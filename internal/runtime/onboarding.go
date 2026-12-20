package runtime

import (
	"context"
	"drydock/internal/domain"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// CheckOnboarding inspects installed local CLI tools to guide 1-click runtime setup.
func CheckOnboarding() domain.OnboardingStatus {
	st := domain.OnboardingStatus{
		OS:           runtime.GOOS,
		HasDockerCLI: findBin("docker") != "",
		HasColima:    findBin("colima") != "",
		HasPodman:    findBin("podman") != "",
		HasHomebrew:  findBin("brew") != "",
	}
	return buildOnboardingStatus(runtime.GOOS, st)
}

func buildOnboardingStatus(goos string, st domain.OnboardingStatus) domain.OnboardingStatus {
	st.OS = goos
	switch goos {
	case "darwin":
		if st.HasColima {
			st.RecommendedCmd = "colima start"
			st.CanOneClick = true
		} else if st.HasHomebrew {
			st.RecommendedCmd = "brew install colima docker && colima start"
			st.CanOneClick = true
		} else {
			st.RecommendedCmd = "brew install colima docker && colima start"
		}
	case "linux":
		if st.HasPodman {
			st.RecommendedCmd = "systemctl --user enable --now podman.socket"
		} else {
			st.RecommendedCmd = "sudo systemctl enable --now docker"
		}
	case "windows":
		st.RecommendedCmd = "wsl --install && winget install Docker.DockerDesktop"
	}
	return st
}

// RunOneClickSetup executes safe, fixed-argument 1-click runtime setup on macOS.
func RunOneClickSetup(ctx context.Context) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", fmt.Errorf("1-click setup is currently automated on macOS; follow the displayed command for %s", runtime.GOOS)
	}

	colimaBin := findBin("colima")
	if colimaBin == "" {
		brewBin := findBin("brew")
		if brewBin == "" {
			return "", fmt.Errorf("homebrew not found; install Homebrew first from https://brew.sh")
		}
		cmd := exec.CommandContext(ctx, brewBin, "install", "colima", "docker")
		out, err := cmd.CombinedOutput()
		if err != nil {
			return string(out), fmt.Errorf("brew install failed: %w", err)
		}
		colimaBin = findBin("colima")
		if colimaBin == "" {
			return string(out), fmt.Errorf("colima installed but binary not found in PATH")
		}
	}

	startCmd := exec.CommandContext(ctx, colimaBin, "start")
	out, err := startCmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("colima start failed: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func findBin(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
		candidate := dir + "/" + name
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
