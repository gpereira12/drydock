<div align="center">
  <h1>
    <img src="docs/brand/drydock-icon.png" alt="Drydock Icon" width="48" height="48" align="absmiddle" />
    &nbsp;Drydock
  </h1>
  <h3>Lightweight container control, minus the bloat.</h3>
  <p>
    <img src="docs/brand/drydock-hero-banner.png" alt="Drydock — Lightweight Desktop Client for Docker, Colima &amp; Podman" width="100%" />
  </p>
  <p>
    <strong>Links:</strong>
    <a href="docs/COMPARISON.md">Why Drydock?</a> •
    <a href="docs/ARCHITECTURE.md">Architecture</a> •
    <a href="docs/BRAND.md">Brand Guidelines</a> •
    <a href="https://github.com/gpereira12/drydock/releases">Releases</a>
  </p>
  <p>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-38BDF8.svg?style=flat-square" alt="Apache 2.0 License" /></a>
    <img src="https://img.shields.io/badge/Wails-v3-0284C7.svg?style=flat-square" alt="Wails v3" />
    <img src="https://img.shields.io/badge/Vue-3-42b883.svg?style=flat-square" alt="Vue 3" />
    <img src="https://img.shields.io/badge/Tailwind_CSS-v4-38BDF8.svg?style=flat-square" alt="Tailwind CSS v4" />
    <a href="https://github.com/sponsors/gpereira12"><img src="https://img.shields.io/badge/Sponsor-EA4AAA?style=flat-square&logo=github-sponsors&logoColor=white" alt="Sponsor on GitHub" /></a>
  </p>
</div>

**An open-source, cross-platform desktop client for Docker, Colima & Podman — built with Wails v3 (Go), Vue 3, and Tailwind CSS v4.**

Drydock gives you a fast, lightweight visual interface (~45–75 MB RAM) over your existing container runtime (**Colima** on macOS, **Docker Engine / Podman** on Linux, **WSL2 / Named Pipe** on Windows, and **`ssh://` remote hosts**) — with custom container groups (**Universes**), a 2D connectivity map, live CPU/RAM telemetry, live log filtering, embedded `xterm.js` PTY terminal, Dockerfile/Compose builds, selective Build Cache prune, opt-in **Extensions** (**Dockwatch** for local dev servers/ports & Android/iOS emulators, plus **Git Worktrees**), and a built-in **MCP server** with per-group security policies.

> Curious how Drydock compares to **Docker Desktop**, **OrbStack**, and **Colima CLI**? See **[docs/COMPARISON.md](docs/COMPARISON.md)**.

---

## Screenshots

### Containers & Grouping
<p align="center">
  <img src="docs/screenshots/containers-list.png" alt="Drydock Containers View" width="100%" />
</p>

### 2D Connectivity Map (Opt-in, Lazy-Loaded SVG)
Visualize how **Localhost ports**, **Containers** (grouped by `Stack`, `Image`, or `Custom`), and **Docker Networks** connect in real time — with GPU-animated traffic lines and zero heavy canvas/WebGL overhead.
<p align="center">
  <img src="docs/screenshots/containers-map-2d.png" alt="Drydock 2D Connectivity Map" width="100%" />
</p>

### Container Inspect (Sub-tabs, Instant Search & Secret Masking)
<p align="center">
  <img src="docs/screenshots/inspect-drawer.png" alt="Drydock Container Inspect Drawer" width="100%" />
</p>

### Storage & Selective Maintenance
<p align="center">
  <img src="docs/screenshots/storage-prune.png" alt="Drydock Storage &amp; Maintenance View" width="100%" />
</p>

### Dockwatch — Local Dev Servers, Emulators & Git Worktrees (Opt-in Extension)
<p align="center">
  <img src="docs/screenshots/dockwatch.png" alt="Drydock Dockwatch View" width="100%" />
</p>

---

## How to Use Drydock

1. **Containers, Groups & Universes (`Stack` | `Image` | `Custom`):**
   - Switch grouping modes in the top bar or click **New Group** to create custom folders with auto-match rules (e.g. `redis, postgres, nginx`) and optional **Project Root Folders (`rootDirs`)** to turn any group into a **Universe** that unifies its containers, local dev servers, and Git worktrees.
   - Use **Start All / Stop All / Restart All** on any group header to manage multiple services together.
   - Click **+ New Container** to spin up any image with automatic *Smart Pull*.
   - Click the **Hammer (Rebuild)** icon on any Compose container to rebuild that single service (`--no-deps`) with live BuildKit output.
2. **Opt-in Extensions Catalog (Zero Overhead by Default):**
   - Open **Settings → Extensions** to enable **Dockwatch** or **Git Worktrees** on demand. Both are **disabled by default** (persisted in `~/.config/drydock/extensions.json`), so Drydock runs zero host/Git scans and loads zero extra UI chunks unless you opt in.
3. **Dockwatch (Local Dev Servers, TCP Ports & Emulators) + Git Worktrees:**
   - **Ports & Servers:** Inspect listening TCP dev servers with PID, RAM, working directory, and **Universe** badge — **Open in Browser** or **Stop** safely with confirmation.
   - **Emulators:** View and stop running **Android** (`adb`) emulators and **iOS** (`xcrun simctl`) simulators.
   - **Git Worktrees:** Browse worktrees discovered under your Universe `rootDirs` (branch, path, `Main` and dirty-file badges) and remove secondary worktrees cleanly (main worktrees are protected).
