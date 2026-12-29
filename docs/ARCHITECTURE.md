# Drydock — Architecture & Engineering Choices

This document explains **how Drydock is built** and **why each architectural and technical choice was made** across the backend, frontend, transport, terminal, and AI integration layers.

---

## 1. High-Level Architecture (Clean Architecture — Policy vs. Detail)

Drydock separates **Core Domain Contracts (Policy)** from **Infrastructure & UI Delivery (Detail)**. The exact same Go core powers both the **Desktop GUI (Wails v3)** and the **AI Agent MCP Server (`drydock mcp`)** with zero duplicated business logic.

```mermaid
flowchart TB
    classDef ui fill:#1e1b4b,stroke:#818cf8,stroke-width:2px,color:#eef2ff
    classDef delivery fill:#0f172a,stroke:#38bdf8,stroke-width:2px,color:#f0f9ff
    classDef domain fill:#064e3b,stroke:#22c55e,stroke-width:2px,color:#ecfdf5
    classDef adapter fill:#451a03,stroke:#f59e0b,stroke-width:2px,color:#fffbeb

    subgraph Delivery ["Delivery Layer"]
        VUE["Vue 3 + TypeScript + Tailwind v4\n(Native OS WebView • Lazy 2D Map & Dockwatch)"]:::ui
        RPC["Wails v3 RPC + Events\n(internal/services)"]:::delivery
        MCP["MCP stdio Server + Policy Engine\n(internal/mcp — drydock mcp)"]:::delivery
        WS["Local WebSocket Terminal Bridge\n(internal/terminal — 127.0.0.1 + 256-bit token)"]:::delivery
    end

    subgraph Core ["Core Domain (Policy)"]
        PORTS["Interfaces & DTOs\n(internal/domain)"]:::domain
    end

    subgraph Adapters ["Infrastructure Adapters (Detail)"]
        DOCKER["Docker / Podman REST Client + Discovery\n+ Loopback SSH Tunnel Manager (internal/docker)"]:::adapter
        RUNTIME["Colima CLI & 1-Click Onboarding\n(internal/runtime)"]:::adapter
        BUILDS["BuildKit / Compose Runner\n(internal/builds)"]:::adapter
        GROUPS["Local JSON Stores (groups.json / hosts.json)\n(internal/groups)"]:::adapter
        EXT["Opt-in Extensions, Dockwatch & Worktrees\n(internal/extensions, dockwatch, worktrees)"]:::adapter
    end

    VUE <-->|"Typed Bindings & Events"| RPC
    VUE <-->|"Ephemeral Token WS"| WS
    RPC --> PORTS
    MCP --> PORTS
    PORTS --> DOCKER
    PORTS --> RUNTIME
    PORTS --> BUILDS
    PORTS --> GROUPS
    PORTS --> EXT
```

---

## 2. Why Each Technology & Pattern Was Chosen

### Wails v3 (Go) instead of Electron
- **How it works:** Renders the Vue 3 UI inside the OS-native WebView (`WKWebView` on macOS, `WebView2` on Windows, `WebKitGTK 6.0` on Linux) backed by a compiled Go binary.
- **Why:** Keeps memory usage around **~45–75 MB RAM** (vs. 500 MB–2 GB in Electron), aligns natively with the Go container ecosystem (Docker, Colima, Lima, BuildKit), and provides native System Tray, OS file dialogs, and generated TypeScript bindings out of the box.

### Vue 3 + Tailwind CSS v4 + Opt-in Lazy SVG 2D Map
- **How it works:** Composition API with strict TypeScript, theme tokens (`System | Light | Dark`), zero-bloat typed i18n (`EN | PT-BR | ES`), and an opt-in **2D Connectivity Map** (`ContainersMapView.vue`) loaded asynchronously via `defineAsyncComponent`.
- **Why:**
  - Vue's fine-grained Proxy reactivity updates live CPU/RAM telemetry without re-rendering unrelated subtrees.
  - The 2D Connectivity Map uses **pure SVG + GPU-composited CSS dash animations** (`~3.3 kB` gzipped, loaded only when opened) instead of a heavy WebGL/Canvas graph library, keeping idle RAM and CPU near zero.

### Pure Go Stdlib HTTP Client instead of Docker's Go SDK
- **How it works:** `internal/docker/engine.go` talks directly to the Docker/Podman REST API over `net/http` with custom dialers for Unix sockets, Windows Named Pipes (`go-winio`), and local SSH tunnels.
- **Why:** Avoids dozens of transitive dependencies and module conflicts from Docker's official SDK, compiles in ~2 seconds, is trivially testable with `net/http/httptest`, and works seamlessly with **Podman** (which exposes a Docker-compatible REST API).

