package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func buildSyntheticContainersPayload(count int) []byte {
	items := make([]rawContainer, count)
	for i := 0; i < count; i++ {
		items[i] = rawContainer{
			ID:      fmt.Sprintf("%064x", i+1),
			Names:   []string{fmt.Sprintf("/svc-project-%02d-worker-%03d", i%10, i)},
			Image:   fmt.Sprintf("ghcr.io/drydock/service-%02d:v1.2.%d", i%12, i%5),
			State:   "running",
			Status:  "Up 3 hours (healthy)",
			Created: 1730000000 + int64(i),
			Labels: map[string]string{
				"com.docker.compose.project":             fmt.Sprintf("stack-%02d", i%10),
				"com.docker.compose.service":             fmt.Sprintf("worker-%03d", i),
				"com.docker.compose.project.working_dir": "/workspace/apps/stack",
				"com.docker.compose.project.config_files": "/workspace/apps/stack/compose.yml,/workspace/apps/stack/compose.override.yml",
			},
			Ports: []rawPort{
				{PublicPort: uint16(8000 + (i % 1000)), PrivatePort: 8080, Type: "tcp"},
				{PublicPort: uint16(9000 + (i % 1000)), PrivatePort: 9090, Type: "tcp"},
			},
		}
		items[i].NetworkSettings.Networks = map[string]any{
			"frontend": map[string]any{},
			"backend":  map[string]any{},
		}
	}
	payload, _ := json.Marshal(items)
	return payload
}

func TestEngineConcurrentScale500(t *testing.T) {
	payload := buildSyntheticContainersPayload(500)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/containers/json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(payload)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	ctx := context.Background()

	const workers = 10
	var wg sync.WaitGroup
	wg.Add(workers)
	errs := make(chan error, workers)

	for g := 0; g < workers; g++ {
		go func() {
			defer wg.Done()
			list, err := eng.ListContainers(ctx)
			if err != nil {
				errs <- err
				return
			}
			if len(list) != 500 {
				errs <- fmt.Errorf("got %d containers, want 500", len(list))
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent ListContainers(500) failed: %v", err)
	}
}

func benchmarkListContainersN(b *testing.B, count int) {
	payload := buildSyntheticContainersPayload(count)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	eng := NewEngine(srv.URL)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		list, err := eng.ListContainers(ctx)
		if err != nil || len(list) != count {
			b.Fatalf("ListContainers(%d) = (%d, %v)", count, len(list), err)
		}
	}
}

func BenchmarkListContainers50(b *testing.B)  { benchmarkListContainersN(b, 50) }
func BenchmarkListContainers200(b *testing.B) { benchmarkListContainersN(b, 200) }
func BenchmarkListContainers500(b *testing.B) { benchmarkListContainersN(b, 500) }
