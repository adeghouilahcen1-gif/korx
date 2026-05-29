package email

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"reg_go/internal/storage"
)

// OutlookAccount Outlook email account
type OutlookAccount struct {
	Email        string
	Password     string
	ClientID     string
	RefreshToken string
}

// ParseOutlookCSV parses outlook.csv
func ParseOutlookCSV(path string) ([]OutlookAccount, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var accounts []OutlookAccount
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "----", 4)
		if len(parts) != 4 {
			log.Printf("Skipping malformed line: %s", line[:min(50, len(line))])
			continue
		}
		accounts = append(accounts, OutlookAccount{
			Email:        parts[0],
			Password:     parts[1],
			ClientID:     parts[2],
			RefreshToken: parts[3],
		})
	}
	return accounts, nil
}

// ParseOutlookLines parses Outlook accounts directly from text content (used by Web UI)
// Supports two formats:
// 1. Newline-separated: one account per line
// 2. Space-separated: accounts separated by spaces
func ParseOutlookLines(data string) []OutlookAccount {
	var accounts []OutlookAccount
	data = strings.TrimSpace(data)
	if data == "" {
		return accounts
	}

	// First try splitting by newline
	lines := strings.Split(data, "\n")

	// If only one line, it might be space-separated format
	if len(lines) == 1 {
		// Try splitting by spaces (account format: email----password----clientid----token)
		// Each account ends with a space, next account starts
		parts := strings.Fields(data) // Fields splits by whitespace and trims
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			fields := strings.SplitN(part, "----", 4)
			if len(fields) == 4 {
				accounts = append(accounts, OutlookAccount{
					Email:        strings.TrimSpace(fields[0]),
					Password:     strings.TrimSpace(fields[1]),
					ClientID:     strings.TrimSpace(fields[2]),
					RefreshToken: strings.TrimSpace(fields[3]),
				})
			}
		}
	} else {
		// Multi-line format, parse by line
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "----", 4)
			if len(parts) == 4 {
				accounts = append(accounts, OutlookAccount{
					Email:        strings.TrimSpace(parts[0]),
					Password:     strings.TrimSpace(parts[1]),
					ClientID:     strings.TrimSpace(parts[2]),
					RefreshToken: strings.TrimSpace(parts[3]),
				})
			}
		}
	}

	return accounts
}

