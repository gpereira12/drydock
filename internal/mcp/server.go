package mcp

import (
	"bufio"
	"context"
	"drydock/internal/builds"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Server implements a lightweight stdio JSON-RPC 2.0 MCP server for Drydock.
type Server struct {
	engine     domain.ContainerEngine
	runtime    domain.RuntimeManager
	groupStore *groups.Store
	builds     *builds.Runner
	readOnly   bool
}

// NewServer creates an MCP server backed by Drydock's domain ports.
func NewServer(engine domain.ContainerEngine, rt domain.RuntimeManager, store *groups.Store, buildRunner *builds.Runner, readOnly bool) *Server {
	return &Server{
		engine:     engine,
		runtime:    rt,
		groupStore: store,
		builds:     buildRunner,
		readOnly:   readOnly,
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"inputSchema"`
}

// Serve processes newline-delimited JSON-RPC 2.0 MCP messages until EOF.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(w)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "invalid JSON"},
			})
			continue
		}

		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue // notification
		}

		resp := s.handleRequest(ctx, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) handleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "drydock-mcp", "version": "0.1.0"},
			},
		}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": s.tools()},
		}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
		}
		text, isErr := s.callTool(ctx, params.Name, params.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": text}},
				"isError": isErr,
			},
		}
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)},
		}
	}
}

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
	}
}

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) (string, bool) {
	switch name {
	case "drydock_runtime_status":
		st := s.runtime.Status(ctx)
		if ver, err := s.engine.Ping(ctx); err == nil {
			st.Running = true
			st.DockerVersion = ver
		}
		return toJSON(st), false

	case "drydock_list_containers":
		list, err := s.engine.ListContainers(ctx)
		if err != nil {
			return err.Error(), true
		}
		grps, _ := s.groupStore.List()
		state := strArg(args, "state")
		query := strings.ToLower(strArg(args, "query"))
		out := make([]domain.ContainerSummary, 0, len(list))
		for _, c := range list {
			if CheckContainerRead(c, grps) != nil {
				continue
			}
			if state == "running" && c.State != "running" {
				continue
			}
			if state == "stopped" && c.State == "running" {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(c.Name+c.Image+c.ComposeProject), query) {
				continue
			}
			out = append(out, c)
		}
		return toJSON(out), false

	case "drydock_list_groups":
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

	case "drydock_get_logs":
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

	case "drydock_disk_usage":
		du, err := s.engine.DiskUsage(ctx)
		if err != nil {
			return err.Error(), true
		}
		return toJSON(du), false

	case "drydock_container_action":
		if s.readOnly {
			return "action blocked: drydock mcp is running in --read-only mode", true
		}
		id := strArg(args, "container_id")
		action := strArg(args, "action")
		if err := s.checkContainerAccessByID(ctx, id, true); err != nil {
			return err.Error(), true
		}
		if err := s.execAction(ctx, id, action); err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("container %s %s completed", id, action), false

	case "drydock_group_action":
		if s.readOnly {
			return "action blocked: drydock mcp is running in --read-only mode", true
		}
		groupName := strArg(args, "group_name")
		action := strArg(args, "action")
		grps, err := s.groupStore.List()
		if err != nil {
			return err.Error(), true
		}
		var target *domain.ContainerGroup
		for i := range grps {
			if strings.EqualFold(grps[i].Name, groupName) || strings.EqualFold(grps[i].ID, groupName) {
				target = &grps[i]
				break
			}
		}
		if target == nil {
			return fmt.Sprintf("group %q not found", groupName), true
		}
		if err := CheckGroupWrite(*target); err != nil {
			return err.Error(), true
		}
		containers, err := s.engine.ListContainers(ctx)
		if err != nil {
			return err.Error(), true
		}
		var ids []string
		for _, c := range containers {
			if groups.MatchesContainer(*target, c) {
				if err := CheckContainerWrite(c, grps); err != nil {
					continue
				}
				ids = append(ids, c.ID)
			}
		}
		if len(ids) == 0 {
			return fmt.Sprintf("no containers matched group %q", groupName), false
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		var errs []string
		for _, id := range ids {
			wg.Add(1)
			go func(cid string) {
				defer wg.Done()
				if err := s.execAction(ctx, cid, action); err != nil {
					mu.Lock()
					errs = append(errs, err.Error())
					mu.Unlock()
				}
			}(id)
		}
		wg.Wait()
		if len(errs) > 0 {
			return strings.Join(errs, "; "), true
		}
		return fmt.Sprintf("group %q (%d containers) %s completed", target.Name, len(ids), action), false

	case "drydock_create_container":
		if s.readOnly {
			return "action blocked: drydock mcp is running in --read-only mode", true
		}
		autoStart := true
		if v, ok := args["auto_start"].(bool); ok {
			autoStart = v
		}
		id, err := s.engine.CreateContainer(ctx, domain.CreateContainerRequest{
			Image:     strArg(args, "image"),
			Name:      strArg(args, "name"),
			AutoStart: autoStart,
		})
		if err != nil {
			return err.Error(), true
		}
		return fmt.Sprintf("container created: %s", id), false

	case "drydock_start_build":
		if s.readOnly {
			return "action blocked: drydock mcp is running in --read-only mode", true
		}
		if s.builds == nil {
			return "build runner unavailable", true
		}
		rec, err := s.builds.Start(domain.BuildRequest{
			ContextDir: strArg(args, "context_dir"),
			Mode:       strArg(args, "mode"),
			Tag:        strArg(args, "tag"),
		})
		if err != nil {
			return err.Error(), true
		}
		return toJSON(rec), false

	default:
		return fmt.Sprintf("unknown tool: %s", name), true
	}
}

func (s *Server) checkContainerAccessByID(ctx context.Context, idOrName string, write bool) error {
	grps, err := s.groupStore.List()
	if err != nil || len(grps) == 0 {
		return nil
	}
	containers, err := s.engine.ListContainers(ctx)
	if err != nil {
		return nil
	}
	for _, c := range containers {
		if c.ID == idOrName || c.ShortID == idOrName || strings.EqualFold(c.Name, idOrName) {
			if write {
				return CheckContainerWrite(c, grps)
			}
			return CheckContainerRead(c, grps)
		}
	}
	return nil
}

func (s *Server) execAction(ctx context.Context, id, action string) error {
	switch action {
	case "start":
		return s.engine.StartContainer(ctx, id)
	case "stop":
		return s.engine.StopContainer(ctx, id)
	case "restart":
		return s.engine.RestartContainer(ctx, id)
	default:
		return fmt.Errorf("unsupported action: %s", action)
	}
}

func strArg(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func toJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
