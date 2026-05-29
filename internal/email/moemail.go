package email

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// MoeMailConfig MoeMail configuration
type MoeMailConfig struct {
	Name   string `json:"name"`   // config name (user-defined)
	URL    string `json:"url"`    // API base URL
	APIKey string `json:"apiKey"` // API Key
}

// MoeMailClient MoeMail API client
type MoeMailClient struct {
	config MoeMailConfig
	client *http.Client
}

// MoeMailSystemConfig system config response
type MoeMailSystemConfig struct {
	EmailDomains string `json:"emailDomains"` // available domains (comma-separated string)
	Domains      []string                      // parsed domain list (not in JSON)
}

// MoeMailEmail email information
type MoeMailEmail struct {
	ID         string `json:"id"`
	Email      string `json:"email"`      // full email address
	Address    string `json:"address"`    // compatible with old format
	Name       string `json:"name"`       // email name (part before @)
	Domain     string `json:"domain"`     // domain
	ExpiryTime int64  `json:"expiryTime"` // milliseconds
	CreatedAt  int64  `json:"createdAt"`
}

// MoeMailMessage message information
type MoeMailMessage struct {
	ID          string `json:"id"`
	FromAddress string `json:"from_address"`
	ToAddress   string `json:"to_address"`
	Subject     string `json:"subject"`
	Content     string `json:"content"` // plain text content
	HTML        string `json:"html"`
	CreatedAt   string `json:"createdAt"`
}

// MoeMailMessagesResponse message list response
type MoeMailMessagesResponse struct {
	Messages   []MoeMailMessage `json:"messages"`
	NextCursor string           `json:"nextCursor"`
}

// NewMoeMailClient creates a MoeMail client
func NewMoeMailClient(config MoeMailConfig) *MoeMailClient {
	return &MoeMailClient{
		config: config,
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

// request sends an HTTP request
func (c *MoeMailClient) request(method, path string, body io.Reader) (*http.Response, error) {
	url := strings.TrimRight(c.config.URL, "/") + path
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}

	req.Header.Set("X-API-Key", c.config.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return c.client.Do(req)
}

// GetSystemConfig retrieves system configuration
func (c *MoeMailClient) GetSystemConfig() (*MoeMailSystemConfig, error) {
	resp, err := c.request("GET", "/api/config", nil)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get config %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var config MoeMailSystemConfig
	if err := json.Unmarshal(body, &config); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w, response content: %s", err, string(body))
	}

	// Parse domain list from emailDomains string
	if config.EmailDomains != "" {
		for _, domain := range strings.Split(config.EmailDomains, ",") {
			domain = strings.TrimSpace(domain)
			if domain != "" {
				config.Domains = append(config.Domains, domain)
			}
		}
	}

	if len(config.Domains) == 0 {
		return nil, fmt.Errorf("API did not return available domains")
	}

	return &config, nil
}

// GenerateEmail generates a temporary email
func (c *MoeMailClient) GenerateEmail(name string, expiryTime int64, domain string) (*MoeMailEmail, error) {
	reqData := map[string]interface{}{
		"name":       name,
		"expiryTime": expiryTime,
		"domain":     domain,
	}
	reqJSON, _ := json.Marshal(reqData)

	resp, err := c.request("POST", "/api/emails/generate", strings.NewReader(string(reqJSON)))
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 && resp.StatusCode != 201 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to generate email %d: %s", resp.StatusCode, string(body))
	}

	var email MoeMailEmail
	if err := json.NewDecoder(resp.Body).Decode(&email); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// Compatible with both response formats
	if email.Email != "" && email.Address == "" {
		email.Address = email.Email
	}

	return &email, nil
}

// GetMessages retrieves the message list
func (c *MoeMailClient) GetMessages(emailID, cursor string) (*MoeMailMessagesResponse, error) {
	path := fmt.Sprintf("/api/emails/%s", emailID)
	if cursor != "" {
		path += "?cursor=" + cursor
	}

	resp, err := c.request("GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get message list %d: %s", resp.StatusCode, string(body))
	}

	var result MoeMailMessagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &result, nil
}

// TestConnection tests connection (verified by fetching system config)
func (c *MoeMailClient) TestConnection() error {
	_, err := c.GetSystemConfig()
	return err
}

// MoeMailProvider implements the EmailProvider interface
type MoeMailProvider struct {
	client              *MoeMailClient
	emailID             string
	address             string
	initialMessageCount int // mail count at creation time
}

// GenerateEmailName generates a random email name
func GenerateEmailName(taskIndex int) string {
	// Use nanosecond timestamp + task index as random seed
	seed := time.Now().UnixNano() + int64(taskIndex)*1000000
	if seed < 0 {
		seed = -seed
	}

	// Generate 10-15 character random alphanumeric combination
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	length := 10 + int(seed%6) // 10-15 characters

	name := make([]byte, length)
	for i := range name {
		seed = seed*1103515245 + 12345 // linear congruential generator
		if seed < 0 {
			seed = -seed
		}
		name[i] = charset[seed%int64(len(charset))]
	}

	return string(name)
}

