package docker

import (
	"crypto/sha256"
	"drydock/internal/domain"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type dockerConfig struct {
	CurrentContext string `json:"currentContext"`
}

type contextMeta struct {
	Endpoints map[string]struct {
		Host string `json:"Host"`
	} `json:"Endpoints"`
}

// DiscoverSocket resolves the active Docker Engine endpoint in priority order:
// 1. DOCKER_HOST env var
// 2. Active Docker context (~/.docker/config.json)
// 3. Colima default socket (~/.colima/default/docker.sock)
// 4. Standard OS socket (/var/run/docker.sock or //./pipe/docker_engine)
func DiscoverSocket() string {
	if host := strings.TrimSpace(os.Getenv("DOCKER_HOST")); host != "" {
		return host
	}

	home, _ := os.UserHomeDir()
	if home != "" {
		if ctxHost := discoverFromDockerContext(home); ctxHost != "" {
			return ctxHost
		}

		colimaSock := filepath.Join(home, ".colima", "default", "docker.sock")
		if fileExists(colimaSock) {
			return "unix://" + colimaSock
		}
	}

	if runtime.GOOS == "windows" {
		return "npipe:////./pipe/docker_engine"
	}

	if fileExists("/var/run/docker.sock") {
		return "unix:///var/run/docker.sock"
	}

	for _, podmanSock := range podmanSocketPaths(home) {
		if fileExists(podmanSock) {
			return "unix://" + podmanSock
		}
	}

	if home != "" {
		return "unix://" + filepath.Join(home, ".colima", "default", "docker.sock")
	}

	return "unix:///var/run/docker.sock"
}

func podmanSocketPaths(home string) []string {
	var paths []string
	if xdg := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "podman", "podman.sock"))
	}
	if home != "" {
		paths = append(paths,
			filepath.Join(home, ".local", "share", "containers", "podman", "machine", "podman.sock"),
			filepath.Join(home, ".local", "share", "containers", "podman", "machine", "applehv", "podman.sock"),
			filepath.Join(home, ".local", "share", "containers", "podman", "machine", "qemu", "podman.sock"),
		)
	}
	if runtime.GOOS == "linux" {
		if uid := os.Getuid(); uid >= 0 {
			paths = append(paths, filepath.Join("/run/user", strings.TrimSpace(strconvItoa(uid)), "podman", "podman.sock"))
		}
		paths = append(paths, "/run/podman/podman.sock")
	}
	return paths
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func discoverFromDockerContext(home string) string {
	cfgPath := filepath.Join(home, ".docker", "config.json")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return ""
	}

	var cfg dockerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ""
	}

	ctxName := strings.TrimSpace(cfg.CurrentContext)
	if ctxName == "" || ctxName == "default" {
		return ""
	}

	sum := sha256.Sum256([]byte(ctxName))
	hash := hex.EncodeToString(sum[:])
	metaPath := filepath.Join(home, ".docker", "contexts", "meta", hash, "meta.json")
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return ""
	}

	var meta contextMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return ""
	}

	if ep, ok := meta.Endpoints["docker"]; ok && strings.TrimSpace(ep.Host) != "" {
		return strings.TrimSpace(ep.Host)
	}
	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// ListContexts returns discovered Docker contexts and known local sockets.
func ListContexts(activeHost string) []domain.DockerContextInfo {
	seen := make(map[string]struct{})
	var out []domain.DockerContextInfo

	add := func(name, host string) {
		host = strings.TrimSpace(host)
		if host == "" {
			return
		}
		if _, ok := seen[host]; ok {
			return
		}
		seen[host] = struct{}{}
		out = append(out, domain.DockerContextInfo{
			Name:   name,
			Host:   host,
			Active: host == activeHost,
		})
	}

	home, _ := os.UserHomeDir()
	if home != "" {
		metaDir := filepath.Join(home, ".docker", "contexts", "meta")
		if entries, err := os.ReadDir(metaDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				data, err := os.ReadFile(filepath.Join(metaDir, e.Name(), "meta.json"))
				if err != nil {
					continue
				}
				var m struct {
					Name      string `json:"Name"`
					Endpoints map[string]struct {
						Host string `json:"Host"`
					} `json:"Endpoints"`
				}
				if json.Unmarshal(data, &m) == nil {
					if ep, ok := m.Endpoints["docker"]; ok && ep.Host != "" {
						add(m.Name, ep.Host)
					}
				}
			}
		}

		colimaSock := filepath.Join(home, ".colima", "default", "docker.sock")
		if fileExists(colimaSock) {
			add("colima", "unix://"+colimaSock)
		}
	}

	if runtime.GOOS == "windows" {
		add("default (windows)", "npipe:////./pipe/docker_engine")
	} else {
		if fileExists("/var/run/docker.sock") {
			add("default", "unix:///var/run/docker.sock")
		}
		for _, podmanSock := range podmanSocketPaths(home) {
			if fileExists(podmanSock) {
				add("podman", "unix://"+podmanSock)
				break
			}
		}
	}

	for _, rh := range ListSavedRemoteHosts() {
		add(rh.Name+" (ssh)", rh.Host)
	}

	if activeHost != "" {
		add("active", activeHost)
	}
	return out
}
