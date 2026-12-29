package worktrees

import (
	"context"
	"drydock/internal/domain"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestListAndRemoveWorktreesIntegration(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)

	workspace := filepath.Join(home, "Projects")
	repo := filepath.Join(workspace, "sample-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGit(repo, "init")
	runGit(repo, "config", "user.email", "dev@example.com")
	runGit(repo, "config", "user.name", "Developer")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", "README.md")
	runGit(repo, "commit", "-m", "initial")

	// Create a sibling worktree outside repoRoot (../feature-sibling)
	siblingWT := filepath.Join(workspace, "feature-sibling")
	runGit(repo, "worktree", "add", "-b", "feature-sibling", siblingWT)

	if err := os.WriteFile(filepath.Join(siblingWT, "dirty.txt"), []byte("wip"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Point RootDirs at ~/Projects (parent workspace folder with ~ expansion)
	scopes := []domain.UniverseScope{
		{Name: "SampleUniverse", RootDirs: []string{"~/Projects", filepath.Join(home, "missing-dir")}},
	}

	list, err := ListWorktrees(context.Background(), scopes)
	if err != nil {
		t.Fatalf("ListWorktrees() error = %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 deduplicated worktrees, got %d: %+v", len(list), list)
	}
	if !list[0].IsMain || list[0].Universe != "SampleUniverse" {
		t.Fatalf("expected first worktree to be main in SampleUniverse: %+v", list[0])
	}
	if list[1].IsMain || list[1].Branch != "feature-sibling" || list[1].DirtyCount != 1 {
		t.Fatalf("unexpected secondary sibling worktree: %+v", list[1])
	}

	// Refuse removing main worktree
	if err := RemoveWorktree(context.Background(), repo, repo); err == nil {
		t.Fatal("expected error refusing to remove main worktree")
	}

	// Refuse removing unregistered directory
	unregistered := filepath.Join(workspace, "unregistered-dir")
	if err := os.MkdirAll(unregistered, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(context.Background(), repo, unregistered); err == nil {
		t.Fatal("expected error refusing to remove unregistered path")
	}

	// Clean dirty file and remove registered sibling worktree
	if err := os.Remove(filepath.Join(siblingWT, "dirty.txt")); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(context.Background(), repo, siblingWT); err != nil {
		t.Fatalf("RemoveWorktree(sibling) error = %v", err)
	}

	after, err := ListWorktrees(context.Background(), scopes)
	if err != nil {
		t.Fatalf("ListWorktrees() after remove error = %v", err)
	}
	if len(after) != 1 {
		t.Fatalf("expected 1 worktree after removal, got %d", len(after))
	}
}
