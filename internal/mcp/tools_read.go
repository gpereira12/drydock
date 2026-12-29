package mcp

import (
	"context"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"fmt"
	"strings"
)

const readOnlyBlockedMsg = "action blocked: drydock mcp is running in --read-only mode"

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) (string, bool) {
	switch name {
	case "drydock_runtime_status":
		return s.handleRuntimeStatus(ctx)
	case "drydock_list_containers":
		return s.handleListContainers(ctx, args)
	case "drydock_list_groups":
		return s.handleListGroups(ctx)
	case "drydock_get_logs":
		return s.handleGetLogs(ctx, args)
	case "drydock_disk_usage":
		return s.handleDiskUsage(ctx)
	case "drydock_container_action":
		return s.handleContainerAction(ctx, args)
	case "drydock_group_action":
		return s.handleGroupAction(ctx, args)
	case "drydock_create_container":
		return s.handleCreateContainer(ctx, args)
	case "drydock_start_build":
		return s.handleStartBuild(args)
	case "drydock_dockwatch_list":
		return s.handleDockwatchList(ctx, args)
	case "drydock_universe_cleanup":
		return s.handleUniverseCleanup(ctx, args)
	default:
		return fmt.Sprintf("unknown tool: %s", name), true
	}
}

func (s *Server) handleRuntimeStatus(ctx context.Context) (string, bool) {
	st := s.runtime.Status(ctx)
	if ver, err := s.engine.Ping(ctx); err == nil {
		st.Running = true
		st.DockerVersion = ver
	}
	return toJSON(st), false
}

func (s *Server) handleListContainers(ctx context.Context, args map[string]any) (string, bool) {
	list, err := s.engine.ListContainers(ctx)
	if err != nil {
		return err.Error(), true
	}
	grps, err := s.groupStore.List()
	if err != nil {
		return fmt.Sprintf("failed to load MCP group policies: %v", err), true
	}
	state := strArg(args, "state")
	query := strings.ToLower(strArg(args, "query"))
	out := make([]domain.ContainerSummary, 0, len(list))
	for _, c := range list {
		if matchesContainerFilter(c, grps, state, query) {
			out = append(out, c)
		}
	}
	return toJSON(out), false
}

func matchesContainerFilter(c domain.ContainerSummary, grps []domain.ContainerGroup, state, query string) bool {
	if CheckContainerRead(c, grps) != nil {
		return false
	}
	if state == "running" && c.State != "running" {
		return false
	}
	if state == "stopped" && c.State == "running" {
		return false
	}
	if query != "" && !strings.Contains(strings.ToLower(c.Name+c.Image+c.ComposeProject), query) {
		return false
	}
	return true
}

func (s *Server) handleListGroups(ctx context.Context) (string, bool) {
	grps, err := s.groupStore.List()
	if err != nil {
		return err.Error(), true
	}
	containers, _ := s.engine.ListContainers(ctx)
	type groupView struct {
		domain.ContainerGroup
		MatchedContainers []string `json:"matchedContainers"`
	}
	views := make([]groupView, 0, len(grps))
	for _, g := range grps {
		if NormalizePolicy(g.MCPPolicy) == PolicyDeny {
			continue
		}
		var matched []string
		for _, c := range containers {
			if groups.MatchesContainer(g, c) && CheckContainerRead(c, grps) == nil {
				matched = append(matched, c.Name)
			}
		}
		views = append(views, groupView{ContainerGroup: g, MatchedContainers: matched})
	}
	return toJSON(views), false
}

func (s *Server) handleGetLogs(ctx context.Context, args map[string]any) (string, bool) {
	id := strArg(args, "container_id")
	if err := s.checkContainerAccessByID(ctx, id, false); err != nil {
		return err.Error(), true
	}
	tail := 200
	if v, ok := args["tail"].(float64); ok && v > 0 {
		tail = int(v)
	}
	logs, err := s.engine.ContainerLogs(ctx, id, tail)
	if err != nil {
		return err.Error(), true
	}
	return logs, false
}

func (s *Server) handleDiskUsage(ctx context.Context) (string, bool) {
	du, err := s.engine.DiskUsage(ctx)
	if err != nil {
		return err.Error(), true
	}
	return toJSON(du), false
}
