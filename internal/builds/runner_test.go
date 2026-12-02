package builds

import (
	"drydock/internal/domain"
	"reflect"
	"testing"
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
