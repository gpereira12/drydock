package services

import (
	"context"
	"drydock/internal/builds"
	"drydock/internal/docker"
	"drydock/internal/domain"
	"drydock/internal/groups"
	rtpkg "drydock/internal/runtime"
	"drydock/internal/terminal"
	"drydock/internal/updater"
	"encoding/json"
	"errors"
	"os"
	"time"
)

// DrydockService is the typed Wails v3 RPC service exposed to the Vue frontend.
type DrydockService struct {
	engine     domain.ContainerEngine
	dockerEng  *docker.Engine
	runtime    domain.RuntimeManager
	groups     *groups.Store
	builds     *builds.Runner
	termBridge *terminal.Bridge
	pickDir    func() (string, error)
	openURL    func(string) error
	saveFile   func(defaultName string) (string, error)
	openFile   func() (string, error)
}

// NewDrydockService wires the container engine, runtime manager, group store, build runner, and terminal bridge.
func NewDrydockService(
	engine *docker.Engine,
	rt domain.RuntimeManager,
	groupStore *groups.Store,
	buildRunner *builds.Runner,
	termBridge *terminal.Bridge,
) *DrydockService {
	return &DrydockService{
		engine:     engine,
		dockerEng:  engine,
		runtime:    rt,
		groups:     groupStore,
		builds:     buildRunner,
		termBridge: termBridge,
	}
}

// SetDirectoryPicker injects the OS-native directory chooser callback from Wails.
func (s *DrydockService) SetDirectoryPicker(fn func() (string, error)) {
	s.pickDir = fn
}

// SetURLOpener injects the OS-native browser opener callback from Wails.
func (s *DrydockService) SetURLOpener(fn func(string) error) {
	s.openURL = fn
}

// SetFileDialogs injects OS-native Save/Open file dialog callbacks from Wails.
func (s *DrydockService) SetFileDialogs(saveFn func(string) (string, error), openFn func() (string, error)) {
	s.saveFile = saveFn
	s.openFile = openFn
}

// CheckForUpdates queries GitHub Releases for a newer Drydock version.
func (s *DrydockService) CheckForUpdates() domain.UpdateInfo {
	return updater.Check(context.Background(), updater.DefaultAPIURL, updater.Version)
}

// OpenURL opens a URL using the injected Wails browser opener.
func (s *DrydockService) OpenURL(target string) error {
	if s.openURL == nil {
		return errors.New("browser opener unavailable")
	}
	return s.openURL(target)
}

// GetRuntimeStatus reports container runtime and Docker Engine availability.
func (s *DrydockService) GetRuntimeStatus() domain.RuntimeStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	status := s.runtime.Status(ctx)
	if version, err := s.engine.Ping(ctx); err == nil {
		status.Running = true
		status.DockerVersion = version
	}
	return status
}

// GetMCPConfigJSON returns a ready-to-paste read-only MCP configuration snippet.
func (s *DrydockService) GetMCPConfigJSON() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "drydock"
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"drydock": map[string]any{
				"command": exe,
				"args":    []string{"mcp", "--read-only"},
			},
		},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
}

// StartColima starts the Colima container runtime.
func (s *DrydockService) StartColima() error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return s.runtime.Start(ctx)
}

// StopColima stops the Colima container runtime.
func (s *DrydockService) StopColima() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.runtime.Stop(ctx)
}

// CheckOnboarding detects installed local container CLI tools for the onboarding wizard.
func (s *DrydockService) CheckOnboarding() domain.OnboardingStatus {
	return rtpkg.CheckOnboarding()
}

// RunOneClickSetup runs automated local runtime setup on supported platforms.
func (s *DrydockService) RunOneClickSetup() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return rtpkg.RunOneClickSetup(ctx)
}
