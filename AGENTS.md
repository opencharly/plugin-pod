# AGENTS.md — plugin-pod

Standalone plugin repo owning the `pod` deployment kind (`kind:pod`), served over the method
table. The plugin is a Go module at `candy/plugin-pod/` (module path
`github.com/opencharly/plugin-pod/candy/plugin-pod`); the root `charly.yml` declares
`discover: candy` + `discover: box` (so the repo is a project, its candy is scanned, and the
`check-pod` R10 bed is declared) and the candy carries eleven `skill:` entities — three in the
`pod-verbs` family (`restart`, `volume`, `cp`) and eight `core` verb skills (`charly-config`,
`charly-update`, `logs`, `remove`, `service`, `shell`, `start`, `stop`) for the commands as they act
on a pod.

Canonical files:

- `candy/plugin-pod/charly.yml` — the `plugin-pod:` candy entity (`plugin:`
  block, `plan:` check) and the eleven `skill:` entities (`restart-skill:` /
  `volume-skill:` / `cp-skill:` plus the eight `core` verb nodes).
- `.agents/skills/<name>/SKILL.md` — the prose for those eleven, one directory
  per skill at the repo root (the Agent-Skills standard tree the marketplace
  generator and the `ai.opencharly.skill` label both read).
- `candy/plugin-pod/` — the Go source: `plugin.go` (the `pb.CharlyServer`), `schema/pod.cue`,
  `cmd/serve/main.go`.
- `charly.yml` — the root manifest (`discover: candy` + `discover: box`), the
  `check-pod` disposable R10 bed (including its remove leg and the throwaway
  `check-pod-remove-child` deployment that leg creates and removes).
- `.github/workflows/tag-on-merge.yml` — the CalVer tag at every merge commit.
- `README.md` — user overview only; never agent guidance.

## Load these skills first (R0)

- `/charly-pod-verbs:restart`, `/charly-pod-verbs:volume`, `/charly-pod-verbs:cp` and the
  eight `/charly-core:*` verb skills — projected from THIS candy's own `skill:` entities.
- `/charly-internals:plugin` — the plugin authoring reference: the `plugin:` block, the
  method-table server, the per-plugin CUE-schema contract.
- `/charly-internals:git-workflow` — before any git/PR action.

## Build / validate / test

- `go build ./...` in `candy/plugin-pod/` — compile the plugin module.
- `go test ./...` in `candy/plugin-pod/` — the plugin's Go tests (the served key and the `resolve`
  row).
- `charly box validate` at the repo root — the structural check (the candy +
  `plugin:` block, CUE schema).
- The merge gate is the **org-wide** `charly/pr-validator` (required check
  `validate / validate`, defined in `opencharly/.github`); this repo has **no**
  per-repo candy gate.
- The live R10 witness is `charly check run check-pod` (declared in the root
  `charly.yml`).

## Modify this repo

- Edit the `plugin-pod:` candy entity, the Go source, and `schema/pod.cue` **together**; a row is
  added to the server in the change that tests it, and the entity's description names the rows served.
- Keep each `skill:` entity in step with the command it documents — they are the projected sources
  for `/charly-pod-verbs:restart|volume|cp` and for the eight `/charly-core:*` verb skills.

## Landing

Load `/charly-internals:git-workflow` before any git/PR action; it owns the
landing mechanics. The authoritative rulebook is the umbrella `AGENTS.md` in
`opencharly/opencharly` and `charly/AGENTS.md` in the charly repo.
