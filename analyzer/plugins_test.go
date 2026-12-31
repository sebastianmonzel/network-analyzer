package analyzer

import "testing"

func TestFritzBoxPluginToggle(t *testing.T) {
	oldPlugin, exists := GetPluginState("fritzbox")
	if !exists {
		t.Fatal("fritzbox plugin is not registered")
	}
	defer SetPluginEnabled("fritzbox", oldPlugin.Enabled)

	if !SetPluginEnabled("fritzbox", false) {
		t.Fatal("fritzbox plugin could not be disabled")
	}
	if FritzBoxPluginEnabled() {
		t.Fatal("fritzbox plugin is enabled after disabling")
	}

	if !SetPluginEnabled("fritzbox", true) {
		t.Fatal("fritzbox plugin could not be enabled")
	}
	if !FritzBoxPluginEnabled() {
		t.Fatal("fritzbox plugin is disabled after enabling")
	}
}

func TestUpdateMeshTopologyClearsMeshWhenPluginDisabled(t *testing.T) {
	oldPlugin, _ := GetPluginState("fritzbox")
	defer SetPluginEnabled("fritzbox", oldPlugin.Enabled)

	stats.Lock()
	stats.MeshTree = &NetworkNode{Name: "FRITZ!Box", IP: "192.0.2.1", DeviceType: "router", Active: true}
	stats.LastMeshUpdate = "12:00:00"
	stats.Unlock()

	SetPluginEnabled("fritzbox", false)
	UpdateMeshTopology("192.0.2.1")

	stats.RLock()
	defer stats.RUnlock()
	if stats.MeshTree != nil {
		t.Fatal("mesh tree was not cleared while fritzbox plugin is disabled")
	}
	if stats.LastMeshUpdate != "" {
		t.Fatal("mesh update timestamp was not cleared")
	}
}

func TestWebfilesPluginRegistration(t *testing.T) {
	state, exists := GetPluginState("webfiles")
	if !exists {
		t.Fatal("webfiles plugin is not registered")
	}
	if state.ID != "webfiles" {
		t.Fatalf("plugin ID = %q, want webfiles", state.ID)
	}
}
