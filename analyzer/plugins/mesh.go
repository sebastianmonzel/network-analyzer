package plugins

import "sort"

type MeshNode struct {
	Name         string
	IP           string
	MAC          string
	Manufacturer string
	DeviceType   string
	Active       bool
	Children     []*MeshNode
}

type MeshProvider interface {
	ID() string
	IsEnabled() bool
	GetTopology(rootIP string, showOnlyActive bool) (*MeshNode, error)
}

var meshProviders = map[string]MeshProvider{}

func RegisterMeshProvider(provider MeshProvider) {
	meshProviders[provider.ID()] = provider
}

func GetMeshProvider(id string) (MeshProvider, bool) {
	provider, exists := meshProviders[id]
	return provider, exists
}

func GetEnabledMeshProviders() []MeshProvider {
	result := make([]MeshProvider, 0, len(meshProviders))
	for _, provider := range meshProviders {
		if provider.IsEnabled() {
			result = append(result, provider)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID() < result[j].ID()
	})
	return result
}