// NewMoeMailProvider creates a MoeMail provider
func NewMoeMailProvider(config MoeMailConfig, name string, expiryTime int64, domain string) (*MoeMailProvider, error) {
	client := NewMoeMailClient(config)

	// Fetch available domain list in real-time, verify domain availability
	sysConfig, err := client.GetSystemConfig()
	if err != nil {
		log.Printf("[MoeMail] Warning: failed to get system config: %v, trying to use domain directly", err)
	} else {
		// Verify domain is in the available list
		domainValid := false
		for _, availableDomain := range sysConfig.Domains {
			if availableDomain == domain {
				domainValid = true
				break
			}
		}

		if !domainValid {
			// Domain unavailable, try using the first available domain
			if len(sysConfig.Domains) > 0 {
				oldDomain := domain
				domain = sysConfig.Domains[0]
				log.Printf("[MoeMail] Domain %s unavailable, auto-switching to %s", oldDomain, domain)
			} else {
				return nil, fmt.Errorf("domain %s is not in the available list and no other domains are available", domain)
			}
		}
	}

	// Generate temporary email
	email, err := client.GenerateEmail(name, expiryTime, domain)
	if err != nil {
		return nil, fmt.Errorf("failed to generate email: %w", err)
	}

	// Record initial mail count immediately
	initialCount := 0
	initialMessages, err := client.GetMessages(email.ID, "")
	if err != nil {
		log.Printf("[MoeMail] Failed to get initial message list: %v, assuming 0", err)
	} else if initialMessages != nil {
		initialCount = len(initialMessages.Messages)
	}
	log.Printf("[MoeMail] Email created: %s, initial mail count: %d", email.Address, initialCount)

	return &MoeMailProvider{
		client:              client,
		emailID:             email.ID,
		address:             email.Address,
		initialMessageCount: initialCount,
	}, nil
}

// GetAddress returns the email address
func (p *MoeMailProvider) GetAddress() string {
	return p.address
}

// WaitForCode polls for verification code
func (p *MoeMailProvider) WaitForCode(timeout, interval int) (string, error) {
	maxRetries := timeout / interval
	codeRegex := regexp.MustCompile(`\b(\d{6})\b`)

	// Use initial mail count recorded at creation time
	beforeCount := p.initialMessageCount
	log.Printf("[MoeMail] Starting to wait for verification code, initial mail count: %d", beforeCount)

	for attempt := 1; attempt <= maxRetries; attempt++ {
		// Get message list
		messages, err := p.client.GetMessages(p.emailID, "")
		if err != nil {
			if attempt%5 == 0 {
				log.Printf("[MoeMail] Failed to get messages: %v, retrying...", err)
			}
			time.Sleep(time.Duration(interval) * time.Second)
			continue
		}

		currentCount := len(messages.Messages)
		if currentCount <= beforeCount {
			if attempt%5 == 0 {
				log.Printf("[MoeMail] [%d/%d] No new messages yet (%d total)...", attempt, maxRetries, currentCount)
			}
			time.Sleep(time.Duration(interval) * time.Second)
			continue
		}

		// Only check new messages (reverse chronological, newest first)
		newMessageCount := currentCount - beforeCount
		log.Printf("[MoeMail] Detected %d new messages", newMessageCount)

		for i := 0; i < newMessageCount && i < len(messages.Messages); i++ {
			msg := messages.Messages[i]

			// Prefer extracting from text content
			if code := extractCodeFromText(msg.Content, codeRegex); code != "" {
				log.Printf("[MoeMail] Got verification code from new message: %s", code)
				return code, nil
			}

			// Extract from HTML content
			if code := extractCodeFromText(msg.HTML, codeRegex); code != "" {
				log.Printf("[MoeMail] Got verification code from new message: %s", code)
				return code, nil
			}

			// Extract from subject
			if code := extractCodeFromText(msg.Subject, codeRegex); code != "" {
				log.Printf("[MoeMail] Got verification code from new message: %s", code)
				return code, nil
			}
		}

		if attempt%5 == 0 {
			log.Printf("[MoeMail] [%d/%d] No verification code found in new messages...", attempt, maxRetries)
		}
		time.Sleep(time.Duration(interval) * time.Second)
	}

	return "", fmt.Errorf("verification code wait timed out (%ds)", timeout)
}

// extractCodeFromText extracts verification code from text
func extractCodeFromText(text string, regex *regexp.Regexp) string {
	matches := regex.FindStringSubmatch(text)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}
