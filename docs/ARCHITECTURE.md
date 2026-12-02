# Drydock — Technical Architecture & Design Decisions

This document explains **how Drydock is built**, **why each architectural decision was made**, and the **trade-offs** behind every layer of the system.

---

## 1. High-Level Architecture (Clean Architecture — Policy vs. Detail)

Drydock strictly separates **Core Domain Contracts (Policy)** from **Infrastructure & UI Delivery (Detail)**. The same Go core powers both the **Desktop GUI (Wails v3)** and the **AI Agent MCP Server (`drydock mcp`)** without duplicating business logic.

```mermaid
flowchart TB
    classDef ui fill:#1e1b4b,stroke:#818cf8,stroke-width:2px,color:#eef2ff
    classDef delivery fill:#0f172a,stroke:#38bdf8,stroke-width:2px,color:#f0f9ff
    classDef domain fill:#064e3b,stroke:#22c55e,stroke-width:2px,color:#ecfdf5
    classDef adapter fill:#451a03,stroke:#f59e0b,stroke-width:2px,color:#fffbeb

    subgraph Delivery ["Delivery Layer"]
        VUE["Vue 3 + TypeScript + Tailwind v4\n(Native OS WebView)"]:::ui
        RPC["Wails v3 RPC + Events\n(internal/services)"]:::delivery
        MCP["MCP stdio Server\n(internal/mcp — drydock mcp)"]:::delivery
    end

    subgraph Core ["Core Domain (Policy)"]
        PORTS["Interfaces & DTOs\n(internal/domain)"]:::domain
    end

    subgraph Adapters ["Infrastructure Adapters (Detail)"]
        DOCKER["Docker REST Client + Discovery\n(internal/docker)"]:::adapter
        RUNTIME["Colima CLI Manager\n(internal/runtime)"]:::adapter
        BUILDS["BuildKit / Compose Runner\n(internal/builds)"]:::adapter
        GROUPS["Local JSON Group Store\n(internal/groups)"]:::adapter
    end

    VUE <-->|"Typed Bindings & Events"| RPC
    RPC --> PORTS
    MCP --> PORTS
    PORTS --> DOCKER
    PORTS --> RUNTIME
    PORTS --> BUILDS
    PORTS --> GROUPS
```

---

## 2. Architectural Decision Records (ADRs & Trade-offs)

### ADR-01: Wails v3 (Go) over Electron and Tauri v2
- **Decision:** Use **Wails v3 (Go)** with the native OS WebView (`WKWebView` on macOS, `WebView2` on Windows, `WebKitGTK` on Linux).
- **Gains:**
  - **~45–75 MB RAM** vs. 500 MB–2 GB in Electron-based tools (Docker Desktop).
  - **Native ecosystem alignment:** Docker, Colima, Lima, and BuildKit are written in Go — lowering the barrier for DevOps/infrastructure open-source contributors.
  - **First-class Wails v3 features:** Native System Tray, OS file/folder dialogs, static TypeScript binding generation, and ~2s Go incremental builds.
- **Trade-offs:**
  - Relies on the OS WebView (minor CSS/rendering differences across macOS/Windows/Linux compared to shipping a bundled Chromium).
  - Auto-updates are handled via GitHub Releases rather than a built-in Electron updater.

### ADR-02: Vue 3 + Tailwind CSS v4 for the Frontend
- **Decision:** Use **Vue 3 (Composition API + TypeScript)** styled with **Tailwind CSS v4 (`@tailwindcss/vite`)**.
- **Gains:**
  - **Fine-grained Proxy reactivity** avoids unnecessary Virtual DOM re-render cascades on telemetry-heavy views without manual `useMemo`/`useCallback` boilerplate.
  - **Tiny production bundle** (~29 kB CSS + ~147 kB JS gzipped to ~55 kB total).
- **Trade-offs:**
  - Smaller third-party component ecosystem than React in some niches, mitigated by building focused internal UI components (`ConfirmDialog`, `GroupModal`, `CreateContainerModal`).

