package core

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"time"

	"reg_go/internal/email"
	httputil "reg_go/internal/http"
)

// Step6SubmitEmail submits the email
func (r *Registrar) Step6SubmitEmail() (string, error) {
	log.Printf("[6] Submit Email %s", r.Email)
	api := fmt.Sprintf("%s/platform/%s/api/execute", r.Cfg.SigninBase, r.Cfg.DirectoryID)
	ref := fmt.Sprintf("%s/platform/%s/login?workflowStateHandle=%s",
		r.Cfg.SigninBase, r.Cfg.DirectoryID, r.WorkflowHandle)
	fp := r.GenFP("signin", "PageSubmit", len(r.Email), r.Email)

	rid := NewUUID()
	h := r.BuildHeaders(ref, r.Cfg.SigninBase)
	h["x-amzn-requestid"] = rid
	h["x-amz-date"] = GmtDate()
	h["priority"] = "u=1, i"

	body, status, respH, err := r.DoPostRaw(api, map[string]interface{}{
		"stepId":              "get-identity-user",
		"workflowStateHandle": r.WorkflowHandle,
		"actionId":            "SUBMIT",
		"inputs": []interface{}{
			map[string]string{"input_type": "UserRequestInput", "username": r.Email},
			map[string]string{"input_type": "ApplicationTypeRequestInput", "applicationType": "SSO_INDIVIDUAL_ID"},
			map[string]interface{}{
				"input_type":  "UserEventRequestInput",
				"directoryId": r.Cfg.DirectoryID,
				"userName":    r.Email,
				"userEvents": []map[string]interface{}{{
					"input_type":      "UserEvent",
					"eventType":       "PAGE_SUBMIT",
					"pageName":        "IDENTIFICATION",
					"timeSpentOnPage": 5000,
				}},
			},
			map[string]string{"input_type": "FingerPrintRequestInput", "fingerPrint": fp},
		},
		"visitorId": r.VisitorID,
		"requestId": rid,
	}, h)
	if err != nil {
		return "", err
	}
	httputil.SaveCookies(r.Cookies, respH)

	var data map[string]interface{}
	json.Unmarshal(body, &data)
	if wh, ok := data["workflowStateHandle"].(string); ok {
		r.WorkflowHandle = wh
	}

	if status == 400 {
		return "signup", nil
	} else if status == 200 {
		return "login", nil
	}
	return "", fmt.Errorf("submit email failed: %d - %s", status, string(body)[:min(200, len(body))])
}

// Step7Signup registration
func (r *Registrar) Step7Signup() error {
	log.Println("[7] Register (SIGNUP)")
	api := fmt.Sprintf("%s/platform/%s/api/execute", r.Cfg.SigninBase, r.Cfg.DirectoryID)
	ref := fmt.Sprintf("%s/platform/%s/login?workflowStateHandle=%s",
		r.Cfg.SigninBase, r.Cfg.DirectoryID, r.WorkflowHandle)
	fp := r.GenFP("signup", "PageSubmit", 0, "")

	rid := NewUUID()
	h := r.BuildHeaders(ref, r.Cfg.SigninBase)
	h["x-amzn-requestid"] = rid
	h["x-amz-date"] = GmtDate()
	h["priority"] = "u=1, i"

	body, _, respH, err := r.DoPostRaw(api, map[string]interface{}{
		"stepId":              "get-identity-user",
		"workflowStateHandle": r.WorkflowHandle,
		"actionId":            "SIGNUP",
		"inputs": []interface{}{
			map[string]string{"input_type": "UserRequestInput", "username": r.Email},
			map[string]string{"input_type": "FingerPrintRequestInput", "fingerPrint": fp},
		},
		"visitorId": r.VisitorID,
		"requestId": rid,
	}, h)
	if err != nil {
		return err
	}
	httputil.SaveCookies(r.Cookies, respH)

	var data map[string]interface{}
	json.Unmarshal(body, &data)
	if redir, ok := data["redirect"].(map[string]interface{}); ok {
		if rurl, ok := redir["url"].(string); ok && strings.Contains(rurl, "workflowStateHandle=") {
			r.WorkflowHandle = httputil.SplitAfter(rurl, "workflowStateHandle=")
		}
	}
	return nil
}

