package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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

	user := ""
	if u.User != nil {
		user = u.User.Username()
		if user != "" && (strings.HasPrefix(user, "-") || !validSSHUser.MatchString(user)) {
			return SSHEndpoint{}, fmt.Errorf("invalid SSH username: %q", user)
		}
	}

	port := u.Port()
	if port != "" {
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			return SSHEndpoint{}, fmt.Errorf("invalid SSH port: %q", port)
		}
	}

	return SSHEndpoint{Raw: trimmed, User: user, Host: host, Port: port}, nil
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

	remoteSock := "/var/run/docker.sock"
	for _, saved := range ListSavedRemoteHosts() {
		if saved.Host == ep.Raw && saved.RemoteSocket != "" {
			if validSock, vErr := ValidateRemoteSocket(saved.RemoteSocket); vErr == nil {
				remoteSock = validSock
			}
			break
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.rawHost == ep.Raw && m.local != "" && m.cmd != nil && m.cmd.Process != nil {
		return m.local, nil
	}
	m.closeLocked()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("failed to allocate loopback port: %w", err)
	}
	localAddr := ln.Addr().String()
	_ = ln.Close()

	target := ep.Host
	if ep.User != "" {
		target = ep.User + "@" + ep.Host
	}

	args := []string{
		"-N", "-T",
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ConnectTimeout=8",
		"-o", "StrictHostKeyChecking=accept-new",
		"-L", localAddr + ":" + remoteSock,
	}
	if ep.Port != "" {
		args = append(args, "-p", ep.Port)
	}
	args = append(args, "--", target)

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "ssh", args...)
	if err := cmd.Start(); err != nil {
		cancel()
		return "", fmt.Errorf("failed to start ssh tunnel: %w", err)
	}

	// Wait briefly for the loopback forwarder to accept connections.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", localAddr, 150*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			m.rawHost = ep.Raw
			m.local = "tcp://" + localAddr
			m.cancel = cancel
			m.cmd = cmd
			return m.local, nil
		}
		time.Sleep(150 * time.Millisecond)
	}

	cancel()
	_ = cmd.Wait()
	return "", fmt.Errorf("SSH tunnel to %s timed out (verify SSH key access and remote /var/run/docker.sock)", target)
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

// SavedRemoteHost represents a persisted SSH remote Docker host.
type SavedRemoteHost struct {
	Name         string `json:"name"`
	Host         string `json:"host"`
	RemoteSocket string `json:"remoteSocket,omitempty"`
}

func hostsFilePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "drydock", "hosts.json")
}

// ListSavedRemoteHosts reads saved SSH hosts from ~/.config/drydock/hosts.json.
func ListSavedRemoteHosts() []SavedRemoteHost {
	data, err := os.ReadFile(hostsFilePath())
	if err != nil {
		return nil
	}
	var out []SavedRemoteHost
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// SaveRemoteHost validates and persists an SSH remote host with optional remote socket path.
func SaveRemoteHost(name, rawHost, remoteSocket string) ([]SavedRemoteHost, error) {
	ep, err := ValidateSSHHost(rawHost)
	if err != nil {
		return nil, err
	}
	validSock, err := ValidateRemoteSocket(remoteSocket)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = ep.Host
	}

	hosts := ListSavedRemoteHosts()
	updated := false
	for i := range hosts {
		if hosts[i].Host == ep.Raw {
			hosts[i].Name = name
			hosts[i].RemoteSocket = validSock
			updated = true
			break
		}
	}
	if !updated {
		hosts = append(hosts, SavedRemoteHost{Name: name, Host: ep.Raw, RemoteSocket: validSock})
	}
	if err := writeSavedRemoteHosts(hosts); err != nil {
		return nil, err
	}
	return hosts, nil
}

// DeleteRemoteHost removes a persisted SSH remote host by URI.
func DeleteRemoteHost(rawHost string) ([]SavedRemoteHost, error) {
	hosts := ListSavedRemoteHosts()
	var next []SavedRemoteHost
	for _, h := range hosts {
		if h.Host != rawHost {
			next = append(next, h)
		}
	}
	if err := writeSavedRemoteHosts(next); err != nil {
		return nil, err
	}
	return next, nil
}

func writeSavedRemoteHosts(hosts []SavedRemoteHost) error {
	p := hostsFilePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(hosts, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
