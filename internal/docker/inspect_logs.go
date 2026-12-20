package docker

import (
	"bytes"
	"context"
	"drydock/internal/domain"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maskedEnvPlaceholder = "••••••••••••"

var sensitiveEnvTokens = []string{"SECRET", "PASSWORD", "TOKEN", "KEY", "AUTH", "PRIVATE"}

// MaskEnvVars masks environment variable values whose keys match sensitive patterns.
func MaskEnvVars(env []string) []string {
	if len(env) == 0 {
		return nil
	}
	masked := make([]string, len(env))
	for i, entry := range env {
		idx := strings.IndexByte(entry, '=')
		if idx < 0 {
			masked[i] = entry
			continue
		}
		key := entry[:idx]
		if isSensitiveEnvKey(key) {
			masked[i] = key + "=" + maskedEnvPlaceholder
			continue
		}
		masked[i] = entry
	}
	return masked
}

func isSensitiveEnvKey(key string) bool {
	upper := strings.ToUpper(key)
	for _, tok := range sensitiveEnvTokens {
		if strings.Contains(upper, tok) {
			return true
		}
	}
	return false
}

// ContainerLogs fetches and demultiplexes recent stdout/stderr logs for a container.
func (e *Engine) ContainerLogs(ctx context.Context, id string, tail int) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	baseURL, client := e.httpState()
	path := fmt.Sprintf("/containers/%s/logs?stdout=true&stderr=true&tail=%d", url.PathEscape(id), tail)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("docker API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return demuxDockerLogs(body), nil
}

// InspectContainer returns detailed container configuration with sensitive env vars masked by default.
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
		Env:          MaskEnvVars(raw.Config.Env),
		Mounts:       mounts,
		Networks:     networks,
	}, nil
}

// ContainerStats computes live CPU and memory usage for a running container.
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
