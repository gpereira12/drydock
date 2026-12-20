package terminal

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestBridgeAuthLoopbackAndHandshake(t *testing.T) {
	b, err := StartBridge()
	if err != nil {
		t.Fatalf("StartBridge() error = %v", err)
	}

	if !strings.HasPrefix(b.addr, "127.0.0.1:") {
		t.Fatalf("SECURITY FAILURE: bridge bound to %q, must bind strictly to 127.0.0.1", b.addr)
	}
	if len(b.token) != 64 {
		t.Fatalf("expected 256-bit hex token (64 chars), got len=%d", len(b.token))
	}

	resp, err := http.Get("http://" + b.addr + "/ws?token=wrong&container=abc")
	if err != nil {
		t.Fatalf("http.Get() error = %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}

	missingResp, err := http.Get("http://" + b.addr + "/ws?token=" + b.token)
	if err != nil {
		t.Fatalf("http.Get(missing container) error = %v", err)
	}
	_ = missingResp.Body.Close()
	if missingResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", missingResp.StatusCode)
	}

	sess := b.SessionFor("abc")
	if !strings.Contains(sess.URL, "ws://127.0.0.1:") || !strings.Contains(sess.URL, "container=abc") || sess.Token != b.token {
		t.Fatalf("unexpected SessionFor: %+v", sess)
	}

	// Verify authenticated WebSocket upgrade + PTY resize/IO with a fake docker binary.
	binDir := t.TempDir()
	fakeDocker := filepath.Join(binDir, "docker")
	if err := os.WriteFile(fakeDocker, []byte("#!/bin/sh\necho 'ready-pty'\nread line\necho \"got:$line\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, sess.URL, nil)
	if err != nil {
		t.Fatalf("websocket.Dial() error = %v", err)
	}
	defer func() { _ = conn.CloseNow() }()

	_ = conn.Write(ctx, websocket.MessageText, []byte("\x00resize:90,32"))
	_ = conn.Write(ctx, websocket.MessageText, []byte("ping\n"))

	var combined strings.Builder
	for !strings.Contains(combined.String(), "got:ping") {
		_, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		combined.Write(data)
	}
	if !strings.Contains(combined.String(), "ready-pty") || !strings.Contains(combined.String(), "got:ping") {
		t.Fatalf("unexpected PTY WebSocket output: %q", combined.String())
	}
}
