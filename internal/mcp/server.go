package mcp

import (
	"bufio"
	"context"
	"drydock/internal/builds"
	"drydock/internal/dockwatch"
	"drydock/internal/domain"
	"drydock/internal/extensions"
	"drydock/internal/groups"
	"drydock/internal/worktrees"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Server implements a lightweight stdio JSON-RPC 2.0 MCP server for Drydock.
type Server struct {
	engine        domain.ContainerEngine
	runtime       domain.RuntimeManager
	groupStore    *groups.Store
	extensions    *extensions.Store
	builds        *builds.Runner
	readOnly      bool
	listProcesses func(context.Context, []domain.UniverseScope) ([]domain.LocalProcess, error)
	listEmulators func(context.Context) ([]domain.EmulatorInfo, error)
	listWorktrees func(context.Context, []domain.UniverseScope) ([]domain.WorktreeInfo, error)
	killProcess   func(context.Context, int) error
}

// NewServer creates an MCP server backed by Drydock's domain ports.
func NewServer(engine domain.ContainerEngine, rt domain.RuntimeManager, store *groups.Store, buildRunner *builds.Runner, readOnly bool) *Server {
	return &Server{
		engine:        engine,
		runtime:       rt,
		groupStore:    store,
		extensions:    extensions.NewDefaultStore(),
		builds:        buildRunner,
		readOnly:      readOnly,
		listProcesses: dockwatch.ListLocalProcesses,
		listEmulators: dockwatch.ListEmulators,
		listWorktrees: worktrees.ListWorktrees,
		killProcess:   dockwatch.KillLocalProcess,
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

func (s *Server) checkContainerAccessByID(ctx context.Context, idOrName string, write bool) error {
	grps, err := s.groupStore.List()
	if err != nil {
		return fmt.Errorf("failed to evaluate MCP group policies: %w", err)
	}
	if len(grps) == 0 {
		return nil
	}
	containers, err := s.engine.ListContainers(ctx)
	if err != nil {
		return fmt.Errorf("cannot verify container MCP policy: %w", err)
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
