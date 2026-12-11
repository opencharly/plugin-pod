---
name: volume
description: '`charly volume list` / `charly volume reset` — inspect and reset a deployment''s

  charly-managed named volumes, including the image box''s shared (box-wide) volumes.

  The charly-native replacement for ad-hoc `podman volume ls/inspect/rm`.'
---

# charly volume — named-volume inspection and reset

`charly volume` manages a deployment's charly-managed named volumes (app + sidecar
alike). It is served by `candy/plugin-pod` (a `command:volume` plugin) and is the
charly-native replacement for ad-hoc `podman volume ls/inspect/rm`.

## Command tree

- `charly volume list <box> [-i <instance>]` — list the deployment's own named
  volumes with their host mountpoints, then the image box's SHARED volumes marked
  `(shared)`.
- `charly volume reset <box> <name> [-i <instance>]` — remove ONE named volume so
  the next `charly start` recreates it fresh. `<name>` is bare
  (e.g. `tailscale-state`) or the full `charly-<box>-<name>` form. A shared
  volume's full name is refused here: it is reset by its bare name with
  `--shared`.
- `charly volume reset <box> <name> --shared` — reset the image box's SHARED
  volume (`charly-shared-<image-box>-<name>`). It refuses while any other
  deployment of that box is configured, because removing the one store would wipe
  every one's data. The deployments of a box are those whose image carries that
  box, whatever they are named, and the refusal lists them. It also refuses,
  naming them, while a configured pod deployment's image cannot be read, because
  that deployment may be one of them: pull or build its image, or remove it.

## Shared vs exclusive volumes

A layer declares a volume's scope (`sharing: exclusive` — the default — or
`sharing: shared`); the local `charly.yml` only places it (`type` + `host`). A
`shared` volume is ONE store per image box, mounted by every deployment of that
box; its name carries the reserved `charly-shared-<image-box>-` prefix. It can be
a named volume, a bind mount, or an encrypted store.

- `volume list` resolves the deployment's IMAGE box (from its image metadata) to
  find the shared volumes; if that cannot be resolved it fails closed rather than
  guessing.
- Removing a deployment (`charly remove --purge`) never deletes a shared volume or
  tears down a shared encrypted scope.
- A shared volume is read-write: the layer author owns its concurrency safety.
  Never declare a database data directory (`PGDATA`, any single-writer state)
  `shared` — concurrent writers corrupt it, and a shared reset wipes every
  instance.

## When to use it

Reset a volume to force re-initialization — a sidecar's state volume to force
re-auth, or a corrupted cache. The engine refuses an in-use volume, so a running
deployment surfaces an actionable error instead of silent data loss; stop the
deployment first (`charly stop <box>`).

## Cross-References

- `/charly-core:stop` / `/charly-core:start` — stop before a reset, start to recreate.
- `/charly-automation:enc` — encrypted-volume semantics; encryption is orthogonal
  to sharing.
- `/charly-image:layer` — the layer's `volume: {path, sharing}` contract.
- `/charly-core:deploy` — the local `volume: {name, type, host}` placement.
