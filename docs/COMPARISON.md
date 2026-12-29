# Drydock vs. Alternatives

Drydock is designed for developers who want a **lightweight, 100% open-source, cross-platform visual client** over their existing container runtime (Colima, Linux Docker Engine, WSL2, or OrbStack) without Electron bloat or proprietary lock-in.

---

## Feature & Architecture Comparison

| Dimension | **Drydock** *(Wails v3 + Vue 3)* | **Docker Desktop** | **OrbStack** | **Colima (CLI only)** |
| :--- | :--- | :--- | :--- | :--- |
| **License & Cost** | **100% Open Source (Apache 2.0)** | Paid for larger companies | Proprietary (paid for commercial use) | Open Source (MIT) |
| **Platforms** | **macOS, Windows, Linux** | macOS, Windows, Linux | **macOS only** | macOS & Linux |
| **UI Memory Footprint** | **~45–75 MB** (Native WebView) | 500 MB – 2 GB+ (Electron) | Very low (native Swift/Go) | 0 MB (Terminal only) |
| **Visual Container Management** | Clean enterprise UI + `Cmd+K` | Heavy UI with extensions/upsells | Clean native macOS UI | None (manual CLI) |
| **Custom Container Groups & Universes** | **Yes** (Stack / Image / Custom rules + `rootDirs` Universes + Start/Stop All) | Compose stacks only | Compose stacks only | Manual CLI |
| **2D Connectivity Map** | **Yes** (Opt-in lazy SVG: Localhost ↔ Containers ↔ Networks) | No | No | No |
| **Local Dev Servers, Emulators & Git Worktrees** | **Yes** (**Opt-in Extensions**: Dockwatch TCP ports + Android/iOS emulators + Worktrees; zero overhead when disabled) | Separate paid extensions | No | Manual CLI |
| **Live CPU / RAM & Disk (`df`) + Selective Prune** | **Yes** (including Build Cache + Images/Volumes) | Yes (heavy) | Yes | Manual CLI |
| **Logs, Embedded Shell & Inspect** | **Yes** (Logs + `xterm.js` + Sub-tab Inspect with secret masking) | Yes | Yes | Multiple terminal tabs |
| **Built-in AI MCP Server** | **Yes** (`drydock mcp`, 11 tools, `--read-only`, per-group policies, preflight & Universe cleanup) | Separate extension | No | No |
| **Runtime Freedom** | Works with Colima, Linux Docker, Podman, WSL2, OrbStack & `ssh://` | Locked to its own VM | Locked to its own VM | macOS / Linux VM |

---

## When to Choose Each

- **Choose Drydock** if you want a **free, open-source (Apache 2.0), cross-platform** desktop UI that pairs with Colima/Linux/WSL2, stays under ~75 MB of RAM, and includes custom container grouping and a built-in AI MCP server.
- **Choose OrbStack** if you are exclusively on macOS, want a managed all-in-one VM + Kubernetes runtime, and don't mind proprietary/commercial licensing.
- **Choose Colima CLI** if you prefer staying 100% inside the terminal with zero GUI.
- **Choose Docker Desktop** if your organization already pays for it and depends on Docker-specific commercial extensions.
