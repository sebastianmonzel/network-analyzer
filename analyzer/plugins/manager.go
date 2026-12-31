package plugins

import (
	"encoding/json"
	"os"
	"sync"
)

const ConfigFileName = "plugins.json"

const (
	TypeMesh     = "mesh"
	TypeWebfiles = "webfiles"
)

type State struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Enabled     bool   `json:"enabled"`
}

type config struct {
	Plugins map[string]bool `json:"plugins"`
}

type Manager struct {
	sync.RWMutex
	states map[string]*State
}

var defaultManager = &Manager{
	states: map[string]*State{},
}

func Register(state State) {
	defaultManager.Lock()
	defer defaultManager.Unlock()
	defaultManager.states[state.ID] = &state
}

func LoadConfig() {
	data, err := os.ReadFile(ConfigFileName)
	if err != nil {
		return
	}
	var loaded config
	if err := json.Unmarshal(data, &loaded); err != nil {
		return
	}

	defaultManager.Lock()
	defer defaultManager.Unlock()
	for id, enabled := range loaded.Plugins {
		if state, exists := defaultManager.states[id]; exists {
			state.Enabled = enabled
		}
	}
}

func SaveConfig() error {
	defaultManager.RLock()
	loaded := config{Plugins: make(map[string]bool, len(defaultManager.states))}
	for id, state := range defaultManager.states {
		loaded.Plugins[id] = state.Enabled
	}
	defaultManager.RUnlock()

	data, err := json.MarshalIndent(loaded, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigFileName, data, 0644)
}

func GetStates() []State {
	defaultManager.RLock()
	defer defaultManager.RUnlock()

	result := make([]State, 0, len(defaultManager.states))
	for _, state := range defaultManager.states {
		result = append(result, *state)
	}
	return result
}

func GetState(id string) (State, bool) {
	defaultManager.RLock()
	defer defaultManager.RUnlock()
	state, exists := defaultManager.states[id]
	if !exists {
		return State{}, false
	}
	return *state, true
}

func SetEnabled(id string, enabled bool) bool {
	defaultManager.Lock()
	state, exists := defaultManager.states[id]
	if exists {
		state.Enabled = enabled
	}
	defaultManager.Unlock()
	return exists
}

func IsEnabled(id string) bool {
	state, exists := GetState(id)
	return exists && state.Enabled
}
