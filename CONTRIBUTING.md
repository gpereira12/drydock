# Contributing to Drydock

Thank you for considering contributing to **Drydock**! Whether it's a bug report, a UI polish, a new runtime adapter, or a documentation fix, your help is very welcome.

## AI-Friendly Repository
Drydock is **AI-friendly** — using AI coding assistants to explore the codebase, write tests, or draft Pull Requests is completely welcome. In fact, Drydock itself was built with the assistance of **Gemini 4 Neon**.

We only ask that you:
- Review and understand the code you submit.
- Run the verification checks below before opening a PR.
- Keep diffs focused and free of unrelated edits.

---

## Engineering Principles
- **Keep it lightweight:** Avoid heavy dependencies in both Go and Vue.
- **Clean Architecture:** Business rules and ports live in `internal/domain/`. Protocol and CLI adapters live in `internal/docker/`, `internal/runtime/`, and `internal/mcp/`.
- **Security first:** Never pass user-controlled strings into shell commands (`sh -c`). Always use explicit `exec.CommandContext` arguments and strict input validation.
- **No private data:** Never commit company names, real hostnames, tokens, or personal paths in tests, mocks, or screenshots.

---

## Prerequisites
- **Go 1.24+**
- **Node.js 20+** and `npm`
- **Wails v3 CLI:**
  ```bash
  go install github.com/wailsapp/wails/v3/cmd/wails3@latest
  ```
- **Linux only (GTK4 + WebKitGTK 6.0):**
  ```bash
  sudo apt-get install -y libgtk-4-dev libwebkitgtk-6.0-dev pkg-config build-essential
  ```

---

## Local Development

### Full desktop app (hot reload)
```bash
wails3 dev
```

### UI-only mode with fictional demo data (no Docker required)
```bash
cd frontend && npm run dev
# Open http://localhost:5173/?demo=1
```

### Regenerating TypeScript bindings
Whenever you add or modify methods/models in `internal/services/` or `internal/domain/`, regenerate the Wails bindings:
```bash
wails3 generate bindings -ts -i
```

---

## Verification Checklist (Before Opening a PR)
```bash
# Backend static analysis & race-enabled unit/security tests
go vet ./...
go test -race -count=1 ./...

# Frontend typecheck, production build & dependency audit
cd frontend
npx vue-tsc --noEmit
npm run build
npm audit --audit-level=high
```

---

## Pull Request Workflow
1. Fork the repository and create a branch from `main`.
2. Use **Conventional Commits** (`feat:`, `fix:`, `docs:`, `test:`, `refactor:`) in small, logical commits.
3. Open a Pull Request describing the motivation, changes, and how you tested them (include screenshots for UI changes).
