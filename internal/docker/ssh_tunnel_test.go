package docker

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestValidateSSHHost_SecurityBattery(t *testing.T) {
	validCases := []string{
		"ssh://ubuntu@192.168.1.20",
		"ssh://dev@mac-mini.local:2222",
		"ssh://prod-server",
		"ssh://admin_1@my-host.example.com:22",
	}
	for _, raw := range validCases {
		if _, err := ValidateSSHHost(raw); err != nil {
			t.Errorf("expected valid SSH host %q, got error: %v", raw, err)
		}
	}

	maliciousCases := []string{
		"",
		"http://evil.com",
		"unix:///var/run/docker.sock",
		"ssh://-oProxyCommand=id@host",
		"ssh://user@-oProxyCommand=id",
		"ssh://user@host;rm -rf /",
		"ssh://user@host$(whoami)",
		"ssh://user@host`id`",
		"ssh://user@host | cat /etc/passwd",
		"ssh://user@host/extra/path",
		"ssh://user@host:99999",
		"ssh://user@host:0",
		"ssh://user@host -L 0.0.0.0:2375:/var/run/docker.sock",
	}
	for _, raw := range maliciousCases {
		if _, err := ValidateSSHHost(raw); err == nil {
			t.Errorf("SECURITY FAILURE: malicious/invalid SSH host %q was accepted", raw)
		}
	}
}

func TestValidateRemoteSocket(t *testing.T) {
	if got, err := ValidateRemoteSocket(""); err != nil || got != "/var/run/docker.sock" {
		t.Fatalf("ValidateRemoteSocket(\"\") = (%q, %v)", got, err)
	}
	if got, err := ValidateRemoteSocket("/run/user/1000/podman/podman.sock"); err != nil || got == "" {
		t.Fatalf("expected valid podman socket, got (%q, %v)", got, err)
	}
	for _, bad := range []string{"relative/path.sock", "/var/run/../etc/passwd", "/tmp/bad sock", "/tmp/bad;id"} {
		if _, err := ValidateRemoteSocket(bad); err == nil {
			t.Errorf("expected error for invalid remote socket %q", bad)
		}
	}
}

func TestRemoteHostPersistenceAndTunnelReject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	saved, err := SaveRemoteHost("", "ssh://dev@buildbox.local:2222", "/run/podman/podman.sock")
	if err != nil || len(saved) != 1 || saved[0].Name != "buildbox.local" {
		t.Fatalf("SaveRemoteHost() = (%+v, %v)", saved, err)
	}
	updated, err := SaveRemoteHost("BuildBox", "ssh://dev@buildbox.local:2222", "")
	if err != nil || len(updated) != 1 || updated[0].Name != "BuildBox" || updated[0].RemoteSocket != "/var/run/docker.sock" {
		t.Fatalf("SaveRemoteHost(update) = (%+v, %v)", updated, err)
	}
	if len(ListSavedRemoteHosts()) != 1 {
		t.Fatalf("expected 1 persisted remote host")
	}
	if _, err := SaveRemoteHost("Bad", "ssh://-oProxyCommand=evil", ""); err == nil {
		t.Fatal("expected SaveRemoteHost to reject malicious SSH host")
	}

	remaining, err := DeleteRemoteHost("ssh://dev@buildbox.local:2222")
	if err != nil || len(remaining) != 0 {
		t.Fatalf("DeleteRemoteHost() = (%+v, %v)", remaining, err)
	}

	var mgr SSHTunnelManager
	if _, err := mgr.EnsureTunnel("ssh://bad;rm"); err == nil {
		t.Fatal("expected EnsureTunnel to reject malicious host")
	}
	mgr.Close()
}

func TestSSHTunnelHelpersLoopbackAndArgs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	_, _ = SaveRemoteHost("Podman", "ssh://dev@podman.local:2200", "/run/user/1000/podman/podman.sock")

	if got := resolveRemoteSocket("ssh://dev@podman.local:2200"); got != "/run/user/1000/podman/podman.sock" {
		t.Fatalf("resolveRemoteSocket() = %q", got)
	}
	if got := resolveRemoteSocket("ssh://unknown"); got != "/var/run/docker.sock" {
		t.Fatalf("resolveRemoteSocket(default) = %q", got)
	}

	addr, err := allocateLoopbackAddr()
	if err != nil || !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("allocateLoopbackAddr() = (%q, %v)", addr, err)
	}

	args := buildSSHArgs(addr, "/var/run/docker.sock", "2200", "dev@podman.local")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-L "+addr+":/var/run/docker.sock") || !strings.Contains(joined, "-- dev@podman.local") {
		t.Fatalf("unexpected SSH args: %v", args)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, _ := ln.Accept()
		if conn != nil {
			_ = conn.Close()
		}
	}()
	if !waitLoopbackReady(ln.Addr().String(), 500*time.Millisecond) {
		t.Fatal("expected waitLoopbackReady to succeed against active loopback listener")
	}
	_ = ln.Close()
}
