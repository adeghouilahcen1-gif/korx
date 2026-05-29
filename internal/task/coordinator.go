package task

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"strings"
	"sync"
	"time"

	"reg_go/internal/core"
	"reg_go/internal/data"
	"reg_go/internal/email"
	"reg_go/internal/storage"
)

// StartTaskRequest start task request
type StartTaskRequest struct {
	Count             int                              `json:"count"`
	Concurrency       int                              `json:"concurrency"`
	Delay             int                              `json:"delay"`
	OutputPath        string                           `json:"outputPath"`
	EmailProvider     string                           `json:"emailProvider"`     // "outlook" or "moemail"
	MoeMailDomains    []string                         `json:"moemailDomains"`    // selected domain list
	MoeMailConfigs    map[string][]email.MoeMailConfig `json:"moemailConfigs"`    // domain -> config list mapping
	MoeMailRandomMode bool                             `json:"moemailRandomMode"` // whether in random mode
}

// StartTask public method (wrapper)
func StartTask(req StartTaskRequest) map[string]interface{} {
	return startTask(req)
}

// startTask starts a registration task (private method)
func startTask(req StartTaskRequest) map[string]interface{} {
	Manager.mu.Lock()
	if Manager.running {
		Manager.mu.Unlock()
		return map[string]interface{}{"error": "task is already running"}
	}

	// Handle based on email provider type
	emailProvider := req.EmailProvider
	if emailProvider == "" {
		emailProvider = "outlook" // default to Outlook
	}

	var outlookAccounts []email.OutlookAccount

	if emailProvider == "moemail" {
		// MoeMail mode: validate domains and configs
		if len(req.MoeMailDomains) == 0 {
			Manager.mu.Unlock()
			return map[string]interface{}{"error": "please select at least one domain"}
		}
		if len(req.MoeMailConfigs) == 0 {
			Manager.mu.Unlock()
			return map[string]interface{}{"error": "MoeMail config missing"}
		}
		// MoeMail doesn't need pre-loaded accounts, generated dynamically per task
	} else {
		// Outlook mode: load account list
		storedAccounts := storage.GetAccountsCached()
		if len(storedAccounts) == 0 {
			Manager.mu.Unlock()
			return map[string]interface{}{"error": "please add Microsoft email accounts first"}
		}

		// Filter unregistered accounts
		for _, acc := range storedAccounts {
			registered, _ := acc["registered"].(bool)
			if !registered {
				emailAddr, _ := acc["email"].(string)
				password, _ := acc["password"].(string)
				clientID, _ := acc["clientId"].(string)
				refreshToken, _ := acc["refreshToken"].(string)

				outlookAccounts = append(outlookAccounts, email.OutlookAccount{
					Email:        emailAddr,
					Password:     password,
					ClientID:     clientID,
					RefreshToken: refreshToken,
				})
			}
		}

		if len(outlookAccounts) == 0 {
			Manager.mu.Unlock()
			return map[string]interface{}{"error": "no available Outlook accounts (all accounts already registered)"}
		}

		if len(outlookAccounts) < req.Count {
			Manager.mu.Unlock()
			return map[string]interface{}{
				"error": fmt.Sprintf("insufficient Outlook accounts: need %d, only have %d", req.Count, len(outlookAccounts)),
			}
		}
	}

	// Initialize state
	Manager.running = true
	Manager.stopCh = make(chan struct{})
	Manager.total = req.Count
	Manager.completed = 0
	Manager.success = 0
	Manager.failed = 0
	Manager.results = nil
	Manager.startTime = time.Now()
	Manager.mu.Unlock()

	// Clear logs
	Manager.logsMu.Lock()
	Manager.logs = nil
	Manager.logsMu.Unlock()

	// Execute in background
	go runBatch(req, emailProvider, outlookAccounts)

	return map[string]interface{}{"status": "started"}
}

// StopTask stops the task (force cancels all HTTP requests)
func StopTask(force bool) map[string]interface{} {
	Manager.mu.Lock()
	if !Manager.running {
		Manager.mu.Unlock()
		return map[string]interface{}{"error": "no running task"}
	}

	select {
	case <-Manager.stopCh:
	default:
		close(Manager.stopCh)
	}

	// Force cancel all in-progress HTTP requests
	if Manager.cancelFunc != nil {
		Manager.cancelFunc()
	}

	Manager.running = false
	log.Println("[Kiro] Task force stopped, all requests cancelled")
	Manager.mu.Unlock()
	return map[string]interface{}{"status": "force_stopped"}
}

