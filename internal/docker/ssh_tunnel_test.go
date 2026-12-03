package docker

import "testing"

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
