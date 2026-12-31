package unifi

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"

	"network-scanner/analyzer/plugins"
)

const (
	ID          = "unifi"
	configFile  = "unifi.json"
	envAPIKey   = "UNIFI_API_KEY"
	envUsername = "UNIFI_USERNAME"
	envPassword = "UNIFI_PASSWORD"
)

type Config struct {
	BaseURL       string `json:"base_url"`
	Site          string `json:"site"`
	DevicesPath   string `json:"devices_path,omitempty"`
	SkipTLSVerify bool   `json:"skip_tls_verify"`
	UsernameEnv   string `json:"username_env,omitempty"`
	PasswordEnv   string `json:"password_env,omitempty"`
	APIKeyEnv     string `json:"api_key_env,omitempty"`
}

type deviceResponse struct {
	Data []device `json:"data"`
}

type device struct {
	MAC       string `json:"mac"`
	IP        string `json:"ip"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Model     string `json:"model"`
	Adopted   *bool  `json:"adopted"`
	Connected bool   `json:"connected"`
	State     int    `json:"state"`
	UplinkMAC string `json:"uplink_mac"`
	Uplink    *struct {
		Mac string `json:"mac"`
	} `json:"uplink"`
}

type provider struct{}

func Register() {
	plugins.Register(plugins.State{
		ID:          ID,
		Name:        "UniFi-Integration",
		Description: "Ermittelt UniFi-Netzwerkknoten und deren Hierarchie über einen lokalen UniFi-Controller.",
		Type:        plugins.TypeMesh,
		Enabled:     false,
	})
	plugins.RegisterMeshProvider(provider{})
}

func init() {
	Register()
}

func (provider) ID() string {
	return ID
}

func (provider) IsEnabled() bool {
	return plugins.IsEnabled(ID)
}

func (provider) GetTopology(rootIP string, showOnlyActive bool) (*plugins.MeshNode, error) {
	config, err := loadConfig()
	if err != nil {
		return nil, err
	}
	devices, err := fetchDevices(config)
	if err != nil {
		return nil, err
	}
	return buildTopology(devices, rootIP, showOnlyActive)
}

func loadConfig() (Config, error) {
	config := Config{
		BaseURL:       "https://unifi.local",
		Site:          "default",
		SkipTLSVerify: true,
		UsernameEnv:   envUsername,
		PasswordEnv:   envPassword,
		APIKeyEnv:     envAPIKey,
	}
	data, err := os.ReadFile(configFile)
	if err == nil {
		if err := json.Unmarshal(data, &config); err != nil {
			return Config{}, fmt.Errorf("unifi.json konnte nicht gelesen werden: %w", err)
		}
	}
	config.BaseURL = strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	config.Site = strings.Trim(strings.TrimSpace(config.Site), "/")
	if config.BaseURL == "" {
		return Config{}, fmt.Errorf("unifi base_url fehlt")
	}
	return config, nil
}

func fetchDevices(config Config) ([]device, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: config.SkipTLSVerify}}
	client := &http.Client{Jar: jar, Timeout: 15 * time.Second, Transport: transport}

	apiKeyName := config.APIKeyEnv
	if apiKeyName == "" {
		apiKeyName = envAPIKey
	}
	if apiKey := strings.TrimSpace(os.Getenv(apiKeyName)); apiKey != "" {
		devicesURL := devicesURL(config)
		request, err := http.NewRequest(http.MethodGet, devicesURL, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("X-API-KEY", apiKey)
		request.Header.Set("Accept", "application/json")
		return doDevicesRequest(client, request)
	}

	usernameEnv := config.UsernameEnv
	if usernameEnv == "" {
		usernameEnv = envUsername
	}
	passwordEnv := config.PasswordEnv
	if passwordEnv == "" {
		passwordEnv = envPassword
	}
	username := os.Getenv(usernameEnv)
	password := os.Getenv(passwordEnv)
	if username == "" || password == "" {
		return nil, fmt.Errorf("UniFi-Zugang fehlt: setze %s und %s oder %s", usernameEnv, passwordEnv, apiKeyName)
	}

	loginPaths := []string{"/api/auth/login", "/api/login"}
	loginSucceeded := false
	for _, loginPath := range loginPaths {
		payload, _ := json.Marshal(map[string]string{"username": username, "password": password})
		request, err := http.NewRequest(http.MethodPost, config.BaseURL+loginPath, strings.NewReader(string(payload)))
		if err != nil {
			return nil, err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err == nil {
			response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				loginSucceeded = true
				break
			}
		}
	}
	if !loginSucceeded {
		return nil, fmt.Errorf("UniFi-Anmeldung fehlgeschlagen")
	}

	request, err := http.NewRequest(http.MethodGet, devicesURL(config), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	return doDevicesRequest(client, request)
}

func devicesURL(config Config) string {
	if strings.TrimSpace(config.DevicesPath) != "" {
		path := "/" + strings.Trim(config.DevicesPath, "/")
		return config.BaseURL + path
	}
	return config.BaseURL + "/proxy/network/api/s/" + url.PathEscape(config.Site) + "/stat/device"
}

func doDevicesRequest(client *http.Client, request *http.Request) ([]device, error) {
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("UniFi-Geräteabfrage fehlgeschlagen: HTTP %d", response.StatusCode)
	}
	var result deviceResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("UniFi-Geräteantwort konnte nicht gelesen werden: %w", err)
	}
	return result.Data, nil
}

func buildTopology(devices []device, rootIP string, showOnlyActive bool) (*plugins.MeshNode, error) {
	byMAC := make(map[string]*plugins.MeshNode)
	nodes := make([]*plugins.MeshNode, 0, len(devices))

	for _, item := range devices {
		if showOnlyActive && item.Adopted != nil && !*item.Adopted {
			continue
		}
		active := item.Adopted == nil || *item.Adopted
		if item.State != 0 {
			active = item.State == 1
		}
		if showOnlyActive && item.Connected && item.State == 0 {
			active = true
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = item.Model
		}
		if name == "" {
			name = item.MAC
		}
		node := &plugins.MeshNode{
			Name: name, IP: item.IP, MAC: strings.ToLower(item.MAC),
			DeviceType: unifiDeviceType(item.Type, item.Model), Active: active,
		}
		nodes = append(nodes, node)
		if node.MAC != "" {
			byMAC[node.MAC] = node
		}
	}

	var root *plugins.MeshNode
	for _, node := range nodes {
		if node.IP == rootIP || node.DeviceType == "router" || node.DeviceType == "gateway" {
			root = node
			break
		}
	}
	if root == nil && len(nodes) > 0 {
		root = nodes[0]
	}
	if root == nil {
		return nil, nil
	}

	for _, item := range devices {
		childMAC := strings.ToLower(item.MAC)
		child := byMAC[childMAC]
		if child == nil || child == root {
			continue
		}
		parentMAC := strings.ToLower(item.UplinkMAC)
		if item.Uplink != nil && strings.TrimSpace(item.Uplink.Mac) != "" {
			parentMAC = strings.ToLower(item.Uplink.Mac)
		}
		parent := byMAC[parentMAC]
		if parent == nil {
			parent = root
		}
		parent.Children = append(parent.Children, child)
	}
	return root, nil
}

func unifiDeviceType(deviceType, model string) string {
	value := strings.ToLower(strings.TrimSpace(deviceType + " " + model))
	switch {
	case strings.Contains(value, "gateway"), strings.Contains(value, "router"), strings.Contains(value, "ugw"), strings.Contains(value, "udm"):
		return "router"
	case strings.Contains(value, "switch"), strings.Contains(value, "usw"):
		return "switch"
	case strings.Contains(value, "mesh"), strings.Contains(value, "uap"), strings.Contains(value, "ap"):
		return "repeater"
	default:
		return "client"
	}
}
