# limatree — agent context & rules

Lima CoW forks of a started machine for true parallel agent workspaces.
One base Lima VM, snapshotted once, forked per workspace. Disk shared until
written; each workspace is a separate machine with private `localhost`
services. A workspace is the Docker-container analogue: whatever runs inside
it — repos, services, agents — is workload, not limatree's concern.

## TL;DR model

```
~/.lima/<project>-base/disk            ← base VM (working instance, STOPPED
        │                                  before snapshotting, never serves
        │  snapshot create (APFS clonefile of the stopped base disk)
        ▼
~/.lima/<project>-snapshot-v1/disk     ← snapshot: frozen, never booted
        │  limactl clone (APFS clonefile ⇒ CoW)
        ├─ ~/.lima/<project>-feat-login/disk   ← workspace: own kernel, own RAM,
        ├─ ~/.lima/<project>-fix-tests/disk       own Postgres/Redis, port 5432
        └─ ...                                    is *its own* 5432 in each guest
```

- **Fork = `limactl clone` of a stopped snapshot.** Unchanged blocks are shared
  (APFS `clonefile` of the instance disk file). A write privatizes only the
  written blocks. Idle workspaces cost ~a header; active ones grow by what
  they change.
- **No port offsets, no compose-project tricks.** Each guest has its own network
  namespace, so Postgres/Redis/app use the *same* ports in every workspace.
  Port-offsetting (Clove-style `CLOVE_PORT_OFFSET`) only names separate full
  copies; it saves no disk and is not what we do.
- **Not Clove.** Clove CoWs a repo *folder* on the host and hands you ids/ports
  to wire services yourself. limatree CoWs a whole *machine disk* instead.
  Do not extend `.clove.toml`-style config; our config is `limatree.yaml`:
  project name, a `lima-config:` reference to a Lima template, and the
  `workdir:`/`repos:` base-baking entries. The disk copy itself is Lima's.
- **Git stays out of workspaces.** Limatree's lifecycle knows base, snapshot,
  and workspace only — never repos or branches. A workspace may contain many
  repos on any branches; checking them out there is workload the user/agent
  does *inside* the workspace. The sole exception is `repos:` in
  `limatree.yaml`, consulted only by `bake` to bake host repos into the base
  (see Hard rule 7); it never reaches the registry, any other command, or
  any flag.

## Hard rules (invariants — do not violate silently)

1. **Base is stopped before snapshotting; snapshots are immutable and never
   booted.** Snapshot only from a stopped base (clean Postgres/Redis shutdown
   ⇒ consistent files; crash recovery replays WAL if not). Never boot a
   snapshot to serve agents. Rebuilding the base or a snapshot is a deliberate,
   explicitly confirmed user action, never an implicit side effect of adding
   a workspace.
2. **Everything that must fork lives on the instance disk**
   (`~/.lima/*/disk`): repos, `node_modules`/deps, Postgres `PGDATA`, Redis dir.
   Anything on a Lima host mount (default: your home dir via virtiofs) is
   *shared Mac files* — identical in every workspace. Workspaces must use
   `--mount-none` unless a mount is deliberately read-only/host-shared.
   Docker volumes / bind mounts have the same problem: outside the disk, not forked.
3. **RAM is not shared.** Disk forks share blocks; memory does not. Each running
   workspace pays guest OS + its services (Redis loads its dataset per guest).
   CPU is contended, not reserved. Design for few-running/many-stopped workspaces.
4. **Cloud-init/provision re-runs on every boot of every workspace.** Lima provision
   scripts (`boot`/`system`/`user`/`data`) run via `scripts_per_boot`. They must
   be *idempotent*; `data` overwrites by default (`overwrite: false` to preserve).
   Provision scripts that install packages must notice work already done, or
   they will re-write blocks and silently unshare the disk on each boot.
5. **Writes never flow back.** A workspace's writes (migrations, package installs,
   logs, Redis rewrite) privatize blocks in that workspace only. Rewriting a whole
   file (editor tmp+rename, package-manager rewrite, Redis dump rewrite)
   privatizes the whole file. Deleting inside the guest does not return blocks
   to the host until overwritten.
6. **Block granularity motto:** fork at the disk, not the file. (Docker overlay
   copies a whole file on first write — 2 GB DB file touched ⇒ 2 GB. Lima/APFS
   clonefile copies only written blocks. Prefer Lima route for DB-heavy fan-out.)
7. **Limatree stays below git — one bake-time exception.** No repo/branch
   concepts in the registry, command or flag names, or (outside `bake`
   validation) error messages; nothing may learn what is checked out inside
   a workspace. `repos:` entries in `limatree.yaml` are the exception: `bake`
   reads them to transfer host repos into the base, and limatree passes
   `source:`/`ref:` verbatim to `git bundle`, runs each entry's `bake:` verbatim
   in the guest at its destination, and injects its `start:` as a provision entry
   at clone time — it never interprets refs, branches, or the scripts, and
   records no repo state per workspace.
