package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// VersionInfo version information
type VersionInfo struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	Sha256      string `json:"sha256"`
	ReleaseDate string `json:"release_date"`
	Changelog   string `json:"changelog"`
	Required    bool   `json:"required"`
}

var (
	cachedVersionInfo *VersionInfo
	cachedVersionMu   sync.Mutex
)

// GetCurrentVersion returns the current version
func GetCurrentVersion() string {
	return "v1.0.2"
}

// CleanupTemp cleans up leftover temp files from updates
func CleanupTemp() {
	// Clean up kiro-update temp directory
	tempDir := filepath.Join(os.TempDir(), "kiro-update")
	os.RemoveAll(tempDir)

	// Clean up .backup files
	if exePath, err := os.Executable(); err == nil {
		backupPath := exePath + ".backup"
		os.Remove(backupPath)
	}
}

// githubRelease GitHub Release API response
type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
	} `json:"assets"`
}

const githubReleasesURL = "https://api.github.com/repos/huey1in/kirox/releases/latest"

// semverGreater returns whether a is semantically greater than b (format vX.Y.Z or X.Y.Z)
func semverGreater(a, b string) bool {
	parse := func(v string) [3]int {
		v = strings.TrimPrefix(v, "v")
		parts := strings.SplitN(v, ".", 3)
		var nums [3]int
		for i, p := range parts {
			if i >= 3 {
				break
			}
			fmt.Sscanf(p, "%d", &nums[i])
		}
		return nums
	}
	va, vb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// CheckUpdate checks for the latest GitHub Release
func CheckUpdate() map[string]interface{} {
	currentVersion := GetCurrentVersion()

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", githubReleasesURL, nil)
	if err != nil {
		return map[string]interface{}{"error": "Failed to build request: " + err.Error()}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kirox/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return map[string]interface{}{"error": "Failed to check for updates: " + err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return map[string]interface{}{
			"hasUpdate":      false,
			"currentVersion": currentVersion,
			"latestVersion":  currentVersion,
			"message":        "No releases available",
		}
	}
	if resp.StatusCode != 200 {
		return map[string]interface{}{"error": fmt.Sprintf("GitHub API returned %d", resp.StatusCode)}
	}

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return map[string]interface{}{"error": "Failed to parse response: " + err.Error()}
	}

	latestVersion := release.TagName
	if latestVersion == "" {
		latestVersion = release.Name
	}

	hasUpdate := latestVersion != "" && semverGreater(latestVersion, currentVersion)

	// Find Windows executable download URL
	downloadURL := ""
	for _, asset := range release.Assets {
		name := strings.ToLower(asset.Name)
		if strings.HasSuffix(name, ".exe") || (strings.Contains(name, "windows") && !strings.HasSuffix(name, ".sha256")) {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}

	// Cache version info for DownloadUpdate to use
	if hasUpdate && downloadURL != "" {
		cachedVersionMu.Lock()
		cachedVersionInfo = &VersionInfo{
			Version:     latestVersion,
			DownloadURL: downloadURL,
			ReleaseDate: release.PublishedAt,
			Changelog:   release.Body,
		}
		cachedVersionMu.Unlock()
	}

	releaseDate := ""
	if len(release.PublishedAt) >= 10 {
		releaseDate = release.PublishedAt[:10]
	}

	releaseURL := release.HTMLURL
	if releaseURL == "" {
		releaseURL = "https://github.com/huey1in/kirox/releases/latest"
	}

	return map[string]interface{}{
		"hasUpdate":      hasUpdate,
		"currentVersion": currentVersion,
		"latestVersion":  latestVersion,
		"releaseDate":    releaseDate,
		"changelog":      release.Body,
		"downloadURL":    downloadURL,
		"releaseURL":     releaseURL,
	}
}

var (
	downloadCancel context.CancelFunc
	downloadMutex  sync.Mutex
)

// CancelUpdate cancels an ongoing update download
func CancelUpdate() map[string]interface{} {
	downloadMutex.Lock()
	defer downloadMutex.Unlock()
	if downloadCancel != nil {
		downloadCancel()
		downloadCancel = nil
		return map[string]interface{}{"success": true, "message": "Update cancelled"}
	}
	return map[string]interface{}{"success": false, "message": "No update in progress"}
}

// DownloadUpdate downloads and installs the update (does not accept frontend URL, gets download URL from cached server version info)
func DownloadUpdate(ctx context.Context) map[string]interface{} {
	// Get version info from cache (do not trust frontend-supplied URLs)
	cachedVersionMu.Lock()
	vInfo := cachedVersionInfo
	cachedVersionMu.Unlock()

	if vInfo == nil || vInfo.DownloadURL == "" {
		return map[string]interface{}{
			"error": "Please check for updates first",
		}
	}

	downloadURL := vInfo.DownloadURL
	expectedHash := vInfo.Sha256

	log.Printf("Starting update download: %s", downloadURL)

	downloadMutex.Lock()
	// Create cancellable context
	dlCtx, cancel := context.WithCancel(ctx)
	if downloadCancel != nil {
		downloadCancel() // cancel old one
	}
	downloadCancel = cancel
	downloadMutex.Unlock()

	defer func() {
		downloadMutex.Lock()
		if downloadCancel != nil {
			downloadCancel()
			downloadCancel = nil
		}
		downloadMutex.Unlock()
	}()

	// Create temp directory
	tempDir := filepath.Join(os.TempDir(), "kiro-update")
	os.MkdirAll(tempDir, 0755)

	// Ensure temp directory is cleaned up on error
	updateSuccess := false
	defer func() {
		if !updateSuccess {
			os.RemoveAll(tempDir)
		}
	}()

	// Use request with Context cancellation support
	req, err := http.NewRequestWithContext(dlCtx, "GET", downloadURL, nil)
	if err != nil {
		return map[string]interface{}{"error": "Failed to build request: " + err.Error()}
	}

	// Force HTTP/1.1 to avoid Go HTTP/2 stream INTERNAL_ERROR bug caused by Nginx/Cloudflare large file chunking
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:           http.ProxyFromEnvironment,
			ForceAttemptHTTP2: false,
		},
	}

	// Download file
	resp, err := client.Do(req)
	if err != nil {
		// Check if cancelled by user
		if errors.Is(err, context.Canceled) {
			return map[string]interface{}{"error": "Update cancelled by user"}
		}
		return map[string]interface{}{
			"error": "Download failed: " + err.Error(),
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return map[string]interface{}{
			"error": fmt.Sprintf("Download failed: HTTP %d", resp.StatusCode),
		}
	}

	// Save to temp file
	newExeName := "kirox-new"
	if runtime.GOOS == "windows" {
		newExeName += ".exe"
	}
	newExePath := filepath.Join(tempDir, newExeName)
	out, err := os.Create(newExePath)
	if err != nil {
		return map[string]interface{}{
			"error": "Failed to create temp file: " + err.Error(),
		}
	}

	// Download with progress
	totalSize := resp.ContentLength
	downloaded := int64(0)
	buffer := make([]byte, 32*1024) // 32KB buffer
	lastEventTime := time.Now()

	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			out.Write(buffer[:n])
			downloaded += int64(n)

			// Send progress event (throttled, every 100ms, to avoid blocking frontend)
			now := time.Now()
			if ctx != nil && (now.Sub(lastEventTime) > 100*time.Millisecond || downloaded == totalSize) {
				lastEventTime = now
				progress := float64(0)
				if totalSize > 0 {
					progress = float64(downloaded) / float64(totalSize) * 100
				}
				// Note: frontend task.js listens for update-progress and receives three separate parameters
				wailsRuntime.EventsEmit(ctx, "update-progress", progress, downloaded, totalSize)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			out.Close()
			os.Remove(newExePath)
			return map[string]interface{}{
				"error": "Download interrupted: " + err.Error(),
			}
		}
	}
	out.Close()

	log.Printf("Download complete: %s (%d bytes)", newExePath, downloaded)

	// Verify download completeness
	if totalSize > 0 && downloaded != totalSize {
		return map[string]interface{}{
			"error": fmt.Sprintf("Incomplete download: expected %d bytes, got %d bytes", totalSize, downloaded),
		}
	}

	// SHA256 integrity check (prevent man-in-the-middle file replacement)
	if expectedHash != "" {
		fileData, err := os.ReadFile(newExePath)
		if err != nil {
			return map[string]interface{}{
				"error": "Failed to read downloaded file: " + err.Error(),
			}
		}
		actualHash := sha256.Sum256(fileData)
		actualHashStr := hex.EncodeToString(actualHash[:])
		if !strings.EqualFold(actualHashStr, expectedHash) {
			log.Printf("SHA256 verification failed: expected %s, actual %s", expectedHash, actualHashStr)
			return map[string]interface{}{
				"error": "File integrity check failed, file may have been tampered with",
			}
		}
		log.Printf("SHA256 verification passed: %s", actualHashStr)
	}

	// Verify PE executable header (MZ header, as a secondary defense)
	if f, err := os.Open(newExePath); err == nil {
		header := make([]byte, 2)
		f.Read(header)
		f.Close()
		if len(header) < 2 || header[0] != 'M' || header[1] != 'Z' {
			return map[string]interface{}{
				"error": "Downloaded file is not a valid executable",
			}
		}
	}

	// Get current executable path
	currentExePath, err := os.Executable()
	if err != nil {
		return map[string]interface{}{
			"error": "Failed to get current executable path: " + err.Error(),
		}
	}
	// Resolve symlinks to get real path
	if resolved, err := filepath.EvalSymlinks(currentExePath); err == nil {
		currentExePath = resolved
	}

	log.Printf("Current executable path: %s", currentExePath)

	// Windows: Use a bat script to replace the exe and restart after the process exits
	// This is the only reliable self-update method on Windows
	batContent := fmt.Sprintf(`@echo off
@chcp 65001 >NUL
setlocal
set "TARGET=%s"
set "SOURCE=%s"
set "BACKUP=%s"
set "TEMPDIR=%s"
set "LOGFILE=%%TEMPDIR%%\update.log"

echo [%%TIME%%] Start update >> "%%LOGFILE%%"
echo TARGET=%%TARGET%% >> "%%LOGFILE%%"
echo SOURCE=%%SOURCE%% >> "%%LOGFILE%%"

:: Wait for process to exit (max 30 seconds)
set /a count=0
:waitloop
tasklist /FI "PID eq %d" /NH 2>NUL | find "%d" >NUL
if %%ERRORLEVEL%% == 0 (
    set /a count+=1
    echo [%%TIME%%] Process is still running, waiting... >> "%%LOGFILE%%"
    if %%count%% GEQ 30 goto :forcekill
    timeout /t 1 /nobreak >NUL
    goto :waitloop
)
goto :doupdate

:forcekill
echo [%%TIME%%] Timeout reached, force killing PID %d >> "%%LOGFILE%%"
taskkill /F /PID %d >NUL 2>&1
timeout /t 1 /nobreak >NUL

:doupdate
:: Wait 1 extra second to ensure file handles are released
timeout /t 1 /nobreak >NUL

echo [%%TIME%%] Proceeding to move/copy >> "%%LOGFILE%%"
:: Backup current file
if exist "%%TARGET%%" (
    move /Y "%%TARGET%%" "%%BACKUP%%" >> "%%LOGFILE%%" 2>&1
    echo [%%TIME%%] Move ERRORLEVEL: %%ERRORLEVEL%% >> "%%LOGFILE%%"
)

:: Copy new file
copy /Y "%%SOURCE%%" "%%TARGET%%" >> "%%LOGFILE%%" 2>&1
if %%ERRORLEVEL%% NEQ 0 (
    echo [%%TIME%%] Copy failed with ERRORLEVEL %%ERRORLEVEL%%, restoring backup >> "%%LOGFILE%%"
    :: Restore backup if copy failed
    if exist "%%BACKUP%%" (
        move /Y "%%BACKUP%%" "%%TARGET%%" >> "%%LOGFILE%%" 2>&1
    )
    goto :cleanup
)

echo [%%TIME%%] Copy success, launching target >> "%%LOGFILE%%"
:: Start new program
start "" "%%TARGET%%"

:cleanup
:: Clean up temp files (not TEMPDIR so log is preserved for now)
if exist "%%BACKUP%%" del /F "%%BACKUP%%" >NUL 2>&1
echo [%%TIME%%] Update script finished >> "%%LOGFILE%%"
:: Delete self
(goto) 2>NUL & del "%%~f0"
exit
`,
		currentExePath,
		newExePath,
		currentExePath+".backup",
		tempDir,
		os.Getpid(),
		os.Getpid(),
		os.Getpid(),
		os.Getpid(),
	)

	batPath := filepath.Join(tempDir, "update.bat")
	
	// CMD.exe has a notorious bug where batch files with only LF (\n) line endings get first characters swallowed
	// Must force replace line endings with Windows standard CRLF (\r\n)
	batContent = strings.ReplaceAll(batContent, "\r", "")
	batContent = strings.ReplaceAll(batContent, "\n", "\r\n")

	if err := os.WriteFile(batPath, []byte(batContent), 0755); err != nil {
		return map[string]interface{}{
			"error": "Failed to create update script: " + err.Error(),
		}
	}

	// Launch bat script (run with completely hidden window, via SysProcAttr.HideWindow)
	cmd := exec.Command("cmd.exe", "/C", batPath)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return map[string]interface{}{
			"error": "Failed to launch update script: " + err.Error(),
		}
	}

	updateSuccess = true
	log.Printf("Update script launched, application will exit shortly")

	// Delay exit to give frontend time to show notification
	go func() {
		time.Sleep(1 * time.Second)
		os.Exit(0)
	}()

	return map[string]interface{}{
		"success": true,
		"message": "Update successful, application will restart shortly",
	}
}