### Multi-Runtime Discovery & Loopback-Only SSH Remote Hosts
- **How it works:**
  1. `DOCKER_HOST` environment variable
  2. Active Docker context (`~/.docker/config.json`)
  3. Colima (`~/.colima/default/docker.sock`)
  4. Standard Docker socket (`/var/run/docker.sock` or `//./pipe/docker_engine` on Windows)
  5. Podman sockets (macOS Podman Machine, Linux rootless `/run/user/$UID/podman/podman.sock`, and rootful `/run/podman/podman.sock`)
  6. Saved **SSH Remote Hosts** (`ssh://[user@]host[:port]` in `~/.config/drydock/hosts.json`)
- **Why:** Zero-config local experience, plus remote host management without ever exposing unencrypted Docker TCP port `2375`. SSH tunnels bind strictly to `127.0.0.1:<ephemeral-port>`, validate URIs against option/command injection, and terminate cleanly on context switch.

### Localhost WebSocket Terminal Bridge (`xterm.js`)
- **How it works:** `internal/terminal/bridge.go` binds an ephemeral WebSocket server on `127.0.0.1` protected by a 256-bit random session token, bridging `xterm.js` to the container's interactive shell.
- **Why:** Keeps interactive PTY streams smooth and decoupled from Wails RPC while ensuring no other machine on the network can reach the terminal session.

### Built-in `stdio` MCP Server + Per-Group Security Policies
- **How it works:** The same `drydock` binary runs `drydock mcp [--read-only]` over JSON-RPC 2.0 stdio, exposing **11 tools** to AI coding agents (Cursor, Antigravity, Claude Desktop). Every custom group (Universe) supports an **MCP Policy**: `read-write`, `read-only`, or `deny` (strict precedence: `deny > read-only > read-write`).
- **Preflight & Post-Task Cleanup:**
  - `drydock_dockwatch_list`: Read-only preflight returning local listening TCP processes, running Android/iOS emulators, and Git worktrees (optionally filtered by `universe`, with `deny` groups excluded).
  - `drydock_universe_cleanup`: Post-task cleanup that stops local dev servers belonging to a named `universe`. Blocked in `--read-only` mode and on any group with `read-only` or `deny` policy.
- **Why:** Zero hosting cost, 100% reuse of user groups, and deterministic guardrails so AI agents can inspect environments and clean up dev servers while sensitive groups (like production databases) remain invisible or read-only.

### Opt-in Extensions Catalog, Dockwatch, Worktrees & Universes
- **Zero-Overhead Opt-In (`internal/extensions`):** Official extensions (`dockwatch`, `worktrees`) are **disabled by default** and persisted in `~/.config/drydock/extensions.json` (`0600`). When disabled, `GetDockwatchSnapshot` skips process, emulator, and worktree scanning entirely, the Dockwatch sidebar tab stays hidden, and `DockwatchView.vue` is never loaded (`defineAsyncComponent`).
- **Universes (`rootDirs`):** Any `ContainerGroup` can declare project root directories (`rootDirs`) alongside container `matchPatterns`. Drydock matches local process working directories/commands and Git repositories against `rootDirs` to group **Containers + Local Dev Servers + Git Worktrees** under a single Universe.
- **Dockwatch (`internal/dockwatch`):** Discovers local listening TCP processes (`lsof` + `ps` on Unix, PowerShell `Get-NetTCPConnection` on Windows) with RAM and working directory, plus running **Android** (`adb devices -l`) and **iOS** (`xcrun simctl list devices booted -j` on macOS) emulators.
- **Git Worktrees (`internal/worktrees`):** Scans Universe `rootDirs` via `git -C <dir> worktree list --porcelain` with dirty-file counts and allows safe removal of secondary worktrees.

### Local-First Config Portability (`drydock-config.json`) instead of Cloud Accounts
- **How it works:** Export and import theme, language, custom groups (`rootDirs`, policies), and enabled extensions (`enabledExtensions`) via native OS file dialogs.
- **Why:** Developers can sync their setup via dotfiles/Git/iCloud without creating accounts, sharing telemetry, or depending on an external cloud backend.

---

## 3. Security Invariants

1. **No shell interpolation (`sh -c`):** All CLI invocations (`colima`, `docker build`, `docker compose`, `ssh`, `brew`, `lsof`, `ps`, `adb`, `xcrun`, `git`) use `exec.CommandContext` with explicit static argument slices.
2. **Strict SSH URI validation:** Rejects leading `-` option injection, shell metacharacters, paths, and invalid ports before spawning `ssh`.
3. **Host process, emulator & worktree guards:** `KillLocalProcess` rejects `pid <= 1`, self/parent PIDs, and processes not owned by the current user (`os.Getuid()`); `StopEmulator` validates IDs against `^[a-zA-Z0-9._-]+$`; `RemoveWorktree` refuses removing `IsMain` worktrees or paths outside `repoRoot`.
4. **Secret masking by default:** Container Inspect automatically masks `SECRET`, `PASSWORD`, `TOKEN`, `KEY`, `AUTH`, and `PRIVATE` environment variables until explicitly revealed.
5. **Explicit confirmation:** Destructive or mutating container/group/prune/Dockwatch/worktree actions require confirmation and display active loading state.
