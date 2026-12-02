package builds

import (
	"bufio"
	"context"
	"drydock/internal/domain"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Runner executes Dockerfile and Docker Compose builds safely via exec.CommandContext.
type Runner struct {
	mu       sync.RWMutex
	history  []domain.BuildRecord
	cancels  map[string]context.CancelFunc
	onLog    func(ev domain.BuildLogEvent)
	onStatus func(rec domain.BuildRecord)
}

// NewRunner creates a build runner with optional live log and status callbacks.
func NewRunner(onLog func(domain.BuildLogEvent), onStatus func(domain.BuildRecord)) *Runner {
	return &Runner{
		cancels:  make(map[string]context.CancelFunc),
		onLog:    onLog,
		onStatus: onStatus,
	}
}

// BuildArgs validates the request and constructs safe static CLI arguments for docker.
func BuildArgs(req domain.BuildRequest) ([]string, error) {
	dir := strings.TrimSpace(req.ContextDir)
	if dir == "" {
		return nil, errors.New("project directory is required")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("project directory does not exist: %s", dir)
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "dockerfile"
	}

	switch mode {
	case "dockerfile":
		args := []string{"build"}
		if tag := strings.TrimSpace(req.Tag); tag != "" {
			args = append(args, "-t", tag)
		}
		if file := strings.TrimSpace(req.File); file != "" {
			args = append(args, "-f", file)
		}
		if req.NoCache {
			args = append(args, "--no-cache")
		}
		args = append(args, ".")
		return args, nil

	case "compose":
		args := []string{"compose"}
		if file := strings.TrimSpace(req.File); file != "" {
			args = append(args, "-f", file)
		}
		args = append(args, "up", "--build", "-d")
		if svc := strings.TrimSpace(req.Service); svc != "" {
			args = append(args, "--no-deps", svc)
		}
		return args, nil

	default:
		return nil, fmt.Errorf("unsupported build mode: %s", req.Mode)
	}
}

// Start launches an asynchronous build and returns its initial BuildRecord.
func (r *Runner) Start(req domain.BuildRequest) (domain.BuildRecord, error) {
	args, err := BuildArgs(req)
	if err != nil {
		return domain.BuildRecord{}, err
	}

	dockerBin, err := exec.LookPath("docker")
	if err != nil {
		return domain.BuildRecord{}, fmt.Errorf("docker CLI not found in PATH: %w", err)
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "dockerfile"
	}
	started := time.Now()
	rec := domain.BuildRecord{
		ID:         fmt.Sprintf("build-%d", started.UnixNano()),
		Mode:       mode,
		ContextDir: strings.TrimSpace(req.ContextDir),
		Tag:        strings.TrimSpace(req.Tag),
		Status:     "running",
		StartedAt:  started.Unix(),
	}

	ctx, cancel := context.WithCancel(context.Background())

	r.mu.Lock()
	r.history = append([]domain.BuildRecord{rec}, r.history...)
	if len(r.history) > 20 {
		r.history = r.history[:20]
	}
	r.cancels[rec.ID] = cancel
	r.mu.Unlock()

	if r.onStatus != nil {
		r.onStatus(rec)
	}

	go r.execute(ctx, cancel, rec.ID, started, dockerBin, rec.ContextDir, args)
	return rec, nil
}

// Cancel terminates a running build by ID.
func (r *Runner) Cancel(id string) error {
	r.mu.RLock()
	cancel, ok := r.cancels[id]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("build %s is not running", id)
	}
	cancel()
	return nil
}

// List returns recent builds in reverse chronological order.
func (r *Runner) List() []domain.BuildRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]domain.BuildRecord, len(r.history))
	copy(out, r.history)
	return out
}

func (r *Runner) execute(ctx context.Context, cancel context.CancelFunc, id string, started time.Time, dockerBin, dir string, args []string) {
	defer cancel()

	cmd := exec.CommandContext(ctx, dockerBin, args...)
	cmd.Dir = dir

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	var outBuf strings.Builder
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			outBuf.WriteString(line)
			outBuf.WriteByte('\n')
			if r.onLog != nil {
				r.onLog(domain.BuildLogEvent{BuildID: id, Line: line})
			}
		}
	}()

	err := cmd.Start()
	if err == nil {
		err = cmd.Wait()
	}
	_ = pw.Close()
	wg.Wait()
	_ = pr.Close()

	status := "success"
	errMsg := ""
	if ctx.Err() == context.Canceled {
		status = "cancelled"
		errMsg = "Build cancelled by user"
	} else if err != nil {
		status = "failed"
		errMsg = err.Error()
	}

	durationMs := time.Since(started).Milliseconds()

	r.mu.Lock()
	delete(r.cancels, id)
	var updated domain.BuildRecord
	for i := range r.history {
		if r.history[i].ID == id {
			r.history[i].Status = status
			r.history[i].DurationMs = durationMs
			r.history[i].Output = outBuf.String()
			r.history[i].Error = errMsg
			updated = r.history[i]
			break
		}
	}
	r.mu.Unlock()

	if r.onStatus != nil && updated.ID != "" {
		r.onStatus(updated)
	}
}
