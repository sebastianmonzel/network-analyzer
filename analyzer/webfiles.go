package analyzer

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	webfilesMethodRetrieve            = "retrieveWebfiles"
	webfilesMethodSearchByTemplate    = "searchByTemplate"
	webfilesMethodStoreWebfile        = "storeWebfile"
	webfilesMethodDeleteByTemplate    = "deleteByTemplate"
	webfilesMethodGetLatestWebfiles   = "getLatestWebfiles"
	webfilesMethodGetNextForTimestamp = "getNextWebfileForTimestamp"
	webfilesMethodIsReadOnly          = "isReadOnly"
	webfilesMethodTryConnect          = "tryConnect"
)

type webfile struct {
	Classname string         `json:"classname"`
	Webfile   map[string]any `json:"webfile"`
}

type webfileTemplate struct {
	Classname string         `json:"classname"`
	Webfile   map[string]any `json:"webfile"`
}

// registerWebfilesModule adds the remote-datastore protocol used by
// sebastianmonzel/webfiles-framework-php.
func registerWebfilesModule(mux *http.ServeMux) {
	mux.HandleFunc("/datastore", handleWebfilesRequest)
	mux.HandleFunc("/datastore/", handleWebfilesRequest)
	mux.HandleFunc("/api/webfiles", handleWebfilesRequest)
	mux.HandleFunc("/api/webfiles/", handleWebfilesRequest)
}

