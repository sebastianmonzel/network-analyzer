package fritzbox

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"network-scanner/analyzer/plugins"
)

const ID = "fritzbox"

func Register() {
	plugins.Register(plugins.State{
		ID:          ID,
		Name:        "FRITZ!Box-Integration",
		Description: "Ermittelt Mesh-Topologie, Repeater und Powerline-Geräte ueber die FRITZ!Box-TR-064-Schnittstelle.",
		Type:        plugins.TypeMesh,
		Enabled:     true,
	})
}

func IsEnabled() bool {
	return plugins.IsEnabled(ID)
}

type provider struct{}

func init() {
	Register()
	plugins.RegisterMeshProvider(provider{})
}

func (provider) ID() string {
	return ID
}

func (provider) IsEnabled() bool {
	return IsEnabled()
}

func (provider) GetTopology(rootIP string, showOnlyActive bool) (*plugins.MeshNode, error) {
	return buildTopology(rootIP, showOnlyActive)
}

type envelope struct {
	XMLName xml.Name
	Body    struct {
		HostCount struct {
			Count int `xml:"NewHostNumberOfEntries"`
		} `xml:"GetHostNumberOfEntriesResponse"`
		HostEntry struct {
			Name       string `xml:"NewHostName"`
			IPAddress  string `xml:"NewIPAddress"`
			MACAddress string `xml:"NewMACAddress"`
			Active     bool   `xml:"NewActive"`
		} `xml:"GetGenericHostEntryResponse"`
	} `xml:"Body"`
}

func sendSOAPRequest(deviceIP, service, action, soapBody string) ([]byte, error) {
	targetURL := fmt.Sprintf("http://%s:49000/upnp/control/%s", deviceIP, service)
	soapAction := fmt.Sprintf("urn:dslforum-org:service:%s:1#%s", service, action)
	body := fmt.Sprintf(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>%s</s:Body></s:Envelope>`, soapBody)
	request, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewBufferString(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	request.Header.Set("SOAPAction", fmt.Sprintf(`"%s"`, soapAction))

	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(response.Body)
}

func fetchHosts(deviceIP string) ([]*plugins.MeshNode, error) {
	countBody := `<u:GetHostNumberOfEntries xmlns:u="urn:dslforum-org:service:Hosts:1"/>`
	data, err := sendSOAPRequest(deviceIP, "Hosts", "GetHostNumberOfEntries", countBody)
	if err != nil {
		return nil, err
	}
	var countEnvelope envelope
	if err := xml.Unmarshal(data, &countEnvelope); err != nil {
		return nil, err
	}

	hosts := make([]*plugins.MeshNode, 0, countEnvelope.Body.HostCount.Count)
	for i := 0; i < countEnvelope.Body.HostCount.Count; i++ {
		entryBody := fmt.Sprintf(`<u:GetGenericHostEntry xmlns:u="urn:dslforum-org:service:Hosts:1"><NewIndex>%d</NewIndex></u:GetGenericHostEntry>`, i)
		entryData, err := sendSOAPRequest(deviceIP, "Hosts", "GetGenericHostEntry", entryBody)
		if err != nil {
			continue
		}
		var entryEnvelope envelope
		if err := xml.Unmarshal(entryData, &entryEnvelope); err != nil {
			continue
		}
		entry := entryEnvelope.Body.HostEntry
		if entry.IPAddress == "" {
			continue
		}
		deviceType := "client"
		nameLower := strings.ToLower(entry.Name)
		if strings.Contains(nameLower, "powerline") || strings.Contains(nameLower, "power-line") {
			deviceType = "powerline"
		} else if strings.Contains(nameLower, "repeater") {
			deviceType = "repeater"
		}
		hosts = append(hosts, &plugins.MeshNode{
			Name: entry.Name, IP: entry.IPAddress, MAC: entry.MACAddress,
			DeviceType: deviceType, Active: entry.Active,
		})
	}
	return hosts, nil
}

func infrastructureType(name string) (string, bool) {
	name = strings.ToLower(name)
	if strings.Contains(name, "powerline") || strings.Contains(name, "power-line") {
		return "powerline", true
	}
	if strings.Contains(name, "repeater") {
		return "repeater", true
	}
	return "", false
}

func appendClients(parent *plugins.MeshNode, hosts []*plugins.MeshNode, seenIPs map[string]bool, showOnlyActive bool) {
	for _, host := range hosts {
		if seenIPs[host.IP] || (showOnlyActive && !host.Active) {
			continue
		}
		parent.Children = append(parent.Children, host)
		seenIPs[host.IP] = true
	}
}

func buildTopology(rootIP string, showOnlyActive bool) (*plugins.MeshNode, error) {
	boxHosts, err := fetchHosts(rootIP)
	if err != nil {
		return nil, err
	}
	root := &plugins.MeshNode{Name: "FRITZ!Box", IP: rootIP, MAC: "Router", DeviceType: "router", Active: true}
	seenIPs := map[string]bool{rootIP: true}

	for _, host := range boxHosts {
		deviceType, isInfrastructure := infrastructureType(host.Name)
		if !isInfrastructure || (showOnlyActive && !host.Active) {
			continue
		}
		infrastructure := *host
		infrastructure.DeviceType = deviceType
		infrastructure.Children = nil
		repeaterHosts, err := fetchHosts(infrastructure.IP)
		if err == nil {
			appendClients(&infrastructure, repeaterHosts, seenIPs, showOnlyActive)
		}
		root.Children = append(root.Children, &infrastructure)
		seenIPs[infrastructure.IP] = true
	}
	appendClients(root, boxHosts, seenIPs, showOnlyActive)
	return root, nil
}
