package services

import (
	"drydock/internal/builds"
	"drydock/internal/docker"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"drydock/internal/runtime"
	"drydock/internal/terminal"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newMockDockerServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			_, _ = w.Write([]byte(`{"Version":"29.5.2"}`))
		case r.URL.Path == "/containers/json":
			_, _ = w.Write([]byte(`[{"Id":"c1","Names":["/api-1"],"Image":"node:22","State":"running","Status":"Up"}]`))
		case r.URL.Path == "/containers/c1/json":
			_, _ = w.Write([]byte(`{"Id":"c1","Name":"/api-1","Config":{"Image":"node:22","Env":["NODE_ENV=prod","DB_PASSWORD=secret"]}}`))
		case r.URL.Path == "/containers/c1/logs":
			_, _ = w.Write([]byte("line1\n"))
		case r.URL.Path == "/containers/c1/stats":
			_, _ = w.Write([]byte(`{"cpu_stats":{"cpu_usage":{"total_usage":20},"system_cpu_usage":100,"online_cpus":1},"precpu_stats":{"cpu_usage":{"total_usage":10},"system_cpu_usage":50},"memory_stats":{"usage":1000,"limit":2000}}`))
		case strings.HasSuffix(r.URL.Path, "/start") || strings.HasSuffix(r.URL.Path, "/stop") || strings.HasSuffix(r.URL.Path, "/restart") || r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/containers/create":
			_, _ = w.Write([]byte(`{"Id":"c2"}`))
		case r.URL.Path == "/system/df":
			_, _ = w.Write([]byte(`{"Images":[{"Size":100}]}`))
		case r.URL.Path == "/images/json":
			_, _ = w.Write([]byte(`[{"Id":"sha256:abc","RepoTags":["alpine:latest"],"Size":10}]`))
		case r.URL.Path == "/volumes":
			_, _ = w.Write([]byte(`{"Volumes":[{"Name":"v1","Driver":"local"}]}`))
		case strings.HasSuffix(r.URL.Path, "/prune"):
			_, _ = w.Write([]byte(`{"SpaceReclaimed":50}`))
		default:
			http.NotFound(w, r)
		}
	}))
}

func newTestService(t *testing.T, srvURL string) *DrydockService {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	eng := docker.NewEngine(srvURL)
	rt := runtime.NewColimaManager(srvURL)
	store := groups.NewStore(filepath.Join(t.TempDir(), "groups.json"))
	runner := builds.NewRunner(nil, nil)
	bridge, err := terminal.StartBridge()
	if err != nil {
		t.Fatalf("StartBridge() error = %v", err)
	}
	return NewDrydockService(eng, rt, store, runner, bridge)
}

func TestDrydockServiceContainerAndStorageOps(t *testing.T) {
	srv := newMockDockerServer(t)
	defer srv.Close()
	svc := newTestService(t, srv.URL)

	st := svc.GetRuntimeStatus()
	if !st.Running || st.DockerVersion != "29.5.2" {
		t.Fatalf("GetRuntimeStatus() = %+v", st)
	}
	if list, err := svc.ListContainers(); err != nil || len(list) != 1 {
		t.Fatalf("ListContainers() = (%+v, %v)", list, err)
	}
	if id, err := svc.CreateContainer(domain.CreateContainerRequest{Image: "alpine"}); err != nil || id != "c2" {
		t.Fatalf("CreateContainer() = (%q, %v)", id, err)
	}
	if err := svc.StartContainer("c1"); err != nil {
		t.Fatalf("StartContainer() error = %v", err)
	}
	if err := svc.StopContainer("c1"); err != nil {
		t.Fatalf("StopContainer() error = %v", err)
	}
	if err := svc.RestartContainer("c1"); err != nil {
		t.Fatalf("RestartContainer() error = %v", err)
	}
	if err := svc.RemoveContainer("c1"); err != nil {
		t.Fatalf("RemoveContainer() error = %v", err)
	}
	if err := svc.BatchContainerAction(nil, "start"); err != nil {
		t.Fatalf("BatchContainerAction(empty) error = %v", err)
	}
	if err := svc.BatchContainerAction([]string{"c1"}, "invalid"); err == nil {
		t.Fatal("expected error for invalid batch action")
	}
	if err := svc.BatchContainerAction([]string{"c1"}, "restart"); err != nil {
		t.Fatalf("BatchContainerAction(restart) error = %v", err)
	}
	if logs, err := svc.GetContainerLogs("c1", 10); err != nil || logs != "line1\n" {
		t.Fatalf("GetContainerLogs() = (%q, %v)", logs, err)
	}
	insp, err := svc.InspectContainer("c1")
	if err != nil || len(insp.Env) != 2 || insp.Env[1] == "DB_PASSWORD=secret" {
		t.Fatalf("InspectContainer() did not mask secret: %+v, err=%v", insp, err)
	}
	if stats, err := svc.GetContainersStats(); err != nil || stats["c1"].MemoryUsage != 1000 {
		t.Fatalf("GetContainersStats() = (%+v, %v)", stats, err)
	}
	if du, err := svc.GetDiskUsage(); err != nil || du.ImagesSize != 100 {
		t.Fatalf("GetDiskUsage() = (%+v, %v)", du, err)
	}
	if imgs, err := svc.ListImages(); err != nil || len(imgs) != 1 {
		t.Fatalf("ListImages() = (%+v, %v)", imgs, err)
	}
	if err := svc.RemoveImage("img1"); err != nil {
		t.Fatalf("RemoveImage() error = %v", err)
	}
	if vols, err := svc.ListVolumes(); err != nil || len(vols) != 1 {
		t.Fatalf("ListVolumes() = (%+v, %v)", vols, err)
	}
	if err := svc.RemoveVolume("v1"); err != nil {
		t.Fatalf("RemoveVolume() error = %v", err)
	}
	if pr, err := svc.PruneUnused(); err != nil || pr.SpaceReclaimed != 150 {
		t.Fatalf("PruneUnused() = (%+v, %v)", pr, err)
	}
}