func handleWebfilesRequest(w http.ResponseWriter, r *http.Request) {
	if !WebfilesPluginEnabled() {
		http.Error(w, "Webfiles-Plugin ist deaktiviert", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültige Webfiles-Anfrage", http.StatusBadRequest)
		return
	}

	method := r.Form.Get("method")
	switch method {
	case "":
		writeWebfileStream(w, r, retrieveAllWebfiles())
	case webfilesMethodTryConnect:
		writeWebfilesText(w, r, "true")
	case webfilesMethodIsReadOnly:
		writeWebfilesText(w, r, "true")
	case webfilesMethodRetrieve:
		writeWebfileStream(w, r, retrieveAllWebfiles())
	case webfilesMethodSearchByTemplate:
		template, err := parseWebfileTemplate(r.Form.Get("template"))
		if err != nil {
			http.Error(w, "Ungültiges Webfile-Template", http.StatusBadRequest)
			return
		}
		writeWebfileStream(w, r, searchWebfiles(template))
	case webfilesMethodGetLatestWebfiles:
		count := 5
		if value := r.Form.Get("count"); value != "" {
			if parsed, err := strconv.Atoi(value); err == nil && parsed >= 0 {
				count = parsed
			}
		}
		writeWebfileStream(w, r, retrieveLatestHistoryWebfiles(count))
	case webfilesMethodGetNextForTimestamp:
		writeWebfileStream(w, r, retrieveNextHistoryWebfile(r.Form.Get("timestamp")))
	case webfilesMethodStoreWebfile, webfilesMethodDeleteByTemplate:
		http.Error(w, "Datastore ist schreibgeschützt", http.StatusMethodNotAllowed)
	default:
		http.Error(w, "Unbekannte Webfiles-Operation", http.StatusBadRequest)
	}
}

func retrieveAllWebfiles() []webfile {
	stats.RLock()
	defer stats.RUnlock()

	result := make([]webfile, 0, len(stats.Devices)+len(stats.Agents)+len(stats.History)+len(stats.Recommendations)+1)
	for i, device := range stats.Devices {
		result = append(result, webfile{
			Classname: "networkanalyzer\\DeviceState",
			Webfile: map[string]any{
				"id": i + 1, "ip": device.IP, "mac": device.MAC, "manufacturer": device.Manufacturer,
				"hostname": device.Hostname, "device_type": device.DeviceType, "port": device.Port,
				"latency_ms": device.Latency, "jitter_ms": device.Jitter, "status": device.Status,
				"connected_via": device.ConnectedVia, "mesh_icon": device.MeshIcon,
			},
		})
	}
	agentIPs := make([]string, 0, len(stats.Agents))
	for ip := range stats.Agents {
		agentIPs = append(agentIPs, ip)
	}
	sort.Strings(agentIPs)
	for i, ip := range agentIPs {
		agent := stats.Agents[ip]
		result = append(result, webfile{
			Classname: "networkanalyzer\\AgentState",
			Webfile: map[string]any{
				"id": i + 1, "hostname": agent.Hostname, "device_type": agent.DeviceType, "ip": agent.IP,
				"latency_ms": agent.Latency, "jitter_ms": agent.Jitter, "wifi_rssi_dbm": agent.WifiRSSI,
				"access_point": agent.AccessPoint, "repeater_name": agent.RepeaterName, "version": agent.Version,
				"last_updated": agent.LastUpdated, "last_checked_at": agent.LastCheckedAt,
				"last_measurement_at": agent.LastMeasurementAt, "probe_attempts": agent.ProbeAttempts,
				"probe_successes": agent.ProbeSuccesses,
			},
		})
	}
	for i, point := range stats.History {
		result = append(result, webfile{
			Classname: "networkanalyzer\\HistoryPoint",
			Webfile: map[string]any{
				"id": i + 1, "time": point.Time, "active": point.Active, "avg_latency": point.AvgLatency,
				"wan_latency_ms": point.WanLatency, "wan_jitter_ms": point.WanJitter,
				"wan_download_mbps": point.WanDownloadMbps, "wan_upload_mbps": point.WanUploadMbps,
				"wan_probe_successes": point.WanProbeSuccesses,
			},
		})
	}
	recommendations := generateNetworkRecommendations(stats)
	for _, recommendation := range recommendations {
		result = append(result, webfile{
			Classname: "networkanalyzer\\NetworkRecommendation",
			Webfile: map[string]any{
				"id": recommendation.ID, "severity": recommendation.Severity, "title": recommendation.Title,
				"description": recommendation.Description, "action": recommendation.Action,
			},
		})
	}
	if stats.MeshTree != nil {
		appendMeshWebfiles(&result, stats.MeshTree, 1)
	}
	return result
}

func appendMeshWebfiles(result *[]webfile, node *NetworkNode, id int) int {
	if node == nil {
		return id
	}
	*result = append(*result, webfile{
		Classname: "networkanalyzer\\NetworkNode",
		Webfile: map[string]any{
			"id": id, "name": node.Name, "ip": node.IP, "mac": node.MAC,
			"manufacturer": node.Manufacturer, "device_type": node.DeviceType, "active": node.Active,
		},
	})
	id++
	for _, child := range node.Children {
		id = appendMeshWebfiles(result, child, id)
	}
	return id
}

func retrieveLatestHistoryWebfiles(count int) []webfile {
	stats.RLock()
	defer stats.RUnlock()
	if count <= 0 || len(stats.History) == 0 {
		return []webfile{}
	}
	start := 0
	if count < len(stats.History) {
		start = len(stats.History) - count
	}
	result := make([]webfile, 0, len(stats.History)-start)
	for i := start; i < len(stats.History); i++ {
		point := stats.History[i]
		result = append(result, webfile{
			Classname: "networkanalyzer\\HistoryPoint",
			Webfile: map[string]any{
				"id": i + 1, "time": point.Time, "active": point.Active, "avg_latency": point.AvgLatency,
				"wan_latency_ms": point.WanLatency, "wan_jitter_ms": point.WanJitter,
				"wan_download_mbps": point.WanDownloadMbps, "wan_upload_mbps": point.WanUploadMbps,
				"wan_probe_successes": point.WanProbeSuccesses,
			},
		})
	}
	return result
}

func retrieveNextHistoryWebfile(timestamp string) []webfile {
	if timestamp == "" {
		return []webfile{}
	}
	stats.RLock()
	defer stats.RUnlock()
	for i, point := range stats.History {
		if point.Time > timestamp {
			return []webfile{{
				Classname: "networkanalyzer\\HistoryPoint",
				Webfile: map[string]any{
					"id": i + 1, "time": point.Time, "active": point.Active, "avg_latency": point.AvgLatency,
					"wan_latency_ms": point.WanLatency, "wan_jitter_ms": point.WanJitter,
					"wan_download_mbps": point.WanDownloadMbps, "wan_upload_mbps": point.WanUploadMbps,
					"wan_probe_successes": point.WanProbeSuccesses,
				},
			}}
		}
	}
	return []webfile{}
}

func parseWebfileTemplate(input string) (*webfileTemplate, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return &webfileTemplate{Webfile: map[string]any{}}, nil
	}
	if input[0] == '{' {
		var template webfileTemplate
		if err := json.Unmarshal([]byte(input), &template); err != nil {
			return nil, err
		}
		if template.Webfile == nil {
			template.Webfile = map[string]any{}
		}
		return &template, nil
	}
	var object struct {
		Classname string `xml:"classname,attr"`
		XMLName   xml.Name
		Fields    []struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
		} `xml:",any"`
	}
	if err := xml.Unmarshal([]byte(input), &object); err != nil {
		return nil, err
	}
	template := &webfileTemplate{Classname: object.Classname, Webfile: map[string]any{}}
	for _, field := range object.Fields {
		template.Webfile[field.XMLName.Local] = strings.TrimSpace(field.Value)
	}
	return template, nil
}

