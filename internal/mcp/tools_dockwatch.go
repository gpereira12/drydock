package mcp

import (
	"context"
	"drydock/internal/domain"
	"drydock/internal/extensions"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) extensionStore() *extensions.Store {
	if s.extensions == nil {
		s.extensions = extensions.NewDefaultStore()
	}
	return s.extensions
}

func (s *Server) handleDockwatchList(ctx context.Context, args map[string]any) (string, bool) {
	store := s.extensionStore()
	dockwatchEnabled := store.IsEnabled(extensions.ExtDockwatch)
	worktreesEnabled := store.IsEnabled(extensions.ExtWorktrees)
	if !dockwatchEnabled && !worktreesEnabled {
		return "extensions disabled: enable 'dockwatch' or 'worktrees' in Drydock Settings -> Extensions to use drydock_dockwatch_list", true
	}

	grps, err := s.groupStore.List()
	if err != nil {
		return fmt.Sprintf("failed to load MCP group policies: %v", err), true
	}
	universeFilter := strArg(args, "universe")
	denied := make(map[string]bool)
	scopes := make([]domain.UniverseScope, 0, len(grps))
	for _, g := range grps {
		if NormalizePolicy(g.MCPPolicy) == PolicyDeny {
			denied[strings.ToLower(g.Name)] = true
			if universeFilter != "" && (strings.EqualFold(g.Name, universeFilter) || strings.EqualFold(g.ID, universeFilter)) {
				return fmt.Sprintf("access denied by MCP group policy on group %q", g.Name), true
			}
			continue
		}
		scopes = append(scopes, domain.UniverseScope{Name: g.Name, RootDirs: g.RootDirs, MatchPatterns: g.MatchPatterns})
	}

	snap := domain.DockwatchSnapshot{
		Processes: []domain.LocalProcess{},
		Emulators: []domain.EmulatorInfo{},
		Worktrees: []domain.WorktreeInfo{},
	}
	if dockwatchEnabled {
		procs, err := s.listProcesses(ctx, scopes)
		if err != nil {
			return err.Error(), true
		}
		emus, err := s.listEmulators(ctx)
		if err != nil {
			return err.Error(), true
		}
		snap.Processes = filterDockwatchProcesses(procs, denied, universeFilter)
		snap.Emulators = emus
	}
	if worktreesEnabled {
		wts, err := s.listWorktrees(ctx, scopes)
		if err != nil {
			return err.Error(), true
		}
		snap.Worktrees = filterDockwatchWorktrees(wts, denied, universeFilter)
	}
	return toJSON(snap), false
}

func (s *Server) handleUniverseCleanup(ctx context.Context, args map[string]any) (string, bool) {
	if s.readOnly {
		return readOnlyBlockedMsg, true
	}
	if !s.extensionStore().IsEnabled(extensions.ExtDockwatch) {
		return "extension 'dockwatch' is disabled: enable it in Drydock Settings -> Extensions to use drydock_universe_cleanup", true
	}
	universe := strArg(args, "universe")
	if universe == "" {
		return "universe is required", true
	}
	target, _, err := s.resolveWritableGroup(universe)
	if err != nil {
		return err.Error(), true
	}
	if len(target.RootDirs) == 0 {
		return fmt.Sprintf("universe %q has no rootDirs configured; refusing to stop processes without strict directory scope", target.Name), true
	}

	scopes := []domain.UniverseScope{{Name: target.Name, RootDirs: target.RootDirs}}
	procs, err := s.listProcesses(ctx, scopes)
	if err != nil {
		return err.Error(), true
	}

	var killed []int
	var errs []string
	for _, p := range procs {
		// Strictly require WorkingDir inside target.RootDirs; never kill based on MatchPatterns fallback.
		if !isWorkingDirInRootDirs(p.WorkingDir, target.RootDirs) {
			continue
		}
		if err := s.killProcess(ctx, p.PID); err != nil {
			errs = append(errs, fmt.Sprintf("pid %d: %v", p.PID, err))
			continue
		}
		killed = append(killed, p.PID)
	}
	if len(errs) > 0 {
		return fmt.Sprintf("universe %q cleanup partial (killed=%v): %s", target.Name, killed, strings.Join(errs, "; ")), true
	}
	return fmt.Sprintf("universe %q cleanup completed: stopped %d local process(es) %v", target.Name, len(killed), killed), false
}

func isWorkingDirInRootDirs(workingDir string, rootDirs []string) bool {
	wd := strings.TrimSpace(workingDir)
	if wd == "" || len(rootDirs) == 0 {
		return false
	}
	absWD, err := filepath.Abs(expandTilde(wd))
	if err != nil {
		return false
	}
	for _, rd := range rootDirs {
		rd = strings.TrimSpace(rd)
		if rd == "" {
			continue
		}
		absRoot, err := filepath.Abs(expandTilde(rd))
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(absRoot, absWD)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

func expandTilde(p string) string {
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func filterDockwatchProcesses(procs []domain.LocalProcess, denied map[string]bool, universe string) []domain.LocalProcess {
	out := make([]domain.LocalProcess, 0, len(procs))
	for _, p := range procs {
		if denied[strings.ToLower(p.Universe)] {
			continue
		}
		if universe != "" && !strings.EqualFold(p.Universe, universe) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func filterDockwatchWorktrees(wts []domain.WorktreeInfo, denied map[string]bool, universe string) []domain.WorktreeInfo {
	out := make([]domain.WorktreeInfo, 0, len(wts))
	for _, w := range wts {
		if denied[strings.ToLower(w.Universe)] {
			continue
		}
		if universe != "" && !strings.EqualFold(w.Universe, universe) {
			continue
		}
		out = append(out, w)
	}
	return out
}
