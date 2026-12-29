package services

import (
	"context"
	"drydock/internal/builds"
	"drydock/internal/docker"
	"drydock/internal/dockwatch"
	"drydock/internal/domain"
	"drydock/internal/extensions"
	"drydock/internal/groups"
	rtpkg "drydock/internal/runtime"
	"drydock/internal/terminal"
	"drydock/internal/updater"
	"drydock/internal/worktrees"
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
	extensions *extensions.Store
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
		extensions: extensions.NewDefaultStore(),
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

func (s *DrydockService) extensionStore() *extensions.Store {
	if s.extensions == nil {
		s.extensions = extensions.NewDefaultStore()
	}
	return s.extensions
}

// ListExtensions returns the official extensions catalog and each extension's enabled state.
func (s *DrydockService) ListExtensions() ([]domain.ExtensionInfo, error) {
	return s.extensionStore().List()
}

// SetExtensionEnabled enables or disables an official extension and returns the updated catalog.
func (s *DrydockService) SetExtensionEnabled(id string, enabled bool) ([]domain.ExtensionInfo, error) {
	return s.extensionStore().SetEnabled(id, enabled)
}

// GetDockwatchSnapshot returns local processes, emulators, and Git worktrees for enabled extensions.
func (s *DrydockService) GetDockwatchSnapshot() (domain.DockwatchSnapshot, error) {
	snap := domain.DockwatchSnapshot{
		Processes: []domain.LocalProcess{},
		Emulators: []domain.EmulatorInfo{},
		Worktrees: []domain.WorktreeInfo{},
	}
	scopes, err := s.universeScopes()
	if err != nil {
		return snap, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store := s.extensionStore()
	if store.IsEnabled(extensions.ExtDockwatch) {
		procs, err := dockwatch.ListLocalProcesses(ctx, scopes)
		if err != nil {
			return snap, err
		}
		emus, err := dockwatch.ListEmulators(ctx)
		if err != nil {
			return snap, err
		}
		snap.Processes = procs
		snap.Emulators = emus
	}
	if store.IsEnabled(extensions.ExtWorktrees) {
		wtScopes := make([]domain.UniverseScope, 0, len(scopes)+len(snap.Processes))
		wtScopes = append(wtScopes, scopes...)
		home, _ := os.UserHomeDir()
		seenDir := make(map[string]struct{})
		for _, p := range snap.Processes {
			dir := p.WorkingDir
			if dir == "" || dir == "/" || dir == home {
				continue
			}
			if _, ok := seenDir[dir]; ok {
				continue
			}
			seenDir[dir] = struct{}{}
			wtScopes = append(wtScopes, domain.UniverseScope{
				Name:     p.Universe,
				RootDirs: []string{dir},
			})
		}
		wts, err := worktrees.ListWorktrees(ctx, wtScopes)
		if err != nil {
			return snap, err
		}
		snap.Worktrees = wts
	}
	return snap, nil
}

// KillLocalProcess safely terminates a user-owned local listening process.
func (s *DrydockService) KillLocalProcess(pid int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return dockwatch.KillLocalProcess(ctx, pid)
}

// StopEmulator stops a running Android emulator or iOS simulator.
func (s *DrydockService) StopEmulator(platform, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return dockwatch.StopEmulator(ctx, platform, id)
}

// RemoveWorktree removes a non-main Git worktree inside repoRoot.
func (s *DrydockService) RemoveWorktree(repoRoot, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return worktrees.RemoveWorktree(ctx, repoRoot, path)
}

func (s *DrydockService) universeScopes() ([]domain.UniverseScope, error) {
	if s.groups == nil {
		return nil, nil
	}
	grps, err := s.groups.List()
	if err != nil {
		return nil, err
	}
	scopes := make([]domain.UniverseScope, 0, len(grps))
	for _, g := range grps {
		scopes = append(scopes, domain.UniverseScope{
			Name:          g.Name,
			RootDirs:      g.RootDirs,
			MatchPatterns: g.MatchPatterns,
		})
	}
	return scopes, nil
}
