package analyzer

import (
	"network-scanner/analyzer/plugins"
	"network-scanner/analyzer/plugins/fritzbox"
	"network-scanner/analyzer/plugins/unifi"
	webfilesplugin "network-scanner/analyzer/plugins/webfiles"
)

type PluginState = plugins.State

func init() {
	fritzbox.Register()
	unifi.Register()
	webfilesplugin.Register(registerWebfilesModule)
}

func LoadPluginConfig() {
	plugins.LoadConfig()
}

func SavePluginConfig() error {
	return plugins.SaveConfig()
}

func GetPluginStates() []PluginState {
	return plugins.GetStates()
}

func GetPluginState(id string) (PluginState, bool) {
	return plugins.GetState(id)
}

func SetPluginEnabled(id string, enabled bool) bool {
	return plugins.SetEnabled(id, enabled)
}

func FritzBoxPluginEnabled() bool {
	return fritzbox.IsEnabled()
}

func HasEnabledMeshProvider() bool {
	return len(plugins.GetEnabledMeshProviders()) > 0
}

func WebfilesPluginEnabled() bool {
	return plugins.IsEnabled(webfilesplugin.ID)
}
