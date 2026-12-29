package dockwatch

import (
	"bytes"
	"context"
	"drydock/internal/domain"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type cmdRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

var defaultRunner cmdRunner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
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

// ListLocalProcesses returns local TCP listening processes enriched with memory,
// working directory, and Universe matching against UniverseScope.RootDirs.
func ListLocalProcesses(ctx context.Context, scopes []domain.UniverseScope) ([]domain.LocalProcess, error) {
	return listLocalProcessesWithRunner(ctx, runtime.GOOS, scopes, defaultRunner)
}

func listLocalProcessesWithRunner(ctx context.Context, goos string, scopes []domain.UniverseScope, run cmdRunner) ([]domain.LocalProcess, error) {
	if goos == "windows" {
		return listWindowsProcesses(ctx, scopes, run)
	}
	return listUnixProcesses(ctx, scopes, run)
}

func listUnixProcesses(ctx context.Context, scopes []domain.UniverseScope, run cmdRunner) ([]domain.LocalProcess, error) {
	out, err := run(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn")
	if err != nil && len(out) == 0 {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && !strings.Contains(err.Error(), "lsof:") {
			return []domain.LocalProcess{}, nil
		}
		return nil, fmt.Errorf("failed to list local listening ports: %w", err)
	}

	procs := parseLsofListen(string(out))
	if len(procs) == 0 {
		return []domain.LocalProcess{}, nil
	}

	pidArg := joinUniquePIDs(procs)
	psOut, _ := run(ctx, "ps", "-o", "pid=,rss=,args=", "-p", pidArg)
	psInfo := parsePSOutput(string(psOut))

	cwdOut, _ := run(ctx, "lsof", "-a", "-d", "cwd", "-F", "pn", "-p", pidArg)
	cwdMap := parseLsofCWD(string(cwdOut))

	for i := range procs {
		if info, ok := psInfo[procs[i].PID]; ok {
			procs[i].MemoryMB = info.memoryMB
			if info.command != "" {
				procs[i].Command = info.command
			}
		}
		if wd, ok := cwdMap[procs[i].PID]; ok {
			procs[i].WorkingDir = wd
		}
		procs[i].Universe = MatchUniverse(procs[i].WorkingDir, procs[i].Command, scopes)
	}

	sortProcesses(procs)
	return procs, nil
}

func listWindowsProcesses(ctx context.Context, scopes []domain.UniverseScope, run cmdRunner) ([]domain.LocalProcess, error) {
	netOut, err := run(ctx, "netstat", "-ano", "-p", "TCP")
	if err != nil && len(netOut) == 0 {
		return nil, fmt.Errorf("failed to list windows listening ports: %w", err)
	}
	procs := parseNetstatListen(string(netOut))
	if len(procs) == 0 {
		return []domain.LocalProcess{}, nil
	}

	taskOut, _ := run(ctx, "tasklist", "/FO", "CSV", "/NH")
	taskInfo := parseTasklistCSV(string(taskOut))
	for i := range procs {
		if info, ok := taskInfo[procs[i].PID]; ok {
			procs[i].Name = info.name
			procs[i].Command = info.name
			procs[i].MemoryMB = info.memoryMB
		}
		procs[i].Universe = MatchUniverse(procs[i].WorkingDir, procs[i].Command, scopes)
	}

	sortProcesses(procs)
	return procs, nil
}

// KillLocalProcess terminates a user-owned local process after strict validation.
func KillLocalProcess(ctx context.Context, pid int) error {
	return killLocalProcessWith(ctx, runtime.GOOS, pid, os.Getpid(), os.Getppid(), os.Getuid(), defaultRunner, signalProcess)
}

func killLocalProcessWith(
	ctx context.Context,
	goos string,
	pid, selfPID, parentPID, currentUID int,
	run cmdRunner,
	signaler func(int) error,
) error {
	minProtectedPID := 1
	if goos == "windows" {
		minProtectedPID = 4
	}
	if pid <= minProtectedPID {
		return fmt.Errorf("refusing to terminate protected or invalid PID %d", pid)
	}
	if pid == selfPID || pid == parentPID {
		return fmt.Errorf("refusing to terminate drydock or parent process (PID %d)", pid)
	}

	if goos != "windows" {
		out, err := run(ctx, "ps", "-o", "uid=", "-p", strconv.Itoa(pid))
		if err != nil {
			return fmt.Errorf("unable to verify owner for PID %d: %w", pid, err)
		}
		procUID, err := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil {
			return fmt.Errorf("unable to parse owner UID for PID %d: %w", pid, err)
		}
		if procUID != currentUID {
			return fmt.Errorf("refusing to terminate non-user or system process (PID %d, uid %d)", pid, procUID)
		}
	}
	return signaler(pid)
}

func signalProcess(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return proc.Kill()
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	// Wait briefly (up to 500ms) for graceful exit so immediate UI refresh sees it gone.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := proc.Signal(syscall.Signal(0)); err != nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	return nil
}

// MatchUniverse resolves which UniverseScope owns a process based on its WorkingDir
// (longest expanded RootDir path prefix) or fallback MatchPatterns against WorkingDir/Command.
func MatchUniverse(workingDir, command string, scopes []domain.UniverseScope) string {
	cleanWD := ""
	if strings.TrimSpace(workingDir) != "" {
		cleanWD = filepath.Clean(expandHomeDir(workingDir))
	}

	bestName := ""
	bestLen := -1
	for _, s := range scopes {
		if cleanWD == "" {
			continue
		}
		for _, root := range s.RootDirs {
			trimmed := strings.TrimSpace(root)
			if trimmed == "" {
				continue
			}
			cleanRoot := filepath.Clean(expandHomeDir(trimmed))
			if cleanWD == cleanRoot || strings.HasPrefix(cleanWD, cleanRoot+string(filepath.Separator)) {
				if len(cleanRoot) > bestLen {
					bestLen = len(cleanRoot)
					bestName = s.Name
				}
			}
		}
	}
	if bestName != "" {
		return bestName
	}

	lowerWD := strings.ToLower(cleanWD)
	lowerCmd := strings.ToLower(command)
	for _, s := range scopes {
		for _, pat := range s.MatchPatterns {
			p := strings.ToLower(strings.TrimSpace(pat))
			if p == "" {
				continue
			}
			if (lowerWD != "" && strings.Contains(lowerWD, p)) || (lowerCmd != "" && strings.Contains(lowerCmd, p)) {
				return s.Name
			}
		}
	}
	return ""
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

func sortProcesses(procs []domain.LocalProcess) {
	sort.Slice(procs, func(i, j int) bool {
		if procs[i].Port != procs[j].Port {
			return procs[i].Port < procs[j].Port
		}
		return procs[i].PID < procs[j].PID
	})
}
