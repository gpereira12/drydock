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
    <a href="docs/ARCHITECTURE.md">Architecture &amp; Decisions</a> •
    <a href="docs/BRAND.md">Brand Guidelines &amp; Assets</a>
  </p>
</div>

**An open-source desktop client for Docker & Colima — built with Wails v3 (Go), Vue 3, and Tailwind CSS v4.**

Drydock gives you a clean, enterprise-grade visual interface over your existing container runtime (Colima on macOS, Docker Engine on Linux, or Docker/WSL2 on Windows) without the memory bloat, licensing restrictions, or proprietary VM lock-in of Docker Desktop.

---

## Why Drydock?

Developers shouldn't have to choose between a **1.5 GB Electron desktop app** and **juggling five terminal tabs** just to inspect logs, check disk usage, or restart a Compose stack.

| Dimension | **Drydock** *(Wails v3 + Vue 3)* | **Docker Desktop** | **Colima (CLI only)** |
| :--- | :--- | :--- | :--- |
| **UI Memory Footprint** | **~45–75 MB** (Native OS WebView) | 500 MB – 2 GB+ (Electron) | 0 MB (Terminal only) |
| **License & Cost** | **100% Open Source (Apache 2.0)** | Paid for larger companies | Open Source (MIT) |
| **Visual Management** | Clean enterprise UI + System Tray | Heavy UI with extensions/upsells | None (manual CLI commands) |
| **Live Disk (`system df`) & Prune** | Visual breakdown + 1-click Prune | Yes (heavy) | `docker system df` / `prune` by hand |
| **Logs & Container Shell** | Searchable logs drawer + shell *(v0.1+)* | Yes | Multiple terminal tabs |
| **Compose Stacks** | Auto-grouped by project | Yes | Manual CLI per directory |
| **Runtime Freedom** | Works with Colima, Linux Docker, WSL2 | Locked to its own VM | macOS / Linux VM only |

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
- [ ] Remote Docker hosts over SSH (`ssh://`)
- [ ] Podman socket support
- [ ] Network topology & port-conflict detector
- [ ] Per-group MCP security policies

---

## License

Licensed under the [Apache License 2.0](LICENSE).
