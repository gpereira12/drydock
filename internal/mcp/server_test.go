package mcp

import (
	"bytes"
	"context"
	"drydock/internal/builds"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeEngine struct {
	mu         sync.Mutex
	containers []domain.ContainerSummary
	started    []string
	stopped    []string
	restarted  []string
	listErr    error
}

func (f *fakeEngine) Ping(context.Context) (string, error) { return "29.5.2", nil }
func (f *fakeEngine) ListContainers(context.Context) ([]domain.ContainerSummary, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	if len(f.containers) > 0 {
		return f.containers, nil
	}
	return []domain.ContainerSummary{{ID: "c1", ShortID: "c1", Name: "acme-broker-1", Image: "acme/broker:latest", State: "running"}}, nil
}
func (f *fakeEngine) ContainerStats(context.Context, string) (domain.ContainerStats, error) {
	return domain.ContainerStats{}, nil
}
func (f *fakeEngine) PullImage(context.Context, string) error { return nil }
func (f *fakeEngine) CreateContainer(context.Context, domain.CreateContainerRequest) (string, error) {
	return "c2", nil
}
func (f *fakeEngine) ListImages(context.Context) ([]domain.ImageSummary, error)   { return nil, nil }
func (f *fakeEngine) RemoveImage(context.Context, string) error                   { return nil }
func (f *fakeEngine) ListVolumes(context.Context) ([]domain.VolumeSummary, error) { return nil, nil }
func (f *fakeEngine) RemoveVolume(context.Context, string) error                  { return nil }
func (f *fakeEngine) PruneSelective(context.Context, domain.PruneOptions) (domain.PruneResult, error) {
	return domain.PruneResult{}, nil
}
func (f *fakeEngine) StartContainer(_ context.Context, id string) error {
	f.mu.Lock()
	f.started = append(f.started, id)
	f.mu.Unlock()
	return nil
}
func (f *fakeEngine) StopContainer(_ context.Context, id string) error {
	f.mu.Lock()
	f.stopped = append(f.stopped, id)
	f.mu.Unlock()
	return nil
}
func (f *fakeEngine) RestartContainer(_ context.Context, id string) error {
	f.mu.Lock()
	f.restarted = append(f.restarted, id)
	f.mu.Unlock()
	return nil
}
func (f *fakeEngine) RemoveContainer(context.Context, string) error { return nil }
func (f *fakeEngine) ContainerLogs(context.Context, string, int) (string, error) {
	return "ok\n", nil
}
func (f *fakeEngine) InspectContainer(context.Context, string) (domain.ContainerInspect, error) {
	return domain.ContainerInspect{}, nil
}
func (f *fakeEngine) DiskUsage(context.Context) (domain.DiskUsage, error) {
	return domain.DiskUsage{TotalSize: 1024}, nil
}
func (f *fakeEngine) PruneUnused(context.Context) (domain.PruneResult, error) {
	return domain.PruneResult{}, nil
}

type fakeRuntime struct{}

func (fakeRuntime) Status(context.Context) domain.RuntimeStatus {
	return domain.RuntimeStatus{Name: "Colima", Running: true}
}
func (fakeRuntime) Start(context.Context) error { return nil }
func (fakeRuntime) Stop(context.Context) error  { return nil }

func TestMCPServerToolsAndReadOnly(t *testing.T) {
	store := groups.NewStore(filepath.Join(t.TempDir(), "groups.json"))
	_, _ = store.Save(domain.ContainerGroup{Name: "Acme", MatchPatterns: []string{"acme"}})

	srv := NewServer(&fakeEngine{}, fakeRuntime{}, store, nil, true)
	input := strings.Join([]string{
		"",
		`{invalid-json`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"drydock_container_action","arguments":{"container_id":"c1","action":"restart"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"drydock_create_container","arguments":{"image":"redis:7"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"drydock_group_action","arguments":{"group_name":"Acme","action":"start"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"drydock_start_build","arguments":{"context_dir":"/tmp"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"unknown/method","params":{}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 8 {
		t.Fatalf("expected 8 responses, got %d: %s", len(lines), out.String())
	}

	var errResp rpcResponse
	_ = json.Unmarshal([]byte(lines[0]), &errResp)
	if errResp.Error == nil || errResp.Error.Code != -32700 {
		t.Fatalf("expected -32700 parse error, got: %s", lines[0])
	}
	if !strings.Contains(lines[2], "drydock_create_container") || !strings.Contains(lines[2], "drydock_start_build") {
		t.Fatalf("tools/list missing expected tools: %s", lines[2])
	}
	for i := 3; i <= 6; i++ {
		if !strings.Contains(lines[i], "read-only") {
			t.Fatalf("expected read-only rejection on line %d, got: %s", i, lines[i])
		}
	}
	if !strings.Contains(lines[7], "-32601") {
		t.Fatalf("expected -32601 method not found, got: %s", lines[7])
	}
}

func TestMCPServerFailClosedOnCorruptPolicyStore(t *testing.T) {
	badPath := filepath.Join(t.TempDir(), "groups.json")
	if err := os.WriteFile(badPath, []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(&fakeEngine{}, fakeRuntime{}, groups.NewStore(badPath), builds.NewRunner(nil, nil), false)

	if _, isErr := srv.callTool(context.Background(), "drydock_list_containers", nil); !isErr {
		t.Fatal("expected fail-closed error when group policy store is corrupt")
	}
	if _, isErr := srv.callTool(context.Background(), "drydock_get_logs", map[string]any{"container_id": "c1"}); !isErr {
		t.Fatal("expected fail-closed error on drydock_get_logs when store is corrupt")
	}
	if _, isErr := srv.callTool(context.Background(), "drydock_container_action", map[string]any{"container_id": "c1", "action": "start"}); !isErr {
		t.Fatal("expected fail-closed error on drydock_container_action when store is corrupt")
	}
}
