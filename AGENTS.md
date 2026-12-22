# AGENTS.md

## Project Overview

`autobgm` is a lightweight, self-hosted Go application for automated anime tracking and downloading (inspired by `Auto_Bangumi` and `Mikan-Downloader`). It monitors Mikan/RSS feeds, pushes torrents to qBittorrent, organizes completed downloads into Jellyfin-compatible directory and naming structures while preserving qBittorrent seeding, and writes minimal `tvshow.nfo` files containing `<bangumiid>` so Jellyfin can scrape metadata directly via Bangumi.tv.

Out of scope (do not introduce): built-in media players, LLM/AI title parsers, Passkey/WebAuthn auth, plugin SDKs/MCP servers, or full metadata scraping (plot, cast, episode NFOs, artwork).

## Repository Structure

Follow standard Go engineering layout:

```text
autobgm/
├── cmd/
│   └── autobgm/            # Main binary entry point (wiring, flags, graceful shutdown)
├── internal/
│   ├── api/                # HTTP router, handlers, DTOs, middleware
│   ├── bangumi/            # Bangumi.tv API v0 client & Mikan detail page ID extractor
│   ├── config/             # Configuration loading, validation, defaults
│   ├── db/                 # SQLite connection, migrations, repositories
│   ├── model/              # Core domain structs (Subscription, Torrent, Activity, etc.)
│   ├── nfo/                # Minimal tvshow.nfo writer (<bangumiid>)
│   ├── notifier/           # Webhook (HTTP GET/POST) notifier with custom templates
│   ├── parser/             # Rule-based release title / episode / season / subtitle parser
│   ├── qbittorrent/        # qBittorrent WebUI API v2 client (4.x & 5.x compatible)
│   ├── renamer/            # Jellyfin naming engine & seeding-preserving organizer
│   ├── rss/                # RSS fetcher, Mikan search, subscription sync
│   └── scheduler/          # Periodic job runner (RSS poll, rename poll)
├── web/                    # Lightweight WebUI frontend (embedded into binary via embed.FS)
├── configs/                # Example configuration files (config.example.yaml)
├── docs/                   # Architecture & API documentation
├── temp/                   # Local reference repos (gitignored, never commit)
├── Dockerfile
├── docker-compose.yml
├── go.mod
├── go.sum
└── AGENTS.md
```

## Engineering Principles & Code Standards

### Think Before Coding
- Before writing code, evaluate whether the design is the simplest, cleanest, and most optimal solution for the actual problem.
- Prefer clarity and directness over cleverness or premature abstraction. Do not introduce interfaces, generics, or indirection layers unless there are multiple concrete implementations or a clear testing boundary.

### No Redundant or Defensive Fallback Code
- Write only what is required. Do not add speculative fallback paths, silent default-swallowing chains, compatibility shims for unused versions, or "just in case" recovery branches.
- Fail fast and explicitly: return concrete errors with context (`fmt.Errorf("...: %w", err)`) and let the caller decide how to handle them. Never swallow errors with empty `if err != nil {}` blocks.
- Keep functions small, cohesive, and single-purpose. Avoid duplicating logic or introducing dead code, unused parameters, or redundant wrappers.

### Minimal Comments
- Do not write comments unless strictly necessary. Code, naming, and types must be self-explanatory.
- Never write comments that restate what the code does, nor boilerplate doc comments on internal functions.
- Only add a brief comment when explaining a non-obvious **why**, an external protocol quirk (e.g., qBittorrent 4.x vs 5.x HTTP status/endpoint differences), or an intentional invariant.

### Go Conventions
- Follow `gofmt`, `go vet`, and idiomatic Go conventions (effective Go).
- Pass `context.Context` as the first parameter for I/O, network, and database operations.
- Keep `internal/` packages decoupled with clear ownership; avoid circular dependencies.
- Guard shared mutable state explicitly (`sync.Mutex` / `sync.RWMutex` / `singleflight`) and prevent goroutine leaks on shutdown.
- Write focused table-driven unit tests (`*_test.go`) for parsers, renamers, NFO writers, and HTTP/API clients using `httptest`.

## Validation

Before committing any change, run relevant checks:
- `go test ./...`
- `go vet ./...`
- `go build ./cmd/autobgm`
- Frontend build check (when `web/` changes)

## Commits

After adding or changing functionality, run the relevant validation and create a Git commit.
- Write commit subjects and bodies in English.
- Use exactly `feat (module): description`, for example:
  `feat (settings): integrate game and plugin configuration pages`
- Group commits by complete functionality.
- Review staged changes and include only task-related source, documentation, patches, and upstream gitlinks.
- Do not commit user configuration, build outputs, `temp/`, or unrelated lock-file rewrites.
- Do not push or publish unless explicitly requested.
