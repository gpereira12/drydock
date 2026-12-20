package builds

import (
	"drydock/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestBuildArgsValidationAndFormatting(t *testing.T) {
	dir := t.TempDir()

	if _, err := BuildArgs(domain.BuildRequest{Mode: "dockerfile", ContextDir: ""}); err == nil {
		t.Fatal("expected error for empty contextDir")
	}

	if _, err := BuildArgs(domain.BuildRequest{Mode: "unknown", ContextDir: dir}); err == nil {
		t.Fatal("expected error for unknown build mode")
	}

	got, err := BuildArgs(domain.BuildRequest{
		Mode:       "dockerfile",
		ContextDir: dir,
		Tag:        "demo-app:local",
		File:       "Dockerfile.dev",
		NoCache:    true,
	})
	if err != nil {
		t.Fatalf("BuildArgs(dockerfile) error = %v", err)
	}
	want := []string{"build", "-t", "demo-app:local", "-f", "Dockerfile.dev", "--no-cache", "."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildArgs(dockerfile) = %v, want %v", got, want)
	}

	gotCompose, err := BuildArgs(domain.BuildRequest{
		Mode:       "compose",
		ContextDir: dir,
		File:       "compose.yaml",
		Service:    "api",
	})
	if err != nil {
		t.Fatalf("BuildArgs(compose) error = %v", err)
	}
	wantCompose := []string{"compose", "-f", "compose.yaml", "up", "--build", "-d", "--no-deps", "api"}
	if !reflect.DeepEqual(gotCompose, wantCompose) {
		t.Fatalf("BuildArgs(compose) = %v, want %v", gotCompose, wantCompose)
	}
}

func writeFakeDocker(t *testing.T, scriptBody string) string {
	t.Helper()
	binDir := t.TempDir()
	dockerPath := filepath.Join(binDir, "docker")
	if err := os.WriteFile(dockerPath, []byte("#!/bin/sh\n"+scriptBody+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir
}

func TestRunnerStartListAndCallbacks(t *testing.T) {
	binDir := writeFakeDocker(t, "echo \"building $*\"\nexit 0")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var mu sync.Mutex
	var logs []domain.BuildLogEvent
	statuses := make(chan domain.BuildRecord, 4)

	runner := NewRunner(
		func(ev domain.BuildLogEvent) {
			mu.Lock()
			logs = append(logs, ev)
			mu.Unlock()
		},
		func(rec domain.BuildRecord) {
			statuses <- rec
		},
	)

	ctxDir := t.TempDir()
	rec, err := runner.Start(domain.BuildRequest{ContextDir: ctxDir, Tag: "app:dev"})
	if err != nil || rec.Status != "running" {
		t.Fatalf("Start() = (%+v, %v)", rec, err)
	}

	var final domain.BuildRecord
	deadline := time.After(3 * time.Second)
	for final.Status != "success" {
		select {
		case st := <-statuses:
			final = st
		case <-deadline:
			t.Fatalf("timed out waiting for success status; last=%+v", final)
		}
	}

	if len(runner.List()) != 1 || runner.List()[0].Status != "success" {
		t.Fatalf("unexpected runner.List(): %+v", runner.List())
	}
	mu.Lock()
	logCount := len(logs)
	mu.Unlock()
	if logCount == 0 {
		t.Fatal("expected build log events to be emitted")
	}
	if err := runner.Cancel(rec.ID); err == nil {
		t.Fatal("expected error cancelling completed build")
	}
}

func TestRunnerCancelAndFailure(t *testing.T) {
	binDir := writeFakeDocker(t, "if [ \"$1\" = \"build\" ]; then sleep 2; exit 0; fi\nexit 1")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	done := make(chan domain.BuildRecord, 4)
	runner := NewRunner(nil, func(rec domain.BuildRecord) {
		if rec.Status != "running" {
			done <- rec
		}
	})

	rec, err := runner.Start(domain.BuildRequest{ContextDir: t.TempDir()})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := runner.Cancel(rec.ID); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}

	select {
	case st := <-done:
		if st.Status != "cancelled" {
			t.Fatalf("expected cancelled status, got %q", st.Status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for cancelled build")
	}
}
