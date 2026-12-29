package domain

// ExtensionInfo describes an official opt-in Drydock extension and its enabled state.
type ExtensionInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
}

// UniverseScope defines the project root directories and patterns associated with a Universe.
type UniverseScope struct {
	Name          string   `json:"name"`
	RootDirs      []string `json:"rootDirs"`
	MatchPatterns []string `json:"matchPatterns,omitempty"`
}

// LocalProcess represents a local listening TCP process detected by Dockwatch.
type LocalProcess struct {
	PID        int     `json:"pid"`
	Name       string  `json:"name"`
	Port       int     `json:"port"`
	Command    string  `json:"command"`
	WorkingDir string  `json:"workingDir"`
	MemoryMB   float64 `json:"memoryMb"`
	Universe   string  `json:"universe"`
}

// EmulatorInfo represents a running Android or iOS emulator/simulator.
type EmulatorInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"` // "android" | "ios"
	Status   string `json:"status"`
}

// WorktreeInfo represents a Git worktree discovered under a Universe's root directories.
type WorktreeInfo struct {
	Path       string `json:"path"`
	RepoRoot   string `json:"repoRoot"`
	Branch     string `json:"branch"`
	Commit     string `json:"commit"`
	IsMain     bool   `json:"isMain"`
	DirtyCount int    `json:"dirtyCount"`
	Universe   string `json:"universe"`
}

// DockwatchSnapshot aggregates local processes, emulators, and Git worktrees.
type DockwatchSnapshot struct {
	Processes []LocalProcess `json:"processes"`
	Emulators []EmulatorInfo `json:"emulators"`
	Worktrees []WorktreeInfo `json:"worktrees"`
}
