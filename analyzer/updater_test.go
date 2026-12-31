package analyzer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServerIsNewerVersion(t *testing.T) {
	tests := []struct {
		candidate string
		current   string
		want      bool
	}{
		{candidate: "v0.0.2", current: "0.0.1", want: true},
		{candidate: "v0.1.0", current: "0.0.9", want: true},
		{candidate: "v1.0.0", current: "0.9.9", want: true},
		{candidate: "v0.0.1", current: "0.0.1", want: false},
		{candidate: "v0.0.0", current: "0.0.1", want: false},
	}

	for _, test := range tests {
		if got := serverIsNewerVersion(test.candidate, test.current); got != test.want {
			t.Errorf("serverIsNewerVersion(%q, %q) = %v, want %v", test.candidate, test.current, got, test.want)
		}
	}
}

func TestAutoUpdatesDisabledByDefault(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(filepath.Dir(executable), "auto_update.json")
	_ = os.Remove(configPath)
	t.Cleanup(func() { _ = os.Remove(configPath) })
	if autoUpdatesEnabled() {
		t.Fatal("auto updates should be disabled without auto_update.json")
	}
	if err := os.WriteFile(configPath, []byte(`{"enabled":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	if !autoUpdatesEnabled() {
		t.Fatal("auto updates should be enabled when configured")
	}
}
