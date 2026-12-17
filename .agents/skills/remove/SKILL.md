---
name: remove
description: |-
  Remove service container, quadlet file, and charly.yml entry — `charly remove`, cleaning up containers, removing quadlets, purging volumes.
---

# charly remove -- Remove Service Container

## Overview

Removes a service container along with its quadlet file and charly.yml entry. `--purge` additionally purges the deploy's named volumes, its encrypted (gocryptfs) volumes, AND the synthesized `<name>-overlay` images an `add_candy:` overlay build produced (`charly/commands.go` `purgeDeployArtifacts`). Runs lifecycle hooks before removal.

## Quick Reference

| Action | Command | Description |
|--------|---------|-------------|
| Remove container | `charly remove <image>` | Remove container, quadlet, and deploy entry |
| Purge volumes | `charly remove <image> --purge` | Also remove named + encrypted volumes AND the `<name>-overlay` images |
| Keep deploy entry | `charly remove <image> --keep-deploy` | Keep charly.yml entry for re-configuration |
| With env vars | `charly remove <image> -e KEY=VALUE` | Pass env vars to pre_remove hooks |

## Usage

```bash
# Remove a service (container + quadlet + charly.yml entry)
charly remove jupyter

# Remove and purge all named volumes
charly remove ollama --purge

# Remove but keep charly.yml entry for later re-configuration
charly remove immich --keep-deploy

# Pass environment variables to pre_remove hooks
charly remove openclaw -e CLEANUP_MODE=full
```

## Flags

| Flag | Description |
|------|-------------|
| `--purge` | Also remove the deploy's named + encrypted volumes AND the synthesized `<name>-overlay` images (an `add_candy:` overlay build's artifacts) — so a pod check bed's `charly remove --purge` teardown no longer leaks its overlay image |
| `--keep-deploy` | Preserve the charly.yml entry (useful for re-running `charly config`) |
| `-e, --env KEY=VALUE` | Pass environment variables to pre_remove lifecycle hooks |

## Behavior

1. Runs `pre_remove` lifecycle hooks (if defined in image labels)
2. Stops the container if still running
3. Removes the deployment's unit files (quadlet mode): the container and pod quadlets, each
   sidecar's, and the volume lease holder unit `charly config` writes for an `exclusive` volume;
   `--keep-deploy` keeps them. In direct mode it removes the container
4. Removes the podman secrets the deploy provisioned (`charly-<image>-*`, required, accepted and
   auto-generated ones) — unless another deployment of the SAME image is still in `charly.yml`,
   because podman secret names are image-scoped (`charly-<image>-<slug>`) and that deployment still
   resolves them. The question is answered from the deploy ENTRIES, never from container names (a
   sidecar's container is `charly-<image>-<sidecar>` and the default instance's is `charly-<image>`).
   The credential STORE entry is untouched: it can serve other deployments, so teardown never
   erases a credential (`opencharly/plugin-deploy-pod#64`, `opencharly/pod-openwebui#19`)
5. Unmounts the deployment's encrypted volumes, so none of its plaintext stays readable, and
   deletes the storage of the deployment's inner volume nodes (D-VOL-5): every mount of its
   effective `mount:` map that names no top-level volume node, by its realized name (D-VOL-3) —
   a bind directory at its `host:` path when one is set, otherwise
   `$CHARLY_DATA_HOME/volume/<realized name>`; an encrypted inner node's cipher at its `host:`
   path or `$CHARLY_DATA_HOME/volume/<realized name>` and its plaintext at
   `$CHARLY_RUNTIME_DIR/volume/<realized name>`; or the engine volume `charly-<realized name>`.
   A mount naming a top-level volume node stays (an `external` one is never removed);
   `--keep-deploy` keeps the inner storage too
6. Removes the charly.yml entry (unless `--keep-deploy`)
7. With `--purge`: removes named volumes (`charly-<image>-<name>`)

## Lifecycle Hooks

Images can define `pre_remove` hooks that run before the container is removed. These are useful for graceful shutdown, data export, or cleanup tasks. Use `-e` to pass context to hooks.

## Instance Removal

Remove specific instances with `-i`:

```bash
charly remove selkies-desktop -i 192.241.92.221          # Remove instance
charly remove selkies-desktop -i 192.241.92.221 --purge  # Also purge volumes
```

Instance removal automatically cleans the instance's `env_provide` and `mcp_provide` from `charly.yml` provides section. Other instances of the same base image are unaffected — including their podman secrets: the engine-side secret cleanup only fires when the remove leaves no other deployment of the same image behind.

## Cross-References

- `/charly-build:pull` -- Prerequisite: fetch the image into local storage; handles remote refs (`@github.com/...`) and the `ErrImageNotLocal` recovery path

- `/charly-core:stop` -- Stop without removing
- `/charly-core:charly-config` -- Configure/reconfigure services (see "Full instance removal" for the teardown semantics)
- `/charly-core:deploy` -- Deploy.yml management, tunnel configuration
- `/charly-core:service` -- Full service lifecycle
- `/charly-build:charly-mcp-cmd` -- after `charly config remove` cleans this instance's `mcp_provide` from the global `provides.mcp:` list, consumers' `CHARLY_MCP_SERVERS` no longer lists it; use `charly check live <consumer> --filter mcp` to confirm the cleanup propagated
