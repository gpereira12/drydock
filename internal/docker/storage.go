package docker

import (
	"context"
	"drydock/internal/domain"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// PullImage pulls a remote image reference into the local container daemon.
func (e *Engine) PullImage(ctx context.Context, image string) error {
	image = strings.TrimSpace(image)
	if image == "" {
		return fmt.Errorf("image name is required")
	}
	baseURL, baseClient := e.httpState()
	path := fmt.Sprintf("/images/create?fromImage=%s", url.QueryEscape(image))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, nil)
	if err != nil {
		return err
	}
	pullClient := &http.Client{
		Transport: baseClient.Transport,
		Timeout:   5 * time.Minute,
	}
	resp, err := pullClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("docker pull error (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// DiskUsage queries Docker system disk usage across images, containers, volumes, and build cache.
func (e *Engine) DiskUsage(ctx context.Context) (domain.DiskUsage, error) {
	var raw struct {
		Images []struct {
			Size int64 `json:"Size"`
		} `json:"Images"`
		Containers []struct {
			SizeRw int64 `json:"SizeRw"`
		} `json:"Containers"`
		Volumes []struct {
			UsageData struct {
				Size int64 `json:"Size"`
			} `json:"UsageData"`
		} `json:"Volumes"`
		BuildCache []struct {
			Size int64 `json:"Size"`
		} `json:"BuildCache"`
	}

	if err := e.doJSON(ctx, http.MethodGet, "/system/df", nil, &raw); err != nil {
		return domain.DiskUsage{}, err
	}

	var du domain.DiskUsage
	du.ImagesCount = len(raw.Images)
	for _, img := range raw.Images {
		du.ImagesSize += img.Size
	}
	du.ContainersCount = len(raw.Containers)
	for _, c := range raw.Containers {
		du.ContainersSize += c.SizeRw
	}
	du.VolumesCount = len(raw.Volumes)
	for _, v := range raw.Volumes {
		if v.UsageData.Size > 0 {
			du.VolumesSize += v.UsageData.Size
		}
	}
	for _, bc := range raw.BuildCache {
		du.BuildCacheSize += bc.Size
	}
	du.TotalSize = du.ImagesSize + du.ContainersSize + du.VolumesSize + du.BuildCacheSize
	return du, nil
}

// ListImages lists local Docker images.
func (e *Engine) ListImages(ctx context.Context) ([]domain.ImageSummary, error) {
	var raw []struct {
		ID       string   `json:"Id"`
		RepoTags []string `json:"RepoTags"`
		Size     int64    `json:"Size"`
		Created  int64    `json:"Created"`
	}
	if err := e.doJSON(ctx, http.MethodGet, "/images/json", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]domain.ImageSummary, 0, len(raw))
	for _, img := range raw {
		shortID := strings.TrimPrefix(img.ID, "sha256:")
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		tags := img.RepoTags
		if len(tags) == 0 {
			tags = []string{"<none>:<none>"}
		}
		out = append(out, domain.ImageSummary{
			ID:       img.ID,
			ShortID:  shortID,
			RepoTags: tags,
			Size:     img.Size,
			Created:  img.Created,
		})
	}
	return out, nil
}

// RemoveImage force-removes an image by ID or reference.
func (e *Engine) RemoveImage(ctx context.Context, id string) error {
	return e.doEmpty(ctx, http.MethodDelete, fmt.Sprintf("/images/%s?force=true", url.PathEscape(id)))
}

// ListVolumes lists local Docker volumes.
func (e *Engine) ListVolumes(ctx context.Context) ([]domain.VolumeSummary, error) {
	var raw struct {
		Volumes []struct {
			Name       string `json:"Name"`
			Driver     string `json:"Driver"`
			Mountpoint string `json:"Mountpoint"`
			CreatedAt  string `json:"CreatedAt"`
		} `json:"Volumes"`
	}
	if err := e.doJSON(ctx, http.MethodGet, "/volumes", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]domain.VolumeSummary, 0, len(raw.Volumes))
	for _, v := range raw.Volumes {
		out = append(out, domain.VolumeSummary{
			Name:       v.Name,
			Driver:     v.Driver,
			Mountpoint: v.Mountpoint,
			CreatedAt:  v.CreatedAt,
		})
	}
	return out, nil
}

// RemoveVolume force-removes a Docker volume by name.
func (e *Engine) RemoveVolume(ctx context.Context, name string) error {
	return e.doEmpty(ctx, http.MethodDelete, fmt.Sprintf("/volumes/%s?force=true", url.PathEscape(name)))
}

// PruneUnused prunes stopped containers, dangling images, and unused volumes.
func (e *Engine) PruneUnused(ctx context.Context) (domain.PruneResult, error) {
	return e.PruneSelective(ctx, domain.PruneOptions{
		Containers: true,
		Images:     true,
		Volumes:    true,
		BuildCache: false,
	})
}

// PruneSelective prunes selected Docker resource categories and aggregates reclaimed space.
func (e *Engine) PruneSelective(ctx context.Context, opts domain.PruneOptions) (domain.PruneResult, error) {
	targets := []struct {
		enabled bool
		path    string
		label   string
	}{
		{opts.Containers, "/containers/prune", "stopped containers"},
		{opts.Images, "/images/prune", "dangling images"},
		{opts.Volumes, "/volumes/prune", "unused volumes"},
		{opts.BuildCache, "/build/prune", "build cache"},
	}

	var total int64
	var cleaned []string
	for _, t := range targets {
		if !t.enabled {
			continue
		}
		var resp struct {
			SpaceReclaimed int64 `json:"SpaceReclaimed"`
		}
		if err := e.doJSON(ctx, http.MethodPost, t.path, nil, &resp); err != nil {
			return domain.PruneResult{}, err
		}
		total += resp.SpaceReclaimed
		cleaned = append(cleaned, t.label)
	}
	if len(cleaned) == 0 {
		return domain.PruneResult{Summary: "No resource categories selected."}, nil
	}
	return domain.PruneResult{
		SpaceReclaimed: total,
		Summary:        "Pruned " + strings.Join(cleaned, ", ") + ".",
	}, nil
}