// Step7_5SignupInit Signup API initialization
func (r *Registrar) Step7_5SignupInit() error {
	log.Println("[7.5] Signup API Initialization")
	api := fmt.Sprintf("%s/platform/%s/signup/api/execute", r.Cfg.SigninBase, r.Cfg.DirectoryID)
	ref := fmt.Sprintf("%s/platform/%s/signup?workflowStateHandle=%s",
		r.Cfg.SigninBase, r.Cfg.DirectoryID, r.WorkflowHandle)

	fp := r.GenFP("signup", "first_load", 0, "")
	rid := NewUUID()
	h := r.BuildHeaders(ref, r.Cfg.SigninBase)
	h["x-amzn-requestid"] = rid
	h["x-amz-date"] = GmtDate()
	h["priority"] = "u=1, i"

	body, _, respH, err := r.DoPostRaw(api, map[string]interface{}{
		"stepId": "", "workflowStateHandle": r.WorkflowHandle,
		"inputs": []interface{}{
			map[string]string{"input_type": "UserRequestInput", "username": r.Email},
			map[string]string{"input_type": "FingerPrintRequestInput", "fingerPrint": fp},
		},
		"visitorId": r.VisitorID, "requestId": rid,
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
	if data["stepId"] != "start" {
		return fmt.Errorf("Signup init returned unexpected stepId: %v", data["stepId"])
	}

	// Second request
	fp = r.GenFP("signup", "PageLoad", 0, "")
	rid = NewUUID()
	h = r.BuildHeaders(ref, r.Cfg.SigninBase)
	h["x-amzn-requestid"] = rid
	h["x-amz-date"] = GmtDate()
	h["priority"] = "u=1, i"

	body, _, respH, err = r.DoPostRaw(api, map[string]interface{}{
		"stepId": "start", "workflowStateHandle": r.WorkflowHandle,
		"inputs": []interface{}{
			map[string]string{"input_type": "UserRequestInput", "username": r.Email},
			map[string]string{"input_type": "FingerPrintRequestInput", "fingerPrint": fp},
		},
		"visitorId": r.VisitorID, "requestId": rid,
	}, h)
	if err != nil {
		return err
	}
	httputil.SaveCookies(r.Cookies, respH)

	json.Unmarshal(body, &data)
	if wh, ok := data["workflowStateHandle"].(string); ok {
		r.WorkflowHandle = wh
	}
	if redir, ok := data["redirect"].(map[string]interface{}); ok {
		if rurl, ok := redir["url"].(string); ok && strings.Contains(rurl, "workflowID=") {
			wid := httputil.SplitAfter(rurl, "workflowID=")
			if i := strings.IndexByte(wid, '#'); i >= 0 {
				wid = wid[:i]
			}
			r.WorkflowID = wid
		}
	}
	if r.WorkflowID == "" {
		return fmt.Errorf("Signup init did not return workflowID")
	}
	return nil
}

// Step7_8ProfileInit Profile page initialization
func (r *Registrar) Step7_8ProfileInit() error {
	log.Println("[7.8] Profile Page Initialization")
	r.Ubid = httputil.UbidGen()
	r.Cookies["aws-user-profile-ubid"] = r.Ubid
	r.Cookies["i18next"] = "zh-CN"
	if _, ok := r.Cookies["awsccc"]; !ok {
		r.Cookies["awsccc"] = httputil.Awsccc()
	}

	url := fmt.Sprintf("%s/?workflowID=%s", r.Cfg.ProfileBase, r.WorkflowID)
	_, _, respH, err := r.DoGet(url, map[string]string{
		"Accept":         "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"User-Agent":     r.Identity.UA,
		"sec-fetch-dest": "document",
		"sec-fetch-mode": "navigate",
	})
	if err != nil {
		return err
	}
	httputil.SaveCookies(r.Cookies, respH)
	r.FPCtx.ResetPerfTiming()
	return r.FetchD2CToken(r.Cfg.ProfileBase, url)
}

// Step8ProfileStart Profile start
func (r *Registrar) Step8ProfileStart() error {
	log.Println("[8] Profile Start")
	ref := fmt.Sprintf("%s/?workflowID=%s", r.Cfg.ProfileBase, r.WorkflowID)
	fp := r.GenFP("profile", "PageLoad", 0, "")

	body, _, _, err := r.DoPostRaw(r.Cfg.ProfileBase+"/api/start", map[string]interface{}{
		"workflowID": r.WorkflowID,
		"browserData": map[string]interface{}{
			"attributes": map[string]interface{}{
				"fingerprint":     fp,
				"eventTimestamp":  time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
				"timeSpentOnPage": "38",
				"eventType":       "PageLoad",
				"ubid":            r.Ubid,
				"visitorId":       r.VisitorID,
			},
			"cookies": map[string]interface{}{},
		},
	}, r.BuildProfileHeaders(ref))
	if err != nil {
		return err
	}

	var data map[string]interface{}
	json.Unmarshal(body, &data)
	r.WorkflowState, _ = data["workflowState"].(string)
	if r.WorkflowState == "" {
		return fmt.Errorf("Profile start did not return workflowState: %s", string(body))
	}
	if len(r.WorkflowState) > 30 {
		log.Printf("workflowState=%s...", r.WorkflowState[:30])
	}
	return nil
}

// Step9SendOTP sends the verification code
func (r *Registrar) Step9SendOTP() error {
	log.Println("[9] Send Verification Code")

	// Outlook mode: record mail count before sending
	if r.Cfg.UseOutlook && r.Cfg.OutlookAccount != nil {
		count, err := email.GetInboxCount(*r.Cfg.OutlookAccount)
		if err != nil {
			log.Printf("Failed to get mail count: %v, defaulting to 0", err)
		} else {
			r.OutlookMailCount = count
			log.Printf("Mail count before send: %d", count)
		}
	}

	ref := fmt.Sprintf("%s/?workflowID=%s", r.Cfg.ProfileBase, r.WorkflowID)
	timeOnPage := 5000 + rand.Intn(3001)
	fp := r.GenFPWithTime("profile", "PageSubmit", timeOnPage, len(r.Email), r.Email)
	tsp := fmt.Sprintf("%d", timeOnPage)

	reqPayload := map[string]interface{}{
		"workflowState": r.WorkflowState,
		"email":         r.Email,
		"browserData": map[string]interface{}{
			"attributes": map[string]interface{}{
				"fingerprint":     fp,
				"eventTimestamp":  time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
				"timeSpentOnPage": tsp,
				"pageName":        "EMAIL_COLLECTION",
				"eventType":       "PageSubmit",
				"ubid":            r.Ubid,
				"visitorId":       r.VisitorID,
			},
			"cookies": map[string]interface{}{},
		},
	}

	respBody, status, _, err := r.DoPostRaw(r.Cfg.ProfileBase+"/api/send-otp", reqPayload, r.BuildProfileHeaders(ref))
	if err != nil {
		return err
	}
	if status != 200 {
		if r.Cfg.Debug {
			log.Printf("[DEBUG] send-otp failed: status=%d, body=%s, fp_len=%d", status, string(respBody), len(fp))
		}
		return fmt.Errorf("send-otp failed (%d)", status)
	}
	log.Println("Verification code sent")
	return nil
}

// Step10GetOTP waits for verification code (temporary email or Outlook IMAP)
func (r *Registrar) Step10GetOTP() (string, error) {
	log.Println("[10] Wait for Verification Code")
	if r.Cfg.UseOutlook && r.Cfg.OutlookAccount != nil {
		code, err := email.WaitForOTP(*r.Cfg.OutlookAccount, r.OutlookMailCount, 120, 5)
		if err != nil {
			return "", err
		}
		log.Printf("Verification code: %s", code)
		return code, nil
	}
	code, err := r.EmailSvc.WaitForCode(120, 3)
	if err != nil {
		return "", err
	}
	log.Printf("Verification code: %s", code)
	return code, nil
}
