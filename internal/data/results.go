package data

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// SaveKiroSuccess writes successfully registered accounts to outDir/accounts.json as a plaintext JSON array.
// Duplicate emails are overwritten with the latest entry; only successful records are persisted (failures/bans stay in runtime logs only).
func SaveKiroSuccess(result map[string]interface{}, outDir string) error {
	if result == nil || result["status"] != "success" {
		return nil
	}
	emailAddr, _ := result["email"].(string)
	if emailAddr == "" {
		return fmt.Errorf("missing email field")
	}

	at, _ := result["aws_token"].(map[string]interface{})
	if at == nil {
		at = map[string]interface{}{}
	}
	verify, _ := result["verify"].(map[string]interface{})
	item := map[string]interface{}{
		"refreshToken": at["refreshToken"],
		"provider":     "BuilderId",
		"clientId":     result["client_id"],
		"clientSecret": result["client_secret"],
		"region":       "us-east-1",
		"email":        emailAddr,
		"time":         time.Now().Format("2006-01-02 15:04:05"),
	}
	if verify != nil {
		item["creditUsed"] = verify["credit_used"]
		item["creditLimit"] = verify["credit_limit"]
		item["subscription"] = verify["subscription"]
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}
	path := filepath.Join(outDir, "accounts.json")

	existing, err := loadJSONArray(path)
	if err != nil {
		return fmt.Errorf("failed to read accounts.json: %w", err)
	}

	merged := make([]map[string]interface{}, 0, len(existing)+1)
	for _, e := range existing {
		if em, _ := e["email"].(string); em == emailAddr {
			continue
		}
		merged = append(merged, e)
	}
	merged = append(merged, item)

	if err := writeJSONArrayAtomic(path, merged); err != nil {
		return fmt.Errorf("failed to write accounts.json: %w", err)
	}
	log.Printf("[Kiro] Results saved: %s", path)
	return nil
}

// LoadAccounts reads the account list saved in outDir/accounts.json (returned in write order).
func LoadAccounts(outDir string) ([]map[string]interface{}, error) {
	return loadJSONArray(filepath.Join(outDir, "accounts.json"))
}

// DeleteAccount removes the account with the specified email from outDir/accounts.json; returns whether it was actually deleted.
func DeleteAccount(outDir, email string) (bool, error) {
	path := filepath.Join(outDir, "accounts.json")
	existing, err := loadJSONArray(path)
	if err != nil || len(existing) == 0 {
		return false, err
	}
	out := make([]map[string]interface{}, 0, len(existing))
	removed := false
	for _, e := range existing {
		if em, _ := e["email"].(string); em == email {
			removed = true
			continue
		}
		out = append(out, e)
	}
	if !removed {
		return false, nil
	}
	if err := writeJSONArrayAtomic(path, out); err != nil {
		return false, err
	}
	return true, nil
}

func loadJSONArray(path string) ([]map[string]interface{}, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(b) == 0 {
		return nil, nil
	}
	var arr []map[string]interface{}
	if err := json.Unmarshal(b, &arr); err != nil {
		return nil, err
	}
	return arr, nil
}

func writeJSONArrayAtomic(path string, arr []map[string]interface{}) error {
	b, err := json.MarshalIndent(arr, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