func TestDrydockServiceConfigGroupsContextsAndCallbacks(t *testing.T) {
	srv := newMockDockerServer(t)
	defer srv.Close()
	svc := newTestService(t, srv.URL)

	if _, err := svc.PickDirectory(); err == nil {
		t.Fatal("expected error when directory picker is nil")
	}
	if err := svc.OpenURL("https://example.com"); err == nil {
		t.Fatal("expected error when URL opener is nil")
	}
	if _, err := svc.ExportConfig("dark", "en"); err == nil {
		t.Fatal("expected error when save dialog is nil")
	}
	if _, err := svc.ImportConfig(); err == nil {
		t.Fatal("expected error when open dialog is nil")
	}

	svc.SetDirectoryPicker(func() (string, error) { return "/tmp/project", nil })
	if dir, err := svc.PickDirectory(); err != nil || dir != "/tmp/project" {
		t.Fatalf("PickDirectory() = (%q, %v)", dir, err)
	}
	var opened string
	svc.SetURLOpener(func(u string) error { opened = u; return nil })
	if err := svc.OpenURL("https://drydock.dev"); err != nil || opened != "https://drydock.dev" {
		t.Fatalf("OpenURL() = %q, %v", opened, err)
	}

	if _, err := svc.SaveCustomGroup(domain.ContainerGroup{Name: "Acme", MatchPatterns: []string{"acme"}}); err != nil {
		t.Fatalf("SaveCustomGroup() error = %v", err)
	}
	cfgPath := filepath.Join(t.TempDir(), "drydock-config.json")
	svc.SetFileDialogs(
		func(string) (string, error) { return cfgPath, nil },
		func() (string, error) { return cfgPath, nil },
	)
	if outPath, err := svc.ExportConfig("dark", "pt-BR"); err != nil || outPath != cfgPath {
		t.Fatalf("ExportConfig() = (%q, %v)", outPath, err)
	}
	bundle, err := svc.ImportConfig()
	if err != nil || bundle.Theme != "dark" || len(bundle.Groups) != 1 {
		t.Fatalf("ImportConfig() = (%+v, %v)", bundle, err)
	}
	if _, err := svc.DeleteCustomGroup("acme"); err != nil {
		t.Fatalf("DeleteCustomGroup() error = %v", err)
	}
	if sess, err := svc.GetTerminalSession("c1"); err != nil || !strings.Contains(sess.URL, "127.0.0.1") {
		t.Fatalf("GetTerminalSession() = (%+v, %v)", sess, err)
	}
	if mcpJSON := svc.GetMCPConfigJSON(); !strings.Contains(mcpJSON, "--read-only") {
		t.Fatalf("GetMCPConfigJSON() missing --read-only: %s", mcpJSON)
	}
	if _, err := svc.SaveRemoteHost("Box", "ssh://dev@box.local", ""); err != nil {
		t.Fatalf("SaveRemoteHost() error = %v", err)
	}
	if err := svc.SwitchContext("http://127.0.0.1:2375"); err != nil {
		t.Fatalf("SwitchContext() error = %v", err)
	}
	if err := svc.SwitchContext(srv.URL); err != nil {
		t.Fatalf("SwitchContext(restore) error = %v", err)
	}
	if _, err := svc.DeleteRemoteHost("ssh://dev@box.local"); err != nil {
		t.Fatalf("DeleteRemoteHost() error = %v", err)
	}
	if len(svc.ListContexts()) == 0 || svc.CheckOnboarding().OS == "" || svc.ListBuilds() == nil {
		t.Fatal("expected non-empty contexts, onboarding OS, and builds slice")
	}

	binDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(binDir, "colima"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	_ = os.WriteFile(filepath.Join(binDir, "docker"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("PATH", binDir)
	if err := svc.StartColima(); err != nil {
		t.Fatalf("StartColima() error = %v", err)
	}
	if err := svc.StopColima(); err != nil {
		t.Fatalf("StopColima() error = %v", err)
	}
	if _, err := svc.StartBuild(domain.BuildRequest{ContextDir: t.TempDir()}); err != nil {
		t.Fatalf("StartBuild() error = %v", err)
	}
	_ = svc.CancelBuild("missing")
	if _, err := svc.PruneSelective(domain.PruneOptions{Containers: true}); err != nil {
		t.Fatalf("PruneSelective() error = %v", err)
	}
}
