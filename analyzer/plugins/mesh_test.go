package plugins

import "testing"

type mockMeshProvider struct {
	enabled bool
}

func (mockMeshProvider) ID() string {
	return "mock"
}

func (provider mockMeshProvider) IsEnabled() bool {
	return provider.enabled
}

func (mockMeshProvider) GetTopology(string, bool) (*MeshNode, error) {
	return &MeshNode{Name: "Mock Root", IP: "192.0.2.1", DeviceType: "router", Active: true}, nil
}

func TestMeshProviderRegistry(t *testing.T) {
	RegisterMeshProvider(mockMeshProvider{enabled: true})
	provider, exists := GetMeshProvider("mock")
	if !exists {
		t.Fatal("mock mesh provider is not registered")
	}
	if !provider.IsEnabled() {
		t.Fatal("mock mesh provider is disabled")
	}
}