8. **Thin wrapper: Lima does mechanisms, limatree does project workflow.** Lima
   already owns template format/editing/validation, provisioning/cloud-init,
   VM lifecycle, global list/delete, and the disk CoW — never reimplement any
   of it. Limatree adds only what Lima's flat global namespace lacks: project
   naming/scoping (`<project>-base`, `<project>-snapshot-<tag>`,
   `<project>-<workspace>`), provenance (which snapshot each workspace forked
   from), guarded sequences (`bake` = create the base from `lima-config:`
   — the Lima template, e.g. the starter `lima.yaml` — start it,
   wait ready, run top-level `bake:` once in the guest, for each `repos:` entry
   bundle the host `source:` at `ref:`, copy the bundle in, clone/check out at
   `workdir:`/`destination:`, run the entry's `bake:` once at the destination →
   stop; `add` injects top-level and per-repo `start:` scripts as provision entries
   via `limactl clone --set` at clone time; snapshot requires a stopped base), and
   `init` scaffolding. Passthrough commands (`start`/`stop`/`shell`/`rm`/`ls`) only resolve short names,
   apply safety refusals, and call `limactl`. If a command cannot point at
   naming, provenance, a guarded sequence, or scaffolding, it should not exist
   — use `limactl` directly. The per-boot scripts limatree owns are `start:` (see
   vocabulary), injected as `provision:` entries at clone time — never at base
   create, so `start:` never runs during `bake`; `provision:` written by hand in
   the Lima template still runs on the base's first boot and must tolerate that.

## Concepts & vocabulary

- **Base** — the single working Lima instance per project (`<project>-base`),
  created by `bake` from the Lima template (first boot runs its `provision:`
  scripts), stopped before snapshotting. Never serves agents. (The word is
  `base`, never the old name for this thing.)
- **Snapshot** — a named, frozen CoW copy of the stopped base disk
  (`<project>-snapshot-<tag>`), itself a stopped Lima instance that is never
  booted. The source workspaces fork from. **Deferred**: until snapshots
  land, `add` forks workspaces directly from the stopped base. This is *not* Lima's
  `limactl snapshot` (in-place restore points inside one instance); limatree
  does not expose that command.
- **Workspace** — a per-agent forked Lima instance (`<project>-<workspace>`)
  cloned from the base (or a snapshot, once deferred snapshots land): the Docker-container analogue. Own kernel, own RAM,
  own `localhost` services, its own disk blocks once written. May contain many
  repos; limatree records only `workspace name → source instance` (the base
  until snapshots land).
- **Workdir** — the guest directory repos live under (`workdir:` in
  `limatree.yaml`, default `~/workspace`; `~` expands inside the guest). Each
  repo's `destination:` is relative to it, landing at `<workdir>/<destination>`
  on the instance disk. Baked into the base by `bake`; inherited by every
  workspace forked from the snapshot.
- **Bake** — once-only shell run inside the guest during `bake`, while baking
  the base. Top-level `bake:` in `limatree.yaml` runs first, in the guest home
  directory, before any repo is cloned (machine-level installs/seeds belong
  here); a repo entry's `bake:` runs after that repo's clone/checkout, with the
  destination as working directory (repo-level installs belong here). Either
  level's `bake:` failure stops the base. Runs as the guest user with
  `~/.local/bin` on `PATH`; use `sudo` explicitly for root work. Never per boot.
