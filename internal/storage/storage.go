package storage

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	keyDataDir         = "data_dir"
	keyResultOutputDir = "result_output_dir"
	keyProxy           = "proxy"
)

var (
	_dataDir          string
	_dataDirOnce      sync.Once
	_resultOutputDir  string
	_resultOutputOnce sync.Once
	_proxy            string
	_proxyOnce        sync.Once
)

// GetDefaultDataDir returns the default application data directory
func GetDefaultDataDir() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = "."
	}
	return filepath.Join(configDir, "kirox")
}

// getConfigFilePath returns the config file path (always under default directory)
func getConfigFilePath() string {
	return filepath.Join(GetDefaultDataDir(), "storage.conf")
}

// loadConfigMap parses storage.conf as KV; compatible with old format (entire file is data_dir path)
func loadConfigMap() map[string]string {
	m := map[string]string{}
	data, err := os.ReadFile(getConfigFilePath())
	if err != nil {
		return m
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return m
	}
	if !strings.ContainsRune(text, '=') {
		m[keyDataDir] = text
		return m
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.IndexByte(line, '=')
		if i < 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		if k != "" {
			m[k] = v
		}
	}
	return m
}

func saveConfigMap(m map[string]string) error {
	os.MkdirAll(GetDefaultDataDir(), 0755)
	var b strings.Builder
	for _, k := range []string{keyDataDir, keyResultOutputDir, keyProxy} {
		if v := strings.TrimSpace(m[k]); v != "" {
			b.WriteString(k)
			b.WriteByte('=')
			b.WriteString(v)
			b.WriteByte('\n')
		}
	}
	return os.WriteFile(getConfigFilePath(), []byte(b.String()), 0600)
}

// GetDataDir returns the application data directory (prefers custom directory)
func GetDataDir() string {
	_dataDirOnce.Do(func() {
		m := loadConfigMap()
		custom := strings.TrimSpace(m[keyDataDir])
		if custom != "" {
			if info, err := os.Stat(custom); err == nil && info.IsDir() {
				_dataDir = custom
			}
		}
		if _dataDir == "" {
			_dataDir = GetDefaultDataDir()
		}
		os.MkdirAll(_dataDir, 0755)
	})
	return _dataDir
}

// SetDataDirPath sets a custom storage directory (auto-migrates accounts.dat)
func SetDataDirPath(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("directory cannot be empty")
	}
	oldDir := GetDataDir()

	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create directory: %w", err)
	}

	if oldDir != "" && oldDir != dir {
		migrated, migErr := migrateData(oldDir, dir)
		if migErr != nil {
			return "", fmt.Errorf("data migration failed: %w", migErr)
		}
		if migrated > 0 {
			log.Printf("Migrated %d data files: %s -> %s", migrated, oldDir, dir)
		}
	}

	m := loadConfigMap()
	m[keyDataDir] = dir
	if err := saveConfigMap(m); err != nil {
		return "", fmt.Errorf("failed to save config: %w", err)
	}

	_dataDir = dir
	_dataDirOnce = sync.Once{}
	_dataDirOnce.Do(func() {})

	return dir, nil
}

// ResetDataDirPath resets to default storage directory (auto-migrates data back to default)
func ResetDataDirPath() string {
	oldDir := GetDataDir()
	defaultDir := GetDefaultDataDir()

	if oldDir != "" && oldDir != defaultDir {
		migrated, _ := migrateData(oldDir, defaultDir)
		if migrated > 0 {
			log.Printf("Migrated %d data files: %s -> %s", migrated, oldDir, defaultDir)
		}
	}

	m := loadConfigMap()
	delete(m, keyDataDir)
	_ = saveConfigMap(m)

	os.MkdirAll(defaultDir, 0755)
	_dataDir = defaultDir
	_dataDirOnce = sync.Once{}
	_dataDirOnce.Do(func() {})

	return defaultDir
}

// getDefaultResultOutputDir returns the default output directory: Kirox folder under user Documents.
// Falls back to output folder under executable directory if user home cannot be resolved.
func getDefaultResultOutputDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Documents", "Kirox")
	}
	base := "."
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		base = filepath.Dir(exe)
	} else if cwd, err := os.Getwd(); err == nil {
		base = cwd
	}
	return filepath.Join(base, "output")
}

