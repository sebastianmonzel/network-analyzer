package analyzer

import (
	"fmt"
	"testing"
)

func recommendationWithID(recommendations []NetworkRecommendation, idPrefix string) *NetworkRecommendation {
	for i := range recommendations {
		if recommendations[i].ID == idPrefix {
			return &recommendations[i]
		}
	}
	return nil
}

func TestGenerateNetworkRecommendationsForWeakAgent(t *testing.T) {
	statsSnapshot := &NetworkStats{
		Agents: map[string]AgentState{
			"192.0.2.20": {Hostname: "Wohnzimmer", WifiRSSI: -82, Latency: 35, ProbeAttempts: 5, ProbeSuccesses: 5},
		},
	}

	recommendations := generateNetworkRecommendations(statsSnapshot)
	if recommendationWithID(recommendations, "weak-wifi-192.0.2.20") == nil {
		t.Fatal("expected weak Wi-Fi recommendation")
	}
}

func TestGenerateNetworkRecommendationsForMeshOverload(t *testing.T) {
	children := make([]*NetworkNode, 12)
	for i := range children {
		children[i] = &NetworkNode{Name: "Client", IP: fmt.Sprintf("192.0.2.%d", 30+i), DeviceType: "client", Active: true}
	}
	root := &NetworkNode{
		Name: "Router", IP: "192.0.2.1", DeviceType: "router", Active: true,
		Children: []*NetworkNode{{Name: "Repeater", IP: "192.0.2.2", DeviceType: "repeater", Active: true, Children: children}},
	}

	recommendations := generateNetworkRecommendations(&NetworkStats{MeshTree: root, Agents: map[string]AgentState{}})
	if recommendationWithID(recommendations, "node-overload-192.0.2.2") == nil {
		t.Fatal("expected repeater overload recommendation")
	}
}

func TestGenerateNetworkRecommendationsHealthy(t *testing.T) {
	root := &NetworkNode{Name: "Router", IP: "192.0.2.1", DeviceType: "router", Active: true}
	recommendations := generateNetworkRecommendations(&NetworkStats{MeshTree: root, Agents: map[string]AgentState{}})
	if recommendationWithID(recommendations, "network-healthy") == nil {
		t.Fatal("expected healthy network recommendation")
	}
}