// runBatch executes batch registration
func runBatch(req StartTaskRequest, emailProvider string, outlookAccounts []email.OutlookAccount) {
	// Create cancellable context, immediately interrupt all HTTP requests when stopped
	taskCtx, taskCancel := context.WithCancel(context.Background())
	defer taskCancel()

	Manager.mu.Lock()
	Manager.cancelFunc = taskCancel
	Manager.mu.Unlock()

	defer func() {
		Manager.mu.Lock()
		Manager.running = false
		Manager.cancelFunc = nil
		Manager.mu.Unlock()
	}()

	outDir := req.OutputPath
	if outDir == "" {
		outDir = storage.GetResultOutputDir()
	}
	os.MkdirAll(outDir, 0755)

	taskConfig := core.NewConfig()
	taskConfig.EmailProvider = emailProvider
	taskConfig.Proxy = storage.GetProxy()
	if taskConfig.Proxy != "" {
		log.Printf("[Kiro] Proxy enabled")
	}

	// Prepare MoeMail domain pool in advance
	var moemailDomainPool []string
	var moemailDomainConfigs map[string][]email.MoeMailConfig
	if emailProvider == "moemail" {
		taskConfig.UseMoeMail = true
		moemailDomainPool = req.MoeMailDomains
		moemailDomainConfigs = req.MoeMailConfigs

		if len(moemailDomainPool) == 0 || len(moemailDomainConfigs) == 0 {
			log.Println("[Kiro] MoeMail domains or configs empty, task terminated")
			Manager.mu.Lock()
			Manager.running = false
			Manager.mu.Unlock()
			return
		}

		log.Printf("[Kiro] MoeMail domain pool: %v (%d domains total)", moemailDomainPool, len(moemailDomainPool))
	} else if emailProvider == "outlook" {
		taskConfig.UseOutlook = true
	}

	// Statistics counters
	var statsMu sync.Mutex
	var taskDurations []float64
	var failRegistered, failNetwork, failBanned, failOther int
	taskStartTime := time.Now()

	// Shared account pool (concurrency-safe), goroutines dynamically claim accounts (Outlook mode only)
	var accountPoolMu sync.Mutex
	accountPoolIdx := 0
	nextAccount := func() (email.OutlookAccount, bool) {
		accountPoolMu.Lock()
		defer accountPoolMu.Unlock()
		if accountPoolIdx >= len(outlookAccounts) {
			return email.OutlookAccount{}, false
		}
		acc := outlookAccounts[accountPoolIdx]
		accountPoolIdx++
		return acc, true
	}

	// MoeMail domain pool index (concurrency-safe)
	var moemailDomainIdx int
	var moemailDomainMu sync.Mutex
	nextMoeMailDomain := func() (string, email.MoeMailConfig) {
		moemailDomainMu.Lock()
		defer moemailDomainMu.Unlock()

		var domain string
		if req.MoeMailRandomMode {
			domain = moemailDomainPool[rand.Intn(len(moemailDomainPool))]
		} else {
			domain = moemailDomainPool[moemailDomainIdx%len(moemailDomainPool)]
			moemailDomainIdx++
		}

		configs := moemailDomainConfigs[domain]
		return domain, configs[rand.Intn(len(configs))]
	}

	// send-otp 400 circuit breaker: terminate all concurrent tasks when any task hits this error (triggered only once)
	var otpKillOnce sync.Once
	doTask := func(i int) {
		select {
		case <-Manager.stopCh:
			return
		default:
		}

		taskCfg := *taskConfig
		taskCfg.Password = core.GenPassword()
		var currentEmail string

		// Get email based on provider type
		if emailProvider == "outlook" {
			// Outlook mode: claim account from shared pool
			acc, ok := nextAccount()
			if !ok {
				log.Printf("[Kiro][%d/%d] No available accounts, skipping", i+1, req.Count)
				Manager.mu.Lock()
				Manager.completed++
				Manager.failed++
				Manager.mu.Unlock()
				return
			}
			taskCfg.OutlookAccount = &acc
			currentEmail = acc.Email
		} else if emailProvider == "moemail" {
			// MoeMail mode: dynamically generate temporary email
			// Get domain and config from domain pool
			domain, config := nextMoeMailDomain()

			// Generate fully random email name
			emailName := email.GenerateEmailName(i)

			// Use 1 hour expiry
			expiryTime := int64(3600000) // 1 hour (milliseconds)

			log.Printf("[Kiro][%d/%d] Creating MoeMail email: %s@%s (config: %s)", i+1, req.Count, emailName, domain, config.Name)

			// Create MoeMail provider
			provider, err := email.NewMoeMailProvider(config, emailName, expiryTime, domain)
			if err != nil {
				log.Printf("[Kiro][%d/%d] Failed to generate MoeMail email: %v", i+1, req.Count, err)
				Manager.mu.Lock()
				Manager.completed++
				Manager.failed++
				Manager.mu.Unlock()
				return
			}

			taskCfg.MoeMailProvider = provider
			currentEmail = provider.GetAddress()
		}

		log.Printf("[Kiro][%d/%d] Starting registration", i+1, req.Count)
		itemStart := time.Now()

		const maxAttempts = 2

		var result map[string]interface{}
	retryLoop:
		for attempt := 0; attempt < maxAttempts; attempt++ {
			// Check stop signal before each retry
			select {
			case <-Manager.stopCh:
				return
			default:
			}

			if attempt > 0 {
				log.Printf("[Kiro][%d/%d] Retry attempt %d", i+1, req.Count, attempt)
				select {
				case <-Manager.stopCh:
					return
				case <-time.After(time.Duration(2+attempt) * time.Second):
				}
			}

			if taskCtx.Err() != nil {
				return
			}

			reg := core.NewRegistrar(&taskCfg)
			reg.Ctx = taskCtx
			reg.TaskLabel = fmt.Sprintf("%d/%d", i+1, req.Count)
			result = reg.Run()

			if result["status"] == "success" {
				break
			}

			errorMsg, _ := result["error"].(string)

			// AWS circuit breaker: terminate all tasks when any hits 400/BLOCKED/IP-flagged errors
			// Continuing after trigger would only waste emails and proxy quota
			if isKillSwitchError(errorMsg) {
				otpKillOnce.Do(func() {
					log.Printf("[Kiro] Circuit breaker error detected (%s), immediately terminating all registration tasks", errorMsg)
					go StopTask(true)
				})
				break
			}

			// Email already registered: mark current account, switch to next (reset attempt)
			if taskConfig.UseOutlook && strings.Contains(errorMsg, "email already registered") {
				log.Printf("[Kiro][%d/%d] %s already registered, marking and switching account", i+1, req.Count, currentEmail)
				email.UpdateAccountStatus(currentEmail, true, false)
				acc, ok := nextAccount()
				if ok {
					taskCfg.OutlookAccount = &acc
					taskCfg.Password = core.GenPassword()
					currentEmail = acc.Email
					attempt = -1 // switch account: reset proxy budget
					continue retryLoop
				}
				// Account pool exhausted
				log.Printf("[Kiro][%d/%d] Account pool exhausted", i+1, req.Count)
				break
			}

			// Point of no return: Step12 completed but overall failed -> email consumed, don't retry with new proxy
			if pwSet, _ := result["passwordSet"].(bool); pwSet {
				log.Printf("[Kiro][%d/%d] Password set but verification failed, email consumed, no more retries", i+1, req.Count)
				break
			}

			// Non-retryable error types (context cancelled / banned / temp email duplicate)
			noRetryErrors := []string{"suspended", "temporary email cannot already exist", "failed to generate email", "context canceled", "context deadline exceeded"}
			shouldRetry := true
			for _, noRetry := range noRetryErrors {
				if strings.Contains(errorMsg, noRetry) {
					shouldRetry = false
					break
				}
			}

			if !shouldRetry || attempt >= maxAttempts-1 {
				break
			}

			log.Printf("[Kiro][%d/%d] Registration failed: %s, preparing to retry", i+1, req.Count, errorMsg)
		}

		itemDuration := time.Since(itemStart).Seconds()

		Manager.mu.Lock()
		Manager.results = append(Manager.results, result)
		Manager.completed++

		success := result["status"] == "success"
		if success {
			Manager.success++
		} else {
			Manager.failed++
		}
		completedCount := Manager.completed
		Manager.mu.Unlock()

		// Statistics classification
		statsMu.Lock()
		taskDurations = append(taskDurations, itemDuration)
		if !success {
			errorMsg, _ := result["error"].(string)
			errClass := classifyError(errorMsg)
			switch errClass {
			case "registered":
				failRegistered++
			case "banned":
				failBanned++
			default:
				if strings.Contains(errorMsg, "timeout") || strings.Contains(errorMsg, "network") || strings.Contains(errorMsg, "connection") || strings.Contains(errorMsg, "TLS") {
					failNetwork++
				} else {
					failOther++
				}
			}
		}
		statsMu.Unlock()

		// log.Printf must be called outside state.mu, otherwise deadlock with logWriter
		if !success {
			if errMsg, ok := result["error"].(string); ok {
				log.Printf("[Kiro][%d/%d] Failed: %s (%s)", completedCount, req.Count, errMsg, currentEmail)
			}
		}

		// Only mark email as registered after password is set (passwordSet=true)
		// Emails that failed at earlier steps are not marked, equivalent to returning to pool
		if taskConfig.UseOutlook && currentEmail != "" {
			passwordSet, _ := result["passwordSet"].(bool)
			if passwordSet {
				email.UpdateAccountStatus(currentEmail, true, success)
			}
			// Failed emails without password set are not marked registered, can be reused in next task
		}
		if success {
			if err := data.SaveKiroSuccess(result, outDir); err != nil {
				log.Printf("[Kiro] Failed to save result: %v", err)
			}
		}
	}

	if req.Concurrency > 1 {
		log.Printf("[Kiro] Starting concurrent tasks: %d tasks, concurrency %d", req.Count, req.Concurrency)
		sem := make(chan struct{}, req.Concurrency)
		var wg sync.WaitGroup
	loop:
		for i := 0; i < req.Count; i++ {
			select {
			case <-Manager.stopCh:
				break loop
			default:
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(idx int) {
				defer wg.Done()
				defer func() { <-sem }()
				doTask(idx)
			}(i)
		}
		wg.Wait()
	} else {
		log.Printf("[Kiro] Starting sequential tasks: %d tasks", req.Count)
		for i := 0; i < req.Count; i++ {
			select {
			case <-Manager.stopCh:
				log.Println("Task stopped")
				return
			default:
			}
			doTask(i)
			if req.Delay > 0 && i < req.Count-1 {
				time.Sleep(time.Duration(req.Delay) * time.Second)
			}
		}
	}

	totalDuration := time.Since(taskStartTime).Seconds()

	Manager.mu.Lock()
	sucCount := Manager.success
	failCount := Manager.failed
	totalCount := Manager.completed
	Manager.mu.Unlock()

	// Calculate average duration
	var avgDur float64
	if len(taskDurations) > 0 {
		var sum float64
		for _, d := range taskDurations {
			sum += d
		}
		avgDur = sum / float64(len(taskDurations))
	}

	// Statistics report
	log.Println("[Kiro] ═══════════════════════════════")
	log.Printf("[Kiro] Task completed — Total: %d, Success: %d, Failed: %d", totalCount, sucCount, failCount)
	log.Printf("[Kiro] Total duration: %.1fs, Average: %.1fs/task", totalDuration, avgDur)
	if totalCount > 0 {
		log.Printf("[Kiro] Success rate: %.1f%%", float64(sucCount)/float64(totalCount)*100)
	}
	if failCount > 0 {
		log.Printf("[Kiro] Failure details:")
		if failRegistered > 0 {
			log.Printf("[Kiro]   Email already registered: %d (%.0f%%)", failRegistered, float64(failRegistered)/float64(totalCount)*100)
		}
		if failBanned > 0 {
			log.Printf("[Kiro]   Account banned: %d (%.0f%%)", failBanned, float64(failBanned)/float64(totalCount)*100)
		}
		if failNetwork > 0 {
			log.Printf("[Kiro]   Network issues: %d (%.0f%%)", failNetwork, float64(failNetwork)/float64(totalCount)*100)
		}
		if failOther > 0 {
			log.Printf("[Kiro]   Other errors: %d (%.0f%%)", failOther, float64(failOther)/float64(totalCount)*100)
		}
	}
	if sucCount > 0 {
		log.Printf("[Kiro] Success results: %s", outDir)
	}
	log.Println("[Kiro] ═══════════════════════════════")
}

// classifyError roughly classifies errors based on message, used for statistics display.
func classifyError(errorMsg string) string {
	if errorMsg == "" {
		return "failed"
	}
	if strings.Contains(errorMsg, "suspended") {
		return "banned"
	}
	if strings.Contains(errorMsg, "email already registered") || strings.Contains(errorMsg, "temporary email cannot already exist") {
		return "registered"
	}
	return "failed"
}

// isKillSwitchError determines if the error is a circuit-breaker-level error meaning "AWS has blacklisted us, no point continuing".
// If triggered, immediately terminate all concurrent tasks. Distinct from transient failures (network timeout, OTP delay).
func isKillSwitchError(errorMsg string) bool {
	if errorMsg == "" {
		return false
	}
	triggers := []string{
		"send-otp failed (400)",                 // Step9 raw 400
		"Registration blocked",                  // formatError translation for BLOCKED/registration request blocked
		"IP or browser fingerprint detected",    // fingerprint/IP flagged
		"BLOCKED",                               // risk control flag directly in response body
		"registration request blocked",
	}
	for _, t := range triggers {
		if strings.Contains(errorMsg, t) {
			return true
		}
	}
	return false
}
