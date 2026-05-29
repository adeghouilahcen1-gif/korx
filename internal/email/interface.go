package email

import (
	"log"
)

// TempEmailService temporary email service interface
type TempEmailService interface {
	// Create creates a temporary email, returns the email address
	Create() string

	// WaitForCode waits for the verification code, returns the code string
	WaitForCode(timeoutSec, intervalSec int) (string, error)

	// GetAddress returns the current email address
	GetAddress() string
}

// moEmailAdapter adapter that wraps MoeMailProvider as TempEmailService
type moEmailAdapter struct {
	baseURL string
	apiKey  string
	provider *MoeMailProvider
}

// NewMoEmailService creates a MoEmail temporary email service (compatible with reg_go core calls)
func NewMoEmailService(baseURL, apiKey string) TempEmailService {
	return &moEmailAdapter{
		baseURL: baseURL,
		apiKey:  apiKey,
	}
}

// Create creates a temporary email
func (a *moEmailAdapter) Create() string {
	config := MoeMailConfig{
		Name:   "auto",
		URL:    a.baseURL,
		APIKey: a.apiKey,
	}

	// Get available domains
	client := NewMoeMailClient(config)
	sysConfig, err := client.GetSystemConfig()
	if err != nil {
		log.Printf("[MoEmail] Failed to get system config: %v", err)
		return ""
	}
	if len(sysConfig.Domains) == 0 {
		log.Printf("[MoEmail] No available domains")
		return ""
	}

	domain := sysConfig.Domains[0]
	name := GenerateEmailName(0)

	provider, err := NewMoeMailProvider(config, name, 3600000, domain)
	if err != nil {
		log.Printf("[MoEmail] Failed to create email: %v", err)
		return ""
	}

	a.provider = provider
	return provider.GetAddress()
}

// WaitForCode waits for the verification code
func (a *moEmailAdapter) WaitForCode(timeout, interval int) (string, error) {
	if a.provider == nil {
		return "", nil
	}
	return a.provider.WaitForCode(timeout, interval)
}

// GetAddress returns the email address
func (a *moEmailAdapter) GetAddress() string {
	if a.provider == nil {
		return ""
	}
	return a.provider.GetAddress()
}
