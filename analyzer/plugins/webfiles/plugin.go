package webfiles

import (
	"net/http"

	"network-scanner/analyzer/plugins"
)

const ID = "webfiles"

type RouteRegistrar func(*http.ServeMux)

type provider struct {
	registrar RouteRegistrar
}

func Register(registrar RouteRegistrar) {
	plugins.Register(plugins.State{
		ID:          ID,
		Name:        "Webfiles Remote Datastore",
		Description: "Stellt Netzwerkdaten ueber das webfiles-framework-php Remote-Datastore-Protokoll bereit.",
		Type:        plugins.TypeWebfiles,
		Enabled:     true,
	})
	plugins.RegisterWebfilesProvider(provider{registrar: registrar})
}

func (provider) ID() string {
	return ID
}

func (provider provider) IsEnabled() bool {
	return plugins.IsEnabled(ID)
}

func (provider provider) RegisterRoutes(mux *http.ServeMux) {
	if provider.registrar != nil {
		provider.registrar(mux)
	}
}
