package main

import (
	"context"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
	"os"
	"reg_go/internal/data"
	"reg_go/internal/email"
	"reg_go/internal/proxy"
	"reg_go/internal/subscription"

	"reg_go/internal/storage"
	"reg_go/internal/task"
	"reg_go/internal/updater"
	"time"
)

type App struct {
	ctx context.Context
}

// NewApp creates a new App instance
func NewApp() *App {
	return &App{}
}

// startup is called when the application starts
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Redirect logs to memory
	log.SetOutput(&logWriter{app: a})
	log.SetFlags(log.Ltime)

	// Center the window
	go func() {
		time.Sleep(200 * time.Millisecond)
		runtime.WindowCenter(ctx)
	}()

	// Clean up temp files from previous update
	go updater.CleanupTemp()
}

// shutdown is called when the application closes
func (a *App) shutdown(ctx context.Context) {
	storage.FlushAccountsSync()
}

// OpenURL opens a URL in the system default browser
func (a *App) OpenURL(url string) {
	runtime.BrowserOpenURL(a.ctx, url)
}

// logWriter custom log writer that routes logs based on running state
type logWriter struct {
	app *App
}

func (w *logWriter) Write(p []byte) (int, error) {
	msg := string(p)
	task.Manager.AppendLog(msg)
	return os.Stderr.Write(p)
}

// GetStatus returns the task status
func (a *App) GetStatus() map[string]interface{} {
	return task.Manager.GetStatus()
}

// GetLogs returns logs
func (a *App) GetLogs() []string {
	return task.Manager.GetLogs()
}

// GetOverview returns global overview data
func (a *App) GetOverview() map[string]interface{} {
	// Outlook account statistics
	outlookTotal, outlookRegistered, outlookSuccess, outlookPending := countOutlookAccounts()

	// Current task status
	taskStatus := task.Manager.GetStatus()

	return map[string]interface{}{
		"version": updater.GetCurrentVersion(),
		"kiro": map[string]interface{}{
			"taskRunning":   taskStatus["running"],
			"taskSuccess":   taskStatus["success"],
			"taskFailed":    taskStatus["failed"],
			"taskCompleted": taskStatus["completed"],
			"taskTotal":     taskStatus["total"],
		},
		"outlook": map[string]interface{}{
			"total":      outlookTotal,
			"registered": outlookRegistered,
			"success":    outlookSuccess,
			"pending":    outlookPending,
		},
	}
}

// GetTaskStatus returns real-time task status
func (a *App) GetTaskStatus() map[string]interface{} {
	taskStatus := task.Manager.GetStatus()
	return map[string]interface{}{
		"kiro": map[string]interface{}{
			"taskRunning":   taskStatus["running"],
			"taskSuccess":   taskStatus["success"],
			"taskFailed":    taskStatus["failed"],
			"taskCompleted": taskStatus["completed"],
			"taskTotal":     taskStatus["total"],
		},
	}
}

// countOutlookAccounts counts Outlook accounts
func countOutlookAccounts() (total, registered, success, pending int) {
	accounts := storage.GetAccountsCached()
	if len(accounts) == 0 {
		return
	}
	total = len(accounts)
	for _, acc := range accounts {
		reg, _ := acc["registered"].(bool)
		suc, _ := acc["success"].(bool)
		if reg {
			registered++
			if suc {
				success++
			}
		} else {
			pending++
		}
	}
	return
}

// VerifyLicense verifies a license key
func (a *App) VerifyLicense(licenseKey string) map[string]interface{} {
	return map[string]interface{}{"success": true}
}

// CheckLicense checks local license
func (a *App) CheckLicense() map[string]interface{} {
	return map[string]interface{}{"valid": true}
}

// GetLicenseInfo returns license details
func (a *App) GetLicenseInfo() map[string]interface{} {
	return map[string]interface{}{"success": true, "key": ""}
}

// LogoutLicense logs out of the license
func (a *App) LogoutLicense() map[string]interface{} {
	return map[string]interface{}{"success": true, "message": "Logged out"}
}

// ---- MoeMail ----

func (a *App) GetMoeMailConfigs() []email.MoeMailConfig {
	return email.GetMoeMailConfigs()
}

func (a *App) SaveMoeMailConfigs(configsJSON string) map[string]interface{} {
	return email.SaveMoeMailConfigs(configsJSON)
}

func (a *App) TestMoeMailConnection(configJSON string) map[string]interface{} {
	return email.TestMoeMailConnection(configJSON)
}

// ---- Outlook ----

