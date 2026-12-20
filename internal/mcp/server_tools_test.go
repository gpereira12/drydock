package mcp

import (
	"context"
	"drydock/internal/builds"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"path/filepath"
	"strings"
	"testing"
)

func newTestMCPServer(t *testing.T) (*Server, *fakeEngine) {
	t.Helper()
	store := groups.NewStore(filepath.Join(t.TempDir(), "groups.json"))
	_, _ = store.Save(domain.ContainerGroup{Name: "Acme", MatchPatterns: []string{"acme"}, MCPPolicy: PolicyReadWrite})
	_, _ = store.Save(domain.ContainerGroup{Name: "SecretDB", MatchPatterns: []string{"postgres"}, MCPPolicy: PolicyDeny})
	_, _ = store.Save(domain.ContainerGroup{Name: "Staging", MatchPatterns: []string{"staging"}, MCPPolicy: PolicyReadOnly})

	eng := &fakeEngine{
		containers: []domain.ContainerSummary{
			{ID: "c1", ShortID: "c1", Name: "acme-api", Image: "acme/api:1", State: "running"},
			{ID: "c2", ShortID: "c2", Name: "acme-worker", Image: "acme/worker:1", State: "exited"},
			{ID: "c3", ShortID: "c3", Name: "prod-postgres", Image: "postgres:16", State: "running"},
			{ID: "c4", ShortID: "c4", Name: "staging-web", Image: "acme/staging", State: "running"},
		},
	}
	srv := NewServer(eng, fakeRuntime{}, store, builds.NewRunner(nil, nil), false)
	return srv, eng
}

func TestMCPServerReadToolsAndFiltering(t *testing.T) {
	srv, _ := newTestMCPServer(t)
	ctx := context.Background()

	text, isErr := srv.callTool(ctx, "drydock_runtime_status", nil)
	if isErr || !strings.Contains(text, "29.5.2") {
		t.Fatalf("drydock_runtime_status = (%s, %v)", text, isErr)
	}

	text, isErr = srv.callTool(ctx, "drydock_list_containers", map[string]any{"state": "running", "query": "acme"})
	if isErr || !strings.Contains(text, "acme-api") || strings.Contains(text, "prod-postgres") || strings.Contains(text, "acme-worker") {
		t.Fatalf("drydock_list_containers = (%s, %v)", text, isErr)
	}

	text, isErr = srv.callTool(ctx, "drydock_list_groups", nil)
	if isErr || strings.Contains(text, "SecretDB") || !strings.Contains(text, "Acme") {
		t.Fatalf("drydock_list_groups = (%s, %v)", text, isErr)
	}

	text, isErr = srv.callTool(ctx, "drydock_get_logs", map[string]any{"container_id": "c4", "tail": float64(50)})
	if isErr || text != "ok\n" {
		t.Fatalf("drydock_get_logs(staging) = (%q, %v)", text, isErr)
	}
	if _, isErr = srv.callTool(ctx, "drydock_get_logs", map[string]any{"container_id": "c3"}); !isErr {
		t.Fatal("expected deny group to block drydock_get_logs")
	}

	text, isErr = srv.callTool(ctx, "drydock_disk_usage", nil)
	if isErr || !strings.Contains(text, "1024") {
		t.Fatalf("drydock_disk_usage = (%s, %v)", text, isErr)
	}
}

func TestMCPServerWriteToolsAndGroupPolicies(t *testing.T) {
	srv, eng := newTestMCPServer(t)
	ctx := context.Background()

	if text, isErr := srv.callTool(ctx, "drydock_container_action", map[string]any{"container_id": "c1", "action": "start"}); isErr || !strings.Contains(text, "completed") {
		t.Fatalf("drydock_container_action(start) = (%s, %v)", text, isErr)
	}
	if _, isErr := srv.callTool(ctx, "drydock_container_action", map[string]any{"container_id": "c4", "action": "stop"}); !isErr {
		t.Fatal("expected read-only policy to block container write")
	}
	if _, isErr := srv.callTool(ctx, "drydock_container_action", map[string]any{"container_id": "c1", "action": "bogus"}); !isErr {
		t.Fatal("expected error for unsupported container action")
	}

	// Acme group matches c1 (read-write), c2 (read-write), and c4 (also in Staging read-only).
	// c4 must be skipped while c1 & c2 are restarted.
	text, isErr := srv.callTool(ctx, "drydock_group_action", map[string]any{"group_name": "Acme", "action": "restart"})
	if isErr || !strings.Contains(text, "2 containers") || len(eng.restarted) != 2 {
		t.Fatalf("drydock_group_action(Acme) = (%s, %v), restarted=%v", text, isErr, eng.restarted)
	}
	if _, isErr := srv.callTool(ctx, "drydock_group_action", map[string]any{"group_name": "Staging", "action": "stop"}); !isErr {
		t.Fatal("expected read-only group write to fail")
	}
	if _, isErr := srv.callTool(ctx, "drydock_group_action", map[string]any{"group_name": "Missing", "action": "stop"}); !isErr {
		t.Fatal("expected missing group error")
	}

	if text, isErr := srv.callTool(ctx, "drydock_create_container", map[string]any{"image": "redis:7", "name": "cache", "auto_start": false}); isErr || !strings.Contains(text, "c2") {
		t.Fatalf("drydock_create_container = (%s, %v)", text, isErr)
	}
	if _, isErr := srv.callTool(ctx, "drydock_start_build", map[string]any{"context_dir": ""}); !isErr {
		t.Fatal("expected drydock_start_build validation error for empty context_dir")
	}
	if _, isErr := srv.callTool(ctx, "unknown_tool", nil); !isErr {
		t.Fatal("expected error for unknown tool")
	}
}
