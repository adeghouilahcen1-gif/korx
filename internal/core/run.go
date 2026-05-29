package core

import (
	"log"
	"regexp"
	"strings"
	"time"
)

// urlRegex replaces full URLs in logs/errors with <endpoint> to avoid exposing backend addresses.
var urlRegex = regexp.MustCompile(`https?://[^\s"'<>]+`)

// scrubURLs replaces all http(s):// URLs in a string with <endpoint>.
// Used for error messages exposed to UI logs, to avoid leaking aws/amazonaws/kiro backend domains.
func scrubURLs(s string) string {
	return urlRegex.ReplaceAllString(s, "<endpoint>")
}

// formatError converts technical errors to user-friendly error messages
func (r *Registrar) formatError(step string, err error) string {
	errMsg := scrubURLs(err.Error())

	// Network connection errors
	if strings.Contains(errMsg, "dial tcp") || strings.Contains(errMsg, "connectex") {
		if strings.Contains(errMsg, "refused") {
			return "Network connection failed: proxy server refused connection, please check proxy settings"
		}
		if strings.Contains(errMsg, "timeout") {
			return "Network connection timed out, please check network or proxy settings"
		}
		return "Network connection failed, please check network or proxy settings"
	}

	// HTTP status code errors
	if strings.Contains(errMsg, "IP or browser fingerprint detected") {
		return "Registration failed: IP or browser fingerprint detected, please change proxy or regenerate fingerprint"
	}
	if strings.Contains(errMsg, "too many requests") {
		return "Registration failed: too many requests, please try again later"
	}
	if strings.Contains(errMsg, "service temporarily unavailable") {
		return "Registration failed: AWS service temporarily unavailable, please try again later"
	}

	// OTP related errors
	if strings.Contains(errMsg, "INVALID_OTP") {
		return "Verification code error: code is invalid or expired, please retry"
	}
	if strings.Contains(errMsg, "verification code wait timed out") {
		return "Verification code receive timed out, please check email service or try again later"
	}

	// Email related errors
	if strings.Contains(errMsg, "email already registered") {
		return "Email already registered, skipping"
	}
	if strings.Contains(errMsg, "failed to get messages") {
		return "Email service error, unable to receive verification code"
	}

	// Registration blocked
	if strings.Contains(errMsg, "BLOCKED") || strings.Contains(errMsg, "registration request blocked") {
		return "Registration blocked: please change IP or try again later"
	}

	// Account banned
	if strings.Contains(errMsg, "suspended") {
		return "Account has been banned"
	}

	// Encryption related errors
	if strings.Contains(errMsg, "JWE encryption failed") || strings.Contains(errMsg, "remote JWE encryption not configured") {
		return "Password encryption failed, please check encryption service configuration"
	}

	// Other known errors returned directly
	if strings.Contains(errMsg, "registration failed:") || strings.Contains(errMsg, "failed:") {
		return errMsg
	}

	// Unknown error, add step info
	stepNames := map[string]string{
		"OIDC":           "Initialize Registration",
		"Device":         "Device Registration",
		"Email":          "Email Verification",
		"Portal":         "Portal Access",
		"WorkflowInit":   "Workflow Initialization",
		"SubmitEmail":    "Submit Email",
		"Signup":         "Registration Flow",
		"SignupInit":     "Registration Initialization",
		"ProfileInit":    "Profile Initialization",
		"ProfileStart":   "Profile Start",
		"SendOTP":        "Send Verification Code",
		"GetOTP":         "Receive Verification Code",
		"CreateIdentity": "Create Identity",
		"SetPassword":    "Set Password",
		"SSOWorkflow":    "SSO Workflow",
		"SSOToken":       "Get Login Credentials",
		"KiroAuthorize":  "Authorize Kiro Access",
		"KiroExchange":   "Get Access Token",
	}

	friendlyStep := stepNames[step]
	if friendlyStep == "" {
		friendlyStep = step
	}

	return friendlyStep + " failed: " + errMsg
}


// ctxCancelled checks if the context has been cancelled
func (r *Registrar) ctxCancelled() bool {
	return r.Ctx != nil && r.Ctx.Err() != nil
}

