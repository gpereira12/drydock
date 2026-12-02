package docker

import "testing"

func TestDiscoverSocketPrefersEnvVar(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/custom-docker.sock")
	got := DiscoverSocket()
	want := "unix:///tmp/custom-docker.sock"
	if got != want {
		t.Fatalf("DiscoverSocket() = %q, want %q", got, want)
	}
}

func TestDiscoverSocketFallbackNonEmpty(t *testing.T) {
	t.Setenv("DOCKER_HOST", "")
	got := DiscoverSocket()
	if got == "" {
		t.Fatal("DiscoverSocket() returned empty string")
	}
}