func (a *App) AddOutlookAccounts(data string) map[string]interface{} {
	return email.AddOutlookAccounts(data)
}

func (a *App) GetOutlookAccounts() []map[string]interface{} {
	return email.GetOutlookAccounts()
}

func (a *App) DeleteOutlookAccount(em string) map[string]interface{} {
	return email.DeleteOutlookAccount(em)
}

func (a *App) ClearOutlookAccounts() map[string]interface{} {
	return email.ClearOutlookAccounts()
}

func (a *App) ClearRegisteredOutlookAccounts() map[string]interface{} {
	return email.ClearRegisteredOutlookAccounts()
}

func (a *App) ImportOutlookFile(filePath string) map[string]interface{} {
	return email.ImportOutlookFile(filePath)
}

// ---- Wails Dialog Helpers ----

// SelectDirectory opens a directory selection dialog (Wails Dialog)
func (a *App) SelectDirectory() string {
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Directory",
	})
	if err != nil {
		log.Printf("Failed to select directory: %v", err)
		return ""
	}
	return path
}

// SelectOutlookFile opens a file selection dialog for Outlook account files (Wails Dialog)
func (a *App) SelectOutlookFile() string {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select Outlook Account File",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "Text Files (*.txt)",
				Pattern:     "*.txt",
			},
			{
				DisplayName: "CSV Files (*.csv)",
				Pattern:     "*.csv",
			},
			{
				DisplayName: "All Files (*.*)",
				Pattern:     "*.*",
			},
		},
	})
	if err != nil {
		log.Printf("Failed to select file: %v", err)
		return ""
	}
	return path
}

// GetDataDir returns the current storage directory for the frontend
func (a *App) GetDataDir() string {
	return storage.GetDataDir()
}

// SetDataDir sets a custom storage directory (auto-migrates old data)
func (a *App) SetDataDir(dir string) map[string]interface{} {
	path, err := storage.SetDataDirPath(dir)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	return map[string]interface{}{"success": true, "path": path}
}

// ResetDataDir resets to the default storage directory
func (a *App) ResetDataDir() map[string]interface{} {
	path := storage.ResetDataDirPath()
	return map[string]interface{}{"success": true, "path": path}
}

// GetResultOutputDir returns the registration result output directory (where plaintext accounts.json is written)
func (a *App) GetResultOutputDir() string {
	return storage.GetResultOutputDir()
}

// SetResultOutputDir sets the registration result output directory
func (a *App) SetResultOutputDir(dir string) map[string]interface{} {
	path, err := storage.SetResultOutputDir(dir)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	return map[string]interface{}{"success": true, "path": path}
}

// ResetResultOutputDir resets to the default output directory
func (a *App) ResetResultOutputDir() map[string]interface{} {
	path := storage.ResetResultOutputDir()
	return map[string]interface{}{"success": true, "path": path}
}

// GetProxy returns the current global proxy (empty string = direct connection)
func (a *App) GetProxy() string {
	return storage.GetProxy()
}

// SetProxy saves the global proxy; shorthand input (host:port:user:pass etc.) is auto-normalized;
// after saving, detects proxy exit IP and attribution info and returns them together.
func (a *App) SetProxy(raw string) map[string]interface{} {
	normalized, err := storage.SetProxy(raw)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	resp := map[string]interface{}{"success": true, "proxy": normalized}
	if normalized != "" {
		resp["detect"] = proxy.Detect(normalized)
	}
	return resp
}

// DetectProxy tests a proxy without saving, used for "test connection"
func (a *App) DetectProxy(raw string) proxy.Info {
	normalized := storage.NormalizeProxyAddress(raw)
	return proxy.Detect(normalized)
}

// ResetProxy clears the proxy, restores direct connection
func (a *App) ResetProxy() map[string]interface{} {
	storage.ResetProxy()
	return map[string]interface{}{"success": true}
}

// StartTask starts a registration task
func (a *App) StartTask(req task.StartTaskRequest) map[string]interface{} {
	return task.StartTask(req)
}

// StopTask stops a registration task
func (a *App) StopTask() map[string]interface{} {
	return task.StopTask(true)
}

// CheckUpdate manually checks for updates
func (a *App) CheckUpdate() map[string]interface{} {
	return updater.CheckUpdate()
}

// DownloadUpdate downloads the update (uses server-cached download URL, no frontend parameters)
func (a *App) DownloadUpdate() map[string]interface{} {
	return updater.DownloadUpdate(a.ctx)
}

// CancelUpdate cancels an ongoing update download
func (a *App) CancelUpdate() map[string]interface{} {
	return updater.CancelUpdate()
}

