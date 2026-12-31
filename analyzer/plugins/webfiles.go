package plugins

import "net/http"

type WebfilesProvider interface {
	ID() string
	IsEnabled() bool
	RegisterRoutes(mux *http.ServeMux)
}

var webfilesProviders = map[string]WebfilesProvider{}

func RegisterWebfilesProvider(provider WebfilesProvider) {
	webfilesProviders[provider.ID()] = provider
}

func GetWebfilesProvider(id string) (WebfilesProvider, bool) {
	provider, exists := webfilesProviders[id]
	return provider, exists
}

func GetWebfilesProviders() []WebfilesProvider {
	result := make([]WebfilesProvider, 0, len(webfilesProviders))
	for _, provider := range webfilesProviders {
		result = append(result, provider)
	}
	return result
}

func RegisterAllWebfilesRoutes(mux *http.ServeMux) {
	for _, provider := range GetWebfilesProviders() {
		provider.RegisterRoutes(mux)
	}
}
