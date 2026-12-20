package docker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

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

// ListSavedRemoteHosts reads saved SSH hosts from the user config hosts.json file.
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
