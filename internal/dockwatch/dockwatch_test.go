package dockwatch

import (
	"context"
	"drydock/internal/domain"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestListUnixProcessesAndUniverseMatching(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	webDir := filepath.Join(home, "Projects", "portal-web")
	apiDir := filepath.Join("/workspace", "portal-api")

	scopes := []domain.UniverseScope{
		{
			Name:          "Alpha",
			RootDirs:      []string{"~/Projects/portal-web", apiDir},
			MatchPatterns: []string{"alpha"},
		},
		{
			Name:          "Beta",
			RootDirs:      []string{filepath.Join("/workspace", "beta-app")},
			MatchPatterns: []string{"beta"},
		},
	}

	runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "lsof":
			if len(args) > 0 && args[0] == "-nP" {
				return []byte(strings.Join([]string{
					"p1200",
					"cnode",
					"f10",
					"n*:3000",
					"f11",
					"n[::1]:3000",
					"p1300",
					"cgo-server",
					"f8",
					"n127.0.0.1:8080",
				}, "\n")), nil
			}
			return []byte(strings.Join([]string{
				"p1200",
				"fcwd",
				"n" + filepath.Join(webDir, "packages", "ui"),
				"p1300",
				"fcwd",
				"n/tmp/other",
			}, "\n")), nil
		case "ps":
			return []byte(strings.Join([]string{
				"1200 102400 vite --port 3000",
				"1300 51200 /usr/local/bin/beta-worker --port 8080",
			}, "\n")), nil
		default:
			return nil, errors.New("unexpected command")
		}
	}

	procs, err := listLocalProcessesWithRunner(context.Background(), "darwin", scopes, runner)
	if err != nil {
		t.Fatalf("listLocalProcessesWithRunner() error = %v", err)
	}
	if len(procs) != 2 {
		t.Fatalf("expected 2 deduplicated processes, got %d: %+v", len(procs), procs)
	}

	if procs[0].PID != 1200 || procs[0].Port != 3000 || procs[0].MemoryMB != 100 || procs[0].Universe != "Alpha" {
		t.Fatalf("unexpected first process: %+v", procs[0])
	}
	if procs[1].PID != 1300 || procs[1].Port != 8080 || procs[1].MemoryMB != 50 || procs[1].Universe != "Beta" {
		t.Fatalf("unexpected second process: %+v", procs[1])
	}

	// Verify lsof errors are surfaced instead of swallowed
	errRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, exec.ErrNotFound
	}
	if _, err := listLocalProcessesWithRunner(context.Background(), "darwin", scopes, errRunner); err == nil {
		t.Fatal("expected error when lsof binary is missing")
	}
}

func TestListWindowsProcesses(t *testing.T) {
	scopes := []domain.UniverseScope{
		{Name: "Alpha", MatchPatterns: []string{"node"}},
	}
	runner := func(_ context.Context, name string, _ ...string) ([]byte, error) {
		switch name {
		case "netstat":
			return []byte("  TCP    0.0.0.0:5173    0.0.0.0:0    LISTENING    4321\n"), nil
		case "tasklist":
			return []byte("\"node.exe\",\"4321\",\"Console\",\"1\",\"65,536 K\"\n"), nil
		default:
			return nil, nil
		}
	}

	procs, err := listLocalProcessesWithRunner(context.Background(), "windows", scopes, runner)
	if err != nil {
		t.Fatalf("listLocalProcessesWithRunner(windows) error = %v", err)
	}
	if len(procs) != 1 || procs[0].PID != 4321 || procs[0].Port != 5173 || procs[0].MemoryMB != 64 || procs[0].Universe != "Alpha" {
		t.Fatalf("unexpected windows processes: %+v", procs[0])
	}
}

func TestKillLocalProcessSecurityValidation(t *testing.T) {
	called := false
	signaler := func(_ int) error {
		called = true
		return nil
	}
	uidRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("501\n"), nil
	}

	for _, badPID := range []int{-5, 0, 1, 9999, 8888} {
		if err := killLocalProcessWith(context.Background(), "darwin", badPID, 9999, 8888, 501, uidRunner, signaler); err == nil {
			t.Fatalf("expected error for protected PID %d", badPID)
		}
	}

	// Windows system PIDs (<= 4) must be rejected
	for _, winSysPID := range []int{0, 1, 4} {
		if err := killLocalProcessWith(context.Background(), "windows", winSysPID, 9999, 8888, 0, uidRunner, signaler); err == nil {
			t.Fatalf("expected error for Windows system PID %d", winSysPID)
		}
	}

	rootRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("0\n"), nil
	}
	if err := killLocalProcessWith(context.Background(), "darwin", 4242, 9999, 8888, 501, rootRunner, signaler); err == nil {
		t.Fatal("expected error when attempting to kill root/non-user PID")
	}
	if called {
		t.Fatal("signaler must not be called on rejected PIDs")
	}

	if err := killLocalProcessWith(context.Background(), "darwin", 4242, 9999, 8888, 501, uidRunner, signaler); err != nil {
		t.Fatalf("expected valid user PID to succeed, got %v", err)
	}
	if !called {
		t.Fatal("expected signaler to be called for valid user PID")
	}
}

func TestListAndStopEmulators(t *testing.T) {
	var seenCmd string
	var seenArgs []string

	runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		seenCmd = name
		seenArgs = args
		if name == "adb" && len(args) > 0 && args[0] == "devices" {
			return []byte("List of devices attached\nemulator-5554          device product:sdk_arm64 model:Pixel_8 device:emu64a\n"), nil
		}
		if name == "xcrun" && len(args) > 0 && args[0] == "simctl" && args[1] == "list" {
			return []byte(`{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-18-0":[{"udid":"ABC-123","name":"iPhone 16","state":"Booted"}]}}`), nil
		}
		return nil, nil
	}

	emus, err := listEmulatorsWithRunner(context.Background(), "darwin", runner)
	if err != nil {
		t.Fatalf("listEmulatorsWithRunner() error = %v", err)
	}
	if len(emus) != 2 {
		t.Fatalf("expected 2 emulators, got %d: %+v", len(emus), emus)
	}

	for _, badID := range []string{"", "emu;rm -rf /", "../bad", "emu 1"} {
		if err := stopEmulatorWithRunner(context.Background(), "darwin", "android", badID, runner); err == nil {
			t.Fatalf("expected error for invalid emulator ID %q", badID)
		}
	}

	if err := stopEmulatorWithRunner(context.Background(), "darwin", "android", "emulator-5554", runner); err != nil {
		t.Fatalf("stopEmulator(android) error = %v", err)
	}
	if seenCmd != "adb" || len(seenArgs) != 4 || seenArgs[1] != "emulator-5554" {
		t.Fatalf("unexpected adb stop invocation: %s %v", seenCmd, seenArgs)
	}

	if err := stopEmulatorWithRunner(context.Background(), "darwin", "ios", "ABC-123", runner); err != nil {
		t.Fatalf("stopEmulator(ios) error = %v", err)
	}
	if seenCmd != "xcrun" || len(seenArgs) != 3 || seenArgs[2] != "ABC-123" {
		t.Fatalf("unexpected xcrun stop invocation: %s %v", seenCmd, seenArgs)
	}

	missingRunner := func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, exec.ErrNotFound
	}
	emus, err = listEmulatorsWithRunner(context.Background(), "darwin", missingRunner)
	if err != nil || len(emus) != 0 {
		t.Fatalf("expected empty slice when tools missing, got (%+v, %v)", emus, err)
	}
}
