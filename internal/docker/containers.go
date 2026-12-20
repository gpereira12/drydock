package docker

import (
	"context"
	"drydock/internal/domain"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

type rawPort struct {
	PublicPort  uint16 `json:"PublicPort"`
	PrivatePort uint16 `json:"PrivatePort"`
	Type        string `json:"Type"`
}

type rawContainer struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Created int64             `json:"Created"`
	Labels  map[string]string `json:"Labels"`
	Ports   []rawPort         `json:"Ports"`
	NetworkSettings struct {
		Networks map[string]any `json:"Networks"`
	} `json:"NetworkSettings"`
}

// Ping verifies daemon connectivity and returns the Docker Engine version.
func (e *Engine) Ping(ctx context.Context) (string, error) {
	var resp struct {
		Version string `json:"Version"`
	}
	if err := e.doJSON(ctx, http.MethodGet, "/version", nil, &resp); err != nil {
		return "", err
	}
	return resp.Version, nil
}

// ListContainers returns all local containers normalized into domain summaries.
func (e *Engine) ListContainers(ctx context.Context) ([]domain.ContainerSummary, error) {
	var raw []rawContainer
	if err := e.doJSON(ctx, http.MethodGet, "/containers/json?all=true", nil, &raw); err != nil {
		return nil, err
	}

	out := make([]domain.ContainerSummary, 0, len(raw))
	for _, c := range raw {
		out = append(out, toContainerSummary(c))
	}
	return out, nil
}

func toContainerSummary(c rawContainer) domain.ContainerSummary {
	name := ""
	if len(c.Names) > 0 {
		name = strings.TrimPrefix(c.Names[0], "/")
	}
	shortID := c.ID
	if len(shortID) > 12 {
		shortID = shortID[:12]
	}
	networks := make([]string, 0, len(c.NetworkSettings.Networks))
	for netName := range c.NetworkSettings.Networks {
		networks = append(networks, netName)
	}
	sort.Strings(networks)
	configFile := c.Labels["com.docker.compose.project.config_files"]
	if idx := strings.Index(configFile, ","); idx > 0 {
		configFile = strings.TrimSpace(configFile[:idx])
	}
	return domain.ContainerSummary{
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
		Ports:             formatPorts(c.Ports),
		Networks:          networks,
		CreatedAt:         c.Created,
	}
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

// StartContainer starts a stopped or created container.
func (e *Engine) StartContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/start", url.PathEscape(id)))
}

// StopContainer gracefully stops a running container.
func (e *Engine) StopContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/stop", url.PathEscape(id)))
}

// RestartContainer restarts a container.
func (e *Engine) RestartContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodPost, fmt.Sprintf("/containers/%s/restart", url.PathEscape(id)))
}

// RemoveContainer force-removes a container.
func (e *Engine) RemoveContainer(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodDelete, fmt.Sprintf("/containers/%s?force=true", url.PathEscape(id)))
}

func formatPorts(raw []rawPort) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		label := fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
		if p.PublicPort > 0 {
			label = fmt.Sprintf("%d:%d/%s", p.PublicPort, p.PrivatePort, p.Type)
		}
		if _, ok := seen[label]; !ok {
			seen[label] = struct{}{}
			out = append(out, label)
		}
	}
	return out
}
