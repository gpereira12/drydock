package docker

import (
	"bufio"
	"bytes"
	"context"
	"drydock/internal/domain"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Engine implements domain.ContainerEngine over the Docker Engine REST API.
type Engine struct {
	mu       sync.RWMutex
	endpoint string
	baseURL  string
	client   *http.Client
	sshMgr   SSHTunnelManager
}

// NewEngine creates a Docker Engine client for the given endpoint (e.g., unix:///..., http://...).
func NewEngine(endpoint string) *Engine {
	e := &Engine{}
	e.SwitchEndpoint(endpoint)
	return e
}

// SwitchEndpoint reconfigures the active Docker Engine socket/URL safely at runtime.
func (e *Engine) SwitchEndpoint(endpoint string) {
	baseURL := "http://docker"
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", addr)
		},
	}

	switch {
	case strings.HasPrefix(endpoint, "unix://"):
		sockPath := strings.TrimPrefix(endpoint, "unix://")
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", sockPath)
		}
	case strings.HasPrefix(endpoint, "npipe://"):
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialNpipe(ctx, endpoint)
		}
	case strings.HasPrefix(endpoint, "http://"), strings.HasPrefix(endpoint, "https://"):
		baseURL = strings.TrimRight(endpoint, "/")
	case strings.HasPrefix(endpoint, "tcp://"):
		e.sshMgr.Close()
		baseURL = "http://" + strings.TrimPrefix(endpoint, "tcp://")
	case strings.HasPrefix(endpoint, "ssh://"):
		if localTCP, err := e.sshMgr.EnsureTunnel(endpoint); err == nil {
			baseURL = "http://" + strings.TrimPrefix(localTCP, "tcp://")
		} else {
			baseURL = "http://127.0.0.1:0"
		}
	default:
		e.sshMgr.Close()
	}

	e.mu.Lock()
	e.endpoint = endpoint
	e.baseURL = baseURL
	e.client = &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
	}
	e.mu.Unlock()
}

func (e *Engine) Endpoint() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.endpoint
}

