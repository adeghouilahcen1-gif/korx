package email

import (
	"os"
	"time"

	"reg_go/internal/storage"
)

// ParseOutlook parses Outlook accounts
func ParseOutlook(data string) map[string]interface{} {
	accounts := ParseOutlookLines(data)

	var accountList []map[string]string
	for _, acc := range accounts {
		accountList = append(accountList, map[string]string{
			"email":    acc.Email,
			"password": acc.Password,
		})
	}

	return map[string]interface{}{
		"count":    len(accounts),
		"accounts": accountList,
	}
}

// AddOutlookAccounts adds Outlook accounts to persistent storage
func AddOutlookAccounts(data string) map[string]interface{} {
	accounts := ParseOutlookLines(data)
	if len(accounts) == 0 {
		return map[string]interface{}{"error": "no valid accounts parsed"}
	}

	addedCount := 0
	now := time.Now().Format("2006-01-02 15:04:05")
	storage.ModifyAccountsCached(func(existing []map[string]interface{}) []map[string]interface{} {
		for _, acc := range accounts {
			exists := false
			for _, e := range existing {
				if e["email"] == acc.Email {
					exists = true
					break
				}
			}
			if !exists {
				existing = append(existing, map[string]interface{}{
					"email":        acc.Email,
					"password":     acc.Password,
					"clientId":     acc.ClientID,
					"refreshToken": acc.RefreshToken,
					"registered":   false,
					"success":      false,
					"addedAt":      now,
				})
				addedCount++
			}
		}
		return existing
	})

	return map[string]interface{}{
		"added": addedCount,
		"total": len(storage.GetAccountsCached()),
	}
}

// GetOutlookAccounts returns the Outlook account list
func GetOutlookAccounts() []map[string]interface{} {
	return storage.GetAccountsCached()
}

// UpdateAccountStatus updates account registration status (in-memory operation, async flush to disk)
func UpdateAccountStatus(email string, registered bool, success bool) map[string]interface{} {
	found := false
	now := time.Now().Format("2006-01-02 15:04:05")
	storage.ModifyAccountsCached(func(accounts []map[string]interface{}) []map[string]interface{} {
		for i, acc := range accounts {
			if acc["email"] == email {
				accounts[i]["registered"] = registered
				accounts[i]["success"] = success
				accounts[i]["registeredAt"] = now
				found = true
				break
			}
		}
		return accounts
	})
	if !found {
		return map[string]interface{}{"error": "account does not exist"}
	}
	return map[string]interface{}{"status": "updated"}
}

// DeleteOutlookAccount deletes a single Outlook account (in-memory operation, async flush to disk)
func DeleteOutlookAccount(email string) map[string]interface{} {
	found := false
	newLen := 0
	storage.ModifyAccountsCached(func(accounts []map[string]interface{}) []map[string]interface{} {
		newAccounts := make([]map[string]interface{}, 0, len(accounts))
		for _, acc := range accounts {
			if acc["email"] == email {
				found = true
				continue
			}
			newAccounts = append(newAccounts, acc)
		}
		newLen = len(newAccounts)
		return newAccounts
	})
	if !found {
		return map[string]interface{}{"error": "account does not exist"}
	}
	return map[string]interface{}{
		"status": "deleted",
		"total":  newLen,
	}
}

// ClearOutlookAccounts clears all Outlook accounts
func ClearOutlookAccounts() map[string]interface{} {
	storage.SetAccountsCached([]map[string]interface{}{})
	return map[string]interface{}{"status": "cleared"}
}

// ClearRegisteredOutlookAccounts removes only accounts marked as registered (both success and failure)
func ClearRegisteredOutlookAccounts() map[string]interface{} {
	removed := 0
	newLen := 0
	storage.ModifyAccountsCached(func(accounts []map[string]interface{}) []map[string]interface{} {
		out := make([]map[string]interface{}, 0, len(accounts))
		for _, acc := range accounts {
			if reg, _ := acc["registered"].(bool); reg {
				removed++
				continue
			}
			out = append(out, acc)
		}
		newLen = len(out)
		return out
	})
	return map[string]interface{}{"status": "ok", "removed": removed, "total": newLen}
}

// ImportOutlookFile imports an Outlook account file
func ImportOutlookFile(filePath string) map[string]interface{} {
	if filePath == "" {
		return map[string]interface{}{"error": "no file selected"}
	}

	// Read file contents
	data, err := os.ReadFile(filePath)
	if err != nil {
		return map[string]interface{}{"error": "failed to read file: " + err.Error()}
	}

	// Use existing parsing and adding logic
	return AddOutlookAccounts(string(data))
}
