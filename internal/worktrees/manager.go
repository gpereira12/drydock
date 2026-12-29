package worktrees

import (
	"bytes"
	"context"
	"drydock/internal/domain"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type cmdRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

var defaultRunner cmdRunner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "git" {
		name = findGitBinary()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return stdout.Bytes(), fmt.Errorf("%s: %s: %w", name, msg, err)
		}
		return stdout.Bytes(), err
	}
	return stdout.Bytes(), nil
}

func findGitBinary() string {
	if p, err := exec.LookPath("git"); err == nil {
		return p
	}
	for _, candidate := range []string{"/opt/homebrew/bin/git", "/usr/local/bin/git", "/usr/bin/git"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return "git"
}

// ListWorktrees scans UniverseScope RootDirs (and immediate child directories when
// a RootDir is a workspace parent folder) for Git repositories and returns all worktrees.
func ListWorktrees(ctx context.Context, scopes []domain.UniverseScope) ([]domain.WorktreeInfo, error) {
	return listWorktreesWithRunner(ctx, scopes, defaultRunner)
}

func listWorktreesWithRunner(ctx context.Context, scopes []domain.UniverseScope, run cmdRunner) ([]domain.WorktreeInfo, error) {
	seenPaths := make(map[string]struct{})
	var result []domain.WorktreeInfo

	for _, scope := range scopes {
		for _, dir := range scope.RootDirs {
			trimmed := strings.TrimSpace(dir)
			if trimmed == "" {
				continue
			}
			cleanDir := filepath.Clean(expandHomeDir(trimmed))
			info, err := os.Stat(cleanDir)
			if err != nil || !info.IsDir() {
				continue
			}

			if out, err := run(ctx, "git", "-C", cleanDir, "worktree", "list", "--porcelain"); err == nil {
				result = appendUniqueWorktrees(ctx, result, seenPaths, scope.Name, string(out), run)
				continue
			}

			// Not a Git repo directly: scan immediate subdirectories as workspace repos.
			entries, err := os.ReadDir(cleanDir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
					continue
				}
				subDir := filepath.Join(cleanDir, entry.Name())
				if out, err := run(ctx, "git", "-C", subDir, "worktree", "list", "--porcelain"); err == nil {
					result = appendUniqueWorktrees(ctx, result, seenPaths, scope.Name, string(out), run)
				}
			}
		}
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].RepoRoot != result[j].RepoRoot {
			return result[i].RepoRoot < result[j].RepoRoot
		}
		if result[i].IsMain != result[j].IsMain {
			return result[i].IsMain
		}
		return result[i].Path < result[j].Path
	})

	if result == nil {
		return []domain.WorktreeInfo{}, nil
	}
	return result, nil
}

func appendUniqueWorktrees(
	ctx context.Context,
	result []domain.WorktreeInfo,
	seenPaths map[string]struct{},
	universe string,
	porcelain string,
	run cmdRunner,
) []domain.WorktreeInfo {
	for _, wt := range parseWorktreePorcelain(porcelain) {
		normPath := normalizePath(wt.Path)
		if _, dup := seenPaths[normPath]; dup {
			continue
		}
		seenPaths[normPath] = struct{}{}
		wt.DirtyCount = countDirtyFiles(ctx, wt.Path, run)
		wt.Universe = universe
		result = append(result, wt)
	}
	return result
}

// RemoveWorktree removes a registered non-main Git worktree (including sibling worktrees)
// belonging to repoRoot, refusing main worktrees and unregistered paths.
func RemoveWorktree(ctx context.Context, repoRoot, targetPath string) error {
	return removeWorktreeWithRunner(ctx, repoRoot, targetPath, defaultRunner)
}

func removeWorktreeWithRunner(ctx context.Context, repoRoot, targetPath string, run cmdRunner) error {
	if strings.TrimSpace(repoRoot) == "" || strings.TrimSpace(targetPath) == "" {
		return errors.New("repoRoot and path are required")
	}

	resolvedRoot := normalizePath(expandHomeDir(repoRoot))
	resolvedTarget := normalizePath(expandHomeDir(targetPath))

	out, err := run(ctx, "git", "-C", resolvedRoot, "worktree", "list", "--porcelain")
	if err != nil {
		return fmt.Errorf("failed to list worktrees for %s: %w", repoRoot, err)
	}

	entries := parseWorktreePorcelain(string(out))
	var matched *domain.WorktreeInfo
	for i := range entries {
		if normalizePath(entries[i].Path) == resolvedTarget {
			matched = &entries[i]
			break
		}
	}
	if matched == nil {
		return fmt.Errorf("path is not a registered worktree of %s: %s", repoRoot, targetPath)
	}
	if matched.IsMain {
		return errors.New("refusing to remove main worktree")
	}

	if _, err := run(ctx, "git", "-C", resolvedRoot, "worktree", "remove", resolvedTarget); err != nil {
		return fmt.Errorf("git worktree remove failed: %w", err)
	}
	return nil
}

func countDirtyFiles(ctx context.Context, wtPath string, run cmdRunner) int {
	out, err := run(ctx, "git", "-C", wtPath, "status", "--porcelain")
	if err != nil {
		return 0
	}
	count := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

func parseWorktreePorcelain(raw string) []domain.WorktreeInfo {
	var out []domain.WorktreeInfo
	var cur *domain.WorktreeInfo
	var repoRoot string

	flush := func() {
		if cur == nil || cur.Path == "" {
			return
		}
		if len(out) == 0 {
			cur.IsMain = true
			repoRoot = cur.Path
		}
		cur.RepoRoot = repoRoot
		out = append(out, *cur)
		cur = nil
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &domain.WorktreeInfo{Path: strings.TrimPrefix(line, "worktree ")}
		case cur == nil:
			continue
		case strings.HasPrefix(line, "HEAD "):
			cur.Commit = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			ref := strings.TrimPrefix(line, "branch ")
			cur.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case line == "detached":
			if cur.Branch == "" {
				cur.Branch = "detached"
			}
		}
	}
	flush()
	return out
}

func expandHomeDir(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
	}
	if strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, trimmed[2:])
		}
	}
	return trimmed
}

func normalizePath(p string) string {
	abs, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		abs = filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