// WatchEvents streams Docker daemon events (container/image/volume) and calls onChange.
// It reconnects automatically if the runtime restarts.
func (e *Engine) WatchEvents(ctx context.Context, onChange func(action string)) {
	for {
		if ctx.Err() != nil {
			return
		}
		e.streamEventsOnce(ctx, onChange)
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (e *Engine) streamEventsOnce(ctx context.Context, onChange func(action string)) {
	baseURL, baseClient := e.httpState()
	streamClient := &http.Client{Transport: baseClient.Transport}
	path := `/events?filters=` + url.QueryEscape(`{"type":["container","image","volume"]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		var ev struct {
			Action string `json:"Action"`
		}
		if json.Unmarshal(scanner.Bytes(), &ev) == nil && isLifecycleAction(ev.Action) {
			if onChange != nil {
				onChange(ev.Action)
			}
		}
	}
}

func isLifecycleAction(action string) bool {
	switch action {
	case "create", "start", "stop", "die", "kill", "destroy", "pause", "unpause", "restart", "pull", "delete", "prune":
		return true
	default:
		return false
	}
}

func (e *Engine) httpState() (string, *http.Client) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.baseURL, e.client
}

func (e *Engine) Ping(ctx context.Context) (string, error) {
	var resp struct {
		Version string `json:"Version"`
	}
	if err := e.doJSON(ctx, http.MethodGet, "/version", nil, &resp); err != nil {
		return "", err
	}
	return resp.Version, nil
}

func (e *Engine) ListContainers(ctx context.Context) ([]domain.ContainerSummary, error) {
	var raw []struct {
		ID      string            `json:"Id"`
		Names   []string          `json:"Names"`
		Image   string            `json:"Image"`
		State   string            `json:"State"`
		Status  string            `json:"Status"`
		Created int64             `json:"Created"`
		Labels  map[string]string `json:"Labels"`
		Ports   []struct {
			PublicPort  uint16 `json:"PublicPort"`
			PrivatePort uint16 `json:"PrivatePort"`
			Type        string `json:"Type"`
		} `json:"Ports"`
		NetworkSettings struct {
			Networks map[string]any `json:"Networks"`
		} `json:"NetworkSettings"`
	}

	if err := e.doJSON(ctx, http.MethodGet, "/containers/json?all=true", nil, &raw); err != nil {
		return nil, err
	}

	out := make([]domain.ContainerSummary, 0, len(raw))
	for _, c := range raw {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		shortID := c.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		ports := formatPorts(c.Ports)
		networks := make([]string, 0, len(c.NetworkSettings.Networks))
		for netName := range c.NetworkSettings.Networks {
			networks = append(networks, netName)
		}
		sort.Strings(networks)
		configFile := c.Labels["com.docker.compose.project.config_files"]
		if idx := strings.Index(configFile, ","); idx > 0 {
			configFile = strings.TrimSpace(configFile[:idx])
		}
		out = append(out, domain.ContainerSummary{
			ID:                c.ID,
			ShortID:           shortID,
			Name:              name,
			Image:             c.Image,
			State:             c.State,
			Status:            c.Status,
			Health:            parseHealth(c.Status),
			ComposeProject:    c.Labels["com.docker.compose.project"],
			ComposeService:    c.Labels["com.docker.compose.service"],
			ComposeWorkingDir: c.Labels["com.docker.compose.project.working_dir"],
			ComposeConfigFile: configFile,
			Ports:             ports,
			Networks:          networks,
			CreatedAt:         c.Created,
		})
	}
	return out, nil
}

func parseHealth(status string) string {
	low := strings.ToLower(status)
	switch {
	case strings.Contains(low, "(unhealthy)"):
		return "unhealthy"
	case strings.Contains(low, "(healthy)"):
		return "healthy"
	case strings.Contains(low, "(health: starting)"):
		return "starting"
	default:
		return ""
	}
}

func (e *Engine) PullImage(ctx context.Context, image string) error {
	image = strings.TrimSpace(image)
	if image == "" {
		return fmt.Errorf("image name is required")
	}
	path := fmt.Sprintf("/images/create?fromImage=%s", url.QueryEscape(image))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+path, nil)
	if err != nil {
		return err
	}
	pullClient := &http.Client{
		Transport: e.client.Transport,
		Timeout:   5 * time.Minute,
	}
	resp, err := pullClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("docker pull error (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (e *Engine) CreateContainer(ctx context.Context, req domain.CreateContainerRequest) (string, error) {
	req.Image = strings.TrimSpace(req.Image)
	req.Name = strings.TrimSpace(req.Name)
	if req.Image == "" {
		return "", fmt.Errorf("image is required")
	}

	payload, err := buildCreatePayload(req)
	if err != nil {
		return "", err
	}

	path := "/containers/create"
	if req.Name != "" {
		path += "?name=" + url.QueryEscape(req.Name)
	}

	id, status, err := e.postCreate(ctx, path, payload)
	if err != nil && status == http.StatusNotFound {
		// Smart Pull: image missing locally -> pull once and retry create
		if pullErr := e.PullImage(ctx, req.Image); pullErr != nil {
			return "", fmt.Errorf("image %q not found locally and pull failed: %w", req.Image, pullErr)
		}
		id, _, err = e.postCreate(ctx, path, payload)
	}
	if err != nil {
		return "", err
	}

	if req.AutoStart {
		if err := e.StartContainer(ctx, id); err != nil {
			return id, fmt.Errorf("container created (%s) but failed to start: %w", id, err)
		}
	}
	return id, nil
}

func (e *Engine) postCreate(ctx context.Context, path string, payload []byte) (string, int, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return "", 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", resp.StatusCode, fmt.Errorf("docker API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var out struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", resp.StatusCode, err
	}
	return out.ID, resp.StatusCode, nil
}

func buildCreatePayload(req domain.CreateContainerRequest) ([]byte, error) {
	exposed := make(map[string]struct{})
	bindings := make(map[string][]map[string]string)

	for _, p := range req.Ports {
		cPort := strings.TrimSpace(p.ContainerPort)
		hPort := strings.TrimSpace(p.HostPort)
		proto := strings.TrimSpace(p.Protocol)
		if cPort == "" {
			continue
		}
		if proto == "" {
			proto = "tcp"
		}
		key := fmt.Sprintf("%s/%s", cPort, proto)
		exposed[key] = struct{}{}
		if hPort != "" {
			bindings[key] = append(bindings[key], map[string]string{"HostPort": hPort})
		}
	}

	env := make([]string, 0, len(req.Env))
	for _, item := range req.Env {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			env = append(env, trimmed)
		}
	}

	body := map[string]any{
		"Image":        req.Image,
		"Env":          env,
		"ExposedPorts": exposed,
		"HostConfig": map[string]any{
			"PortBindings": bindings,
		},
	}
	return json.Marshal(body)
}

func (e *Engine) StartContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/start", url.PathEscape(id)))
}

func (e *Engine) StopContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/stop", url.PathEscape(id)))
}

func (e *Engine) RestartContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/restart", url.PathEscape(id)))
}

func (e *Engine) RemoveContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodDelete, fmt.Sprintf("/containers/%s?force=true", url.PathEscape(id)))
}

func (e *Engine) ContainerLogs(ctx context.Context, id string, tail int) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	path := fmt.Sprintf("/containers/%s/logs?stdout=true&stderr=true&tail=%d", url.PathEscape(id), tail)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.baseURL+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("docker API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return demuxDockerLogs(body), nil
}

func (e *Engine) InspectContainer(ctx context.Context, id string) (domain.ContainerInspect, error) {
	var raw struct {
		ID      string `json:"Id"`
		Name    string `json:"Name"`
		Created string `json:"Created"`
		Config  struct {
			Image string   `json:"Image"`
			Env   []string `json:"Env"`
		} `json:"Config"`
		Mounts []struct {
			Type        string `json:"Type"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
		NetworkSettings struct {
			Networks map[string]struct {
				IPAddress string `json:"IPAddress"`
				Gateway   string `json:"Gateway"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
		RestartCount int `json:"RestartCount"`
	}

	path := fmt.Sprintf("/containers/%s/json", url.PathEscape(id))
	if err := e.doJSON(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return domain.ContainerInspect{}, err
	}

	mounts := make([]domain.MountInfo, 0, len(raw.Mounts))
	for _, m := range raw.Mounts {
		mounts = append(mounts, domain.MountInfo{
			Type:        m.Type,
			Source:      m.Source,
			Destination: m.Destination,
			RW:          m.RW,
		})
	}

	networks := make([]domain.NetworkInfo, 0, len(raw.NetworkSettings.Networks))
	for name, n := range raw.NetworkSettings.Networks {
		networks = append(networks, domain.NetworkInfo{
			Name:      name,
			IPAddress: n.IPAddress,
			Gateway:   n.Gateway,
		})
	}

	return domain.ContainerInspect{
		ID:           raw.ID,
		Name:         strings.TrimPrefix(raw.Name, "/"),
		Image:        raw.Config.Image,
		Created:      raw.Created,
		RestartCount: raw.RestartCount,
		Env:          raw.Config.Env,
		Mounts:       mounts,
		Networks:     networks,
	}, nil
}

func (e *Engine) DiskUsage(ctx context.Context) (domain.DiskUsage, error) {
	var raw struct {
		Images []struct {
			Size int64 `json:"Size"`
		} `json:"Images"`
		Containers []struct {
			SizeRw int64 `json:"SizeRw"`
		} `json:"Containers"`
		Volumes []struct {
			UsageData struct {
				Size int64 `json:"Size"`
			} `json:"UsageData"`
		} `json:"Volumes"`
		BuildCache []struct {
			Size int64 `json:"Size"`
		} `json:"BuildCache"`
	}

	if err := e.doJSON(ctx, http.MethodGet, "/system/df", nil, &raw); err != nil {
		return domain.DiskUsage{}, err
	}

	var du domain.DiskUsage
	du.ImagesCount = len(raw.Images)
	for _, img := range raw.Images {
		du.ImagesSize += img.Size
	}
	du.ContainersCount = len(raw.Containers)
	for _, c := range raw.Containers {
		du.ContainersSize += c.SizeRw
	}
	du.VolumesCount = len(raw.Volumes)
	for _, v := range raw.Volumes {
		if v.UsageData.Size > 0 {
			du.VolumesSize += v.UsageData.Size
		}
	}
	for _, bc := range raw.BuildCache {
		du.BuildCacheSize += bc.Size
	}
	du.TotalSize = du.ImagesSize + du.ContainersSize + du.VolumesSize + du.BuildCacheSize
	return du, nil
}

func (e *Engine) ContainerStats(ctx context.Context, id string) (domain.ContainerStats, error) {
	var raw struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
			OnlineCPUs     uint32 `json:"online_cpus"`
		} `json:"cpu_stats"`
		PreCPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
		} `json:"precpu_stats"`
		MemoryStats struct {
			Usage uint64 `json:"usage"`
			Limit uint64 `json:"limit"`
			Stats struct {
				Cache uint64 `json:"cache"`
			} `json:"stats"`
		} `json:"memory_stats"`
	}

	path := fmt.Sprintf("/containers/%s/stats?stream=false&one-shot=false", url.PathEscape(id))
	if err := e.doJSON(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return domain.ContainerStats{}, err
	}

	cpuDelta := float64(raw.CPUStats.CPUUsage.TotalUsage - raw.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(raw.CPUStats.SystemCPUUsage - raw.PreCPUStats.SystemCPUUsage)
	cpus := float64(raw.CPUStats.OnlineCPUs)
	if cpus <= 0 {
		cpus = 1
	}
	cpuPct := 0.0
	if sysDelta > 0 && cpuDelta > 0 {
		cpuPct = (cpuDelta / sysDelta) * cpus * 100.0
	}

	memUsage := raw.MemoryStats.Usage
	if raw.MemoryStats.Stats.Cache < memUsage {
		memUsage -= raw.MemoryStats.Stats.Cache
	}

	return domain.ContainerStats{
		CPUPercent:  cpuPct,
		MemoryUsage: int64(memUsage),
		MemoryLimit: int64(raw.MemoryStats.Limit),
	}, nil
}

func (e *Engine) ListImages(ctx context.Context) ([]domain.ImageSummary, error) {
	var raw []struct {
		ID       string   `json:"Id"`
		RepoTags []string `json:"RepoTags"`
		Size     int64    `json:"Size"`
		Created  int64    `json:"Created"`
	}
	if err := e.doJSON(ctx, http.MethodGet, "/images/json", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]domain.ImageSummary, 0, len(raw))
	for _, img := range raw {
		shortID := strings.TrimPrefix(img.ID, "sha256:")
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		tags := img.RepoTags
		if len(tags) == 0 {
			tags = []string{"<none>:<none>"}
		}
		out = append(out, domain.ImageSummary{
			ID:       img.ID,
			ShortID:  shortID,
			RepoTags: tags,
			Size:     img.Size,
			Created:  img.Created,
		})
	}
	return out, nil
}

func (e *Engine) RemoveImage(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodDelete, fmt.Sprintf("/images/%s?force=true", url.PathEscape(id)))
}

func (e *Engine) ListVolumes(ctx context.Context) ([]domain.VolumeSummary, error) {
	var raw struct {
		Volumes []struct {
			Name       string `json:"Name"`
			Driver     string `json:"Driver"`
			Mountpoint string `json:"Mountpoint"`
			CreatedAt  string `json:"CreatedAt"`
		} `json:"Volumes"`
	}
	if err := e.doJSON(ctx, http.MethodGet, "/volumes", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]domain.VolumeSummary, 0, len(raw.Volumes))
	for _, v := range raw.Volumes {
		out = append(out, domain.VolumeSummary{
			Name:       v.Name,
			Driver:     v.Driver,
			Mountpoint: v.Mountpoint,
			CreatedAt:  v.CreatedAt,
		})
	}
	return out, nil
}

func (e *Engine) RemoveVolume(ctx context.Context, name string) error {
	return e.doEmpty(ctx, http.MethodDelete, fmt.Sprintf("/volumes/%s?force=true", url.PathEscape(name)))
}

func (e *Engine) PruneUnused(ctx context.Context) (domain.PruneResult, error) {
	return e.PruneSelective(ctx, domain.PruneOptions{
		Containers: true,
		Images:     true,
		Volumes:    true,
		BuildCache: false,
	})
}

func (e *Engine) PruneSelective(ctx context.Context, opts domain.PruneOptions) (domain.PruneResult, error) {
	type target struct {
		enabled bool
		path    string
		label   string
	}
	targets := []target{
		{opts.Containers, "/containers/prune", "stopped containers"},
		{opts.Images, "/images/prune", "dangling images"},
		{opts.Volumes, "/volumes/prune", "unused volumes"},
		{opts.BuildCache, "/build/prune", "build cache"},
	}

	var total int64
	var cleaned []string
	for _, t := range targets {
		if !t.enabled {
			continue
		}
		var resp struct {
			SpaceReclaimed int64 `json:"SpaceReclaimed"`
		}
		if err := e.doJSON(ctx, http.MethodPost, t.path, nil, &resp); err != nil {
			return domain.PruneResult{}, err
		}
		total += resp.SpaceReclaimed
		cleaned = append(cleaned, t.label)
	}
	if len(cleaned) == 0 {
		return domain.PruneResult{Summary: "No resource categories selected."}, nil
	}
	return domain.PruneResult{
		SpaceReclaimed: total,
		Summary:        "Pruned " + strings.Join(cleaned, ", ") + ".",
	}, nil
}

func (e *Engine) doJSON(ctx context.Context, method, path string, body io.Reader, target any) error {
	req, err := http.NewRequestWithContext(ctx, method, e.baseURL+path, body)
	if err != nil {
		return err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("docker API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if target == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func (e *Engine) doEmpty(ctx context.Context, method, path string) error {
	return e.doJSON(ctx, method, path, nil, nil)
}

func formatPorts(raw []struct {
	PublicPort  uint16 `json:"PublicPort"`
	PrivatePort uint16 `json:"PrivatePort"`
	Type        string `json:"Type"`
}) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		var label string
		if p.PublicPort > 0 {
			label = fmt.Sprintf("%d:%d/%s", p.PublicPort, p.PrivatePort, p.Type)
		} else {
			label = fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
		}
		if _, ok := seen[label]; !ok {
			seen[label] = struct{}{}
			out = append(out, label)
		}
	}
	return out
}

// demuxDockerLogs strips Docker's 8-byte multiplexed stream header when present.
func demuxDockerLogs(raw []byte) string {
	if len(raw) < 8 || (raw[0] != 1 && raw[0] != 2) {
		return string(raw)
	}
	var out bytes.Buffer
	offset := 0
	for offset+8 <= len(raw) {
		streamType := raw[offset]
		if streamType != 1 && streamType != 2 && streamType != 0 {
			return string(raw)
		}
		frameLen := int(binary.BigEndian.Uint32(raw[offset+4 : offset+8]))
		offset += 8
		if frameLen < 0 || offset+frameLen > len(raw) {
			out.Write(raw[offset:])
			break
		}
		out.Write(raw[offset : offset+frameLen])
		offset += frameLen
	}
	return out.String()
}
