package unifi

import (
	"testing"

	"network-scanner/analyzer/plugins"
)

func TestUnifiRegistration(t *testing.T) {
	Register()
	state, exists := plugins.GetState(ID)
	if !exists {
		t.Fatal("UniFi plugin is not registered")
	}
	if state.ID != ID {
		t.Fatalf("plugin ID = %q, want %q", state.ID, ID)
	}
}

func TestBuildTopology(t *testing.T) {
	devices := []device{
		{MAC: "aa:aa", IP: "192.168.1.1", Name: "UniFi Gateway", Type: "udm", State: 1},
		{MAC: "bb:bb", IP: "192.168.1.2", Name: "UniFi Switch", Type: "usw", UplinkMAC: "aa:aa", State: 1},
		{MAC: "cc:cc", IP: "192.168.1.3", Name: "Living Room AP", Type: "uap", UplinkMAC: "bb:bb", State: 1},
	}
	root, err := buildTopology(devices, "192.168.1.1", true)
	if err != nil {
		t.Fatal(err)
	}
	if root == nil || root.Name != "UniFi Gateway" {
		t.Fatalf("root = %#v", root)
	}
	if len(root.Children) != 1 || root.Children[0].Name != "UniFi Switch" {
		t.Fatalf("root children = %#v", root.Children)
	}
	if len(root.Children[0].Children) != 1 || root.Children[0].Children[0].Name != "Living Room AP" {
		t.Fatalf("switch children = %#v", root.Children[0].Children)
	}
}

func TestUnifiDeviceType(t *testing.T) {
	tests := []struct {
		deviceType string
		model      string
		want       string
	}{
		{deviceType: "udm", want: "router"},
		{deviceType: "usw", want: "switch"},
		{deviceType: "uap", want: "repeater"},
		{model: "U7-Mesh", want: "repeater"},
		{model: "Camera", want: "client"},
	}
	for _, test := range tests {
		if got := unifiDeviceType(test.deviceType, test.model); got != test.want {
			t.Errorf("unifiDeviceType(%q, %q) = %q, want %q", test.deviceType, test.model, got, test.want)
		}
	}
}
