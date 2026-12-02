package terminal

import (
	"net/http"
	"strings"
	"testing"
)

func TestBridgeRejectsInvalidToken(t *testing.T) {
	b, err := StartBridge()
	if err != nil {
		t.Fatalf("StartBridge() error = %v", err)
	}

	httpURL := "http://" + b.addr + "/ws?token=wrong&container=abc"
	resp, err := http.Get(httpURL)
	if err != nil {
		t.Fatalf("http.Get() error = %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}

	sess := b.SessionFor("abc")
	if !strings.Contains(sess.URL, "ws://127.0.0.1:") || !strings.Contains(sess.URL, "container=abc") {
		t.Fatalf("unexpected SessionFor URL: %s", sess.URL)
	}
}
