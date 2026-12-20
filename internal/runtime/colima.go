package runtime

import (
	"context"
	"drydock/internal/domain"
	"fmt"
	"os/exec"
	"strings"
)

// ColimaManager implements domain.RuntimeManager using safe, static CLI invocations.
type ColimaManager struct {
	socketPath string
}

var _ domain.RuntimeManager = (*ColimaManager)(nil)

// NewColimaManager creates a manager bound to the discovered socket path.
func NewColimaManager(socketPath string) *ColimaManager {
	return &ColimaManager{socketPath: socketPath}
}

func (m *ColimaManager) Status(ctx context.Context) domain.RuntimeStatus {
	path, err := exec.LookPath("colima")
	if err != nil {
		return domain.RuntimeStatus{
			Name:       "Docker Socket",
			SocketPath: m.socketPath,
			Message:    "Colima CLI not found; using direct Docker socket.",
		}
	}

	cmd := exec.CommandContext(ctx, path, "status")
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	if err != nil {
		if msg == "" {
			msg = "Colima is stopped"
		}
		return domain.RuntimeStatus{
			Name:       "Colima",
			Running:    false,
			SocketPath: m.socketPath,
			Message:    msg,
		}
	}

	return domain.RuntimeStatus{
		Name:       "Colima",
		Running:    true,
		SocketPath: m.socketPath,
		Message:    "Colima is running",
	}
}

func (m *ColimaManager) Start(ctx context.Context) error {
	path, err := exec.LookPath("colima")
	if err != nil {
		return fmt.Errorf("colima CLI not installed: %w", err)
	}
	cmd := exec.CommandContext(ctx, path, "start")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("colima start failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (m *ColimaManager) Stop(ctx context.Context) error {
	path, err := exec.LookPath("colima")
	if err != nil {
		return fmt.Errorf("colima CLI not installed: %w", err)
	}
	cmd := exec.CommandContext(ctx, path, "stop")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("colima stop failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}
