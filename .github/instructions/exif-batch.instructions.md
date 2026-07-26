---
description: "Use when writing Go code, CLI commands, config loading, logging, build scripts, or CI workflows for the exif-batch project. Enforces technology choices and project conventions."
applyTo: "**/*.go"
---

# exif-batch Project Conventions

## CLI Framework

- Use `github.com/urfave/cli/v3` for commands, subcommands, and flags
- Use `github.com/spf13/viper` for YAML config loading and CLI flag binding
- Never use cobra — it is explicitly excluded from this project

## Logging

- Use Go standard library `log/slog` with a JSON handler
- No third-party logging libraries (logrus, zap, zerolog, etc.)
- Every log entry must be structured with named attributes, not formatted strings

## Configuration

- YAML is the primary config format via viper
- CLI flags always override YAML config values
- Example config lives at `exif-batch.example.yaml`

## Project Layout

- `cmd/` — CLI app setup, command definitions (urfave/cli)
- `internal/` — all business logic, not importable externally
- `docs/` — architecture and implementation documentation

## Build

- Cross-platform binaries: `windows/amd64`, `linux/amd64`, `darwin/amd64`, `darwin/arm64`
- Inject version, commit hash, and build time via `-ldflags`
- Build scripts in PowerShell (`build.ps1`)

## External Dependencies

- `exiftool` is called as an external binary, not as a Go EXIF library
- The path to exiftool is configurable via YAML config or `--exiftool` flag
