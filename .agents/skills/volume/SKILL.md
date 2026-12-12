---
name: volume
description: '`charly volume list` / `charly volume reset` — inspect and reset a deployment''s

  engine volumes.

  The charly-native replacement for ad-hoc `podman volume ls/inspect/rm`.'
---

# charly volume — named-volume inspection and reset

`charly volume` manages a deployment's engine volumes (app and sidecar alike). It is served by
`candy/plugin-pod` (a `command:volume` plugin) and is the charly-native replacement for ad-hoc
`podman volume ls/inspect/rm`.

## Command tree

- `charly volume list <box> [-i <instance>]` — list the deployment's own engine volumes with their
  host mountpoints.
- `charly volume reset <box> <name> [-i <instance>]` — remove ONE engine volume so the next
  `charly start` recreates it fresh. `<name>` is bare (e.g. `tailscale-state`) or the full
  `charly-…` engine name.

A mount whose backing is `bind`, the default, or `encrypted` is a directory and not an engine
volume, so neither command lists it. Which volume each mount point gets is the deployment's
`mount:` map (`/charly-core:deploy`).

## When to use it

Reset a volume to force re-initialization — a sidecar's state volume to force re-auth, or a
corrupted cache. The engine refuses an in-use volume, so a running deployment surfaces an
actionable error instead of silent data loss; stop the deployment first (`charly stop <box>`).

## Cross-References

- `/charly-core:stop` / `/charly-core:start` — stop before a reset, start to recreate.
- `/charly-automation:enc` — encrypted-volume semantics.
- `/charly-core:deploy` — mount points, `mount:` and `volume` nodes.