- **Start** — per-boot shell injected as `provision:` entries into each workspace
  at `add` clone time (top-level `start:` as a `system` entry first, then each
  repo's `start:` as a `user` entry with the destination as working directory).
  The base never receives `start:`, so it never runs during `bake`; every later
  boot of a workspace runs it from the instance's stored template. Start scripts
  may assume `bake:` artifacts exist (binaries, seeded data) and must be
  idempotent — start services here, never install.
- **Repo** (entry under `repos:` in `limatree.yaml`) — a host git repo `bake`
  bakes into the base. Fields: `source:` — host repo path, absolute or
  relative to the `limatree.yaml` directory; `destination:` — relative path
  under `workdir:`, unique across entries, no `..`; `ref:` — git ref bundled
  from the source (committed history only; uncommitted work never transfers)
  and checked out at the destination; `bake:`/`start:` — optional multiline
  shell (see Bake/Start above).
- **Lima template** (referenced by `lima-config:` in `limatree.yaml`) — a Lima
  YAML file (or any locator `limactl create` accepts) holding Lima's own schema:
  images, sizing, mounts, and per-boot `provision:` scripts that install deps
  and seed service data. Limatree passes the reference verbatim and never
  parses, duplicates, or edits its keys; `init` only scaffolds a starter file.
  Rendered size/image defaults live here, nowhere in limatree's config. The
  starter `lima.yaml` is self-contained: its own `base:` key pulls the Alpine
  `_images` template, it carries the containerd opt-out, sizing, and
  `provision:`. (An earlier three-file layout split the Alpine/containerd
  defaults into a separate `base.yaml`; it was folded into `lima.yaml` —
  option A — and `init` no longer writes it.)
- **Guest path** — a location *inside* the guest, on the instance disk (chosen
  by the template's provision scripts / the user, never by limatree semantics).

## CLI map (Cobra, `cmd/`)

Commands land one at a time as the user directs, TDD first — do not
speculatively implement beyond the directed command. No aliases: one canonical
name per command (per the DDD rule below).

| Command | Purpose | Status |
|---|---|---|
| `limatree` (root) | prints help; loads config into Viper on subcommand runs | ✅ |
| `limatree completion <shell>` | Cobra-generated | ✅ automatic |
| `limatree init [dir]` | Scaffold `limatree.yaml` + starter Lima template (`lima.yaml`) + `.limatree/` state dir; refuse overwrite | ✅ |
| `limatree bake` | Bake the base: create it from `lima-config:` (the Lima template, e.g. starter `lima.yaml`), start it (template `provision:` runs), wait ready, run top-level `bake:`, bake each `repos:` entry in (bundle → clone/checkout under `workdir:` → run its `bake:`), stop it cleanly; refuse if the base already exists | ✅ |
| `limatree snapshot create <tag>` | Freeze the stopped base disk as a named snapshot instance | ⏸ deferred (add forks from base until needed) |
| `limatree snapshot list` | List snapshots | ⏸ deferred |
| `limatree snapshot delete <tag>` | Delete a snapshot instance | ⏸ deferred |
| `limatree add <workspace> [--no-start]` | Fork a workspace from the stopped base (snapshot deferred), inject `start:` scripts as provision entries at clone time, record its source in the registry; start by default | ✅ |
| `limatree rm <workspace> --force` | Stop if running, delete workspace instance + registry entry; refuse base/snapshot names and unregistered workspaces; --force required | ✅ |
| `limatree ls` | List workspaces: name, source instance, Lima status, created | ✅ |
| `limatree start <workspace>` | Start a stopped workspace | ✅ |
| `limatree stop <workspace>` | Clean shutdown of a workspace | ✅ |
| `limatree shell <workspace> [-- <command...>]` | Interactive shell inside a workspace, or run one command (`--start` passthrough, so exec is native) | ✅ |
| `limatree info [workspace]` | Show limatree config + base (and workspace, if given) instance details + Lima system info | ✅ |

## Package layout (keep it this shape)

```
main.go                 → cmd.Execute()
cmd/root.go             root command + Viper wiring only, until a command is directed
cmd/<command>.go        one file per directed command
tmpl/                   embedded Go templates for files commands scaffold
                        (rendered via tmpl.Render<...>Content, never hardcoded strings)
```

- **Viper owns flags and config.** `spf13/viper` is the single mechanism for
  CLI flags, `limatree.yaml`, and `LIMATREE_*` environment variables. Do not
  hand-roll a config parser. The deleted `internal/config` is not coming back.
- New commands bind their own flags into Viper (`viper.BindPFlag`) in their
  `init()` and read values with `viper.Get*`. Keys are the flag names.
- There is no `internal/` tree right now. Add packages only when a directed
  command actually needs them.

## Explicit non-goals / deferred (decide, don't drift into)

- **No live/memory fork** (resume running processes). Disk fork + normal boot,
  cloud-init re-run. (E2B/Modal do memory fork hosted; not local Lima.)
- **No host-side folder.** Agents work *inside* the guest (via `limactl shell`).
  There is no Mac-hovering checkout to open in an editor — that's Clove's shape.
- **Per-workspace bake automation** — deferred. Repos are baked into the base
  at `bake` time (top-level and per-repo `bake:` included); per-boot work is
  `start:` (injected at `add` clone time) plus hand-written `provision:` in the
  Lima template. Anything else inside a workspace stays manual (via `shell`,
  which also runs commands natively) — a workspace already inherits the base's
  installed deps via the disk fork. `add` never re-runs `bake:`, and editing
  `start:` affects only workspaces added afterwards.
- **Prune/GC of stale workspaces**, disk-usage reporting (`du` per workspace),
  port publishing from guests to host — deferred, likely future subcommands.

## Development rules (hard)

1. **TDD — test-driven development, always.** Write the failing test first,
   run it and watch it fail for the expected reason, then write the minimum
   implementation to pass, then refactor with the test green. No production
   code lands without a test that failed before it existed. Tests exercise
   behaviour through the public surface (CLI commands/flags, config keys,
   exported domain types), never implementation details.
2. **DDD — domain-driven design, one ubiquitous language.** The codebase
   speaks the domain language of `Concepts & vocabulary` above, word for
   word, everywhere: docs, config keys, CLI commands and flags, exported Go
   identifiers, tests, and error messages must use the same wording for the
   same concept. One concept, one canonical term — never introduce a synonym
   (`fork`/`copy`/`duplicate` for one concept) in code or API. A new domain
   term is added to `Concepts & vocabulary` first, then used identically in
   code and public API; renaming a term renames it everywhere in the same
   change.

## Conventions

- **Never add comments to any file unless the user explicitly asks for that
  specific comment.** No doc comments, no section banners, no commented-out
  code. This overrides default Go style (`gofmt` does not require comments).
- **Names carry the intent, so comments are never needed to explain them.**
  Prefer long, explicit names that say what is acted on, from where, and to
  where — e.g. `readLimatreeConfigFileIntoViper`, `baseVMInstanceName`,
  `snapshotVMInstanceName`, `workspaceVMInstanceName`,
  `limatreeConfigFilePathFlagValue`. Forbidden: vague verbs that hide the
  action (`resolveXXX`, `normalizeYYY`, `handle`, `process`, `manage`,
  `get`, `do`) and vague nouns (`data`, `info`, `util`, `temp`, `manager`,
  `helper`). If a reader needs a comment to know what a name means, rename it.
- Go + Cobra + Viper; deps: `spf13/cobra`, `spf13/viper`. Justify additions.
  Build with `mise run build` (see `mise.toml`).
- Errors: short, actionable, name the next command to run. Refuse destructive
  ops without an explicit flag (`--force`/`--yes`).
- `limactl` calls pass stdio through for interactive/long ops; use `--format json`
  + parse for status reads.
- Instance names: `<project-name-slug>-base`, `<project-name-slug>-snapshot-<tag>`,
  `<project-name-slug>-<workspace>`. The project name in `limatree.yaml` is a
  slug (`slugifyDirectoryBaseNameIntoProjectName` in `cmd/init.go`).
- Config: `limatree.yaml` holds `project`, `lima-config:` (a Lima locator
  passed verbatim to `limactl create`), optional `workdir:` (default
  `~/workspace`), optional top-level `bake:`/`start:` scripts, and optional
  `repos:` entries (`source:`/`destination:`/`ref:`/multiline `bake:`/`start:`)
  baked into the base by `bake`. `init` scaffolds
  only `project` + `lima-config:` for now — `tmpl/` stays as-is unless
  directed. Image, `vmType` (`vz` on macOS
  by default; Apple Virtualization.framework — not QEMU — unless user installs
  QEMU), CPUs, memory, disk, and mounts live in the Lima template, never
  duplicated here. Linux guest needs systemd/OpenRC + cloud-init + sudo
  preinstalled.
- Verify before claiming done: `mise run build && go vet ./...` and exercise
  `./dist/limatree --help` and `./dist/limatree completion bash` (plus every
  command that exists at the time). `mise run build` writes the binary to
  `dist/limatree`; `dist/` is gitignored.

## Reference facts (checked against Lima 2.3.1 locally)

- `limactl clone OLD NEW --mount-none --start -y` — refuses a running source.
- `limactl shell [--start] INSTANCE [COMMAND...]` — with a command it runs the
  command non-interactively (so `limatree shell` covers exec; no separate exec command).
- `limactl snapshot create|apply|delete|list INSTANCE` — in-place restore
  points inside one instance; *not* limatree's snapshot concept.
- `limactl list --format json` fields include `name,status,vmType,arch,cpus,memory,disk`.
- Lima provision modes: `boot` (pre-network, /bin/sh) → built-in → `dependency` →
  `data`/`yq` → `system` (root) → `user`; plus `probes` readiness. All per-boot
  (processed per boot by cloud-init stages; `system`/`user` via
  `scripts_per_boot`). Lima has no build-once key — install-once behaviour is a
  guarded provision script or external orchestration.
- `limactl template copy|validate|yq` handle template files; limatree never
  parses or edits Lima templates beyond scaffolding a starter file in `init`.
- Lima template `base:` locators resolve relative to the main template file
  and compose recursively (verified locally: `lima.yaml` → `./base.yaml` →
  `template:_images/alpine-3.24` merged correctly at instance create; the
  starter template now inlines that chain directly). Lima also tolerates
  unknown top-level keys in a template file with non-strict-mode warnings
  (verified) — limatree does not rely on that.
- Templates live in `/opt/homebrew/share/lima/templates` on this machine.
