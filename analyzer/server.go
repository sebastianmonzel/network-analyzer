package analyzer

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"

	"network-scanner/analyzer/plugins"
	staticassets "network-scanner/static"
)

var currentAgentVersion = ServerVersion

const agentBinaryFile = "agent_update" // Unter Windows: "agent_update.exe"

func StartWebServer() {
	mux := http.NewServeMux()
	staticFiles := http.FileServer(http.FS(staticassets.Files))
	mux.Handle("/static/", http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		staticFiles.ServeHTTP(w, r)
	})))

	mux.HandleFunc("/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, staticassets.Files, "openapi.yaml")
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, staticassets.Files, "index.html")
	})

	mux.HandleFunc("/api/data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		stats.Lock()
		stats.Recommendations = generateNetworkRecommendations(stats)
		stats.Unlock()

		stats.RLock()
		defer stats.RUnlock()
		json.NewEncoder(w).Encode(stats)
	})

	mux.HandleFunc("/api/recommendations", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		stats.RLock()
		recommendations := generateNetworkRecommendations(stats)
		stats.RUnlock()
		json.NewEncoder(w).Encode(map[string]interface{}{"recommendations": recommendations})
	})

	mux.HandleFunc("/api/caller", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}

		ip, err := callerIP(r.RemoteAddr)
		if err != nil {
			http.Error(w, "Aufrufer-IP konnte nicht ermittelt werden", http.StatusBadRequest)
			return
		}

		result := struct {
			IP       string         `json:"ip"`
			Device   *DeviceState   `json:"device"`
			Agent    *AgentState    `json:"agent"`
			MeshPath []*NetworkNode `json:"mesh_path"`
		}{IP: ip}

		stats.RLock()
		result.MeshPath = findMeshPath(stats.MeshTree, ip)
		for i := range stats.Devices {
			if sameIP(stats.Devices[i].IP, ip) {
				device := stats.Devices[i]
				result.Device = &device
				break
			}
		}
		for _, agent := range stats.Agents {
			if sameIP(agent.IP, ip) {
				agentCopy := agent
				result.Agent = &agentCopy
				break
			}
		}
		stats.RUnlock()

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(result); err != nil {
			log.Printf("Aufruferdaten konnten nicht ausgegeben werden: %v", err)
		}
	})

	mux.HandleFunc("/api/mesh", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		stats.RLock()
		meshTree := stats.MeshTree
		stats.RUnlock()
		if meshTree == nil {
			w.Write([]byte(`{"mesh_tree": null}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"mesh_tree": meshTree})
	})

	mux.HandleFunc("/api/is-main-server", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"server": "network-analyzer-master", "status": "active"}`))
	})

	mux.HandleFunc("/api/agent-version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"version": currentAgentVersion})
	})

	mux.HandleFunc("/api/server-version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"version": ServerVersion})
	})

	mux.HandleFunc("/api/plugins", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"plugins": GetPluginStates()})
	})

	mux.HandleFunc("/api/plugins/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}

		id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/plugins/"), "/")
		if id == "" {
			http.Error(w, "Plugin-ID fehlt", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodGet {
			plugin, exists := GetPluginState(id)
			if !exists {
				http.Error(w, "Plugin nicht gefunden", http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(plugin)
			return
		}

		var request struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Enabled == nil {
			http.Error(w, "JSON-Feld \"enabled\" erwartet", http.StatusBadRequest)
			return
		}
		if !SetPluginEnabled(id, *request.Enabled) {
			http.Error(w, "Plugin nicht gefunden", http.StatusNotFound)
			return
		}
		if err := SavePluginConfig(); err != nil {
			http.Error(w, "Plugin-Konfiguration konnte nicht gespeichert werden", http.StatusInternalServerError)
			return
		}

		if id == "fritzbox" || id == "unifi" {
			subnet, err := GetLocalSubnet()
			if err == nil {
				UpdateMeshTopology(subnet + "1")
			} else if !*request.Enabled {
				UpdateMeshTopology("")
			}
		}

		plugin, _ := GetPluginState(id)
		json.NewEncoder(w).Encode(plugin)
	})

	mux.HandleFunc("/api/agent-binary", func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(agentBinaryFile); os.IsNotExist(err) {
			http.Error(w, "Update-Datei nicht gefunden", http.StatusNotFound)
			return
		}
		http.ServeFile(w, r, agentBinaryFile)
	})

	plugins.RegisterAllWebfilesRoutes(mux)

	fmt.Println("\n=======================================================")
	fmt.Println("🚀 WEBDASHBOARD GESTARTET: http://localhost:8080")
	fmt.Print("=======================================================\n\n")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func callerIP(remoteAddr string) (string, error) {
	return callerIPWithLocalAddress(remoteAddr, localNetworkIP)
}

func callerIPWithLocalAddress(remoteAddr string, getLocalIP func() (string, error)) (string, error) {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(host, "[]")

	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "", fmt.Errorf("ungültige Aufrufer-IP %q: %w", host, err)
	}
	ip = ip.WithZone("").Unmap()
	if ip.IsLoopback() {
		localIP, err := getLocalIP()
		if err != nil {
			return "", fmt.Errorf("lokale Netzwerk-IP konnte für Loopback-Aufruf nicht ermittelt werden: %w", err)
		}
		ip, err = netip.ParseAddr(localIP)
		if err != nil {
			return "", fmt.Errorf("ungültige lokale Netzwerk-IP %q", localIP)
		}
		ip = ip.WithZone("").Unmap()
		if ip.IsLoopback() {
			return "", fmt.Errorf("ungültige lokale Netzwerk-IP %q", localIP)
		}
	}
	return ip.String(), nil
}

func localNetworkIP() (string, error) {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "", fmt.Errorf("Standard-Netzwerkroute konnte nicht ermittelt werden: %w", err)
	}
	defer conn.Close()

	localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || localAddr.IP.IsUnspecified() || localAddr.IP.IsLoopback() {
		return "", fmt.Errorf("keine gültige lokale Netzwerk-IP gefunden")
	}
	return localAddr.IP.String(), nil
}

func sameIP(left, right string) bool {
	leftIP, err := netip.ParseAddr(strings.Trim(left, "[]"))
	if err != nil {
		return false
	}
	rightIP, err := netip.ParseAddr(strings.Trim(right, "[]"))
	if err != nil {
		return false
	}
	return leftIP.WithZone("").Unmap() == rightIP.WithZone("").Unmap()
}

func findMeshPath(root *NetworkNode, targetIP string) []*NetworkNode {
	if root == nil {
		return nil
	}

	if sameIP(root.IP, targetIP) {
		return []*NetworkNode{{Name: root.Name, IP: root.IP, MAC: root.MAC, Manufacturer: root.Manufacturer, DeviceType: root.DeviceType, Active: root.Active}}
	}

	for _, child := range root.Children {
		path := findMeshPath(child, targetIP)
		if path != nil {
			node := &NetworkNode{
				Name:         root.Name,
				IP:           root.IP,
				MAC:          root.MAC,
				Manufacturer: root.Manufacturer,
				DeviceType:   root.DeviceType,
				Active:       root.Active,
			}
			return append([]*NetworkNode{node}, path...)
		}
	}
	return nil
}
