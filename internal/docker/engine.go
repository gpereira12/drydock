package docker

import (
	"bufio"
	"context"
	"drydock/internal/domain"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var _ domain.ContainerEngine = (*Engine)(nil)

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
	baseURL, transport := e.buildTransport(endpoint)

	e.mu.Lock()
	e.endpoint = endpoint
	e.baseURL = baseURL
	e.client = &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
	}
	e.mu.Unlock()
}

func (e *Engine) buildTransport(endpoint string) (string, *http.Transport) {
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

	return baseURL, transport
}

// Endpoint returns the currently configured engine endpoint URI.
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
	defer func() { _ = resp.Body.Close() }()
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

func (e *Engine) doJSON(ctx context.Context, method, path string, body io.Reader, target any) error {
	baseURL, client := e.httpState()
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, body)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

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
