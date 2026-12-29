package dockwatch

import (
	"context"
	"drydock/internal/domain"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

var validEmulatorIDRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// ListEmulators detects running Android emulators (via adb) and booted iOS simulators (via xcrun simctl on macOS).
func ListEmulators(ctx context.Context) ([]domain.EmulatorInfo, error) {
	return listEmulatorsWithRunner(ctx, runtime.GOOS, defaultRunner)
}

func listEmulatorsWithRunner(ctx context.Context, goos string, run cmdRunner) ([]domain.EmulatorInfo, error) {
	var all []domain.EmulatorInfo

	if adbOut, err := run(ctx, "adb", "devices", "-l"); err == nil {
		all = append(all, parseADBDevices(string(adbOut))...)
	} else if !isCommandMissing(err) {
		// Non-fatal: return other platforms if adb fails transiently.
		_ = err
	}

	if goos == "darwin" {
		if simOut, err := run(ctx, "xcrun", "simctl", "list", "devices", "booted", "-j"); err == nil {
			all = append(all, parseSimctlJSON(simOut)...)
		} else if !isCommandMissing(err) {
			_ = err
		}
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].Platform != all[j].Platform {
			return all[i].Platform < all[j].Platform
		}
		return all[i].ID < all[j].ID
	})
	if all == nil {
		return []domain.EmulatorInfo{}, nil
	}
	return all, nil
}

// StopEmulator stops a running Android emulator or iOS simulator after strict ID validation.
func StopEmulator(ctx context.Context, platform, id string) error {
	return stopEmulatorWithRunner(ctx, runtime.GOOS, platform, id, defaultRunner)
}

func stopEmulatorWithRunner(ctx context.Context, goos, platform, id string, run cmdRunner) error {
	id = strings.TrimSpace(id)
	if !validEmulatorIDRegex.MatchString(id) {
		return fmt.Errorf("invalid emulator id %q", id)
	}

	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "android":
		_, err := run(ctx, "adb", "-s", id, "emu", "kill")
		return err
	case "ios":
		if goos != "darwin" {
			return errors.New("iOS simulator management is only supported on macOS")
		}
		_, err := run(ctx, "xcrun", "simctl", "shutdown", id)
		return err
	default:
		return fmt.Errorf("unsupported emulator platform %q", platform)
	}
}

func parseADBDevices(raw string) []domain.EmulatorInfo {
	var out []domain.EmulatorInfo
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		id := fields[0]
		state := fields[1]
		name := id
		for _, f := range fields[2:] {
			if strings.HasPrefix(f, "model:") {
				name = strings.TrimPrefix(f, "model:")
				break
			}
		}
		status := state
		if state == "device" {
			status = "booted"
		}
		out = append(out, domain.EmulatorInfo{
			ID:       id,
			Name:     name,
			Platform: "android",
			Status:   status,
		})
	}
	return out
}

type simctlOutput struct {
	Devices map[string][]struct {
		UDID  string `json:"udid"`
		Name  string `json:"name"`
		State string `json:"state"`
	} `json:"devices"`
}

func parseSimctlJSON(raw []byte) []domain.EmulatorInfo {
	var parsed simctlOutput
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil
	}
	var out []domain.EmulatorInfo
	for _, list := range parsed.Devices {
		for _, dev := range list {
			if dev.UDID == "" {
				continue
			}
			out = append(out, domain.EmulatorInfo{
				ID:       dev.UDID,
				Name:     dev.Name,
				Platform: "ios",
				Status:   strings.ToLower(dev.State),
			})
		}
	}
	return out
}

func isCommandMissing(err error) bool {
	return errors.Is(err, exec.ErrNotFound)
}
