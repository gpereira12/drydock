package mcp

import (
	"context"
	"drydock/internal/builds"
	"drydock/internal/domain"
	"drydock/internal/extensions"
	"drydock/internal/groups"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizePolicy(t *testing.T) {
	cases := map[string]string{
		"":           PolicyReadWrite,
		"read-write": PolicyReadWrite,
		" READ-ONLY": PolicyReadOnly,
		"Deny":       PolicyDeny,
		"unknown":    PolicyReadWrite,
	}
	for raw, want := range cases {
		if got := NormalizePolicy(raw); got != want {
			t.Fatalf("NormalizePolicy(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMCPGroupPolicy_SecurityPrecedence(t *testing.T) {
	prodDB := domain.ContainerSummary{ID: "c-db", Name: "prod-postgres", Image: "postgres:16-alpine"}
	devAPI := domain.ContainerSummary{ID: "c-api", Name: "dev-api", Image: "acme/api:latest"}
	freeApp := domain.ContainerSummary{ID: "c-free", Name: "sandbox", Image: "alpine"}

	grps := []domain.ContainerGroup{
		{ID: "g1", Name: "All", MatchPatterns: []string{"prod", "dev"}, MCPPolicy: PolicyReadWrite},
		{ID: "g2", Name: "Production DBs", MatchPatterns: []string{"postgres"}, MCPPolicy: PolicyDeny},
		{ID: "g3", Name: "Dev ReadOnly", MatchPatterns: []string{"dev-api"}, MCPPolicy: PolicyReadOnly},
		{ID: "g4", Name: "AlsoReadWrite", MatchPatterns: []string{"postgres", "dev-api"}, MCPPolicy: PolicyReadWrite},
	}

	if err := CheckContainerRead(prodDB, grps); err == nil {
		t.Fatal("SECURITY FAILURE: deny policy did not block read on prod-postgres")
	}
	if err := CheckContainerWrite(prodDB, grps); err == nil {
		t.Fatal("SECURITY FAILURE: deny policy did not block write on prod-postgres")
	}

	if err := CheckContainerRead(devAPI, grps); err != nil {
		t.Fatalf("expected read allowed on read-only group, got: %v", err)
	}
	if err := CheckContainerWrite(devAPI, grps); err == nil {
		t.Fatal("SECURITY FAILURE: read-only policy did not block write on dev-api")
	}

	if err := CheckContainerWrite(freeApp, grps); err != nil {
		t.Fatalf("expected unmatched container writable, got: %v", err)
	}

	if err := CheckGroupWrite(grps[1]); err == nil {
		t.Fatal("expected CheckGroupWrite to block deny group")
	}
	if err := CheckGroupWrite(grps[2]); err == nil {
		t.Fatal("expected CheckGroupWrite to block read-only group")
	}
	if err := CheckGroupWrite(grps[0]); err != nil {
		t.Fatalf("expected CheckGroupWrite to allow read-write group, got: %v", err)
	}
}

func newDockwatchTestServer(t *testing.T, readOnly bool) (*Server, *[]int) {
	t.Helper()
	store := groups.NewStore(filepath.Join(t.TempDir(), "groups.json"))
	_, _ = store.Save(domain.ContainerGroup{Name: "Alpha", RootDirs: []string{"/tmp/alpha"}, MatchPatterns: []string{"alpha", "node"}, MCPPolicy: PolicyReadWrite})
	_, _ = store.Save(domain.ContainerGroup{Name: "Beta", RootDirs: []string{"/tmp/beta"}, MCPPolicy: PolicyReadOnly})
	_, _ = store.Save(domain.ContainerGroup{Name: "Gamma", RootDirs: []string{"/tmp/gamma"}, MCPPolicy: PolicyDeny})
	_, _ = store.Save(domain.ContainerGroup{Name: "NoRoots", MatchPatterns: []string{"node"}, MCPPolicy: PolicyReadWrite})

	extStore := extensions.NewStore(filepath.Join(t.TempDir(), "extensions.json"))
	_, _ = extStore.SetEnabled(extensions.ExtDockwatch, true)
	_, _ = extStore.SetEnabled(extensions.ExtWorktrees, true)

	var killed []int
	srv := NewServer(nil, nil, store, builds.NewRunner(nil, nil), readOnly)
	srv.extensions = extStore
	srv.listProcesses = func(context.Context, []domain.UniverseScope) ([]domain.LocalProcess, error) {
		return []domain.LocalProcess{
			{PID: 101, Name: "node", Port: 3000, WorkingDir: "/tmp/alpha/web", Universe: "Alpha"},
			{PID: 104, Name: "node", Port: 3001, WorkingDir: "/tmp/other-project", Universe: "Alpha"}, // matched only by MatchPatterns, outside RootDirs
			{PID: 105, Name: "node", Port: 3002, WorkingDir: "", Universe: "Alpha"},                   // empty WorkingDir
			{PID: 102, Name: "vite", Port: 5173, WorkingDir: "/tmp/beta", Universe: "Beta"},
			{PID: 103, Name: "postgres", Port: 5432, WorkingDir: "/tmp/gamma", Universe: "Gamma"},
		}, nil
	}
	srv.listEmulators = func(context.Context) ([]domain.EmulatorInfo, error) {
		return []domain.EmulatorInfo{{ID: "emu-1", Name: "Pixel_8", Platform: "android", Status: "running"}}, nil
	}
	srv.listWorktrees = func(context.Context, []domain.UniverseScope) ([]domain.WorktreeInfo, error) {
		return []domain.WorktreeInfo{
			{Path: "/tmp/alpha", RepoRoot: "/tmp/alpha", Branch: "main", IsMain: true, Universe: "Alpha"},
			{Path: "/tmp/gamma", RepoRoot: "/tmp/gamma", Branch: "main", IsMain: true, Universe: "Gamma"},
		}, nil
	}
	srv.killProcess = func(_ context.Context, pid int) error {
		killed = append(killed, pid)
		return nil
	}
	return srv, &killed
}

func TestMCPDockwatchListAndPolicies(t *testing.T) {
	srv, _ := newDockwatchTestServer(t, true)
	ctx := context.Background()

	text, isErr := srv.callTool(ctx, "drydock_dockwatch_list", nil)
	if isErr {
		t.Fatalf("drydock_dockwatch_list failed: %s", text)
	}
	if !strings.Contains(text, "Alpha") || !strings.Contains(text, "Pixel_8") || strings.Contains(text, "Gamma") {
		t.Fatalf("unexpected drydock_dockwatch_list output (deny group leaked or missing allowed): %s", text)
	}
	if _, isErr := srv.callTool(ctx, "drydock_dockwatch_list", map[string]any{"universe": "Gamma"}); !isErr {
		t.Fatal("SECURITY FAILURE: deny policy did not block drydock_dockwatch_list for Gamma")
	}

	// Disabled extensions must block drydock_dockwatch_list
	_, _ = srv.extensions.SetEnabled(extensions.ExtDockwatch, false)
	_, _ = srv.extensions.SetEnabled(extensions.ExtWorktrees, false)
	if text, isErr := srv.callTool(ctx, "drydock_dockwatch_list", nil); !isErr || !strings.Contains(text, "disabled") {
		t.Fatalf("expected disabled extensions error, got (%s, %v)", text, isErr)
	}
}

func TestMCPUniverseCleanupPolicies(t *testing.T) {
	ctx := context.Background()

	roSrv, roKilled := newDockwatchTestServer(t, true)
	if _, isErr := roSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "Alpha"}); !isErr || len(*roKilled) != 0 {
		t.Fatal("SECURITY FAILURE: --read-only did not block drydock_universe_cleanup")
	}

	rwSrv, killed := newDockwatchTestServer(t, false)
	if _, isErr := rwSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "Beta"}); !isErr {
		t.Fatal("SECURITY FAILURE: read-only group policy did not block drydock_universe_cleanup")
	}
	if _, isErr := rwSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "Gamma"}); !isErr {
		t.Fatal("SECURITY FAILURE: deny group policy did not block drydock_universe_cleanup")
	}
	if _, isErr := rwSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "NoRoots"}); !isErr {
		t.Fatal("SECURITY FAILURE: universe without rootDirs must refuse cleanup")
	}
	if _, isErr := rwSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "Missing"}); !isErr {
		t.Fatal("expected error for unknown universe")
	}

	// Only PID 101 (/tmp/alpha/web) is strictly inside Alpha's RootDirs; 104 and 105 must NOT be killed.
	text, isErr := rwSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "Alpha"})
	if isErr || len(*killed) != 1 || (*killed)[0] != 101 {
		t.Fatalf("drydock_universe_cleanup(Alpha) = (%s, %v), killed=%v", text, isErr, *killed)
	}

	// Disabled dockwatch extension must block drydock_universe_cleanup
	_, _ = rwSrv.extensions.SetEnabled(extensions.ExtDockwatch, false)
	if text, isErr := rwSrv.callTool(ctx, "drydock_universe_cleanup", map[string]any{"universe": "Alpha"}); !isErr || !strings.Contains(text, "disabled") {
		t.Fatalf("expected disabled dockwatch extension error, got (%s, %v)", text, isErr)
	}
}