func searchWebfiles(template *webfileTemplate) []webfile {
	all := retrieveAllWebfiles()
	result := make([]webfile, 0)
	for _, item := range all {
		if template.Classname != "" && template.Classname != item.Classname {
			continue
		}
		matches := true
		for key, expected := range template.Webfile {
			actual, exists := item.Webfile[key]
			if !exists {
				matches = false
				break
			}
			expectedText := fmt.Sprint(expected)
			if expectedText != "[any]" && fmt.Sprint(actual) != expectedText {
				matches = false
				break
			}
		}
		if matches {
			result = append(result, item)
		}
	}
	return result
}

func writeWebfilesText(w http.ResponseWriter, r *http.Request, value string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(value))
}

func writeWebfileStream(w http.ResponseWriter, r *http.Request, webfiles []webfile) {
	if webfiles == nil {
		webfiles = []webfile{}
	}
	if _, wantsXML := r.URL.Query()["xml"]; wantsXML || strings.EqualFold(r.URL.Query().Get("format"), "xml") {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Write([]byte(webfilesXML(webfiles)))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(webfilesJSON(webfiles))
}

func webfilesJSON(webfiles []webfile) []byte {
	data, err := json.MarshalIndent(webfiles, "", "  ")
	if err != nil {
		return []byte("[]")
	}
	return data
}

func webfilesXML(webfiles []webfile) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?><webfilestream><webfiles>`)
	for _, item := range webfiles {
		builder.WriteString(`<object classname="`)
		builder.WriteString(xmlEscape(item.Classname))
		builder.WriteString(`">`)
		for key, value := range item.Webfile {
			builder.WriteString("<")
			builder.WriteString(xmlElementName(key))
			builder.WriteString(">")
			builder.WriteString(xmlEscape(fmt.Sprint(value)))
			builder.WriteString("</")
			builder.WriteString(xmlElementName(key))
			builder.WriteString(">")
		}
		builder.WriteString("</object>")
	}
	builder.WriteString("</webfiles></webfilestream>")
	return builder.String()
}

func xmlEscape(value string) string {
	var builder strings.Builder
	_ = xml.EscapeText(&builder, []byte(value))
	return builder.String()
}

func xmlElementName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "field"
	}
	var builder strings.Builder
	for i, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || char == '_' ||
			(i > 0 && char >= '0' && char <= '9') {
			builder.WriteRune(char)
		} else {
			builder.WriteRune('_')
		}
	}
	if builder.Len() == 0 {
		return "field"
	}
	return builder.String()
}
