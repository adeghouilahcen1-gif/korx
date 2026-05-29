package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"strings"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"

	"reg_go/internal/browser"
	"reg_go/internal/crypto"
	"reg_go/internal/email"
	httputil "reg_go/internal/http"
)

// Registrar complete registration workflow
type Registrar struct {
	Cfg      *Config
	Client   tls_client.HttpClient
	Cookies  map[string]string
	Identity *browser.BrowserIdentity
	FPCtx    *browser.FingerprintContext

	VisitorID        string
	Email            string
	EmailSvc         email.TempEmailService // temporary email service
	ClientID         string
	ClientSecret     string
	DeviceCode       string
	UserCode         string
	WorkflowHandle   string
	WorkflowID       string
	WorkflowState    string
	Ubid             string
	RegCode          string
	SignState        string
	AuthCode         string
	SSOState         string
	WdcCSRFToken     string
	SSOToken         string
	KiroCodeVerifier string
	KiroState        string
	KiroClientID     string
	KiroClientSecret string
	KiroRedirectPort int

	// Client extension: task context
	Ctx       context.Context
	TaskLabel string

	// Local encryption
	JWE *crypto.JWEEncryptor

	// Outlook mode: mail count before sending verification code
	OutlookMailCount int
}

// NewRegistrar creates a registrar
func NewRegistrar(cfg *Config) *Registrar {
	identity := browser.RandomIdentity()
	log.Printf("[Fingerprint] Chrome: %s | GPU: %s | Memory: %dGB | Cores: %d | Resolution: %dx%d (%d-bit)", 
		identity.ChromeVer, identity.GPUModel, identity.DeviceMemory, identity.HardwareConcurrency, 
		identity.Screen.Width, identity.Screen.Height, identity.Screen.ColorDepth)

	client := httputil.NewTLSClient(cfg.Proxy, true, identity.ChromeVer)
	return &Registrar{
		Cfg:       cfg,
		Client:    client,
		Cookies:   make(map[string]string),
		Identity:  identity,
		FPCtx:     browser.NewFPContext(identity),
		VisitorID: httputil.VisitorID(),
		JWE:       &crypto.JWEEncryptor{},
	}
}

// isRetryableError checks if it is a retryable transient network error (EOF, connection reset, etc.)
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()
	return strings.Contains(errMsg, "EOF") ||
		strings.Contains(errMsg, "connection reset") ||
		strings.Contains(errMsg, "broken pipe") ||
		strings.Contains(errMsg, "connection refused") ||
		strings.Contains(errMsg, "i/o timeout") ||
		strings.Contains(errMsg, "TLS handshake timeout") ||
		strings.Contains(errMsg, "unexpected EOF")
}

// retryBackoff calculates retry backoff duration (1-2s + random jitter)
func retryBackoff(attempt int) time.Duration {
	base := time.Duration(1000+attempt*500) * time.Millisecond
	jitter := time.Duration(rand.Intn(500)) * time.Millisecond
	return base + jitter
}

// DoPost sends a POST request (with auto-retry)
func (r *Registrar) DoPost(url string, payload interface{}, headers map[string]string) ([]byte, map[string][]string, error) {
	const maxRetries = 2
	var lastErr error
	var payloadBytes []byte
	if payload != nil {
		payloadBytes, _ = json.Marshal(payload)
	}

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			log.Printf("[HTTP] POST retry (%d/%d), waiting for backoff...", attempt, maxRetries)
			time.Sleep(retryBackoff(attempt))
		}

		var body io.Reader
		if payloadBytes != nil {
			body = bytes.NewReader(payloadBytes)
		}
		req, err := http.NewRequest("POST", url, body)
		if err != nil {
			return nil, nil, err
		}
		httputil.SetHeaders(req, headers)
		resp, err := r.Client.Do(req)
		if err != nil {
			lastErr = err
			if isRetryableError(err) {
				continue
			}
			return nil, nil, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.Header, nil
	}
	return nil, nil, lastErr
}

// DoGet sends a GET request, returns full info (with auto-retry)
func (r *Registrar) DoGet(url string, headers map[string]string) ([]byte, int, map[string][]string, error) {
	const maxRetries = 2
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			log.Printf("[HTTP] GET retry (%d/%d), waiting for backoff...", attempt, maxRetries)
			time.Sleep(retryBackoff(attempt))
		}

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, 0, nil, err
		}
		httputil.SetHeaders(req, headers)
		resp, err := r.Client.Do(req)
		if err != nil {
			lastErr = err
			if isRetryableError(err) {
				continue
			}
			return nil, 0, nil, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.StatusCode, resp.Header, nil
	}
	return nil, 0, nil, lastErr
}