4. **Logs, Interactive Shell & Inspect:**
   - Click the **Terminal** or **Inspect** icon on a container to open the slide-over drawer with **Logs**, embedded **`xterm.js` Terminal**, and **Inspect** (with automatic secret masking for `PASSWORD`/`SECRET`/`TOKEN` env vars).
5. **Storage & Selective Maintenance:**
   - Open **Storage & Prune** to inspect `/system/df`, selectively prune **Stopped Containers**, **Dangling Images**, **Unused Volumes**, or **Build Cache**, or delete individual images and volumes.
6. **Keyboard-First (`Cmd+K` / `Ctrl+K`) & Multi-Language (`EN` / `PT` / `ES`):**
   - Press `Cmd+K` (`Ctrl+K` on Windows/Linux) anywhere to jump between views, open container logs/shell, or copy your MCP config.
   - Switch between **English**, **Português**, and **Español** directly from the sidebar.

---

## Architecture

Drydock follows **Clean Architecture (Policy vs. Detail)** so the UI never couples directly to Docker's wire protocol or a specific VM provider:

```text
├── main.go                       # Wails v3 app wiring, main window & native System Tray
├── internal/
│   ├── domain/                   # Pure interfaces (ContainerEngine, RuntimeManager) & DTOs
│   ├── docker/                   # Socket auto-discovery, Docker/Podman REST client & SSH tunnels
│   ├── runtime/                  # Safe Colima lifecycle wrapper (status / start / stop)
│   ├── builds/                   # BuildKit / Docker Compose runner
│   ├── groups/                   # Custom groups (Universes) & SSH hosts JSON stores
│   ├── extensions/               # Opt-in Extensions Catalog store (disabled by default)
│   ├── dockwatch/                # Local TCP dev servers/ports & Android/iOS emulators
│   ├── worktrees/                # Git worktree discovery & safe secondary removal
│   ├── terminal/                 # Ephemeral localhost WebSocket PTY bridge
│   ├── mcp/                      # Built-in stdio MCP server + per-group policy engine
│   └── services/                 # Wails v3 typed RPC service exposed to Vue
└── frontend/                     # Vue 3 + TypeScript + Tailwind CSS v4 + Wails bindings
```

### Socket Auto-Discovery Order
1. `DOCKER_HOST` environment variable
2. Active Docker context in `~/.docker/config.json`
3. Colima default socket (`~/.colima/default/docker.sock`)
4. Standard system socket (`/var/run/docker.sock` or `//./pipe/docker_engine` on Windows)

---

## Install

### Option 1: Homebrew (macOS — Recommended)
Once published to your tap:
```bash
brew tap gpereira12/tap
brew install --cask drydock
```
*(See [`docs/homebrew-cask.rb`](docs/homebrew-cask.rb) for the tap template.)*

### Option 2: GitHub Releases (macOS, Windows, Linux)
Download the latest archive from the **Releases** page.

> **macOS note (unsigned open-source build):** Drydock is not notarized with an Apple Developer certificate yet. If macOS Gatekeeper warns on first launch, right-click `Drydock.app` → **Open**, or run:
> ```bash
> xattr -cr /Applications/Drydock.app
> ```

### Option 3: Build from Source
See [Development Quickstart](#development-quickstart) below.

---

## Development Quickstart

### Prerequisites
- **Go** 1.26+
- **Node.js** 20+ & **npm**
- **Wails v3 CLI**:
  ```bash
  go install github.com/wailsapp/wails/v3/cmd/wails3@latest
  ```
- A running container runtime (e.g., `colima start`, native Linux `dockerd`, or WSL2 Docker).

### Run in Development Mode
```bash
wails3 dev
```

### Run Tests & Build
```bash
# Backend checks
go vet ./...
go test -v ./...

# Frontend checks
cd frontend
npx vue-tsc --noEmit
npm run build
```

---

## MCP Server (AI Agent Integration)

Drydock ships with a built-in **Model Context Protocol (MCP)** stdio server inside the same binary — no separate installation or hosting required.

Add it to **Cursor**, **Antigravity**, or **Claude Desktop**:

```json
{
  "mcpServers": {
    "drydock": {
      "command": "/path/to/drydock",
      "args": ["mcp", "--read-only"]
    }
  }
}
```

- Remove `--read-only` to allow AI agents to start/stop/restart containers and custom groups (`drydock_container_action`, `drydock_group_action`, `drydock_create_container`, `drydock_start_build`) or clean up local dev servers in a Universe (`drydock_universe_cleanup`).
- Available read/preflight tools: `drydock_runtime_status`, `drydock_list_containers`, `drydock_list_groups`, `drydock_get_logs`, `drydock_disk_usage`, and `drydock_dockwatch_list` (preflight listing of local TCP dev servers, running emulators, and Git worktrees, optionally filtered by `universe`).
- **Per-group MCP policies (`read-write` | `read-only` | `deny`):** `drydock_dockwatch_list` excludes `deny` groups, and `drydock_universe_cleanup` refuses `--read-only` mode as well as any `read-only` or `deny` Universe group.

---

## Support Drydock

Drydock is **100% free and open-source** (Apache 2.0) with no telemetry or paid tiers.
If Drydock saves you RAM and time every day, consider sponsoring the project on GitHub — donations directly help fund an **Apple Developer membership (\$99/yr)** so future macOS releases can be officially notarized without Gatekeeper warnings:

<a href="https://github.com/sponsors/gpereira12">
  <img src="https://img.shields.io/badge/Sponsor_on_GitHub-Support_Drydock-EA4AAA?style=for-the-badge&logo=github-sponsors&logoColor=white" alt="Sponsor Drydock on GitHub" />
</a>

---

## License

Licensed under the [Apache License 2.0](LICENSE).
