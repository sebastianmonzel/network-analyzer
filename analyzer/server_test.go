package analyzer

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCallerIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		want       string
		wantErr    bool
	}{
		{name: "IPv4 with port", remoteAddr: "192.0.2.10:8080", want: "192.0.2.10"},
		{name: "IPv6 with port", remoteAddr: "[2001:db8::10]:8080", want: "2001:db8::10"},
		{name: "IPv4-mapped IPv6", remoteAddr: "[::ffff:192.0.2.10]:8080", want: "192.0.2.10"},
		{name: "invalid address", remoteAddr: "not-an-ip:8080", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := callerIP(test.remoteAddr)
			if (err != nil) != test.wantErr {
				t.Fatalf("callerIP() error = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("callerIP() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCallerIPResolvesLoopbackToLocalAddress(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
	}{
		{name: "IPv4 loopback", remoteAddr: "127.0.0.1:8080"},
		{name: "IPv6 loopback", remoteAddr: "[::1]:8080"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := callerIPWithLocalAddress(test.remoteAddr, func() (string, error) {
				return "192.0.2.20", nil
			})
			if err != nil {
				t.Fatalf("callerIPWithLocalAddress() error = %v", err)
			}
			if got != "192.0.2.20" {
				t.Fatalf("callerIPWithLocalAddress() = %q, want %q", got, "192.0.2.20")
			}
		})
	}
}

func TestSameIP(t *testing.T) {
	if !sameIP("192.0.2.10", "::ffff:192.0.2.10") {
		t.Fatal("sameIP() should match equivalent IPv4 and IPv4-mapped IPv6 addresses")
	}
	if sameIP("192.0.2.10", "192.0.2.11") {
		t.Fatal("sameIP() matched different addresses")
	}
}

func TestFindMeshPath(t *testing.T) {
	root := &NetworkNode{
		Name:       "Router",
		IP:         "192.0.2.1",
		DeviceType: "router",
		Active:     true,
		Children: []*NetworkNode{
			{
				Name:       "Repeater",
				IP:         "192.0.2.2",
				DeviceType: "repeater",
				Active:     true,
				Children: []*NetworkNode{
					{Name: "Client", IP: "192.0.2.20", DeviceType: "host", Active: true},
				},
			},
		},
	}

	path := findMeshPath(root, "192.0.2.20")
	if len(path) != 3 {
		t.Fatalf("findMeshPath() returned %d nodes, want 3", len(path))
	}
	for i, want := range []string{"Router", "Repeater", "Client"} {
		if path[i].Name != want {
			t.Errorf("path[%d].Name = %q, want %q", i, path[i].Name, want)
		}
	}

	if got := findMeshPath(root, "192.0.2.99"); got != nil {
		t.Errorf("findMeshPath() for unknown IP = %v, want nil", got)
	}
	if got := findMeshPath(nil, "192.0.2.20"); got != nil {
		t.Errorf("findMeshPath() for nil tree = %v, want nil", got)
	}
}

func TestWebfilesModuleOperations(t *testing.T) {
	stats.Lock()
	oldDevices := stats.Devices
	oldHistory := stats.History
	oldAgents := stats.Agents
	stats.Devices = []DeviceState{{IP: "192.0.2.10", Hostname: "Test-PC", Status: "online"}}
	stats.History = []HistoryPoint{{Time: "10:00:00", Active: 1}, {Time: "10:05:00", Active: 2}}
	stats.Agents = map[string]AgentState{}
	stats.Unlock()
	defer func() {
		stats.Lock()
		stats.Devices = oldDevices
		stats.History = oldHistory
		stats.Agents = oldAgents
		stats.Unlock()
	}()

	mux := http.NewServeMux()
	registerWebfilesModule(mux)

	t.Run("try connect", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/datastore/?json", strings.NewReader(url.Values{"method": {"tryConnect"}}.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Body.String() != "true" {
			t.Fatalf("tryConnect response = %d %q", response.Code, response.Body.String())
		}
	})

	t.Run("retrieve json", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/datastore/?json", nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("retrieve status = %d", response.Code)
		}
		var webfiles []webfile
		if err := json.Unmarshal(response.Body.Bytes(), &webfiles); err != nil {
			t.Fatalf("retrieve JSON: %v", err)
		}
		if len(webfiles) < 3 {
			t.Fatalf("retrieve returned %d webfiles, want at least 3", len(webfiles))
		}
	})

	t.Run("search template", func(t *testing.T) {
		form := url.Values{
			"method":   {"searchByTemplate"},
			"template": {`{"classname":"networkanalyzer\\DeviceState","webfile":{"hostname":"Test-PC"}}`},
		}
		request := httptest.NewRequest(http.MethodPost, "/datastore/?json", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)

		var webfiles []webfile
		if err := json.Unmarshal(response.Body.Bytes(), &webfiles); err != nil {
			t.Fatalf("search JSON: %v", err)
		}
		if len(webfiles) != 1 || webfiles[0].Webfile["ip"] != "192.0.2.10" {
			t.Fatalf("search result = %#v", webfiles)
		}
	})

	t.Run("xml retrieve", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/webfiles/?xml", nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("XML retrieve status = %d", response.Code)
		}
		if !strings.Contains(response.Header().Get("Content-Type"), "application/xml") ||
			!strings.Contains(response.Body.String(), "<webfilestream>") {
			t.Fatalf("unexpected XML response: %s", response.Body.String())
		}
	})
}
