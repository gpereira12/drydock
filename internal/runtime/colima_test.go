package runtime

import (
	"context"
	"drydock/internal/domain"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func writeFakeBin(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestColimaManagerLifecycleWithFakeCLI(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBin(t, binDir, "colima", `
case "$1" in
  status) echo "colima is running"; exit 0 ;;
  start)  echo "started"; exit 0 ;;
  stop)   echo "stopped"; exit 0 ;;
esac
exit 1`)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	mgr := NewColimaManager("unix:///tmp/colima.sock")
	ctx := context.Background()

	st := mgr.Status(ctx)
	if st.Name != "Colima" || !st.Running || st.SocketPath != "unix:///tmp/colima.sock" {
		t.Fatalf("Status(running) = %+v", st)
	}
	if err := mgr.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := mgr.Stop(ctx); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
}

func TestColimaManagerStoppedAndMissing(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBin(t, binDir, "colima", "echo 'not running'; exit 1")
	t.Setenv("PATH", binDir)

	mgr := NewColimaManager("unix:///tmp/docker.sock")
	ctx := context.Background()

	st := mgr.Status(ctx)
	if st.Running || st.Name != "Colima" || st.Message != "not running" {
		t.Fatalf("Status(stopped) = %+v", st)
	}
	if err := mgr.Start(ctx); err == nil {
		t.Fatal("expected Start() error when colima exits 1")
	}
	if err := mgr.Stop(ctx); err == nil {
		t.Fatal("expected Stop() error when colima exits 1")
	}

	t.Setenv("PATH", t.TempDir())
	missing := mgr.Status(ctx)
	if missing.Running || missing.Name != "Docker Socket" {
		t.Fatalf("Status(missing CLI) = %+v", missing)
	}
	if err := mgr.Start(ctx); err == nil {
		t.Fatal("expected Start() error when colima binary is missing")
	}
	if err := mgr.Stop(ctx); err == nil {
		t.Fatal("expected Stop() error when colima binary is missing")
	}
}

func TestOnboardingAndOneClickSetup(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBin(t, binDir, "colima", "echo 'started colima'; exit 0")
	writeFakeBin(t, binDir, "docker", "exit 0")
	t.Setenv("PATH", binDir)

	st := CheckOnboarding()
	if st.OS != goruntime.GOOS || !st.HasColima || !st.HasDockerCLI || st.RecommendedCmd == "" {
		t.Fatalf("CheckOnboarding() = %+v", st)
	}

	out, err := RunOneClickSetup(context.Background())
	if goruntime.GOOS == "darwin" {
		if err != nil || !strings.Contains(out, "started colima") {
			t.Fatalf("RunOneClickSetup(darwin) = (%q, %v)", out, err)
		}
	} else if err == nil {
		t.Fatalf("expected non-darwin RunOneClickSetup error, got (%q, nil)", out)
	}
}

func TestOnboardingCheckAndFindBin(t *testing.T) {
	binDir := t.TempDir()
	writeFakeBin(t, binDir, "drydock-test-cli", "exit 0")
	t.Setenv("PATH", binDir)

	if got := findBin("drydock-test-cli"); got != filepath.Join(binDir, "drydock-test-cli") {
		t.Fatalf("findBin(drydock-test-cli) = %q", got)
	}
	if got := findBin("definitely-nonexistent-binary-xyz"); got != "" {
		t.Fatalf("expected empty string for missing binary, got %q", got)
	}

	st := CheckOnboarding()
	if st.OS != goruntime.GOOS || st.RecommendedCmd == "" {
		t.Fatalf("CheckOnboarding() = %+v", st)
	}
	if goruntime.GOOS == "darwin" && (st.HasColima || st.HasHomebrew) && !st.CanOneClick {
		t.Fatalf("expected CanOneClick=true on darwin when colima or brew present: %+v", st)
	}

	dBrew := buildOnboardingStatus("darwin", domain.OnboardingStatus{HasHomebrew: true})
	dNone := buildOnboardingStatus("darwin", domain.OnboardingStatus{})
	lPod := buildOnboardingStatus("linux", domain.OnboardingStatus{HasPodman: true})
	lDock := buildOnboardingStatus("linux", domain.OnboardingStatus{})
	win := buildOnboardingStatus("windows", domain.OnboardingStatus{})
	if !dBrew.CanOneClick || dNone.CanOneClick || !strings.Contains(lPod.RecommendedCmd, "podman") || !strings.Contains(lDock.RecommendedCmd, "docker") || !strings.Contains(win.RecommendedCmd, "wsl") {
		t.Fatalf("unexpected buildOnboardingStatus variants: %+v %+v %+v %+v %+v", dBrew, dNone, lPod, lDock, win)
	}
}
