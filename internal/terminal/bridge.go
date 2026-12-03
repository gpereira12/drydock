package terminal

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"drydock/internal/domain"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/coder/websocket"
)

// Bridge hosts an authenticated localhost WebSocket server bridging xterm.js to `docker exec`.
type Bridge struct {
	addr  string
	token string
}

// StartBridge starts the local WebSocket server on 127.0.0.1 with an ephemeral 256-bit token.
func StartBridge() (*Bridge, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	b := &Bridge{
		addr:  ln.Addr().String(),
		token: token,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", b.handleWS)

	go func() {
		_ = http.Serve(ln, mux)
	}()

	return b, nil
}

// SessionFor returns the authenticated WebSocket URL for the given container ID.
func (b *Bridge) SessionFor(containerID string) domain.TerminalSession {
	q := url.Values{}
	q.Set("token", b.token)
	q.Set("container", containerID)
	return domain.TerminalSession{
		URL:   fmt.Sprintf("ws://%s/ws?%s", b.addr, q.Encode()),
		Token: b.token,
	}
}

func (b *Bridge) handleWS(w http.ResponseWriter, r *http.Request) {
	gotToken := r.URL.Query().Get("token")
	if subtle.ConstantTimeCompare([]byte(gotToken), []byte(b.token)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	containerID := strings.TrimSpace(r.URL.Query().Get("container"))
	if containerID == "" {
		http.Error(w, "missing container", http.StatusBadRequest)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Wails WebView origin
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	dockerBin, err := findDockerBinary()
	if err != nil {
		_ = conn.Write(ctx, websocket.MessageText, []byte("\r\n[error] docker CLI not found in PATH or /opt/homebrew/bin\r\n"))
		return
	}

	ps1 := "\x1b[1;32m➜ \x1b[1;36m\\w\x1b[1;35m$(git rev-parse --abbrev-ref HEAD 2>/dev/null | sed 's/.*/ (&)/')\x1b[1;34m ❯ \x1b[0m"
	cmd := exec.CommandContext(
		ctx,
		dockerBin,
		"exec",
		"-i",
		"-e", "TERM=xterm-256color",
		"-e", "PS1="+ps1,
		containerID,
		"sh", "-i",
	)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+":/opt/homebrew/bin:/usr/local/bin")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return
	}

	if err := cmd.Start(); err != nil {
		_ = conn.Write(ctx, websocket.MessageText, []byte(fmt.Sprintf("\r\n[error] failed to exec: %v\r\n", err)))
		return
	}

	pump := func(src io.Reader) {
		buf := make([]byte, 4096)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				if wErr := conn.Write(ctx, websocket.MessageText, buf[:n]); wErr != nil {
					cancel()
					return
				}
			}
			if err != nil {
				return
			}
		}
	}

	go pump(stdout)
	go pump(stderr)

	go func() {
		_ = cmd.Wait()
		cancel()
	}()

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		if _, err := stdin.Write(data); err != nil {
			break
		}
	}
	_ = stdin.Close()
}

func findDockerBinary() (string, error) {
	if p, err := exec.LookPath("docker"); err == nil {
		return p, nil
	}
	for _, candidate := range []string{"/opt/homebrew/bin/docker", "/usr/local/bin/docker"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("docker binary not found")
}
