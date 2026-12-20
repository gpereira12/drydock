package docker

import (
	"context"
	"drydock/internal/domain"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEngineListContainersAndActions(t *testing.T) {
	var startedID, stoppedID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/version":
			_, _ = w.Write([]byte(`{"Version":"29.5.2"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/containers/json":
			_, _ = w.Write([]byte(`[
				{
					"Id": "1234567890abcdef",
					"Names": ["/api-web-1"],
					"Image": "node:22-alpine",
					"State": "running",
					"Status": "Up 2 hours",
					"Created": 1700000000,
					"Labels": {
						"com.docker.compose.project": "api",
						"com.docker.compose.service": "web"
					},
					"Ports": [{"PublicPort": 3000, "PrivatePort": 3000, "Type": "tcp"}]
				}
			]`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			startedID = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
			stoppedID = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	ctx := context.Background()

	ver, err := eng.Ping(ctx)
	if err != nil || ver != "29.5.2" {
		t.Fatalf("Ping() = (%q, %v), want (29.5.2, nil)", ver, err)
	}

	list, err := eng.ListContainers(ctx)
	if err != nil {
		t.Fatalf("ListContainers() error = %v", err)
	}
	if len(list) != 1 || list[0].Name != "api-web-1" || list[0].ComposeProject != "api" {
		t.Fatalf("unexpected containers: %+v", list)
	}
	if len(list[0].Ports) != 1 || list[0].Ports[0] != "3000:3000/tcp" {
		t.Fatalf("unexpected ports: %+v", list[0].Ports)
	}

	if err := eng.StartContainer(ctx, "1234567890abcdef"); err != nil {
		t.Fatalf("StartContainer() error = %v", err)
	}
	if err := eng.StopContainer(ctx, "1234567890abcdef"); err != nil {
		t.Fatalf("StopContainer() error = %v", err)
	}
	if startedID == "" || stoppedID == "" {
		t.Fatalf("expected start/stop endpoints to be called")
	}
}

func TestEngineLogsDemuxAndDiskUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/abc/logs":
			msg := []byte("hello drydock\n")
			hdr := make([]byte, 8)
			hdr[0] = 1
			binary.BigEndian.PutUint32(hdr[4:8], uint32(len(msg)))
			_, _ = w.Write(hdr)
			_, _ = w.Write(msg)
		case "/system/df":
			_, _ = w.Write([]byte(`{
				"Images": [{"Size": 1000}, {"Size": 2000}],
				"Containers": [{"SizeRw": 500}],
				"Volumes": [{"UsageData": {"Size": 300}}],
				"BuildCache": [{"Size": 200}]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	ctx := context.Background()

	logs, err := eng.ContainerLogs(ctx, "abc", 100)
	if err != nil {
		t.Fatalf("ContainerLogs() error = %v", err)
	}
	if logs != "hello drydock\n" {
		t.Fatalf("ContainerLogs() = %q, want %q", logs, "hello drydock\n")
	}

	du, err := eng.DiskUsage(ctx)
	if err != nil {
		t.Fatalf("DiskUsage() error = %v", err)
	}
	if du.ImagesSize != 3000 || du.ContainersSize != 500 || du.VolumesSize != 300 || du.BuildCacheSize != 200 || du.TotalSize != 4000 {
		t.Fatalf("unexpected DiskUsage: %+v", du)
	}
}

func TestEngineCreateContainerWithSmartPull(t *testing.T) {
	createAttempts := 0
	pulled := false
	started := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/containers/create":
			createAttempts++
			if createAttempts == 1 {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"No such image"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"Id":"new-container-123"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/images/create":
			pulled = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"Pull complete"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/containers/new-container-123/start":
			started = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	id, err := eng.CreateContainer(context.Background(), domain.CreateContainerRequest{
		Name:      "cache-local",
		Image:     "redis:7-alpine",
		Ports:     []domain.PortMapping{{HostPort: "6379", ContainerPort: "6379", Protocol: "tcp"}},
		Env:       []string{"REDIS_APPENDONLY=yes"},
		AutoStart: true,
	})
	if err != nil {
		t.Fatalf("CreateContainer() error = %v", err)
	}
	if id != "new-container-123" || !pulled || !started || createAttempts != 2 {
		t.Fatalf("unexpected state: id=%q pulled=%v started=%v attempts=%d", id, pulled, started, createAttempts)
	}
}

func TestEngineStatsImagesVolumesAndSelectivePrune(t *testing.T) {
	prunedBuild := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/containers/c1/stats":
			_, _ = w.Write([]byte(`{
				"cpu_stats": {"cpu_usage": {"total_usage": 200}, "system_cpu_usage": 1000, "online_cpus": 2},
				"precpu_stats": {"cpu_usage": {"total_usage": 100}, "system_cpu_usage": 500},
				"memory_stats": {"usage": 209715200, "limit": 1073741824, "stats": {"cache": 10485760}}
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/images/json":
			_, _ = w.Write([]byte(`[{"Id":"sha256:abcdef1234567890","RepoTags":["redis:7-alpine"],"Size":4096,"Created":1700000000}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/volumes":
			_, _ = w.Write([]byte(`{"Volumes":[{"Name":"pgdata","Driver":"local","Mountpoint":"/var/lib/docker/volumes/pgdata"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/build/prune":
			prunedBuild = true
			_, _ = w.Write([]byte(`{"SpaceReclaimed":512000}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	ctx := context.Background()

	st, err := eng.ContainerStats(ctx, "c1")
	if err != nil || st.CPUPercent <= 0 || st.MemoryUsage != 199229440 {
		t.Fatalf("ContainerStats() = (%+v, %v)", st, err)
	}

	imgs, err := eng.ListImages(ctx)
	if err != nil || len(imgs) != 1 || imgs[0].ShortID != "abcdef123456" {
		t.Fatalf("ListImages() = (%+v, %v)", imgs, err)
	}

	vols, err := eng.ListVolumes(ctx)
	if err != nil || len(vols) != 1 || vols[0].Name != "pgdata" {
		t.Fatalf("ListVolumes() = (%+v, %v)", vols, err)
	}

	pr, err := eng.PruneSelective(ctx, domain.PruneOptions{BuildCache: true})
	if err != nil || !prunedBuild || pr.SpaceReclaimed != 512000 {
		t.Fatalf("PruneSelective() = (%+v, %v)", pr, err)
	}
}

func TestEngineInspectContainer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/containers/c1/json" {
			_, _ = w.Write([]byte(`{
				"Id": "c1",
				"Name": "/api-1",
				"Created": "2026-12-01T10:00:00Z",
				"Config": {"Image": "node:22", "Env": ["NODE_ENV=production", "API_SECRET=xyz"]},
				"Mounts": [{"Type": "volume", "Source": "/data", "Destination": "/app/data", "RW": true}],
				"NetworkSettings": {"Networks": {"bridge": {"IPAddress": "172.17.0.2", "Gateway": "172.17.0.1"}}}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	info, err := eng.InspectContainer(context.Background(), "c1")
	if err != nil {
		t.Fatalf("InspectContainer() error = %v", err)
	}
	if info.Name != "api-1" || len(info.Env) != 2 || len(info.Mounts) != 1 || len(info.Networks) != 1 {
		t.Fatalf("unexpected inspect result: %+v", info)
	}
	if info.Env[0] != "NODE_ENV=production" {
		t.Fatalf("expected non-sensitive env preserved, got %q", info.Env[0])
	}
	if info.Env[1] != "API_SECRET="+maskedEnvPlaceholder {
		t.Fatalf("expected API_SECRET masked by default, got %q", info.Env[1])
	}
}
