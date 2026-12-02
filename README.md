<p align="center">
  <img src="internal/web/static/brand/banner.svg" alt="RepoHerder — your repos, kept fresh" width="900">
</p>

<p align="center">
  <strong>Your repos, kept fresh.</strong><br>
  Paste a repository link, choose a folder, and RepoHerder keeps the checkout current.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPLv3-blue.svg" alt="License: GPL v3"></a>
  <a href="VERSION"><img src="https://img.shields.io/badge/version-0.1.0-orange.svg" alt="Version 0.1.0"></a>
</p>

RepoHerder is a small self-hosted web app for keeping local copies of GitHub,
GitLab and Codeberg repositories up to date. It clones each repository with its
full history, checks for new commits on an interval, and fast-forwards the
checkout when the remote moves. It never overwrites local changes.

## Quick start

No configuration is required for public repositories. From the project
directory:

```sh
docker compose up --build
```

Open <http://localhost:8080> and create the admin password on the first-run
screen. That is the only required setup step. New checkouts land in `./repos`
by default. The **How to use** link in the header has a short guide.

For a private repository token, a different port, or another clone directory,
copy `.env.example` to `.env` and edit it first:

```sh
cp .env.example .env
docker compose up --build
```

To stop it:

```sh
docker compose down
```

Your state stays in `./data` and your checkouts stay in `./repos`.

## Adding a repository

1. Open the **Add a repository** form.
2. Paste a GitHub, GitLab or Codeberg URL, for example
   `https://github.com/owner/repo` or
   `https://gitlab.com/group/subgroup/repo`.
3. Optionally type a category, or pick one from the suggestions.
4. Leave the branch empty to use the default branch, or type a branch name.
5. Choose where the checkout should live. The default `/repos` maps to `./repos`.
6. Submit the form.

If the link points at another host, open **Hosts** in the header and add it
first. The dashboard error links back to that page.

The clone starts in the background. The dashboard shows the last check, current
commit, commit timestamp, last synced time, category, local path and status.
Timestamps are displayed in your browser's local timezone. **Sync now** checks
immediately;
**Pause** stops the scheduled checks; **Sync all** checks every active
repository at once; the **Download** icon saves the last synced commit as a
ZIP; **Remove** forgets the repository. The confirmation page has an optional
checkbox to delete the local checkout too.

### Supported hosts

GitHub, GitLab and Codeberg are always allowed. GitLab nested groups become
folders, so `https://gitlab.com/group/subgroup/repo` is cloned to
`repos/group/subgroup/repo`.

To use a self-hosted server, open **Hosts** in the header and add its hostname
there. You can also set `REPOHERDER_ALLOWED_HOSTS` in `.env`, including a port
when the server is not on 443:

```dotenv
REPOHERDER_ALLOWED_HOSTS=git.example.com:8443
```

Both the **Hosts** page and the environment variable only add hosts; they never
remove the built-in three.

Custom hosts are a security decision. Only add a server you control or trust:
RepoHerder runs git against it and keeps its code. A host on your network can
also be used to probe internal services, so do not add link shorteners, paste
sites or anything you would not clone from directly.

### Include host folder

If the same owner and repository name exists on more than one host, tick
**Include host folder**. The host becomes the first folder below the category:

```text
repos/github.com/owner/repo
repos/Tools/gitlab.com/group/repo
```

With the flat layout it becomes `repos/gitlab.com/repo`. Existing repositories
are not moved.

### Categories

Categories are optional and live directly above the owner folder:

```text
repos/
  Tools/owner/repo
  Media/owner/repo
  owner/repo              ← no category
```

You can type a new category or choose an existing one from the input
suggestions. Categories are created on first use and disappear from the
suggestions when no repository uses them anymore. Matching is
case-insensitive, so typing `tools` reuses an existing `Tools` category.

### Flat layout

Tick **Use repository name only** to omit the owner folder:

```text
repos/Tools/repo
repos/repo
```

This is per repository. If two different owners both use a flat repository
named `repo` in the same category/root, the second add is rejected rather than
overwriting the first.

