<div align="center">
  <img src="docs/brand/drydock-icon.png" alt="Drydock Icon" width="96" height="96" />
  <h1>Drydock</h1>
  <p><strong>Lightweight container control, minus the bloat.</strong></p>
  <p>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-38BDF8.svg?style=flat-square" alt="Apache 2.0 License" /></a>
    <img src="https://img.shields.io/badge/Wails-v3-0284C7.svg?style=flat-square" alt="Wails v3" />
    <img src="https://img.shields.io/badge/Vue-3-42b883.svg?style=flat-square" alt="Vue 3" />
    <img src="https://img.shields.io/badge/Tailwind_CSS-v4-38BDF8.svg?style=flat-square" alt="Tailwind CSS v4" />
  </p>
  <p>
    <a href="docs/COMPARISON.md">Why Drydock? (Comparison)</a> •
    <a href="docs/ARCHITECTURE.md">Architecture &amp; Decisions</a> •
    <a href="docs/BRAND.md">Brand Guidelines</a>
  </p>
</div>

**An open-source, cross-platform desktop client for Docker & Colima — built with Wails v3 (Go), Vue 3, and Tailwind CSS v4.**

Drydock gives you a fast, enterprise-grade visual interface (~45–75 MB RAM) over your existing container runtime (**Colima** on macOS, **Docker Engine** on Linux, or **WSL2 / Named Pipe** on Windows) — with custom container groups, live CPU/RAM telemetry, embedded `xterm.js` terminal, Dockerfile/Compose builds, selective Build Cache prune, and a built-in **MCP server** for AI agents.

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

---

## How to Use Drydock

1. **Containers & Grouping (`Stack` | `Image` | `Custom`):**
   - Switch grouping modes in the top bar or click **New Group** to create custom folders with auto-match rules (e.g. `redis, postgres, nginx`).
   - Use **Start All / Stop All / Restart All** on any group header to manage multiple services together.
   - Click **+ New Container** to spin up any image with automatic *Smart Pull*.
   - Click the **Hammer (Rebuild)** icon on any Compose container to rebuild that single service (`--no-deps`) with live BuildKit output.
2. **Logs, Interactive Shell & Inspect:**
   - Click the **Terminal** or **Inspect** icon on a container to open the slide-over drawer with **Logs**, embedded **`xterm.js` Terminal**, and **Inspect** (with automatic secret masking for `PASSWORD`/`SECRET`/`TOKEN` env vars).
3. **Storage & Selective Maintenance:**
   - Open **Storage & Prune** to inspect `/system/df`, selectively prune **Stopped Containers**, **Dangling Images**, **Unused Volumes**, or **Build Cache**, or delete individual images and volumes.
4. **Keyboard-First (`Cmd+K` / `Ctrl+K`) & Multi-Language (`EN` / `PT` / `ES`):**
   - Press `Cmd+K` (`Ctrl+K` on Windows/Linux) anywhere to jump between views, open container logs/shell, or copy your MCP config.
   - Switch between **English**, **Português**, and **Español** directly from the sidebar.

---

## Architecture

Drydock follows **Clean Architecture (Policy vs. Detail)** so the UI never couples directly to Docker's wire protocol or a specific VM provider:

```text
├── main.go                       # Wails v3 app wiring, main window & native System Tray
├── internal/
│   ├── domain/                   # Pure interfaces (ContainerEngine, RuntimeManager) & DTOs
│   ├── docker/                   # Socket auto-discovery + Docker Engine REST API client
│   ├── runtime/                  # Safe Colima lifecycle wrapper (status / start / stop)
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

- Remove `--read-only` to allow AI agents to start/stop/restart containers and custom groups (`drydock_container_action`, `drydock_group_action`).
- Available read tools: `drydock_runtime_status`, `drydock_list_containers`, `drydock_list_groups`, `drydock_get_logs`, `drydock_disk_usage`.

---

## Roadmap

### Shipped (`v0.4.0`)
- [x] Auto-discovery & live switcher for Colima, Docker Contexts, Linux, and Windows sockets
- [x] Containers grouped by Docker Compose stack, Image namespace, or Custom User Groups (`Start`/`Stop`/`Restart` individual & batch)
- [x] Create Container modal with Smart Pull (auto-pulls missing images)
- [x] Live CPU & RAM stats per container
- [x] Container Drawer: real-time **Logs**, embedded **Terminal** (`xterm.js`), and **Inspect** (Env Vars with secret masking, Mounts, Networks)
- [x] Visual Dockerfile & Docker Compose **Builds** runner with live BuildKit output and cancellation
- [x] Storage & Maintenance: `/system/df` breakdown, selective **Prune** (including Build Cache), and individual Image & Volume removal
- [x] Command Palette (`Cmd+K` / `Ctrl+K`) & native System Tray
- [x] Built-in MCP Server (`drydock mcp`) with 9 tools, `--read-only` mode, and 1-click Copy MCP Config

### Next (`v1.0+`)
- [ ] Guided 1-click Runtime Onboarding Wizard (auto-setup Colima on macOS, WSL2 Docker on Windows, or native Linux daemon)
- [ ] Remote Docker hosts over SSH (`ssh://`)
- [ ] Podman socket support
- [ ] Network topology & port-conflict detector
- [ ] Per-group MCP security policies

---

## License

Licensed under the [Apache License 2.0](LICENSE).
