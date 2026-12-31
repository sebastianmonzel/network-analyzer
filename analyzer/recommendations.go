package analyzer

import "fmt"

func refreshNetworkRecommendations() {
	stats.Recommendations = generateNetworkRecommendations(stats)
}

func generateNetworkRecommendations(s *NetworkStats) []NetworkRecommendation {
	recommendations := []NetworkRecommendation{}

	add := func(id, severity, title, description, action string) {
		recommendations = append(recommendations, NetworkRecommendation{
			ID: id, Severity: severity, Title: title, Description: description, Action: action,
		})
	}

	if s.MeshTree == nil {
		add("mesh-unavailable", "info", "Mesh-Daten aktualisieren",
			"Die aktuelle Netzwerkstruktur ist noch nicht verfügbar.",
			"FRITZ!Box-Netzwerk prüfen und die Mesh-Erkennung erneut starten.")
	} else {
		analyzeMeshRecommendations(s.MeshTree, add)
	}

	if s.WanProbeAttempts > 0 {
		loss := 0
		if s.WanProbeAttempts > s.WanProbeSuccesses {
			loss = (s.WanProbeAttempts - s.WanProbeSuccesses) * 100 / s.WanProbeAttempts
		}
		if loss >= 20 {
			add("wan-packet-loss", "critical", "Hoher Paketverlust im Internetzugang",
				fmt.Sprintf("Von %d WAN-Prüfungen waren %d erfolgreich (%d %% Paketverlust).", s.WanProbeAttempts, s.WanProbeSuccesses, loss),
				"Modem und Router neu starten, Kabel prüfen und einen direkten Anschluss am Modem testen.")
		} else if s.CurrentWanLatency >= 100 {
			add("wan-latency", "warning", "Hohe Internet-Latenz",
				fmt.Sprintf("Die aktuelle durchschnittliche WAN-Latenz beträgt %.1f ms.", s.CurrentWanLatency),
				"Bandbreite-Last und Warteschlangen im Router prüfen; bei dauerhafter Abweichung Anbieter kontaktieren.")
		}
		if s.CurrentWanJitter >= 30 {
			add("wan-jitter", "warning", "Stark schwankende Internet-Latenz",
				fmt.Sprintf("Der gemessene WAN-Jitter beträgt %.1f ms.", s.CurrentWanJitter),
				"Videostreaming oder Downloads pausieren und QoS-/Traffic-Shaping-Einstellungen am Router prüfen.")
		}
	}

	unknownCount := 0
	for _, device := range s.Devices {
		if device.ConnectedVia == "Unbekannt" || device.ConnectedVia == "" {
			unknownCount++
		}
	}
	if unknownCount >= 5 {
		add("unknown-connections", "warning", "Viele Geräte mit unbekanntem Übertragungsweg",
			fmt.Sprintf("Für %d Geräte konnte keine Mesh-Verbindung ermittelt werden.", unknownCount),
			"Mesh-Daten aktualisieren und sicherstellen, dass alle Infrastrukturgeräte in der FRITZ!Box-Liste erscheinen.")
	}

	for ip, agent := range s.Agents {
		name := agent.Hostname
		if name == "" {
			name = ip
		}
		if agent.WifiRSSI <= -75 && agent.WifiRSSI < 0 {
			severity := "warning"
			if agent.WifiRSSI <= -85 {
				severity = "critical"
			}
			add("weak-wifi-"+ip, severity, "Schwaches WLAN-Signal bei "+name,
				fmt.Sprintf("Das WLAN-Signal beträgt %d dBm.", agent.WifiRSSI),
				"Den Repeater näher zum Router oder zum betrachteten Raum stellen und Hindernisse oder Funkstörungen reduzieren.")
		}
		loss := getAgentPacketLoss(agent)
		if loss >= 20 {
			add("agent-loss-"+ip, "critical", "Hoher Paketverlust bei "+name,
				fmt.Sprintf("Der letzte Messzyklus wies %d %% Paketverlust auf.", loss),
				"Übertragungsweg und Repeater-Leistung prüfen oder eine kabelgebundene Powerline/LAN-Verbindung verwenden.")
		} else if agent.Latency >= 100 && agent.ProbeSuccesses > 0 {
			add("agent-latency-"+ip, "warning", "Hohe Latenz bei "+name,
				fmt.Sprintf("Die gemessene durchschnittliche Latenz beträgt %.1f ms.", agent.Latency),
				"Knoten näher am Router/Repeater positionieren und unnötige Funkstörungen oder Netzwerklast reduzieren.")
		}
	}

	if len(recommendations) == 0 {
		add("network-healthy", "success", "Netzwerkstruktur in gutem Zustand",
			"Aktuell wurden keine auffälligen Struktur-, Signal- oder Qualitätsprobleme erkannt.",
			"Messungen weiterhin beobachten und Änderungen erst bei wiederkehrenden Auffälligkeiten vornehmen.")
	}
	return recommendations
}

func analyzeMeshRecommendations(root *NetworkNode, add func(string, string, string, string, string)) {
	var walk func(*NetworkNode, int)
	walk = func(node *NetworkNode, depth int) {
		if node == nil {
			return
		}
		if node.DeviceType == "router" {
			directInfrastructure := 0
			directClients := 0
			for _, child := range node.Children {
				if child.DeviceType == "repeater" || child.DeviceType == "powerline" {
					directInfrastructure++
				} else if child.DeviceType == "client" {
					directClients++
				}
			}
			if directInfrastructure >= 6 {
				add("many-root-infrastructure", "warning", "Viele Erweiterungsknoten direkt am Router",
					fmt.Sprintf("Der Router verbindet %d Repeater oder Powerline-Knoten direkt.", directInfrastructure),
					"Mehrere Repeater in einer Ebene auswählen oder einige untereinander in möglichst wenigen Hierarchieebenen platzieren.")
			}
			if directClients >= 15 {
				add("router-client-load", "warning", "Viele Geräte direkt am Router",
					fmt.Sprintf("%d Geräte sind laut Mesh-Baum direkt mit dem Router verbunden.", directClients),
					"Mobilgeräte und dauerhafte Verbraucher gezielt auf Repeater oder LAN verteilen.")
			}
		}
		if node.DeviceType == "repeater" || node.DeviceType == "powerline" {
			clientCount := 0
			for _, child := range node.Children {
				if child.DeviceType == "client" {
					clientCount++
				}
			}
			if clientCount >= 12 {
				add("node-overload-"+node.IP, "warning", "Hohe Geräteanzahl am Knoten "+node.Name,
					fmt.Sprintf("An %s sind %d Client-Geräte angehängt.", node.Name, clientCount),
					"Weitere Infrastrukturpunkte hinzufügen oder Geräte auf einen anderen Repeater beziehungsweise LAN verteilen.")
			}
		}
		if depth >= 3 {
			add("mesh-depth-"+node.IP, "warning", "Tiefe Mesh-Kette bei "+node.Name,
				fmt.Sprintf("Der Knoten liegt auf einer Tiefe von %d unter dem Router.", depth),
				"Repeater direkt mit dem Router oder einem besseren Backbone-Punkt verbinden, statt mehrere Repeater hintereinander zu koppeln.")
		}
		for _, child := range node.Children {
			walk(child, depth+1)
		}
	}
	walk(root, 0)
}

func getAgentPacketLoss(agent AgentState) int {
	if agent.ProbeAttempts <= 0 {
		return 0
	}
	failed := agent.ProbeAttempts - agent.ProbeSuccesses
	if failed <= 0 {
		return 0
	}
	return failed * 100 / agent.ProbeAttempts
}
