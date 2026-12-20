package docker

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	validSSHUser = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	validSSHHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
)

// SSHEndpoint is a strictly validated ssh:// target.
type SSHEndpoint struct {
	Raw  string
	User string
	Host string
	Port string
}

// ValidateSSHHost parses and strictly validates an ssh://[user@]host[:port] URI.
// Rejects option injection (leading '-'), whitespace, shell metacharacters, and invalid ports.
func ValidateSSHHost(raw string) (SSHEndpoint, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "ssh://") {
		return SSHEndpoint{}, fmt.Errorf("SSH host must start with ssh://")
	}
	if strings.ContainsAny(trimmed, " \t\r\n;|&$`\\\"'<>") {
		return SSHEndpoint{}, fmt.Errorf("SSH host contains forbidden characters")
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return SSHEndpoint{}, fmt.Errorf("invalid SSH URI: %w", err)
	}
	if u.Path != "" && u.Path != "/" {
		return SSHEndpoint{}, fmt.Errorf("SSH URI must not contain a path")
	}

	host := u.Hostname()
	if host == "" || strings.HasPrefix(host, "-") || !validSSHHost.MatchString(host) {
		return SSHEndpoint{}, fmt.Errorf("invalid SSH hostname: %q", host)
	}

	user, err := validateSSHUser(u.User)
	if err != nil {
		return SSHEndpoint{}, err
	}
	port, err := validateSSHPort(u.Port())
	if err != nil {
		return SSHEndpoint{}, err
	}

	return SSHEndpoint{Raw: trimmed, User: user, Host: host, Port: port}, nil
}

func validateSSHUser(u *url.Userinfo) (string, error) {
	if u == nil {
		return "", nil
	}
	user := u.Username()
	if user != "" && (strings.HasPrefix(user, "-") || !validSSHUser.MatchString(user)) {
		return "", fmt.Errorf("invalid SSH username: %q", user)
	}
	return user, nil
}

func validateSSHPort(port string) (string, error) {
	if port == "" {
		return "", nil
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return "", fmt.Errorf("invalid SSH port: %q", port)
	}
	return port, nil
}

// SSHTunnelManager maintains a single loopback-only SSH tunnel to a remote Docker socket.
type SSHTunnelManager struct {
	mu      sync.Mutex
	rawHost string
	local   string
	cancel  context.CancelFunc
	cmd     *exec.Cmd
}

// ValidateRemoteSocket validates an optional remote Unix socket path (defaults to /var/run/docker.sock).
func ValidateRemoteSocket(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "/var/run/docker.sock", nil
	}
	if !strings.HasPrefix(s, "/") || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\r\n;|&$`\\\"'<>") {
		return "", fmt.Errorf("invalid remote socket path: %q", raw)
	}
	return s, nil
}

// EnsureTunnel opens (or reuses) a 127.0.0.1 ephemeral tunnel to the remote Docker socket.
func (m *SSHTunnelManager) EnsureTunnel(rawHost string) (string, error) {
	ep, err := ValidateSSHHost(rawHost)
	if err != nil {
		return "", err
	}

	remoteSock := resolveRemoteSocket(ep.Raw)

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.rawHost == ep.Raw && m.local != "" && m.cmd != nil && m.cmd.Process != nil {
		return m.local, nil
	}
	m.closeLocked()

	localAddr, err := allocateLoopbackAddr()
	if err != nil {
		return "", err
	}

	target := ep.Host
	if ep.User != "" {
		target = ep.User + "@" + ep.Host
	}

	args := buildSSHArgs(localAddr, remoteSock, ep.Port, target)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "ssh", args...)
	if err := cmd.Start(); err != nil {
		cancel()
		return "", fmt.Errorf("failed to start ssh tunnel: %w", err)
	}

	if waitLoopbackReady(localAddr, 4*time.Second) {
		m.rawHost = ep.Raw
		m.local = "tcp://" + localAddr
		m.cancel = cancel
		m.cmd = cmd
		return m.local, nil
	}

	cancel()
	_ = cmd.Wait()
	return "", fmt.Errorf("SSH tunnel to %s timed out (verify SSH key access and remote /var/run/docker.sock)", target)
}

func resolveRemoteSocket(rawHost string) string {
	for _, saved := range ListSavedRemoteHosts() {
		if saved.Host == rawHost && saved.RemoteSocket != "" {
			if validSock, err := ValidateRemoteSocket(saved.RemoteSocket); err == nil {
				return validSock
			}
			break
		}
	}
	return "/var/run/docker.sock"
}

func allocateLoopbackAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("failed to allocate loopback port: %w", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr, nil
}

func buildSSHArgs(localAddr, remoteSock, port, target string) []string {
	args := []string{
		"-N", "-T",
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ConnectTimeout=8",
		"-o", "StrictHostKeyChecking=accept-new",
		"-L", localAddr + ":" + remoteSock,
	}
	if port != "" {
		args = append(args, "-p", port)
	}
	return append(args, "--", target)
}

func waitLoopbackReady(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

// Close terminates any active SSH tunnel.
func (m *SSHTunnelManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeLocked()
}

func (m *SSHTunnelManager) closeLocked() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	if m.cmd != nil {
		_ = m.cmd.Wait()
		m.cmd = nil
	}
	m.rawHost = ""
	m.local = ""
}
