# Development

## Requirements

- Go 1.27 or newer
- Git
- Docker with Compose (optional, for the container path)

The project has no Node, Python or database dependency.

## Local commands

```sh
make test      # go test ./...
make vet       # go vet ./...
make build     # binary in .cache/repoherder
make run       # run against ./data
```

`make` keeps the Go build and module caches under `.cache/` so nothing is
written outside the project by the build itself. The runtime data also stays
under `data/` unless `REPOHERDER_DATA` says otherwise.

If Go is not installed on the host, build the container instead:

```sh
docker compose up -d --build
```

## Layout

```
cmd/repoherder/        Process entry point, logging and shutdown
internal/config/       Environment parsing
internal/giturl/       Strict GitHub URL parsing
internal/storage/      Clone-root containment and symlink checks
internal/store/        JSON state, atomic writes and backups
internal/gitops/       Git commands through os/exec
internal/scheduler/    Polling, fast-forward rules and backoff
internal/web/          HTTP routes, auth, templates and CSS
docs/                  Design, security and notes
data/                  Runtime data (gitignored)
```

## Tests

The tests use real temporary git repositories for clone, fetch and
fast-forward behaviour, and a fake git implementation for scheduler rules. No
test needs GitHub or the network.

```sh
go test ./...
go test -race ./...
go test ./internal/gitops -v
```

When adding a behaviour, write the failing test first. The important cases are
URL rejection, path containment, dirty/diverged updates and concurrent syncs.

## Manual smoke test

```sh
rm -rf .cache/dev-data
REPOHERDER_DATA="$PWD/.cache/dev-data" \
REPOHERDER_ADDR=127.0.0.1:18080 \
REPOHERDER_CHECK_INTERVAL=1m \
go run ./cmd/repoherder
```

Open <http://127.0.0.1:18080>, create the admin account, and add a small public
repository. The dashboard should move from `Queued` to `Up to date`.

## Style

- Run `gofmt` before committing.
- Keep packages small and named after the job they do.
- Wrap errors with context.
- Comments should explain why a rule exists, especially around paths,
  timeouts, locking and security.
- Never pass user input to a shell. Use `exec.Command` with separate arguments.
- Keep the UI server-rendered and JavaScript-free.

## Commits

Commit at logical milestones with past-tense messages:

- `Added repository URL validation and safe clone paths.`
- `Fixed scheduler backoff after a failed check.`
- `Changed the dashboard to show the local path.`

## Reset local data

`data/` is disposable during development. Move it aside rather than deleting a
directory you might still need:

```sh
mv data data.old
mkdir data
touch data/.gitkeep
```

The container recreates the runtime files on the next start.
