package domain

import "context"

// ContainerEngine defines operations against a Docker-compatible engine API.
type ContainerEngine interface {
	Ping(ctx context.Context) (version string, err error)
	ListContainers(ctx context.Context) ([]ContainerSummary, error)
	ContainerStats(ctx context.Context, id string) (ContainerStats, error)
	PullImage(ctx context.Context, image string) error
	CreateContainer(ctx context.Context, req CreateContainerRequest) (string, error)
	StartContainer(ctx context.Context, id string) error
	StopContainer(ctx context.Context, id string) error
	RestartContainer(ctx context.Context, id string) error
	RemoveContainer(ctx context.Context, id string) error
	ContainerLogs(ctx context.Context, id string, tail int) (string, error)
	InspectContainer(ctx context.Context, id string) (ContainerInspect, error)
	ListImages(ctx context.Context) ([]ImageSummary, error)
	RemoveImage(ctx context.Context, id string) error
	ListVolumes(ctx context.Context) ([]VolumeSummary, error)
	RemoveVolume(ctx context.Context, name string) error
	DiskUsage(ctx context.Context) (DiskUsage, error)
	PruneUnused(ctx context.Context) (PruneResult, error)
	PruneSelective(ctx context.Context, opts PruneOptions) (PruneResult, error)
}

// RuntimeManager manages the underlying VM/daemon runtime (e.g., Colima).
type RuntimeManager interface {
	Status(ctx context.Context) RuntimeStatus
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}
