package docker

import (
	"bytes"
	"context"
	"drydock/internal/domain"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// CreateContainer creates a container (pulling the image on 404) and starts it if requested.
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
	baseURL, client := e.httpState()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return "", 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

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
		if cPort == "" {
			continue
		}
		proto := strings.TrimSpace(p.Protocol)
		if proto == "" {
			proto = "tcp"
		}
		key := fmt.Sprintf("%s/%s", cPort, proto)
		exposed[key] = struct{}{}
		if hPort := strings.TrimSpace(p.HostPort); hPort != "" {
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
