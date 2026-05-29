package browser

import (
	"fmt"
	"math/rand"
	"time"
)

// FingerprintContext keeps hardware-level fingerprint fields consistent within the same session
type FingerprintContext struct {
	Identity      *BrowserIdentity
	CanvasHash    int32
	HistogramBins [256]int
	LsUbidSignin  string
	LsUbidProfile string
	perfTiming    map[string]int64
	startTime     *int64
}

// NewFPContext creates a fingerprint context
func NewFPContext(identity *BrowserIdentity) *FingerprintContext {
	ts := time.Now().Unix()
	return &FingerprintContext{
		Identity:   identity,
		CanvasHash: identity.CanvasHash,
		HistogramBins: identity.HistogramBase,
		LsUbidSignin: fmt.Sprintf("%s-%07d-%07d:%d",
			identity.LsubidPrefixSignin, rand.Intn(10000000), rand.Intn(10000000), ts),
	}
}

// GetLsUbid returns the lsUbid for the corresponding domain
func (c *FingerprintContext) GetLsUbid(pageType string) string {
	if pageType == "profile" {
		if c.LsUbidProfile == "" {
			var ts int64
			if c.perfTiming != nil {
				ts = c.perfTiming["loadEventEnd"] / 1000
			} else {
				ts = time.Now().Unix()
			}
			c.LsUbidProfile = fmt.Sprintf("%s-%07d-%07d:%d",
				c.Identity.LsubidPrefixProfile, rand.Intn(10000000), rand.Intn(10000000), ts)
		}
		return c.LsUbidProfile
	}
	return c.LsUbidSignin
}

// GetPerfTiming returns performance.timing
func (c *FingerprintContext) GetPerfTiming(nowMs int64) map[string]int64 {
	if c.perfTiming == nil {
		c.perfTiming = GenPerfTiming(nowMs)
	}
	return c.perfTiming
}

// GetStartTime returns the page start timestamp
func (c *FingerprintContext) GetStartTime(nowMs int64) int64 {
	if c.startTime == nil {
		t := nowMs
		c.startTime = &t
	}
	return *c.startTime
}

// ResetPerfTiming resets timing when switching to a new page
func (c *FingerprintContext) ResetPerfTiming() {
	c.perfTiming = nil
}

// GenerateFingerprintJSON generates fingerprint JSON (unencrypted) for remote encryption use
func GenerateFingerprintJSON(
	identity *BrowserIdentity,
	locationURL, referrer string,
	ctx *FingerprintContext,
	pageType, eventType string,
	timeOnPage, emailLen int,
	email string,
) string {
	nowMs := time.Now().UnixMilli()
	fpData := BuildFingerprintData(identity, locationURL, referrer, nowMs, ctx,
		pageType, eventType, timeOnPage, emailLen, email)
	return MarshalOrdered(fpData)
}