// DoPostRaw sends a POST request, returns status code (with auto-retry)
func (r *Registrar) DoPostRaw(url string, payload interface{}, headers map[string]string) ([]byte, int, map[string][]string, error) {
	const maxRetries = 2
	var lastErr error
	var payloadBytes []byte
	if payload != nil {
		payloadBytes, _ = json.Marshal(payload)
	}

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			log.Printf("[HTTP] POST retry (%d/%d), waiting for backoff...", attempt, maxRetries)
			time.Sleep(retryBackoff(attempt))
		}

		var body io.Reader
		if payloadBytes != nil {
			body = bytes.NewReader(payloadBytes)
		}
		req, err := http.NewRequest("POST", url, body)
		if err != nil {
			return nil, 0, nil, err
		}
		httputil.SetHeaders(req, headers)
		resp, err := r.Client.Do(req)
		if err != nil {
			lastErr = err
			if isRetryableError(err) {
				continue
			}
			return nil, 0, nil, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.StatusCode, resp.Header, nil
	}
	return nil, 0, nil, lastErr
}

// GenFP generates a fingerprint
func (r *Registrar) GenFP(pageType, eventType string, emailLen int, emailAddr string) string {
	return r.GenFPWithTime(pageType, eventType, 0, emailLen, emailAddr)
}

// GenFPWithTime generates a fingerprint (with specified page dwell time)
func (r *Registrar) GenFPWithTime(pageType, eventType string, timeOnPage, emailLen int, emailAddr string) string {
	did := r.Cfg.DirectoryID
	var loc, ref string

	switch pageType {
	case "signin":
		loc = fmt.Sprintf("%s/platform/%s/login?workflowStateHandle=%s", r.Cfg.SigninBase, did, r.WorkflowHandle)
	case "signup":
		loc = fmt.Sprintf("%s/platform/%s/signup?workflowStateHandle=%s", r.Cfg.SigninBase, did, r.WorkflowHandle)
	default: // profile
		if eventType == "PageSubmit" {
			loc = fmt.Sprintf("%s/?workflowID=%s#/signup/enter-email", r.Cfg.ProfileBase, r.WorkflowID)
		} else {
			loc = fmt.Sprintf("%s/?workflowID=%s#/signup/start", r.Cfg.ProfileBase, r.WorkflowID)
		}
		if r.WorkflowID == "" {
			loc = r.Cfg.ProfileBase + "/"
		}
	}

	if pageType == "profile" {
		ref = fmt.Sprintf("%s/platform/%s/signup?workflowStateHandle=%s", r.Cfg.SigninBase, did, r.WorkflowHandle)
	} else {
		ref = r.Cfg.ViewBase + "/"
	}

	fpJSON := browser.GenerateFingerprintJSON(r.Identity, loc, ref, r.FPCtx, pageType, eventType, timeOnPage, emailLen, emailAddr)
	return crypto.EncryptFingerprint(fpJSON)
}

// Step1OIDC OIDC registration
func (r *Registrar) Step1OIDC() error {
	log.Println("[1] OIDC Registration")
	body, _, err := r.DoPost(r.Cfg.OIDCBase+"/client/register", map[string]interface{}{
		"clientName": "Amazon Q Developer for command line",
		"clientType": "public",
		"scopes":     []string{"codewhisperer:completions", "codewhisperer:analysis", "codewhisperer:conversations", "codewhisperer:transformations", "codewhisperer:taskassist"},
	}, map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return err
	}
	var data map[string]interface{}
	json.Unmarshal(body, &data)
	r.ClientID, _ = data["clientId"].(string)
	r.ClientSecret, _ = data["clientSecret"].(string)
	if r.ClientID == "" {
		return fmt.Errorf("OIDC registration failed: %s", string(body))
	}
	return nil
}

// Step2Device device authorization
func (r *Registrar) Step2Device() error {
	log.Println("[2] Device Authorization")
	body, _, err := r.DoPost(r.Cfg.OIDCBase+"/device_authorization", map[string]interface{}{
		"clientId": r.ClientID, "clientSecret": r.ClientSecret,
		"startUrl": r.Cfg.StartURL,
	}, map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return err
	}
	var data map[string]interface{}
	json.Unmarshal(body, &data)
	r.DeviceCode, _ = data["deviceCode"].(string)
	r.UserCode, _ = data["userCode"].(string)
	log.Printf("user_code=%s", r.UserCode)
	return nil
}

