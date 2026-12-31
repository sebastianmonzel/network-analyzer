package fritzbox

import (
	"testing"

	"network-scanner/analyzer/plugins"
)

func TestFritzBoxRegistration(t *testing.T) {
	Register()
	state, exists := plugins.GetState(ID)
	if !exists {
		t.Fatal("FRITZ!Box plugin is not registered")
	}
	if state.ID != ID {
		t.Fatalf("plugin ID = %q, want %q", state.ID, ID)
	}
}
