package analyzer

import "strings"

func inferDeviceType(hostname, manufacturer string) string {
	text := strings.ToLower(strings.TrimSpace(hostname + " " + manufacturer))

	if containsAny(text, "fritz!box", "fritzbox", "fritz box", "avm fritz", "avm gmbh", " avm ") {
		return "fritzbox"
	}
	if containsAny(text, "repeater", "range extender", "wifi extender", "wlan-extender", "wlan extender", "mesh node") {
		return "repeater"
	}
	if containsAny(text, "roborock", "saugroboter", "staubsauger", "robot vacuum", "robotvac", "ecovacs", "dreame", "irobot", "roomba", "eufy robovac", "vacuum") {
		return "sauger"
	}
	if containsAny(text, "smart home hub", "smarthome hub", "homehub", "home hub", "smart hub", "homey", "bridge", "deconz", "deconz", "homematic", "smartthings", "hue bridge", "philips hue", "matter hub", "thread border router") {
		return "smarthome_hub"
	}
	if containsAny(text, "router", "gateway", "openwrt", "ubiquiti", "unifi", "eero", "google wifi", "google nest wifi", "asus router", "edge router") {
		return "router"
	}

	return "client"
}

func containsAny(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}
