---
title: Local development
description: Set up Go, Node, and GNU Make to build and run Flagr on Linux, macOS, and Windows.
---

# Local development {#develop-flagr}

Use the same `make` targets on Linux, macOS, and Windows. The default database is `flagr.sqlite` in the repo root.

## Prerequisites

- Go 1.27+ (see `go.mod`)
- Node 26+ (for `browser/flagr-ui/`)
- GNU Make

## Quick start

Clone the repository and start the API and UI:

```bash
git clone https://github.com/openflagr/flagr.git
cd flagr
make deps            # Installs swagger and golangci-lint into $(go env GOPATH)/bin
make build
make start           # Starts API on :18000 and UI dev server on :8080
make test
```

Add `$(go env GOPATH)/bin` to your `PATH`. Run `make help` for the full command list.

- Docs dev server: run `make serve-docs` and open `http://127.0.0.1:8081/flagr/`
- Tests: [Testing](flagr_testing.md)
- Pull requests: [Contributing](CONTRIBUTING.md)
- Repo layout and agent constraints: [AGENTS.md](https://github.com/openflagr/flagr/blob/main/AGENTS.md)

## Windows {#develop-windows}

Windows uses the same Makefile through Git Bash (`sh.exe`).

1. Install [Git for Windows](https://git-scm.com/download/win).
2. Install GNU Make 4.x, Go 1.27+, and Node 26+ with `winget`:

```powershell
winget install --id ezwinports.make -e
winget install --id GoLang.Go -e
winget install --id OpenJS.NodeJS -e # Requires Node 26+ (see Dockerfile and CI)
```

3. Add `C:\Program Files\Git\bin` to your User `PATH` before `WindowsApps`. Keep `%USERPROFILE%\go\bin` on `PATH`.
4. Open a new terminal and verify the tool versions:

```powershell
go version          # go1.27 or newer
node -v             # v26 or newer
make --version      # GNU Make 4.x
where.exe sh        # ...\Git\bin\sh.exe
```

Run `make deps`, `make build`, `make start`, and `make test` from the repo root. The compiled binary is `.\flagr.exe`.

Run UI tasks through `make` (`make run-ui`, `make flagr-ui-check`). PowerShell execution policy can block `npm`. Use `npm.cmd` if you run npm directly.

Install Docker Desktop only if you run `make test-integration-compose`. `make build-docs` uses `python` on Windows and `python3` on Unix.