### Sorting and compact view

Use the search box to match a category, owner, repository name, path or status.
Use **Sort** to order by category, owner, repository name, status, last check or
last update. **Compact** tightens the rows and hides the path and commit. Sort
and view choices are remembered in the browser.

The **Change password** link in the header changes the admin password and
signs out every other session.

Private repositories use a token from `.env`. Use `REPOHERDER_GITHUB_TOKEN`,
`REPOHERDER_GITLAB_TOKEN` or `REPOHERDER_CODEBERG_TOKEN` for the built-in hosts.
For a self-hosted server, use `REPOHERDER_HOST_TOKENS`, for example
`git.example.com=username:token`. Public repositories do not need a token.

Tokens are only sent to the host they belong to and are never written to
`data/state.json`.

## Where files live

By default, state and checkouts are split into two project folders:

| Path | Contents |
| --- | --- |
| `repos/` | Default clone root, grouped as `category/owner/repo`, `host/owner/repo`, nested GitLab groups, or flat layouts |
| `data/state.json` | Repository list, custom hosts, status and admin password hash |
| `data/logs/` | Application log |
| `data/tmp/` | Temporary files used by git and the app |

Back up both `data/` and `repos/`.

## Using a folder from your machine

You don’t need to edit `docker-compose.yml`. Paste full host paths into `.env`:

```dotenv
REPOHERDER_HOST_PATH_1=/mnt/games
REPOHERDER_HOST_PATH_2=/home/you/projects
```

Restart:

```sh
docker compose up -d
```

Those folders appear in the **Save to** picker as `/external/1` and
`/external/2`, labelled with the host path. Up to five can be configured.
Leave the others blank.

In the Add form, tick **Use a custom directory**, choose the mounted location,
and optionally type a subfolder. The picker suggests existing subfolders under
that location; you can also type a relative path. The default remains
`./repos`.

The folder must already exist, and the container user (`PUID` / `PGID`) must be
able to write to it. Subfolders inside a configured folder work normally.

### Why only five?

Docker Compose cannot loop over an environment list and create one bind mount
per entry. Every volume must be declared in `docker-compose.yml`, so RepoHerder
pre-declares five convenient host-folder slots. Unused slots are ignored and
never appear in the UI. Five is a convenience limit, not a RepoHerder limit.

### Adding a sixth folder

Add one volume to `docker-compose.yml`:

```yaml
- /srv/archive:/external/6
```

Add the container path to `.env`:

```dotenv
REPOHERDER_ROOTS=/repos,/external/6
```

Restart:

```sh
docker compose up -d
```

`/external/6` then appears in the **Save to** dropdown. The host folder must
exist and be writable by `PUID`/`PGID`.

For many folders, mount one common parent once and use subfolders under it, or
generate a Compose override file from a list.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `PUID` / `PGID` | `1000` / `1000` | Owner of `./data` and `./repos`; set these if your host user is not UID/GID 1000 |
| `REPOHERDER_PORT` | `8080` | Host port for the web UI |
| `REPOHERDER_GITHUB_TOKEN` | empty | Optional token for GitHub repositories |
| `REPOHERDER_GITLAB_TOKEN` | empty | Optional token for GitLab repositories |
| `REPOHERDER_CODEBERG_TOKEN` | empty | Optional token for Codeberg repositories |
| `REPOHERDER_HOST_TOKENS` | empty | Self-hosted tokens as `host=username:token,host2=token` |
| `REPOHERDER_CHECK_INTERVAL` | `15m` | How often repositories are checked |
| `REPOHERDER_ROOTS` | `/repos` | Comma-separated clone roots |
| `REPOHERDER_HOST_PATH_1..5` | empty | Optional host folders shown as `/external/1..5` |
| `REPOHERDER_ALLOWED_HOSTS` | empty | Extra repository hosts beyond the built-in GitHub, GitLab and Codeberg |
| `REPOHERDER_ALLOW_PRIVATE_HOSTS` | `false` | Allow self-hosted hosts on private or loopback addresses |
| `REPOHERDER_PUBLIC_URL` | empty | Browser-facing URL when a proxy or tunnel changes `Host` |
| `REPOHERDER_SECURE_COOKIES` | `false` | Set `true` when serving over HTTPS |

