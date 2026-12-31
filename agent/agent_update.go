package main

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
	gitHubReleaseAPI = "https://api.github.com/repos/sebastianmonzel/network-analyzer/releases/latest"
	gitHubAgentAsset = "agent.exe"
)

var AgentVersion = "0.0.1"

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

type gitHubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func checkGitHubAgentUpdate(apiURL string) bool {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}

	var release gitHubRelease
	if json.NewDecoder(resp.Body).Decode(&release) != nil {
		return false
	}
	if !isNewerVersion(release.TagName, AgentVersion) {
		return false
	}

	downloadURL := ""
	for _, asset := range release.Assets {
		if asset.Name == gitHubAgentAsset {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}
	if downloadURL == "" {
		return false
	}

	fmt.Printf("🔄 Neue GitHub-Release-Version %s entdeckt (aktuell: %s). Starte Update...\n", release.TagName, AgentVersion)
	if err := replaceExecutableFromURL(downloadURL); err != nil {
		fmt.Printf("⚠️ GitHub-Agent-Update fehlgeschlagen: %v\n", err)
		return false
	}
	restartExecutable()
	return true
}

func replaceExecutableFromURL(downloadURL string) error {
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

func restartExecutable() {
	executable, err := os.Executable()
	if err != nil {
		return
	}
	fmt.Println("✅ GitHub-Update erfolgreich! Starte Agent neu...")
	cmd := exec.Command(executable, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Start()
	os.Exit(0)
}

func isNewerVersion(candidate, current string) bool {
	candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "v")
	current = strings.TrimPrefix(strings.TrimSpace(current), "v")
	candidateParts := strings.Split(candidate, ".")
	currentParts := strings.Split(current, ".")
	length := len(candidateParts)
	if len(currentParts) > length {
		length = len(currentParts)
	}
	for i := 0; i < length; i++ {
		candidateNumber := versionPart(candidateParts, i)
		currentNumber := versionPart(currentParts, i)
		if candidateNumber != currentNumber {
			return candidateNumber > currentNumber
		}
	}
	return false
}

func versionPart(parts []string, index int) int {
	if index >= len(parts) {
		return 0
	}
	var number int
	for _, char := range parts[index] {
		if char >= '0' && char <= '9' {
			number = number*10 + int(char-'0')
		} else {
			break
		}
	}
	return number
}

func checkForUpdate() {
	if !autoUpdatesEnabled() {
		return
	}
	if checkGitHubAgentUpdate(gitHubReleaseAPI) {
		return
	}

	serverURL := getServerBaseURL()
	resp, err := http.Get(serverURL + "/api/agent-version")
	if err != nil {
		setServerBaseURL(discoverMainServer())
		return
	}
	defer resp.Body.Close()

	var result struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return
	}

	if result.Version != "" && result.Version != AgentVersion {
		fmt.Printf("🔄 Neue Agenten-Version %s entdeckt (aktuell: %s). Starte Update...\n", result.Version, AgentVersion)

		binResp, err := http.Get(serverURL + "/api/agent-binary")
		if err != nil {
			return
		}
		defer binResp.Body.Close()

		ex, err := os.Executable()
		if err != nil {
			return
		}

		tmpFile := ex + ".new"
		out, err := os.Create(tmpFile)
		if err != nil {
			return
		}
		io.Copy(out, binResp.Body)
		out.Close()

		os.Chmod(tmpFile, 0755)

		oldFile := ex + ".old"
		os.Remove(oldFile)

		if err := os.Rename(ex, oldFile); err != nil {
			return
		}

		if err := os.Rename(tmpFile, ex); err != nil {
			os.Rename(oldFile, ex)
			return
		}

		fmt.Println("✅ Update erfolgreich! Starte Agent neu...")
		cmd := exec.Command(ex, os.Args[1:]...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Start()
		os.Exit(0)
	}
}
