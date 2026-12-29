package domain

// ContainerSummary represents a normalized view of a container for the UI.
type ContainerSummary struct {
	ID             string   `json:"id"`
	ShortID        string   `json:"shortId"`
	Name           string   `json:"name"`
	Image          string   `json:"image"`
	State             string   `json:"state"`
	Status            string   `json:"status"`
	Health            string   `json:"health"` // "healthy" | "unhealthy" | "starting" | ""
	ComposeProject    string   `json:"composeProject"`
	ComposeService    string   `json:"composeService"`
	ComposeWorkingDir string   `json:"composeWorkingDir"`
	ComposeConfigFile string   `json:"composeConfigFile"`
	Ports             []string `json:"ports"`
	Networks          []string `json:"networks"`
	CreatedAt         int64    `json:"createdAt"`
}

// ConfigBundle represents a portable Drydock settings snapshot (drydock-config.json).
type ConfigBundle struct {
	Version           string           `json:"version"`
	Theme             string           `json:"theme"`
	Locale            string           `json:"locale"`
	Groups            []ContainerGroup `json:"groups"`
	EnabledExtensions []string         `json:"enabledExtensions"`
}

// PortMapping maps a host port to a container port.
type PortMapping struct {
	HostPort      string `json:"hostPort"`
	ContainerPort string `json:"containerPort"`
	Protocol      string `json:"protocol"`
}

// CreateContainerRequest defines parameters for creating a new container.
type CreateContainerRequest struct {
	Name      string        `json:"name"`
	Image     string        `json:"image"`
	Ports     []PortMapping `json:"ports"`
	Env       []string      `json:"env"`
	AutoStart bool          `json:"autoStart"`
}

// BuildRequest defines parameters for running a Dockerfile or Compose build.
type BuildRequest struct {
	Mode       string `json:"mode"` // "dockerfile" | "compose"
	ContextDir string `json:"contextDir"`
	File       string `json:"file"`
	Tag        string `json:"tag"`
	Service    string `json:"service"`
	NoCache    bool   `json:"noCache"`
}

// BuildRecord tracks a build execution and its captured output.
type BuildRecord struct {
	ID         string `json:"id"`
	Mode       string `json:"mode"`
	ContextDir string `json:"contextDir"`
	Tag        string `json:"tag"`
	Status     string `json:"status"` // "running" | "success" | "failed" | "cancelled"
	StartedAt  int64  `json:"startedAt"`
	DurationMs int64  `json:"durationMs"`
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
}

// BuildLogEvent is emitted over Wails events as build output arrives.
type BuildLogEvent struct {
	BuildID string `json:"buildId"`
	Line    string `json:"line"`
}

// ContainerGroup represents a user-defined logical group of containers.
type ContainerGroup struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	MatchPatterns  []string `json:"matchPatterns"`
	ContainerNames []string `json:"containerNames"`
	RootDirs       []string `json:"rootDirs"`
	MCPPolicy      string   `json:"mcpPolicy"` // "read-write" (default) | "read-only" | "deny"
}

// OnboardingStatus reports detected local runtime tools for the 1-click Onboarding Wizard.
type OnboardingStatus struct {
	OS             string `json:"os"`
	HasDockerCLI   bool   `json:"hasDockerCli"`
	HasColima      bool   `json:"hasColima"`
	HasPodman      bool   `json:"hasPodman"`
	HasHomebrew    bool   `json:"hasHomebrew"`
	RecommendedCmd string `json:"recommendedCmd"`
	CanOneClick    bool   `json:"canOneClick"`
}

// DiskUsage represents Docker storage consumption across resource types.
type DiskUsage struct {
	ImagesSize      int64 `json:"imagesSize"`
	ImagesCount     int   `json:"imagesCount"`
	ContainersSize  int64 `json:"containersSize"`
	ContainersCount int   `json:"containersCount"`
	VolumesSize     int64 `json:"volumesSize"`
	VolumesCount    int   `json:"volumesCount"`
	BuildCacheSize  int64 `json:"buildCacheSize"`
	TotalSize       int64 `json:"totalSize"`
}

// ContainerStats holds a live CPU and memory snapshot for a running container.
type ContainerStats struct {
	CPUPercent  float64 `json:"cpuPercent"`
	MemoryUsage int64   `json:"memoryUsage"`
	MemoryLimit int64   `json:"memoryLimit"`
}

// ImageSummary represents a local Docker image.
type ImageSummary struct {
	ID       string   `json:"id"`
	ShortID  string   `json:"shortId"`
	RepoTags []string `json:"repoTags"`
	Size     int64    `json:"size"`
	Created  int64    `json:"created"`
}

// VolumeSummary represents a local Docker volume.
type VolumeSummary struct {
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Mountpoint string `json:"mountpoint"`
	CreatedAt  string `json:"createdAt"`
}

// PruneOptions selects which resource categories to prune.
type PruneOptions struct {
	Containers bool `json:"containers"`
	Images     bool `json:"images"`
	Volumes    bool `json:"volumes"`
	BuildCache bool `json:"buildCache"`
}

// PruneResult summarizes the space reclaimed by a cleanup operation.
type PruneResult struct {
	SpaceReclaimed int64  `json:"spaceReclaimed"`
	Summary        string `json:"summary"`
}

// MountInfo describes a volume or bind mount attached to a container.
type MountInfo struct {
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	RW          bool   `json:"rw"`
}

// NetworkInfo describes a Docker network attached to a container.
type NetworkInfo struct {
	Name      string `json:"name"`
	IPAddress string `json:"ipAddress"`
	Gateway   string `json:"gateway"`
}

// ContainerInspect holds detailed configuration for a single container.
type ContainerInspect struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Image        string        `json:"image"`
	Created      string        `json:"created"`
	RestartCount int           `json:"restartCount"`
	Env          []string      `json:"env"`
	Mounts       []MountInfo   `json:"mounts"`
	Networks     []NetworkInfo `json:"networks"`
}

// DockerContextInfo represents an available Docker Engine endpoint/context.
type DockerContextInfo struct {
	Name   string `json:"name"`
	Host   string `json:"host"`
	Active bool   `json:"active"`
}

// TerminalSession holds the authenticated local WebSocket URL for xterm.js.
type TerminalSession struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// UpdateInfo describes whether a newer GitHub Release is available.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Available      bool   `json:"available"`
	ReleaseURL     string `json:"releaseUrl"`
	Notes          string `json:"notes,omitempty"`
}

// RuntimeStatus describes the active container runtime and Docker socket.
type RuntimeStatus struct {
	Name          string `json:"name"`
	Running       bool   `json:"running"`
	SocketPath    string `json:"socketPath"`
	DockerVersion string `json:"dockerVersion"`
	Message       string `json:"message"`
}
