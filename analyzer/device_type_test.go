package analyzer

import "testing"

func TestInferDeviceType(t *testing.T) {
	tests := []struct {
		name         string
		hostname     string
		manufacturer string
		want         string
	}{
		{name: "FRITZ!Box hostname", hostname: "FRITZ!Box 7590", want: "fritzbox"},
		{name: "AVM manufacturer", hostname: "home-router", manufacturer: "AVM GmbH", want: "fritzbox"},
		{name: "router", hostname: "living-room-router", want: "router"},
		{name: "repeater", hostname: "fritz-repeater-og", want: "repeater"},
		{name: "vacuum German", hostname: "Roboter-Saugroboter", want: "sauger"},
		{name: "vacuum manufacturer", hostname: "cleanbot", manufacturer: "Roborock", want: "sauger"},
		{name: "smart hub", hostname: "Philips-Hue-Bridge", want: "smarthome_hub"},
		{name: "smart hub manufacturer", hostname: "hub", manufacturer: "SmartThings", want: "smarthome_hub"},
		{name: "ordinary client", hostname: "living-room-tv", manufacturer: "LG Electronics", want: "client"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := inferDeviceType(test.hostname, test.manufacturer); got != test.want {
				t.Fatalf("inferDeviceType(%q, %q) = %q, want %q", test.hostname, test.manufacturer, got, test.want)
			}
		})
	}
}
