package docker

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverSocketPrefersEnvVar(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/custom-docker.sock")
	got := DiscoverSocket()
	want := "unix:///tmp/custom-docker.sock"
	if got != want {
		t.Fatalf("DiscoverSocket() = %q, want %q", got, want)
	}
}

func TestDiscoverSocketFromDockerContextAndColima(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DOCKER_HOST", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	// 1. Active Docker context in ~/.docker/config.json
	ctxName := "orbstack"
	sum := sha256.Sum256([]byte(ctxName))
	metaDir := filepath.Join(home, ".docker", "contexts", "meta", hex.EncodeToString(sum[:]))
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".docker", "config.json"), []byte(`{"currentContext":"orbstack"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(metaDir, "meta.json"), []byte(`{"Name":"orbstack","Endpoints":{"docker":{"Host":"unix:///tmp/orb.sock"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DiscoverSocket(); got != "unix:///tmp/orb.sock" {
		t.Fatalf("DiscoverSocket(context) = %q, want unix:///tmp/orb.sock", got)
	}

	// 2. Fallback to Colima socket when context is default
	if err := os.WriteFile(filepath.Join(home, ".docker", "config.json"), []byte(`{"currentContext":"default"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	colimaSock := filepath.Join(home, ".colima", "default", "docker.sock")
	if err := os.MkdirAll(filepath.Dir(colimaSock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(colimaSock, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DiscoverSocket(); got != "unix://"+colimaSock {
		t.Fatalf("DiscoverSocket(colima) = %q, want unix://%s", got, colimaSock)
	}

	// 3. ListContexts includes discovered context, colima, and active host
	ctxs := ListContexts("unix://" + colimaSock)
	if len(ctxs) < 2 {
		t.Fatalf("expected at least 2 discovered contexts, got %+v", ctxs)
	}
	hasActiveColima := false
	for _, c := range ctxs {
		if c.Host == "unix://"+colimaSock && c.Active {
			hasActiveColima = true
		}
	}
	if !hasActiveColima {
		t.Fatalf("expected colima context marked active in %+v", ctxs)
	}
}

func TestDiscoverSocketPodmanAndFallback(t *testing.T) {
	home := t.TempDir()
	xdg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DOCKER_HOST", "")
	t.Setenv("XDG_RUNTIME_DIR", xdg)

	podmanSock := filepath.Join(xdg, "podman", "podman.sock")
	if err := os.MkdirAll(filepath.Dir(podmanSock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(podmanSock, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}

	got := DiscoverSocket()
	if got == "" {
		t.Fatal("DiscoverSocket() returned empty string")
	}
	if !fileExists(podmanSock) {
		t.Fatal("expected podman socket file to exist")
	}
	if ct := ListContexts("unix://" + podmanSock); len(ct) == 0 {
		t.Fatal("expected ListContexts to return at least active context")
	}
}
