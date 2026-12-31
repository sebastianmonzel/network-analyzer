package plugins

import "testing"

func TestPluginEnableDisable(t *testing.T) {
	const id = "test-plugin"
	Register(State{ID: id, Name: "Test", Description: "Test plugin", Enabled: true})
	defer SetEnabled(id, false)

	if !SetEnabled(id, false) {
		t.Fatal("plugin could not be disabled")
	}
	if IsEnabled(id) {
		t.Fatal("plugin is enabled after disabling")
	}

	if !SetEnabled(id, true) {
		t.Fatal("plugin could not be enabled")
	}
	if !IsEnabled(id) {
		t.Fatal("plugin is disabled after enabling")
	}
}
