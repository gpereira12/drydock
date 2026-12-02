# Contributing to Drydock

Thank you for considering contributing to **Drydock**!

## Principles
- **Keep it lightweight:** Avoid heavy dependencies in both Go and Vue.
- **Clean Architecture:** Business rules and ports live in `internal/domain/`. Protocol and CLI adapters live in `internal/docker/` and `internal/runtime/`.
- **Security first:** Never pass user-controlled strings into shell commands (`sh -c`). Always use explicit `exec.CommandContext` arguments.

## Development Workflow
1. Fork the repository and create a branch from `main`.
2. Make your changes with clear, focused commits.
3. Run verification checks before opening a Pull Request:
   ```bash
   go vet ./...
   go test -v ./...
   cd frontend && npx vue-tsc --noEmit && npm run build
   ```
4. Open a Pull Request describing the motivation, changes, and how you tested them.