`REPOHERDER_GIT_TIMEOUT`, `REPOHERDER_MAX_CONCURRENT` and `TZ` are also
available. See [.env.example](.env.example).

## How updates work

By default, each repository is checked every **15 minutes**. Change
`REPOHERDER_CHECK_INTERVAL` in `.env` to adjust it, then restart the container.

RepoHerder runs `git ls-remote` first. If the remote commit has not changed, it
does nothing else. If it has changed, it fetches and runs a fast-forward-only
merge.

- **Local changes:** fetch only, mark `Local changes`, leave the checkout alone.
- **Diverged or force-pushed:** stop, mark `Diverged`, leave the checkout alone.
- **Unreachable or deleted remote:** keep the last good copy and retry with
  backoff.

`Up to date` means the local commit already matched the remote at the last
check. `Updated` means the last check found a new remote commit and
fast-forwarded to it; it becomes `Up to date` on the next check.

## Security

- Login is required; the first-run account is stored as an Argon2id hash.
- Repositories are cloned only from HTTPS URLs on an allowed host.
- Hostnames that resolve to private, loopback or link-local addresses are
  rejected unless `REPOHERDER_ALLOW_PRIVATE_HOSTS=true`.
- Each host's token is only offered to that host.
- Clones must stay inside a mounted root; symlinked paths are rejected.
- Git runs without a shell, submodules or LFS smudging.
- The container runs non-root with `cap_drop: ALL`, `no-new-privileges` and a
  read-only root filesystem.
- No telemetry, analytics or external front-end assets.

Read [docs/security.md](docs/security.md) before exposing the UI beyond your LAN.

### Please don't port-forward it

RepoHerder is meant for your LAN or a private VPN. The plain HTTP port should
not be forwarded from your router.

Login, Argon2id hashing, CSRF protection and rate limiting are all in place, but
this is still a single-admin app with no two-factor authentication and no audit
log, and it expects a reverse proxy to terminate TLS. Putting it directly on the
internet turns a small home tool into an unnecessary risk.

If you need access from outside your network, a VPN such as Tailscale or
WireGuard is the simplest safe answer. If you really must expose it publicly,
serve it over HTTPS through a reverse proxy, set
`REPOHERDER_SECURE_COOKIES=true`, use a long unique password, and restrict it to
trusted addresses with a firewall.

## Planned work

These are known gaps rather than promises. The full list lives in
[docs/TODO.md](docs/TODO.md).

- **Repository management** — rename or move categories, change the flat layout
  or subfolder of an existing checkout, repair diverged repositories, and import
  an existing local clone.
- **Scheduler polish** — backoff that respects intervals over one hour, cleanup
  of orphaned `*.partial-*` directories after a crash, log rotation while
  running, and periodic cleanup of expired sessions.
- **Documentation** — a dashboard screenshot and a short demo clip for this
  README.

## Tech stack

| Part | Technology |
| --- | --- |
| Language | Go |
| Web UI | `net/http` and `html/template`, CSS, one small refresh script |
| State | One JSON file with atomic writes |
| Git | System `git` through `os/exec` |
| Packaging | Docker Compose |

## Docs

- [Design](docs/design.md)
- [Implementation plan](docs/implementation-plan.md)
- [Security](docs/security.md)
- [Development](docs/development.md)
- [Notes and future ideas](docs/notes.md)
- [TODO](docs/TODO.md)

## License

GPL-3.0-only. See [LICENSE](LICENSE).

Manrope and OpenMono are used under the SIL Open Font License. Their licenses
are included at
[Manrope-OFL.txt](internal/web/static/fonts/Manrope-OFL.txt) and
[OpenMono-OFL.txt](internal/web/static/fonts/OpenMono-OFL.txt).

---

Built with ♥ by [DeSynkro](https://desynkro.com).
