package mcp

import (
	"bytes"
	"context"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

type fakeEngine struct {
	started []string
}

func (f *fakeEngine) Ping(context.Context) (string, error) { return "29.5.2", nil }
func (f *fakeEngine) ListContainers(context.Context) ([]domain.ContainerSummary, error) {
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
	f.started = append(f.started, id)
	return nil
}
func (f *fakeEngine) StopContainer(context.Context, string) error    { return nil }
func (f *fakeEngine) RestartContainer(context.Context, string) error { return nil }
func (f *fakeEngine) RemoveContainer(context.Context, string) error  { return nil }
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
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"drydock_container_action","arguments":{"container_id":"c1","action":"restart"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"drydock_create_container","arguments":{"image":"redis:7"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 responses, got %d: %s", len(lines), out.String())
	}

	var listResp rpcResponse
	_ = json.Unmarshal([]byte(lines[1]), &listResp)
	if !strings.Contains(lines[1], "drydock_create_container") || !strings.Contains(lines[1], "drydock_start_build") {
		t.Fatalf("tools/list missing new tools: %s", lines[1])
	}
	if !strings.Contains(lines[2], "read-only") || !strings.Contains(lines[3], "read-only") {
		t.Fatalf("expected read-only rejection, got: %s / %s", lines[2], lines[3])
	}
}
