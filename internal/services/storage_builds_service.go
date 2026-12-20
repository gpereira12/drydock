package services

import (
	"context"
	"drydock/internal/domain"
	"errors"
	"time"
)

// ListCustomGroups lists saved container groups.
func (s *DrydockService) ListCustomGroups() ([]domain.ContainerGroup, error) {
	return s.groups.List()
}

// SaveCustomGroup creates or updates a custom container group.
func (s *DrydockService) SaveCustomGroup(group domain.ContainerGroup) ([]domain.ContainerGroup, error) {
	return s.groups.Save(group)
}

// DeleteCustomGroup deletes a custom container group by ID.
func (s *DrydockService) DeleteCustomGroup(id string) ([]domain.ContainerGroup, error) {
	return s.groups.Delete(id)
}

// PickDirectory prompts the user to select a local project directory.
func (s *DrydockService) PickDirectory() (string, error) {
	if s.pickDir == nil {
		return "", errors.New("directory picker unavailable")
	}
	return s.pickDir()
}

// StartBuild triggers an asynchronous Dockerfile or Compose build.
func (s *DrydockService) StartBuild(req domain.BuildRequest) (domain.BuildRecord, error) {
	return s.builds.Start(req)
}

// CancelBuild cancels a running build by ID.
func (s *DrydockService) CancelBuild(id string) error {
	return s.builds.Cancel(id)
}

// ListBuilds lists recent builds.
func (s *DrydockService) ListBuilds() []domain.BuildRecord {
	return s.builds.List()
}

// GetDiskUsage reports Docker disk consumption across resource categories.
func (s *DrydockService) GetDiskUsage() (domain.DiskUsage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.DiskUsage(ctx)
}

// ListImages returns local Docker images.
func (s *DrydockService) ListImages() ([]domain.ImageSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ListImages(ctx)
}

// RemoveImage force-removes an image by ID.
func (s *DrydockService) RemoveImage(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RemoveImage(ctx, id)
}

// ListVolumes returns local Docker volumes.
func (s *DrydockService) ListVolumes() ([]domain.VolumeSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.engine.ListVolumes(ctx)
}

// RemoveVolume force-removes a Docker volume by name.
func (s *DrydockService) RemoveVolume(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.engine.RemoveVolume(ctx, name)
}

// PruneUnused reclaims space from unused containers, images, and volumes.
func (s *DrydockService) PruneUnused() (domain.PruneResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.engine.PruneUnused(ctx)
}

// PruneSelective reclaims space for the chosen Docker resource categories.
func (s *DrydockService) PruneSelective(opts domain.PruneOptions) (domain.PruneResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return s.engine.PruneSelective(ctx, opts)
}
