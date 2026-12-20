package services

import (
	"context"
	"drydock/internal/domain"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ListContainers returns all normalized containers from the engine.
func (s *DrydockService) ListContainers() ([]domain.ContainerSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ListContainers(ctx)
}

// CreateContainer creates and optionally starts a new container.
func (s *DrydockService) CreateContainer(req domain.CreateContainerRequest) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return s.engine.CreateContainer(ctx, req)
}

// StartContainer starts a container by ID.
func (s *DrydockService) StartContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.StartContainer(ctx, id)
}

// StopContainer stops a container by ID.
func (s *DrydockService) StopContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.StopContainer(ctx, id)
}

// RestartContainer restarts a container by ID.
func (s *DrydockService) RestartContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RestartContainer(ctx, id)
}

// RemoveContainer force-removes a container by ID.
func (s *DrydockService) RemoveContainer(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RemoveContainer(ctx, id)
}

// BatchContainerAction applies start, stop, or restart concurrently across multiple container IDs.
func (s *DrydockService) BatchContainerAction(ids []string, action string) error {
	if len(ids) == 0 {
		return nil
	}
	if action != "start" && action != "stop" && action != "restart" {
		return fmt.Errorf("unsupported batch action: %s", action)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)

	for _, id := range ids {
		wg.Add(1)
		go func(cid string) {
			defer wg.Done()
			if err := s.runSingleAction(ctx, cid, action); err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("%s: %w", cid, err))
				mu.Unlock()
			}
		}(id)
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *DrydockService) runSingleAction(ctx context.Context, cid, action string) error {
	switch action {
	case "start":
		return s.engine.StartContainer(ctx, cid)
	case "stop":
		return s.engine.StopContainer(ctx, cid)
	case "restart":
		return s.engine.RestartContainer(ctx, cid)
	default:
		return fmt.Errorf("unsupported batch action: %s", action)
	}
}

// GetContainerLogs retrieves recent stdout/stderr logs for a container.
func (s *DrydockService) GetContainerLogs(id string, tail int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ContainerLogs(ctx, id, tail)
}

// InspectContainer returns container configuration details with sensitive env vars masked by default.
func (s *DrydockService) InspectContainer(id string) (domain.ContainerInspect, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.InspectContainer(ctx, id)
}

// GetTerminalSession returns the authenticated loopback WebSocket URL for a container shell.
func (s *DrydockService) GetTerminalSession(containerID string) (domain.TerminalSession, error) {
	if s.termBridge == nil {
		return domain.TerminalSession{}, errors.New("terminal bridge unavailable")
	}
	return s.termBridge.SessionFor(containerID), nil
}

// GetContainersStats collects live CPU/memory snapshots for all running containers.
func (s *DrydockService) GetContainersStats() (map[string]domain.ContainerStats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	list, err := s.engine.ListContainers(ctx)
	if err != nil {
		return nil, err
	}

	result := make(map[string]domain.ContainerStats)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)

	for _, c := range list {
		if c.State != "running" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(cid string) {
			defer wg.Done()
			defer func() { <-sem }()
			if st, err := s.engine.ContainerStats(ctx, cid); err == nil {
				mu.Lock()
				result[cid] = st
				mu.Unlock()
			}
		}(c.ID)
	}
	wg.Wait()
	return result, nil
}