// GetResultOutputDir returns the registration result output directory (defaults to Kirox under user Documents)
func GetResultOutputDir() string {
	_resultOutputOnce.Do(func() {
		m := loadConfigMap()
		if custom := strings.TrimSpace(m[keyResultOutputDir]); custom != "" {
			_resultOutputDir = custom
		} else {
			_resultOutputDir = getDefaultResultOutputDir()
		}
		os.MkdirAll(_resultOutputDir, 0755)
	})
	return _resultOutputDir
}

// SetResultOutputDir sets a custom output directory (does not migrate existing JSON files)
func SetResultOutputDir(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("directory cannot be empty")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create directory: %w", err)
	}
	m := loadConfigMap()
	m[keyResultOutputDir] = dir
	if err := saveConfigMap(m); err != nil {
		return "", fmt.Errorf("failed to save config: %w", err)
	}
	_resultOutputDir = dir
	_resultOutputOnce = sync.Once{}
	_resultOutputOnce.Do(func() {})
	return dir, nil
}

// ResetResultOutputDir resets to default output directory (Kirox under user Documents)
func ResetResultOutputDir() string {
	m := loadConfigMap()
	delete(m, keyResultOutputDir)
	_ = saveConfigMap(m)

	defaultDir := getDefaultResultOutputDir()
	os.MkdirAll(defaultDir, 0755)
	_resultOutputDir = defaultDir
	_resultOutputOnce = sync.Once{}
	_resultOutputOnce.Do(func() {})
	return defaultDir
}

// GetProxy returns the current global proxy URL (empty string means direct connection).
func GetProxy() string {
	_proxyOnce.Do(func() {
		m := loadConfigMap()
		_proxy = strings.TrimSpace(m[keyProxy])
	})
	return _proxy
}

// SetProxy sets the global proxy URL (auto-normalizes common shorthand formats).
func SetProxy(raw string) (string, error) {
	normalized := NormalizeProxyAddress(strings.TrimSpace(raw))
	m := loadConfigMap()
	if normalized == "" {
		delete(m, keyProxy)
	} else {
		m[keyProxy] = normalized
	}
	if err := saveConfigMap(m); err != nil {
		return "", err
	}
	_proxy = normalized
	_proxyOnce = sync.Once{}
	_proxyOnce.Do(func() {})
	return normalized, nil
}

// ResetProxy clears the proxy config and restores direct connection.
func ResetProxy() {
	m := loadConfigMap()
	delete(m, keyProxy)
	_ = saveConfigMap(m)
	_proxy = ""
	_proxyOnce = sync.Once{}
	_proxyOnce.Do(func() {})
}

// NormalizeProxyAddress normalizes common proxy formats to full URL:
//   - URLs with scheme are returned as-is
//   - host:port:user:pass -> http://user:pass@host:port (cliproxy export format)
//   - host:port -> socks5://host:port
//   - user:pass@host:port -> http://user:pass@host:port
func NormalizeProxyAddress(s string) string {
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		return s
	}
	if strings.Contains(s, "@") {
		return "http://" + s
	}
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 4:
		host, port, user, pass := parts[0], parts[1], parts[2], parts[3]
		if host != "" && port != "" {
			return fmt.Sprintf("http://%s:%s@%s:%s", user, pass, host, port)
		}
	case 2:
		return "socks5://" + s
	}
	return s
}

// migrateData migrates data files from old directory to new directory
func migrateData(oldDir, newDir string) (int, error) {
	migrated := 0
	items := []string{"accounts.json", "accounts.dat"}

	for _, item := range items {
		src := filepath.Join(oldDir, item)
		dst := filepath.Join(newDir, "accounts.json")

		if _, err := os.Stat(src); err != nil {
			continue
		}
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return migrated, err
		}
		os.MkdirAll(filepath.Dir(dst), 0755)
		if err := os.WriteFile(dst, data, 0600); err != nil {
			return migrated, err
		}
		migrated++
	}
	return migrated, nil
}

// GetAccountsPath returns the Microsoft email account file path
func GetAccountsPath() string {
	return filepath.Join(GetDataDir(), "accounts.json")
}

// ===== Accounts in-memory cache (eliminates concurrent file I/O bottleneck) =====

var (
	_accountsCache  []map[string]interface{}
	_accountsMu     sync.RWMutex
	_accountsLoaded bool
	_accountsDirty  bool
	_flushTimer     *time.Timer
)

