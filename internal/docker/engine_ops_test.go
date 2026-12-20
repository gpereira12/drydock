package docker

import (
	"context"
	"drydock/internal/domain"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMaskEnvVars_AllPatterns(t *testing.T) {
	in := []string{
		"NODE_ENV=production",
		"APP_SECRET=s1",
		"db_password=pw",
		"GITHUB_TOKEN=ghp_123",
		"OPENAI_API_KEY=sk-abc",
		"OAUTH_CLIENT=ok",
		"SSH_PRIVATE_DATA=pem",
		"BARE_FLAG",
	}
	got := MaskEnvVars(in)
	want := []string{
		"NODE_ENV=production",
		"APP_SECRET=" + maskedEnvPlaceholder,
		"db_password=" + maskedEnvPlaceholder,
		"GITHUB_TOKEN=" + maskedEnvPlaceholder,
		"OPENAI_API_KEY=" + maskedEnvPlaceholder,
		"OAUTH_CLIENT=" + maskedEnvPlaceholder,
		"SSH_PRIVATE_DATA=" + maskedEnvPlaceholder,
		"BARE_FLAG",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MaskEnvVars() = %v, want %v", got, want)
	}
	if MaskEnvVars(nil) != nil {
		t.Fatal("expected nil for empty input")
	}
}

func TestEngineLifecycleRemoveAndPrune(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case strings.HasSuffix(r.URL.Path, "/restart") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/prune") && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"SpaceReclaimed":100}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	ctx := context.Background()

	if err := eng.RestartContainer(ctx, "c1"); err != nil {
		t.Fatalf("RestartContainer() error = %v", err)
	}
	if err := eng.RemoveContainer(ctx, "c1"); err != nil {
		t.Fatalf("RemoveContainer() error = %v", err)
	}
	if err := eng.RemoveImage(ctx, "img1"); err != nil {
		t.Fatalf("RemoveImage() error = %v", err)
	}
	if err := eng.RemoveVolume(ctx, "vol1"); err != nil {
		t.Fatalf("RemoveVolume() error = %v", err)
	}

	emptyPrune, err := eng.PruneSelective(ctx, domain.PruneOptions{})
	if err != nil || !strings.Contains(emptyPrune.Summary, "No resource") {
		t.Fatalf("PruneSelective(empty) = (%+v, %v)", emptyPrune, err)
	}

	pr, err := eng.PruneUnused(ctx)
	if err != nil || pr.SpaceReclaimed != 300 {
		t.Fatalf("PruneUnused() = (%+v, %v)", pr, err)
	}
	if len(calls) != 7 {
		t.Fatalf("expected 7 API calls, got %d: %v", len(calls), calls)
	}
}

func TestEngineErrorPathsAndSwitchEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/plain/logs":
			_, _ = w.Write([]byte("plain log line\n"))
		case "/containers/err/logs":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("daemon error"))
		case "/images/create":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("invalid ref"))
		case "/events":
			_, _ = w.Write([]byte("{\"Action\":\"start\"}\n{\"Action\":\"noop\"}\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		}
	}))
	defer srv.Close()

	eng := NewEngine("unix:///tmp/nonexistent.sock")
	if eng.Endpoint() != "unix:///tmp/nonexistent.sock" {
		t.Fatalf("unexpected Endpoint() = %q", eng.Endpoint())
	}
	eng.SwitchEndpoint("tcp://127.0.0.1:2375")
	eng.SwitchEndpoint("ssh://-bad-host")
	eng.SwitchEndpoint(srv.URL)

	ctx := context.Background()
	if logs, err := eng.ContainerLogs(ctx, "plain", 0); err != nil || logs != "plain log line\n" {
		t.Fatalf("ContainerLogs(plain) = (%q, %v)", logs, err)
	}
	if _, err := eng.ContainerLogs(ctx, "err", 10); err == nil {
		t.Fatal("expected error for 500 logs response")
	}
	if err := eng.PullImage(ctx, " "); err == nil {
		t.Fatal("expected error for empty image name")
	}
	if err := eng.PullImage(ctx, "bad:img"); err == nil {
		t.Fatal("expected error for 400 pull response")
	}
	if _, err := eng.CreateContainer(ctx, domain.CreateContainerRequest{}); err == nil {
		t.Fatal("expected error for empty CreateContainer image")
	}
	if _, err := eng.CreateContainer(ctx, domain.CreateContainerRequest{Image: "missing:latest"}); err == nil {
		t.Fatal("expected error when 404 fallback pull fails")
	}

	evCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	gotAction := make(chan string, 2)
	eng.WatchEvents(evCtx, func(action string) {
		gotAction <- action
		cancel()
	})
	select {
	case act := <-gotAction:
		if act != "start" {
			t.Fatalf("WatchEvents action = %q, want start", act)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for WatchEvents callback")
	}

	if parseHealth("Up 1m (healthy)") != "healthy" || parseHealth("Up 1m (unhealthy)") != "unhealthy" || parseHealth("Up 1m (health: starting)") != "starting" || parseHealth("Up 1m") != "" {
		t.Fatal("parseHealth() returned unexpected status")
	}
	if got := demuxDockerLogs([]byte{2, 0, 0, 0, 0, 0, 0, 3, 'e', 'r', 'r'}); got != "err" {
		t.Fatalf("demuxDockerLogs(stderr) = %q, want err", got)
	}
	if got := demuxDockerLogs([]byte{1, 0, 0, 0, 0, 0, 0, 99, 'a', 'b'}); got != "ab" {
		t.Fatalf("demuxDockerLogs(truncated) = %q, want ab", got)
	}

	// Empty RepoTags fallback to <none>:<none> and CreateContainer AutoStart error
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/images/json":
			_, _ = w.Write([]byte(`[{"Id":"sha256:short","RepoTags":null,"Size":42}]`))
		case "/containers/create":
			_, _ = w.Write([]byte(`{"Id":"cid-failstart"}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("start fail"))
		}
	}))
	defer imgSrv.Close()
	eng2 := NewEngine(imgSrv.URL)
	if imgs, err := eng2.ListImages(ctx); err != nil || len(imgs) != 1 || imgs[0].RepoTags[0] != "<none>:<none>" {
		t.Fatalf("ListImages(none) = (%+v, %v)", imgs, err)
	}
	if _, err := eng2.CreateContainer(ctx, domain.CreateContainerRequest{Image: "alpine", AutoStart: true}); err == nil {
		t.Fatal("expected AutoStart failure error")
	}
}
