package analyzer

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	gitHubServerRelease = "https://api.github.com/repos/sebastianmonzel/network-analyzer/releases/latest"
	gitHubServerAsset   = "analyzer.exe"
)

var ServerVersion = "0.0.1"

type autoUpdateConfig struct {
	Enabled bool `json:"enabled"`
}

func autoUpdatesEnabled() bool {
	configPath := "auto_update.json"
	if executable, err := os.Executable(); err == nil {
		configPath = filepath.Join(filepath.Dir(executable), "auto_update.json")
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return false
	}
	var config autoUpdateConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return false
	}
	return config.Enabled
}

type serverGitHubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func StartAutoUpdater() {
	go func() {
		if !autoUpdatesEnabled() {
			return
		}
		time.Sleep(10 * time.Second)
		checkServerGitHubUpdate(gitHubServerRelease)
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			checkServerGitHubUpdate(gitHubServerRelease)
		}
	}()
}

func checkServerGitHubUpdate(apiURL string) bool {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		fmt.Printf("⚠️ GitHub-Updateprüfung fehlgeschlagen: %v\n", err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Printf("⚠️ GitHub-Updateprüfung fehlgeschlagen: HTTP %d\n", resp.StatusCode)
		return false
	}

	var release serverGitHubRelease
	if json.NewDecoder(resp.Body).Decode(&release) != nil {
		return false
	}
	if !serverIsNewerVersion(release.TagName, ServerVersion) {
		return false
	}

	downloadURL := ""
	for _, asset := range release.Assets {
		if asset.Name == gitHubServerAsset {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}
	if downloadURL == "" {
		fmt.Printf("⚠️ GitHub-Release %s enthält keine Datei %s\n", release.TagName, gitHubServerAsset)
		return false
	}

	fmt.Printf("🔄 Neue Server-Version %s entdeckt (aktuell: %s). Starte Update...\n", release.TagName, ServerVersion)
	if err := replaceServerExecutable(downloadURL); err != nil {
		fmt.Printf("⚠️ Server-Update fehlgeschlagen: %v\n", err)
		return false
	}
	restartServerExecutable()
	return true
}

func replaceServerExecutable(downloadURL string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(downloadURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Download fehlgeschlagen: HTTP %d", resp.StatusCode)
	}

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	tmpFile := executable + ".new"
	output, err := os.Create(tmpFile)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, resp.Body)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(tmpFile, 0755); err != nil {
		return err
	}

	oldFile := executable + ".old"
	_ = os.Remove(oldFile)
	if err := os.Rename(executable, oldFile); err != nil {
		_ = os.Remove(tmpFile)
		return err
	}
	if err := os.Rename(tmpFile, executable); err != nil {
		_ = os.Rename(oldFile, executable)
		_ = os.Remove(tmpFile)
		return err
	}
	return nil
}

func restartServerExecutable() {
	executable, err := os.Executable()
	if err != nil {
		return
	}
	fmt.Println("✅ Server-Update erfolgreich! Starte Server neu...")
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Start()
	os.Exit(0)
}

func serverIsNewerVersion(candidate, current string) bool {
	candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "v")
	current = strings.TrimPrefix(strings.TrimSpace(current), "v")
	candidateParts := strings.Split(candidate, ".")
	currentParts := strings.Split(current, ".")
	length := len(candidateParts)
	if len(currentParts) > length {
		length = len(currentParts)
	}
	for i := 0; i < length; i++ {
		candidateNumber := serverVersionPart(candidateParts, i)
		currentNumber := serverVersionPart(currentParts, i)
		if candidateNumber != currentNumber {
			return candidateNumber > currentNumber
		}
	}
	return false
}

func serverVersionPart(parts []string, index int) int {
	if index >= len(parts) {
		return 0
	}
	number := 0
	for _, char := range parts[index] {
		if char >= '0' && char <= '9' {
			number = number*10 + int(char-'0')
		} else {
			break
		}
	}
	return number
}
