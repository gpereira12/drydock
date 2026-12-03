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
	"fmt"
	"os"
	"sync"
	"time"
)

// DrydockService is the typed Wails v3 RPC service exposed to the Vue frontend.
type DrydockService struct {
	engine      domain.ContainerEngine
	dockerEng   *docker.Engine
	runtime     domain.RuntimeManager
	groups      *groups.Store
	builds      *builds.Runner
	termBridge  *terminal.Bridge
	pickDir     func() (string, error)
	openURL     func(string) error
	saveFile    func(defaultName string) (string, error)
	openFile    func() (string, error)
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

func (s *DrydockService) ExportConfig(theme, locale string) (string, error) {
	if s.saveFile == nil {
		return "", errors.New("save dialog unavailable")
	}
	target, err := s.saveFile("drydock-config.json")
	if err != nil || target == "" {
		return "", err
	}
	grps, err := s.groups.List()
	if err != nil {
		return "", err
	}
	bundle := domain.ConfigBundle{
		Version: updater.Version,
		Theme:   theme,
		Locale:  locale,
		Groups:  grps,
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", err
	}
	return target, nil
}

func (s *DrydockService) ImportConfig() (domain.ConfigBundle, error) {
	if s.openFile == nil {
		return domain.ConfigBundle{}, errors.New("open dialog unavailable")
	}
	source, err := s.openFile()
	if err != nil || source == "" {
		return domain.ConfigBundle{}, err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return domain.ConfigBundle{}, err
	}
	var bundle domain.ConfigBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return domain.ConfigBundle{}, fmt.Errorf("invalid drydock config JSON: %w", err)
	}
	for _, g := range bundle.Groups {
		if _, err := s.groups.Save(g); err != nil {
			return domain.ConfigBundle{}, err
		}
	}
	return bundle, nil
}

func (s *DrydockService) CheckForUpdates() domain.UpdateInfo {
	return updater.Check(context.Background(), updater.DefaultAPIURL, updater.Version)
}

func (s *DrydockService) OpenURL(target string) error {
	if s.openURL == nil {
		return errors.New("browser opener unavailable")
	}
	return s.openURL(target)
}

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

func (s *DrydockService) ListContainers() ([]domain.ContainerSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ListContainers(ctx)
}

func (s *DrydockService) CreateContainer(req domain.CreateContainerRequest) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return s.engine.CreateContainer(ctx, req)
}

func (s *DrydockService) StartContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.StartContainer(ctx, id)
}

func (s *DrydockService) StopContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.StopContainer(ctx, id)
}

func (s *DrydockService) RestartContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RestartContainer(ctx, id)
}

func (s *DrydockService) RemoveContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RemoveContainer(ctx, id)
}

func (s *DrydockService) BatchContainerAction(ids []string, action string) error {
	if len(ids) == 0 {
		return nil
	}
	if action != "start" && action != "stop" && action != "restart" {
		return fmt.Errorf("unsupported batch action: %s", action)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)

	for _, id := range ids {
		wg.Add(1)
		go func(cid string) {
			defer wg.Done()
			var err error
			switch action {
			case "start":
				err = s.engine.StartContainer(ctx, cid)
			case "stop":
				err = s.engine.StopContainer(ctx, cid)
			case "restart":
				err = s.engine.RestartContainer(ctx, cid)
			}
			if err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("%s: %w", cid, err))
				mu.Unlock()
			}
		}(id)
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *DrydockService) ListCustomGroups() ([]domain.ContainerGroup, error) {
	return s.groups.List()
}

func (s *DrydockService) SaveCustomGroup(group domain.ContainerGroup) ([]domain.ContainerGroup, error) {
	return s.groups.Save(group)
}

func (s *DrydockService) DeleteCustomGroup(id string) ([]domain.ContainerGroup, error) {
	return s.groups.Delete(id)
}

func (s *DrydockService) PickDirectory() (string, error) {
	if s.pickDir == nil {
		return "", errors.New("directory picker unavailable")
	}
	return s.pickDir()
}

func (s *DrydockService) StartBuild(req domain.BuildRequest) (domain.BuildRecord, error) {
	return s.builds.Start(req)
}

func (s *DrydockService) CancelBuild(id string) error {
	return s.builds.Cancel(id)
}

func (s *DrydockService) ListBuilds() []domain.BuildRecord {
	return s.builds.List()
}

func (s *DrydockService) GetContainerLogs(id string, tail int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ContainerLogs(ctx, id, tail)
}

func (s *DrydockService) InspectContainer(id string) (domain.ContainerInspect, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.InspectContainer(ctx, id)
}

func (s *DrydockService) GetTerminalSession(containerID string) (domain.TerminalSession, error) {
	if s.termBridge == nil {
		return domain.TerminalSession{}, errors.New("terminal bridge unavailable")
	}
	return s.termBridge.SessionFor(containerID), nil
}

func (s *DrydockService) ListContexts() []domain.DockerContextInfo {
	active := ""
	if s.dockerEng != nil {
		active = s.dockerEng.Endpoint()
	}
	return docker.ListContexts(active)
}

func (s *DrydockService) SwitchContext(host string) error {
	if s.dockerEng == nil {
		return errors.New("docker engine unavailable")
	}
	s.dockerEng.SwitchEndpoint(host)
	return nil
}

func (s *DrydockService) GetDiskUsage() (domain.DiskUsage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.DiskUsage(ctx)
}

func (s *DrydockService) GetContainersStats() (map[string]domain.ContainerStats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	list, err := s.engine.ListContainers(ctx)
	if err != nil {
		return nil, err
	}

	result := make(map[string]domain.ContainerStats)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)

	for _, c := range list {
		if c.State != "running" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(cid string) {
			defer wg.Done()
			defer func() { <-sem }()
			if st, err := s.engine.ContainerStats(ctx, cid); err == nil {
				mu.Lock()
				result[cid] = st
				mu.Unlock()
			}
		}(c.ID)
	}
	wg.Wait()
	return result, nil
}

func (s *DrydockService) ListImages() ([]domain.ImageSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ListImages(ctx)
}

func (s *DrydockService) RemoveImage(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RemoveImage(ctx, id)
}

func (s *DrydockService) ListVolumes() ([]domain.VolumeSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ListVolumes(ctx)
}

func (s *DrydockService) RemoveVolume(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RemoveVolume(ctx, name)
}

func (s *DrydockService) PruneUnused() (domain.PruneResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.engine.PruneUnused(ctx)
}

func (s *DrydockService) PruneSelective(opts domain.PruneOptions) (domain.PruneResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return s.engine.PruneSelective(ctx, opts)
}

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

func (s *DrydockService) StartColima() error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return s.runtime.Start(ctx)
}

func (s *DrydockService) StopColima() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.runtime.Stop(ctx)
}

func (s *DrydockService) SaveRemoteHost(name, host, remoteSocket string) ([]domain.DockerContextInfo, error) {
	if _, err := docker.SaveRemoteHost(name, host, remoteSocket); err != nil {
		return nil, err
	}
	return s.ListContexts(), nil
}

func (s *DrydockService) DeleteRemoteHost(host string) ([]domain.DockerContextInfo, error) {
	if _, err := docker.DeleteRemoteHost(host); err != nil {
		return nil, err
	}
	return s.ListContexts(), nil
}

func (s *DrydockService) CheckOnboarding() domain.OnboardingStatus {
	return rtpkg.CheckOnboarding()
}

func (s *DrydockService) RunOneClickSetup() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return rtpkg.RunOneClickSetup(ctx)
}
