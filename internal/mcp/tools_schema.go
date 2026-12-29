package mcp

func (s *Server) tools() []toolDef {
	return []toolDef{
		{
			Name:        "drydock_runtime_status",
			Description: "Get container runtime (Colima / Docker socket) health and Docker Engine version.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "drydock_list_containers",
			Description: "List containers with optional state ('running'|'stopped') and substring query filter.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"state": map[string]any{"type": "string", "enum": []string{"all", "running", "stopped"}},
					"query": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "drydock_list_groups",
			Description: "List user-defined custom container groups and their matched containers.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "drydock_get_logs",
			Description: "Fetch recent stdout/stderr logs for a container ID or name.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"container_id"},
				"properties": map[string]any{
					"container_id": map[string]any{"type": "string"},
					"tail":         map[string]any{"type": "integer"},
				},
			},
		},
		{
			Name:        "drydock_disk_usage",
			Description: "Inspect Docker disk usage across images, containers, volumes, and build cache.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "drydock_container_action",
			Description: "Start, stop, or restart a container (disabled in --read-only mode).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"container_id", "action"},
				"properties": map[string]any{
					"container_id": map[string]any{"type": "string"},
					"action":       map[string]any{"type": "string", "enum": []string{"start", "stop", "restart"}},
				},
			},
		},
		{
			Name:        "drydock_group_action",
			Description: "Start, stop, or restart all containers in a custom Drydock group (disabled in --read-only mode).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"group_name", "action"},
				"properties": map[string]any{
					"group_name": map[string]any{"type": "string"},
					"action":     map[string]any{"type": "string", "enum": []string{"start", "stop", "restart"}},
				},
			},
		},
		{
			Name:        "drydock_create_container",
			Description: "Create and optionally start a container with Smart Pull (disabled in --read-only mode).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"image"},
				"properties": map[string]any{
					"image":      map[string]any{"type": "string"},
					"name":       map[string]any{"type": "string"},
					"auto_start": map[string]any{"type": "boolean"},
				},
			},
		},
		{
			Name:        "drydock_start_build",
			Description: "Start a Dockerfile or Docker Compose build in a local directory (disabled in --read-only mode).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"context_dir"},
				"properties": map[string]any{
					"context_dir": map[string]any{"type": "string"},
					"mode":        map[string]any{"type": "string", "enum": []string{"dockerfile", "compose"}},
					"tag":         map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "drydock_dockwatch_list",
			Description: "Read-only preflight listing local listening processes, running emulators, and Git worktrees.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"universe": map[string]any{"type": "string", "description": "Optional Universe (group) name to filter results."},
				},
			},
		},
		{
			Name:        "drydock_universe_cleanup",
			Description: "Stop local dev servers belonging to a named Universe (disabled in --read-only mode or on read-only/deny groups).",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"universe"},
				"properties": map[string]any{
					"universe": map[string]any{"type": "string"},
				},
			},
		},
	}
}
