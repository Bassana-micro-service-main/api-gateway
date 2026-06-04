package config

import (
	"os"
	"sync"
	"time"
)

type Manager struct {
	mu         sync.RWMutex
	app        *App
	version    int64
	configPath string
	routesPath string
	configMod  time.Time
	routesMod  time.Time
}

func NewManager() (*Manager, error) {
	cfgPath, routesPath, err := ResolvePaths()
	if err != nil {
		return nil, err
	}
	app, err := LoadAppFromPaths(cfgPath, routesPath)
	if err != nil {
		return nil, err
	}

	m := &Manager{
		app:        app,
		version:    1,
		configPath: cfgPath,
		routesPath: routesPath,
	}
	m.configMod = fileModTime(cfgPath)
	m.routesMod = fileModTime(routesPath)
	return m, nil
}

func (m *Manager) Snapshot() (*App, int64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.app, m.version
}

func (m *Manager) ReloadIfChanged() (bool, error) {
	m.mu.RLock()
	cfgPath := m.configPath
	routesPath := m.routesPath
	prevCfg := m.configMod
	prevRoutes := m.routesMod
	m.mu.RUnlock()

	newCfg := fileModTime(cfgPath)
	newRoutes := fileModTime(routesPath)
	if newCfg.Equal(prevCfg) && newRoutes.Equal(prevRoutes) {
		return false, nil
	}

	app, err := LoadAppFromPaths(cfgPath, routesPath)
	if err != nil {
		return false, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.app = app
	m.version++
	m.configMod = newCfg
	m.routesMod = newRoutes
	return true, nil
}

func fileModTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