// Run executes the complete registration workflow
func (r *Registrar) Run() map[string]interface{} {
	// Check context immediately at entry
	if r.ctxCancelled() {
		return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email}
	}

	steps := []struct {
		name string
		fn   func() error
	}{
		{"OIDC", r.Step1OIDC},
		{"Device", r.Step2Device},
		{"Email", r.Step3Email},
		{"Portal", r.Step4Portal},
		{"WorkflowInit", r.Step5WorkflowInit},
	}

	prefix := "[Kiro]"
	if r.TaskLabel != "" {
		prefix = "[Kiro][" + r.TaskLabel + "]"
	}

	for _, s := range steps {
		if r.ctxCancelled() {
			return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email}
		}
		if err := s.fn(); err != nil {
			friendlyErr := r.formatError(s.name, err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email}
		}
	}

	// Step 6: Submit email
	status, err := r.Step6SubmitEmail()
	if err != nil {
		friendlyErr := r.formatError("SubmitEmail", err)
		log.Printf("%s %s", prefix, friendlyErr)
		return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email}
	}

	if status == "signup" {
		signupSteps := []struct {
			name string
			fn   func() error
		}{
			{"Signup", r.Step7Signup},
			{"SignupInit", r.Step7_5SignupInit},
			{"ProfileInit", r.Step7_8ProfileInit},
			{"ProfileStart", r.Step8ProfileStart},
			{"SendOTP", r.Step9SendOTP},
		}
		for _, s := range signupSteps {
			if r.ctxCancelled() {
				return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email}
			}
			if err := s.fn(); err != nil {
				friendlyErr := r.formatError(s.name, err)
				log.Printf("%s %s", prefix, friendlyErr)
				return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email}
			}
		}

		otp, err := r.Step10GetOTP()
		if err != nil {
			friendlyErr := r.formatError("GetOTP", err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email}
		}

		// Step 11: Create identity
		if r.ctxCancelled() {
			return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email}
		}
		if err := r.Step11CreateIdentity(otp); err != nil {
			friendlyErr := r.formatError("CreateIdentity", err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email}
		}

		// Step 12: Set password (only after this step succeeds is the email truly consumed)
		if r.ctxCancelled() {
			return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email}
		}
		if err := r.Step12SetPassword(); err != nil {
			friendlyErr := r.formatError("SetPassword", err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email}
		}
	} else {
		if r.Cfg.UseOutlook {
			log.Printf("%s Email already registered", prefix)
			return map[string]interface{}{"status": "failed", "error": "email already registered, skipping", "email": r.Email}
		}
		log.Printf("%s Email status abnormal", prefix)
		return map[string]interface{}{"status": "failed", "error": "temporary email cannot already exist", "email": r.Email}
	}

	// ========== Reaching here means SetPassword succeeded, email has been consumed ==========

	if r.ctxCancelled() {
		return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email, "passwordSet": true}
	}

	finalSteps := []struct {
		name string
		fn   func() error
	}{
		{"SSOWorkflow", r.Step12_8SSOWorkflow},
	}
	for _, s := range finalSteps {
		if err := s.fn(); err != nil {
			friendlyErr := r.formatError(s.name, err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email, "passwordSet": true}
		}
	}

	// Interruptible wait
	if r.Ctx != nil {
		select {
		case <-r.Ctx.Done():
			return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email, "passwordSet": true}
		case <-time.After(2 * time.Second):
		}
	} else {
		time.Sleep(2 * time.Second)
	}

	// Steps 13-15: Get tokens (account already registered, retry on failure instead of re-registering)
	var awsToken map[string]interface{}
	var kiroCode string
	var kiroTokens map[string]interface{}

	// Step13: Get SSO Token (max 3 retries)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			log.Printf("%s [13] Retry getting login credentials (%d/3)", prefix, attempt)
			time.Sleep(2 * time.Second)
		}
		var err error
		awsToken, err = r.Step13SSOToken()
		if err == nil {
			break
		}
		if attempt == 2 {
			friendlyErr := r.formatError("SSOToken", err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email, "passwordSet": true}
		}
	}

	if r.ctxCancelled() {
		return map[string]interface{}{"status": "failed", "error": "task cancelled", "email": r.Email, "passwordSet": true}
	}

	// Step14: Kiro authorization (max 3 retries)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			log.Printf("%s [14] Retry authorizing Kiro access (%d/3)", prefix, attempt)
			time.Sleep(2 * time.Second)
		}
		var err error
		kiroCode, err = r.Step14KiroAuthorize()
		if err == nil {
			break
		}
		if attempt == 2 {
			friendlyErr := r.formatError("KiroAuthorize", err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email, "passwordSet": true}
		}
	}

	// Step15: Exchange tokens (max 3 retries)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			log.Printf("%s [15] Retry getting access token (%d/3)", prefix, attempt)
			time.Sleep(2 * time.Second)
		}
		var err error
		kiroTokens, err = r.Step15KiroExchange(kiroCode)
		if err == nil {
			break
		}
		if attempt == 2 {
			friendlyErr := r.formatError("KiroExchange", err)
			log.Printf("%s %s", prefix, friendlyErr)
			return map[string]interface{}{"status": "failed", "error": friendlyErr, "email": r.Email, "passwordSet": true}
		}
	}

	verify := r.VerifyAlive(awsToken)
	if suspended, _ := verify["suspended"].(bool); suspended {
		log.Printf("%s Account has been banned", prefix)
		return map[string]interface{}{"status": "failed", "error": "suspended", "email": r.Email, "passwordSet": true}
	}

	alive, _ := verify["alive"].(bool)
	if alive {
		log.Printf("%s Registration successful", prefix)
	} else {
		log.Printf("%s Registration completed", prefix)
	}

	return map[string]interface{}{
		"email":         r.Email,
		"password":      r.Cfg.Password,
		"status":        "success",
		"passwordSet":   true,
		"client_id":     r.ClientID,
		"client_secret": r.ClientSecret,
		"device_code":   r.DeviceCode,
		"aws_token":     awsToken,
		"kiro_tokens":   kiroTokens,
		"verify":        verify,
	}
}
