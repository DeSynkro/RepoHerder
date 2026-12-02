# TODO

## Account recovery

- Add a supported way to reset a forgotten admin password without hand-editing
  `data/state.json`.
  - Proposed CLI command: `repoherder reset-password` inside the container.
  - Read the new password from an interactive prompt or stdin.
  - Write the Argon2id hash atomically and require a restart so all sessions are
    invalidated.
  - Require shell/container access; do not expose a password-reset endpoint on
    the web UI.
- Keep the normal **Change password** page for users who still know the current
  password.

## Repository management

- Rename or move a category.
- Change the flat layout or subfolder of an existing repository.
  - Move the checkout only after an explicit confirmation.
- Add a repair action for diverged or force-pushed repositories.
- Import an existing local clone instead of rejecting an existing destination.

## Other repository hosts

- Add GitLab, Codeberg/Forgejo and generic HTTPS Git support.
- Handle nested GitLab groups.
- Add per-host credentials and keep them out of state and the UI.
- Add SSRF protections for private/loopback targets, with an explicit opt-in for
  LAN hosts.
- Decide on a collision-safe path layout when the same owner/repo exists on
  multiple hosts.

## Scheduler polish

- Fix the backoff cap so a configured interval above one hour is not shortened
  after a failure.
- Clean orphaned `*.partial-*` checkout directories at startup after a hard
  crash.
- Rotate the application log while running, not only at startup.
- Periodically remove expired in-memory sessions.
- Report a missing branch as `error` rather than `unreachable`.

## UI and screenshots

- Add a dashboard screenshot to the README.
- Add a compact-view screenshot or a short demo clip.

## Exposure

RepoHerder is intended for a LAN or VPN. Do not port-forward the plain HTTP port
directly. If remote access is needed, put it behind HTTPS and set
`REPOHERDER_SECURE_COOKIES=true`.