// RefreshOutlookToken gets access_token using refresh_token (prefers global proxy, falls back to direct connection on failure)
func RefreshOutlookToken(acc OutlookAccount) (string, error) {
	form := url.Values{
		"client_id":     {acc.ClientID},
		"refresh_token": {acc.RefreshToken},
		"grant_type":    {"refresh_token"},
		"scope":         {"https://outlook.office.com/IMAP.AccessAsUser.All offline_access"},
	}

	proxyURL := storage.GetProxy()
	tryPost := func(p string) (resp *http.Response, err error) {
		client := httpClientWithProxy(p, 30*time.Second)
		return client.Post(
			"https://login.microsoftonline.com/consumers/oauth2/v2.0/token",
			"application/x-www-form-urlencoded",
			strings.NewReader(form.Encode()),
		)
	}
	resp, err := tryPost(proxyURL)
	if err != nil && proxyURL != "" {
		log.Printf("[Outlook OAuth] Proxy request failed, falling back to direct: %v", err)
		resp, err = tryPost("")
	}
	if err != nil {
		return "", fmt.Errorf("request failed: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("refresh failed %d: %s", resp.StatusCode, string(body[:min(300, len(body))]))
	}

	var result map[string]interface{}
	json.Unmarshal(body, &result)
	token, _ := result["access_token"].(string)
	if token == "" {
		return "", fmt.Errorf("no access_token in response")
	}
	return token, nil
}

// buildXOAuth2 builds the XOAUTH2 authentication string
func buildXOAuth2(email, accessToken string) string {
	auth := fmt.Sprintf("user=%s\x01auth=Bearer %s\x01\x01", email, accessToken)
	return base64.StdEncoding.EncodeToString([]byte(auth))
}

// imapClient simple IMAP client
type imapClient struct {
	conn   net.Conn
	reader *bufio.Reader
	tag    int
}

// newIMAPClient connects to Outlook IMAP (prefers global proxy, auto-falls back to direct when proxy port is blocked)
func newIMAPClient() (*imapClient, error) {
	const target = "outlook.office365.com:993"
	proxyURL := storage.GetProxy()
	rawConn, err := dialThroughProxy(proxyURL, "tcp", target, 15*time.Second)
	if err != nil && proxyURL != "" {
		log.Printf("[IMAP] Proxy dial failed, falling back to direct: %v", err)
		rawConn, err = dialThroughProxy("", "tcp", target, 15*time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("connection failed: %v", err)
	}
	tlsConfig := &tls.Config{ServerName: "outlook.office365.com"}
	conn := tls.Client(rawConn, tlsConfig)
	if err := conn.SetDeadline(time.Now().Add(15 * time.Second)); err == nil {
		err = conn.Handshake()
		conn.SetDeadline(time.Time{})
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("TLS handshake failed: %v", err)
		}
	}

	c := &imapClient{conn: conn, reader: bufio.NewReader(conn), tag: 0}
	greeting, err := c.readLine()
	if err != nil {
		conn.Close()
		return nil, err
	}
	log.Printf("[IMAP] %s", greeting)
	return c, nil
}

func (c *imapClient) sendCommand(cmd string) (string, error) {
	c.tag++
	tagStr := fmt.Sprintf("A%03d", c.tag)
	line := fmt.Sprintf("%s %s\r\n", tagStr, cmd)
	_, err := c.conn.Write([]byte(line))
	if err != nil {
		return "", err
	}
	return tagStr, nil
}

func (c *imapClient) readLine() (string, error) {
	line, err := c.reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (c *imapClient) readUntilTag(tag string) ([]string, string, error) {
	var lines []string
	for {
		line, err := c.readLine()
		if err != nil {
			return lines, "", err
		}
		if strings.HasPrefix(line, tag+" ") {
			return lines, line, nil
		}
		lines = append(lines, line)
	}
}

func (c *imapClient) authenticate(email, accessToken string) error {
	xoauth2 := buildXOAuth2(email, accessToken)
	tag, err := c.sendCommand("AUTHENTICATE XOAUTH2 " + xoauth2)
	if err != nil {
		return err
	}
	_, result, err := c.readUntilTag(tag)
	if err != nil {
		return err
	}
	if !strings.Contains(result, "OK") {
		return fmt.Errorf("authentication failed: %s", result)
	}
	log.Println("[IMAP] Authentication successful")

	// Send NOOP to ensure session is fully ready (Outlook sometimes needs extra handshake after auth)
	for i := 0; i < 3; i++ {
		noopTag, err := c.sendCommand("NOOP")
		if err != nil {
			return err
		}
		_, noopResult, err := c.readUntilTag(noopTag)
		if err != nil {
			return err
		}
		if strings.Contains(noopResult, "OK") {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}

	// Outlook Exchange backend needs extra time to establish mailbox connection after auth, otherwise SELECT returns "not connected"
	time.Sleep(2 * time.Second)
	return nil
}

func (c *imapClient) selectInbox() (int, error) {
	tag, err := c.sendCommand("SELECT INBOX")
	if err != nil {
		return 0, err
	}
	lines, result, err := c.readUntilTag(tag)
	if err != nil {
		return 0, err
	}
	if strings.Contains(result, "OK") {
		total := 0
		for _, line := range lines {
			if strings.Contains(line, "EXISTS") {
				fmt.Sscanf(line, "* %d EXISTS", &total)
			}
		}
		return total, nil
	}
	// "not connected" means Outlook backend is not ready yet, retrying on same connection won't work, caller should reconnect and retry
	errMsg := strings.TrimSpace(result)
	if len(errMsg) > 80 {
		errMsg = errMsg[:80] + "..."
	}
	return 0, fmt.Errorf("SELECT failed: %s", errMsg)
}

func (c *imapClient) close() {
	c.sendCommand("LOGOUT")
	c.conn.Close()
}

// fetchLatestBody fetches the body of the specified message and decodes it
func (c *imapClient) fetchLatestBody(seq int) (string, error) {
	if seq <= 0 {
		return "", fmt.Errorf("invalid message sequence number")
	}
	tag, err := c.sendCommand(fmt.Sprintf("FETCH %d (BODY.PEEK[TEXT])", seq))
	if err != nil {
		return "", err
	}
	lines, result, err := c.readUntilTag(tag)
	if err != nil {
		return "", err
	}
	if !strings.Contains(result, "OK") {
		return "", fmt.Errorf("FETCH TEXT failed: %s", result)
	}

	var rawLines []string
	inBody := false
	for _, line := range lines {
		if strings.Contains(line, "FETCH") {
			inBody = true
			continue
		}
		if line == ")" {
			continue
		}
		if inBody {
			rawLines = append(rawLines, line)
		}
	}

	raw := strings.Join(rawLines, "\n")

	// Try decoding MIME base64 content
	parts := strings.Split(raw, "------=_Part_")
	var decoded string
	for _, part := range parts {
		if strings.Contains(part, "base64") {
			idx := strings.Index(part, "base64")
			content := part[idx+6:]
			b64 := strings.Map(func(r rune) rune {
				if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
					return -1
				}
				return r
			}, content)
			if data, err := base64.StdEncoding.DecodeString(b64); err == nil {
				decoded += string(data) + " "
			}
		}
	}
	if decoded != "" {
		return decoded, nil
	}

	// Full base64 decode
	cleaned := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	if data, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
		return string(data), nil
	}

	return raw, nil
}

// WaitForOTP polls for AWS verification code via IMAP
func WaitForOTP(acc OutlookAccount, beforeCount, timeout, interval int) (string, error) {
	log.Printf("[Outlook IMAP] Waiting for verification code, email=%s, mail count before send=%d", acc.Email, beforeCount)

	accessToken, err := RefreshOutlookToken(acc)
	if err != nil {
		return "", fmt.Errorf("failed to refresh Outlook Token: %v", err)
	}

	codeRegex := regexp.MustCompile(`\b(\d{6})\b`)
	maxRetries := timeout / interval
	consecutiveSelectFail := 0
	maxConsecutiveSelectFail := 3 // give up after 3 consecutive SELECT failures to avoid blocking the entire batch
	for attempt := 1; attempt <= maxRetries; attempt++ {
		client, err := newIMAPClient()
		if err != nil {
			if attempt%5 == 0 {
				log.Printf("[Outlook IMAP] Connection failed: %v, retrying...", err)
			}
			time.Sleep(time.Duration(interval) * time.Second)
			continue
		}

		if err := client.authenticate(acc.Email, accessToken); err != nil {
			client.close()
			accessToken, _ = RefreshOutlookToken(acc)
			time.Sleep(time.Duration(interval) * time.Second)
			continue
		}

		total, err := client.selectInbox()
		if err != nil {
			client.close()
			consecutiveSelectFail++
			if consecutiveSelectFail >= maxConsecutiveSelectFail {
				log.Printf("[Outlook IMAP] Mailbox %s had %d consecutive SELECT failures, giving up", acc.Email, consecutiveSelectFail)
				return "", fmt.Errorf("IMAP SELECT failed %d consecutive times: %v", consecutiveSelectFail, err)
			}
			log.Printf("[Outlook IMAP] SELECT failed (%d/%d): %v", consecutiveSelectFail, maxConsecutiveSelectFail, err)
			time.Sleep(time.Duration(interval) * time.Second)
			continue
		}
		consecutiveSelectFail = 0 // reset on success

		if total <= beforeCount {
			client.close()
			if attempt%5 == 0 {
				log.Printf("[Outlook IMAP] [%d/%d] No new messages yet (%d total)...", attempt, maxRetries, total)
			}
			time.Sleep(time.Duration(interval) * time.Second)
			continue
		}

		for i := total; i > beforeCount; i-- {
			body, err := client.fetchLatestBody(i)
			if err != nil {
				continue
			}
			code := extractCodeFromText(body, codeRegex)
			if code != "" {
				log.Printf("[Outlook IMAP] Got verification code: %s", code)
				client.close()
				return code, nil
			}
		}

		client.close()
		if attempt%5 == 0 {
			log.Printf("[Outlook IMAP] [%d/%d] No verification code found in new messages...", attempt, maxRetries)
		}
		time.Sleep(time.Duration(interval) * time.Second)
	}
	return "", fmt.Errorf("verification code wait timed out (%ds)", timeout)
}

// GetInboxCount gets the current inbox message count (with full reconnect retry)
func GetInboxCount(acc OutlookAccount) (int, error) {
	accessToken, err := RefreshOutlookToken(acc)
	if err != nil {
		return 0, fmt.Errorf("failed to refresh Outlook Token: %v", err)
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(1+attempt) * time.Second)
		}
		client, err := newIMAPClient()
		if err != nil {
			lastErr = fmt.Errorf("failed to connect IMAP: %v", err)
			continue
		}
		if err := client.authenticate(acc.Email, accessToken); err != nil {
			client.close()
			lastErr = fmt.Errorf("IMAP authentication failed: %v", err)
			continue
		}
		total, err := client.selectInbox()
		if err != nil {
			client.close()
			lastErr = fmt.Errorf("failed to select inbox: %v", err)
			log.Printf("[IMAP] GetInboxCount failed, reconnecting retry %d/3...", attempt+1)
			continue
		}
		client.close()
		return total, nil
	}
	return 0, lastErr
}