// Step3Email obtains email (temporary email, Outlook)
func (r *Registrar) Step3Email() error {
	if r.Cfg.UseOutlook && r.Cfg.OutlookAccount != nil {
		log.Println("[3] Using Outlook email")
		r.Email = r.Cfg.OutlookAccount.Email
		log.Printf("email=%s", r.Email)
		return nil
	}
	log.Println("[3] Creating temporary email")
	// If MoEmail URL is not configured, auto-read from saved MoeMail configs
	baseURL := r.Cfg.MoEmailBaseURL
	apiKey := r.Cfg.MoEmailAPIKey
	if baseURL == "" {
		configs := email.GetMoeMailConfigs()
		if len(configs) > 0 {
			baseURL = configs[0].URL
			apiKey = configs[0].APIKey
			log.Printf("[MoEmail] Auto-using saved config: %s", configs[0].Name)
		}
	}
	r.EmailSvc = email.NewMoEmailService(baseURL, apiKey)
	r.Email = r.EmailSvc.Create()
	log.Printf("email=%s", r.Email)
	return nil
}

// Step4Portal Portal initialization
func (r *Registrar) Step4Portal() error {
	log.Println("[4] Portal Initialization")
	r.Cookies["awsccc"] = httputil.Awsccc()

	redirect := fmt.Sprintf("%s/start/#/device?user_code=%s", r.Cfg.ViewBase, r.UserCode)
	url := fmt.Sprintf("%s/login?directory_id=view&redirect_url=%s", r.Cfg.PortalBase, redirect)

	h := map[string]string{
		"Accept":       "application/json, text/plain, */*",
		"Content-Type": "application/json",
		"Origin":       r.Cfg.ViewBase,
		"Referer":      r.Cfg.ViewBase + "/",
		"User-Agent":   r.Identity.UA,
	}

	body, _, respH, err := r.DoGet(url, h)
	if err != nil {
		return err
	}
	httputil.SaveCookies(r.Cookies, respH)

	var data map[string]interface{}
	json.Unmarshal(body, &data)

	rurl, _ := data["redirectUrl"].(string)
	if strings.Contains(rurl, "workflowStateHandle=") {
		r.WorkflowHandle = httputil.SplitAfter(rurl, "workflowStateHandle=")
	}
	if csrf, ok := data["csrfToken"].(string); ok {
		r.Cookies["loginCsrfToken"] = csrf
	}
	if r.WorkflowHandle == "" {
		return fmt.Errorf("Portal did not return workflow handle")
	}

	loginURL := fmt.Sprintf("%s/platform/%s/login?workflowStateHandle=%s",
		r.Cfg.SigninBase, r.Cfg.DirectoryID, r.WorkflowHandle)
	return r.FetchD2CToken(r.Cfg.SigninBase, loginURL)
}

// Step5WorkflowInit workflow initialization
func (r *Registrar) Step5WorkflowInit() error {
	log.Println("[5] Workflow Initialization")
	api := fmt.Sprintf("%s/platform/%s/api/execute", r.Cfg.SigninBase, r.Cfg.DirectoryID)
	ref := fmt.Sprintf("%s/platform/%s/login?workflowStateHandle=%s",
		r.Cfg.SigninBase, r.Cfg.DirectoryID, r.WorkflowHandle)

	fp := r.GenFP("signin", "first_load", 0, "")
	rid := NewUUID()
	h := r.BuildHeaders(ref, r.Cfg.SigninBase)
	h["x-amzn-requestid"] = rid
	h["x-amz-date"] = GmtDate()
	h["priority"] = "u=1, i"

	body, _, respH, err := r.DoPostRaw(api, map[string]interface{}{
		"stepId": "", "workflowStateHandle": r.WorkflowHandle,
		"inputs":    []interface{}{map[string]string{"input_type": "FingerPrintRequestInput", "fingerPrint": fp}},
		"requestId": rid,
	}, h)
	if err != nil {
		return err
	}
	httputil.SaveCookies(r.Cookies, respH)

	var data map[string]interface{}
	json.Unmarshal(body, &data)
	if wh, ok := data["workflowStateHandle"].(string); ok {
		r.WorkflowHandle = wh
	}

	if data["stepId"] == "start" {
		fp = r.GenFP("signin", "PageLoad", 0, "")
		rid = NewUUID()
		h = r.BuildHeaders(ref, r.Cfg.SigninBase)
		h["x-amzn-requestid"] = rid
		h["x-amz-date"] = GmtDate()
		h["priority"] = "u=1, i"

		body, _, respH, err = r.DoPostRaw(api, map[string]interface{}{
			"stepId": "start", "workflowStateHandle": r.WorkflowHandle,
			"inputs":    []interface{}{map[string]string{"input_type": "FingerPrintRequestInput", "fingerPrint": fp}},
			"requestId": rid,
		}, h)
		if err != nil {
			return err
		}
		httputil.SaveCookies(r.Cookies, respH)
		json.Unmarshal(body, &data)
		if wh, ok := data["workflowStateHandle"].(string); ok {
			r.WorkflowHandle = wh
		}
	}
	return nil
}

// NewUUID generates a UUID
func NewUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// GmtDate generates a GMT date string
func GmtDate() string {
	return time.Now().UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")
}
