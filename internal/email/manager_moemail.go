package email

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"reg_go/internal/storage"
)

// getMoeMailConfigPath returns the MoeMail config file path
func getMoeMailConfigPath() string {
	return filepath.Join(storage.GetDataDir(), "moemail.dat")
}

// GetMoeMailConfigs returns the MoeMail config list
func GetMoeMailConfigs() []MoeMailConfig {
	data, err := os.ReadFile(getMoeMailConfigPath())
	if err != nil {
		return []MoeMailConfig{}
	}

	var configs []MoeMailConfig
	if err := json.Unmarshal(data, &configs); err != nil {
		log.Printf("[MoeMail] Invalid config file format, reset: %v", err)
		os.Remove(getMoeMailConfigPath())
		return []MoeMailConfig{}
	}

	return configs
}

// SaveMoeMailConfigs saves the MoeMail config list
func SaveMoeMailConfigs(configsJSON string) map[string]interface{} {
	var configs []MoeMailConfig
	if err := json.Unmarshal([]byte(configsJSON), &configs); err != nil {
		return map[string]interface{}{"error": "invalid config format: " + err.Error()}
	}

	// Validate configs
	for i, cfg := range configs {
		if cfg.Name == "" {
			return map[string]interface{}{"error": fmt.Sprintf("config #%d is missing a name", i+1)}
		}
		if cfg.URL == "" {
			return map[string]interface{}{"error": fmt.Sprintf("config %s is missing URL", cfg.Name)}
		}
		if cfg.APIKey == "" {
			return map[string]interface{}{"error": fmt.Sprintf("config %s is missing API Key", cfg.Name)}
		}
	}

	jsonData, _ := json.Marshal(configs)
	os.MkdirAll(filepath.Dir(getMoeMailConfigPath()), 0755)
	if err := os.WriteFile(getMoeMailConfigPath(), jsonData, 0600); err != nil {
		return map[string]interface{}{"error": "save failed: " + err.Error()}
	}

	log.Printf("[MoeMail] Saved %d configs", len(configs))
	return map[string]interface{}{"success": true}
}

// TestMoeMailConnection tests the MoeMail connection
func TestMoeMailConnection(configJSON string) map[string]interface{} {
	var config MoeMailConfig
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return map[string]interface{}{"error": "invalid config format: " + err.Error()}
	}

	client := NewMoeMailClient(config)
	sysConfig, err := client.GetSystemConfig()
	if err != nil {
		return map[string]interface{}{"error": "connection failed: " + err.Error()}
	}

	return map[string]interface{}{
		"success":     true,
		"domains":     sysConfig.Domains,
		"domainCount": len(sysConfig.Domains),
	}
}

// GetMoeMailDomains returns the list of available domains
func GetMoeMailDomains(configJSON string) map[string]interface{} {
	var config MoeMailConfig
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return map[string]interface{}{"error": "invalid config format: " + err.Error()}
	}

	client := NewMoeMailClient(config)
	sysConfig, err := client.GetSystemConfig()
	if err != nil {
		return map[string]interface{}{"error": "failed to get domain list: " + err.Error()}
	}

	return map[string]interface{}{
		"success": true,
		"domains": sysConfig.Domains,
	}
}