func loadAccountsCache() {
	if _accountsLoaded {
		return
	}
	data, err := loadJSON(GetAccountsPath())
	if err != nil {
		_accountsCache = []map[string]interface{}{}
	} else {
		_accountsCache = data
	}
	_accountsLoaded = true
}

// GetAccountsCached returns the account list (from in-memory cache)
func GetAccountsCached() []map[string]interface{} {
	_accountsMu.Lock()
	if !_accountsLoaded {
		loadAccountsCache()
	}
	result := make([]map[string]interface{}, len(_accountsCache))
	copy(result, _accountsCache)
	_accountsMu.Unlock()
	return result
}

// SetAccountsCached replaces the account list and triggers async flush to disk
func SetAccountsCached(accounts []map[string]interface{}) {
	_accountsMu.Lock()
	_accountsCache = accounts
	_accountsLoaded = true
	_accountsDirty = true
	scheduleFlush()
	_accountsMu.Unlock()
}

// ModifyAccountsCached atomically modifies the account list (callback executes under lock, efficient without file I/O)
func ModifyAccountsCached(fn func([]map[string]interface{}) []map[string]interface{}) {
	_accountsMu.Lock()
	if !_accountsLoaded {
		loadAccountsCache()
	}
	_accountsCache = fn(_accountsCache)
	_accountsDirty = true
	scheduleFlush()
	_accountsMu.Unlock()
}

func scheduleFlush() {
	if _flushTimer != nil {
		_flushTimer.Stop()
	}
	_flushTimer = time.AfterFunc(500*time.Millisecond, flushAccountsToDisk)
}

func flushAccountsToDisk() {
	_accountsMu.RLock()
	if !_accountsDirty {
		_accountsMu.RUnlock()
		return
	}
	data := make([]map[string]interface{}, len(_accountsCache))
	copy(data, _accountsCache)
	_accountsMu.RUnlock()

	err := SaveJSON(GetAccountsPath(), data)

	_accountsMu.Lock()
	if err == nil {
		_accountsDirty = false
	}
	_accountsMu.Unlock()
}

// FlushAccountsSync synchronously flushes to disk (call before program exit)
func FlushAccountsSync() {
	if _flushTimer != nil {
		_flushTimer.Stop()
	}
	flushAccountsToDisk()
}

// ===== JSON storage read/write =====

var fileMutexes sync.Map

func getFileMutex(filePath string) *sync.Mutex {
	val, _ := fileMutexes.LoadOrStore(filePath, &sync.Mutex{})
	return val.(*sync.Mutex)
}

// LoadJSON reads a JSON array from file (thread-safe)
func LoadJSON(filePath string) ([]map[string]interface{}, error) {
	mu := getFileMutex(filePath)
	mu.Lock()
	defer mu.Unlock()
	return loadJSON(filePath)
}

// SaveJSON writes a JSON array to file (thread-safe, atomic write)
func SaveJSON(filePath string, items []map[string]interface{}) error {
	mu := getFileMutex(filePath)
	mu.Lock()
	defer mu.Unlock()
	return saveJSON(filePath, items)
}

// AppendJSON appends a record to a JSON array file (thread-safe)
func AppendJSON(filePath string, item map[string]interface{}) error {
	mu := getFileMutex(filePath)
	mu.Lock()
	defer mu.Unlock()
	existing, _ := loadJSON(filePath)
	existing = append(existing, item)
	return saveJSON(filePath, existing)
}

// ModifyJSON atomic read-modify-write
func ModifyJSON(filePath string, fn func([]map[string]interface{}) []map[string]interface{}) error {
	mu := getFileMutex(filePath)
	mu.Lock()
	defer mu.Unlock()
	existing, _ := loadJSON(filePath)
	return saveJSON(filePath, fn(existing))
}

// CountJSON counts the number of records in a JSON array file
func CountJSON(filePath string) int {
	items, err := LoadJSON(filePath)
	if err != nil {
		return 0
	}
	return len(items)
}

func loadJSON(filePath string) ([]map[string]interface{}, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	var result []map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func saveJSON(filePath string, items []map[string]interface{}) error {
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	os.MkdirAll(filepath.Dir(filePath), 0755)
	tmpFile := filePath + ".tmp"
	if err := os.WriteFile(tmpFile, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmpFile, filePath)
}