// ---- Subscription: Batch Fetch Payment Links ----

func accountFromMap(m map[string]interface{}) subscription.Account {
	get := func(k string) string { v, _ := m[k].(string); return v }
	return subscription.Account{
		Email:        get("email"),
		RefreshToken: get("refreshToken"),
		ClientID:     get("clientId"),
		ClientSecret: get("clientSecret"),
		Region:       get("region"),
		Provider:     get("provider"),
		Time:         get("time"),
		Subscription: get("subscription"),
	}
}

// LoadOutputAccounts reads account list from accounts.json in the output directory, with cached subscription link info
func (a *App) LoadOutputAccounts() map[string]interface{} {
	items, err := data.LoadAccounts(storage.GetResultOutputDir())
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	cache := subscription.LoadCache(storage.GetDataDir())
	for _, m := range items {
		if em, _ := m["email"].(string); em != "" {
			if entry, ok := cache[em]; ok {
				m["cachedUrl"] = entry.URL
				m["cachedPlanType"] = entry.PlanType
				m["cachedFetchedAt"] = entry.FetchedAt
			}
		}
	}
	return map[string]interface{}{"success": true, "accounts": items, "outputDir": storage.GetResultOutputDir()}
}

// GetSubscriptionPlans fetches available subscription plans using the first valid account (email can be specified)
func (a *App) GetSubscriptionPlans(email string) map[string]interface{} {
	items, err := data.LoadAccounts(storage.GetResultOutputDir())
	if err != nil || len(items) == 0 {
		return map[string]interface{}{"success": false, "error": "No accounts found"}
	}
	// If email is specified, use that account first
	if email != "" {
		for _, m := range items {
			if e, _ := m["email"].(string); e == email {
				acc := accountFromMap(m)
				token, err := subscription.RefreshAccessToken(acc)
				if err != nil {
					return map[string]interface{}{"success": false, "error": err.Error()}
				}
				plans, err := subscription.ListPlans(acc, token)
				if err != nil {
					return map[string]interface{}{"success": false, "error": err.Error()}
				}
				return map[string]interface{}{"success": true, "plans": plans}
			}
		}
		return map[string]interface{}{"success": false, "error": "Account not found: " + email}
	}
	var lastErr error
	for _, m := range items {
		acc := accountFromMap(m)
		if acc.RefreshToken == "" || acc.ClientID == "" {
			continue
		}
		token, err := subscription.RefreshAccessToken(acc)
		if err != nil {
			lastErr = err
			continue
		}
		plans, err := subscription.ListPlans(acc, token)
		if err != nil {
			lastErr = err
			continue
		}
		return map[string]interface{}{"success": true, "plans": plans}
	}
	msg := "Failed to fetch plan list for all accounts"
	if lastErr != nil {
		msg = lastErr.Error()
	}
	return map[string]interface{}{"success": false, "error": msg}
}

// GetSubscriptionLink fetches payment/trial link for a single account
func (a *App) GetSubscriptionLink(email, planType string) map[string]interface{} {
	items, err := data.LoadAccounts(storage.GetResultOutputDir())
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	var acc subscription.Account
	for _, m := range items {
		if e, _ := m["email"].(string); e == email {
			acc = accountFromMap(m)
			break
		}
	}
	if acc.Email == "" {
		return map[string]interface{}{"success": false, "error": "Account not found: " + email}
	}
	token, err := subscription.RefreshAccessToken(acc)
	if err != nil {
		if subscription.IsSuspended(err) {
			removed, _ := data.DeleteAccount(storage.GetResultOutputDir(), email)
			subscription.DeleteCache(storage.GetDataDir(), email)
			log.Printf("[Subscription] Account %s has been suspended, removed from output file (removed=%v)", email, removed)
			return map[string]interface{}{"success": false, "error": err.Error(), "suspended": true, "removed": removed}
		}
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	url, err := subscription.CreateSubscriptionLink(acc, token, planType)
	if err != nil {
		if subscription.IsSuspended(err) {
			removed, _ := data.DeleteAccount(storage.GetResultOutputDir(), email)
			subscription.DeleteCache(storage.GetDataDir(), email)
			log.Printf("[Subscription] Account %s has been suspended, removed from output file (removed=%v)", email, removed)
			return map[string]interface{}{"success": false, "error": err.Error(), "suspended": true, "removed": removed}
		}
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	_ = subscription.PutCache(storage.GetDataDir(), email, url, planType)
	return map[string]interface{}{"success": true, "url": url}
}
