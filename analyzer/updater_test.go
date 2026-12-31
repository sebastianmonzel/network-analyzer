package analyzer

import "testing"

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
