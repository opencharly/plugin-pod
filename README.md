# plugin-pod

The `pod` deployment kind for OpenCharly: the `kind:pod` key, served over the method table.

A pod is a deployment of the image form, run by the configured container engine. The plugin is
one `pb.CharlyServer` on the charly SDK. It answers `describe` and, of the `kind` role, `resolve`;
a row it does not list in `describe` is one core never calls.

## What it provides

| Capability | Rows served |
|---|---|
| `kind:pod` | `resolve` |

The lifecycle commands (`charly start`, `stop`, `restart`, `shell`, `cp`, `logs`, `service`,
`volume`, `config`, `update`, `remove`) are core commands for every deployment kind, not this
plugin's.

## Layout

- `candy/plugin-pod/` — the plugin module: `plugin.go` (the server), `schema/pod.cue`, and
  `cmd/serve/main.go` (the out-of-process shim).
- `charly.yml` — the root project manifest (`discover: candy` + `discover: box`)
  plus the `check-pod` disposable R10 bed.
- `.github/workflows/tag-on-merge.yml` — the CalVer tag at every merge commit.
- `.agents/skills/<name>/SKILL.md` — the prose for the candy's eleven `skill:`
  entities, one directory per skill.
- The candy embeds eleven skill entities — `restart-skill:`, `volume-skill:`,
  and `cp-skill:` (family `pod-verbs`), plus the eight `core` verb skills for
  `start`, `stop`, `config`, `update`, `logs`, `remove`, `service`, `shell` —
  the projected sources for `/charly-pod-verbs:*` and `/charly-core:*`.

## R10 witness


`charly check run check-pod` — the pod-runtime bed the root `charly.yml` declares.

## Related

- Owning skills: `/charly-pod-verbs:restart`, `/charly-pod-verbs:volume`,
  `/charly-pod-verbs:cp`, and the eight `/charly-core:*` verb skills
  (`charly-config`, `charly-update`, `logs`, `remove`, `service`, `shell`,
  `start`, `stop`) — all projected from this candy's own `skill:` entities.
- `/charly-internals:plugin` — the plugin/provider model.
- [`opencharly/charly`](https://github.com/opencharly/charly) — the charly CLI.