### ADR-03: Zero-Bloat Go Stdlib HTTP Client over Docker's Official Go SDK
- **Decision:** Implement `internal/docker/engine.go` directly over Go's standard `net/http` + Unix domain socket dialer instead of importing `github.com/docker/docker/client`.
- **Gains:**
  - **Zero transitive dependency bloat** (Docker's Go SDK pulls dozens of packages and frequently causes version/module conflicts across Go releases).
  - **Fast compilation** and trivial unit testing with `net/http/httptest`.
  - **Full control** over timeouts, response size limits (`io.LimitReader`), and multiplexed log stream demuxing (stripping Docker's 8-byte frame header).
- **Trade-offs:**
  - Each new Docker Engine API endpoint must be explicitly typed and mapped in `internal/docker/engine.go`.

### ADR-04: Automatic Socket Discovery Order
- **Decision:** Resolve the active Docker Engine endpoint in `internal/docker/discovery.go` using:
  1. `DOCKER_HOST` environment variable
  2. Active Docker context (`~/.docker/config.json` → `~/.docker/contexts/meta/<sha256>/meta.json`)
  3. Colima default socket (`~/.colima/default/docker.sock`)
  4. Standard OS socket (`/var/run/docker.sock` on Unix, `//./pipe/docker_engine` on Windows)
- **Gains:** Works out-of-the-box with Colima, native Linux Docker, OrbStack, and WSL2 without manual configuration.

### ADR-05: Smart Pull for Container Creation
- **Decision:** `CreateContainer` calls `POST /containers/create` first; only on `404 Not Found` does it call `POST /images/create` (pull) and retry.
- **Gains:** Instant creation for locally cached images and offline support, while still offering 1-click pulls for new images.

### ADR-06: Builds via Safe `exec.CommandContext` + Live Event Streaming
- **Decision:** `internal/builds/runner.go` invokes `docker build` / `docker compose up --build -d` using explicit static argument slices (never `sh -c`), streaming stdout/stderr line-by-line via Wails v3 events (`build:log`, `build:status`).
- **Gains:**
  - Preserves 100% of native **BuildKit** caching, `.dockerignore`, multi-stage builds, and Compose overrides.
  - **Security:** Prevents shell command injection by never interpolating user input into a shell string.
  - **Responsiveness:** Real-time logs and instant cancellation via `context.CancelFunc`.

### ADR-07: Embedded `stdio` MCP Server (`drydock mcp`)
- **Decision:** Ship the Model Context Protocol server directly inside the `drydock` binary (`drydock mcp [--read-only]`), implemented with pure Go stdlib JSON-RPC 2.0.
- **Gains:**
  - **Zero hosting cost** and zero extra installation for users.
  - **100% domain reuse** (including custom user groups from `~/.config/drydock/groups.json`).
  - **Safety:** `--read-only` mode blocks mutating actions so AI agents can inspect logs and disk usage without risk.

---

## 3. Security & UX Invariants

1. **No shell interpolation:** All CLI wrappers (`colima`, `docker build`, `docker compose`) use `exec.CommandContext` with explicit argument arrays.
2. **Explicit confirmation & loading feedback:** Every container mutation (`start`, `stop`, `restart`, `remove`, batch group actions, and `prune`) requires user confirmation and displays an active loading indicator.
3. **Zero-cost open-source distribution:** Automated multi-platform builds via GitHub Actions (`.github/workflows/release.yml`), ad-hoc macOS signing, and Homebrew tap template (`docs/homebrew-cask.rb`).

---

## 4. Planned Technical Evolutions (v0.3+)

- **Live Container Telemetry (CPU / RAM):** Stream `/containers/{id}/stats` with backend throttling/batching (1s intervals) so each container row shows live memory and CPU usage without WebView jank.
- **Selective Maintenance & Build Cache Prune:** Add `/build/prune` support, selective checkboxes (Containers / Images / Volumes / Build Cache), and individual Image/Volume deletion views.
- **Embedded Interactive Terminal (`exec`):** Add a `Terminal` tab next to `Logs` powered by `xterm.js` connected to a local session-authenticated WebSocket bridge to Docker's `/containers/{id}/exec` PTY stream.
