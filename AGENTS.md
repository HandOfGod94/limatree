# limatree — agent context & rules

Lima CoW forks of a warmed machine for true parallel agent workspaces.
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
  Do not extend `.clove.toml`-style config; our config is `limatree.yaml`, whose
  job is the base recipe + VM sizing. The copy itself is Lima's.
- **No git in limatree.** Limatree knows base, snapshot, and workspace only —
  never repos or branches. A workspace may contain many repos on any branches;
  checking them out is workload the user/agent does *inside* the workspace.
  No branch/repo field in config, registry, commands, or flags.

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
   Warm steps that install packages must notice work already done, or they will
   re-write blocks and silently unshare the disk on each boot.
5. **Writes never flow back.** A workspace's writes (migrations, package installs,
   logs, Redis rewrite) privatize blocks in that workspace only. Rewriting a whole
   file (editor tmp+rename, package-manager rewrite, Redis dump rewrite)
   privatizes the whole file. Deleting inside the guest does not return blocks
   to the host until overwritten.
6. **Block granularity motto:** fork at the disk, not the file. (Docker overlay
   copies a whole file on first write — 2 GB DB file touched ⇒ 2 GB. Lima/APFS
   clonefile copies only written blocks. Prefer Lima route for DB-heavy fan-out.)
7. **Limatree stays below git.** No repo/branch concepts in `limatree.yaml`, the
   registry, command or flag names, or error messages. If a feature needs to
   know what is checked out inside a workspace, it does not belong in limatree.

## Concepts & vocabulary

- **Base** — the single working Lima instance per project (`<project>-base`),
  created and warmed by `setup`, stopped before snapshotting. Never serves
  agents. (The word is `base`, never the old name for this thing.)
- **Snapshot** — a named, frozen CoW copy of the stopped base disk
  (`<project>-snapshot-<tag>`), itself a stopped Lima instance that is never
  booted. The source workspaces fork from. This is *not* Lima's
  `limactl snapshot` (in-place restore points inside one instance); limatree
  does not expose that command.
- **Workspace** — a per-agent forked Lima instance (`<project>-<workspace>`)
  cloned from a snapshot: the Docker-container analogue. Own kernel, own RAM,
  own `localhost` services, its own disk blocks once written. May contain many
  repos; limatree records only `workspace name → source snapshot`.
- **Warm steps** (`warm:` in `limatree.yaml`) — arbitrary shell run once in the
  base by `setup` (clone repos, install deps, seed service data). Limatree does
  not interpret them.
- **Guest path** — a location *inside* the guest, on the instance disk (chosen
  by warm steps / the user, never by limatree config semantics).

## CLI map (Cobra, `cmd/`)

Commands land one at a time as the user directs, TDD first — do not
speculatively implement beyond the directed command. No aliases: one canonical
name per command (per the DDD rule below).

| Command | Purpose | Status |
|---|---|---|
| `limatree` (root) | prints help; loads config into Viper on subcommand runs | ✅ |
| `limatree completion <shell>` | Cobra-generated | ✅ automatic |
| `limatree init [dir]` | Scaffold `limatree.yaml` + `.limatree/` state dir; refuse overwrite | 🚧 TODO |
| `limatree setup` | Create the base instance, run `warm:` steps, stop it cleanly | 🚧 TODO |
| `limatree snapshot create <tag>` | Freeze the stopped base disk as a named snapshot instance | 🚧 TODO |
| `limatree snapshot list` | List snapshots | 🚧 TODO |
| `limatree snapshot delete <tag>` | Delete a snapshot instance | 🚧 TODO |
| `limatree add <workspace> [--from <tag>] [--no-start]` | Fork a workspace from a snapshot and record its source; start by default | 🚧 TODO |
| `limatree rm <workspace> [--force]` | Stop if running, delete workspace instance + registry entry; refuse base/snapshot names | 🚧 TODO |
| `limatree ls` | List workspaces: name, source snapshot, Lima status, created | 🚧 TODO |
| `limatree start <workspace>` | Start a stopped workspace | 🚧 TODO |
| `limatree stop <workspace>` | Clean shutdown of a workspace | 🚧 TODO |
| `limatree shell <workspace>` | Interactive shell inside a workspace | 🚧 TODO |
| `limatree exec <workspace> <command...>` | Run one command inside a workspace without an interactive shell; pass through stdio and exit code | 🚧 TODO |

## Package layout (keep it this shape)

```
main.go                 → cmd.Execute()
cmd/root.go             root command + Viper wiring only, until a command is directed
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
- **Per-workspace setup automation** — deferred. Install/checkout steps inside a
  workspace stay manual (via `shell`/`exec`) unless a future config step says
  otherwise; a workspace already inherits the base's installed deps via the
  disk fork.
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
- Instance names: `<sanitized-project>-base`, `<project>-snapshot-<tag>`,
  `<project>-<workspace>`.
- Config defaults: template `ubuntu`, `vmType: vz` (macOS default; Apple
  Virtualization.framework — not QEMU — unless user installs QEMU).
  Linux guest needs systemd/OpenRC + cloud-init + sudo preinstalled.
  The `limatree.yaml` key schema is not finalized — Viper reads the file and
  env vars; keys get defined as commands that consume them land.
- Verify before claiming done: `mise run build && go vet ./...` and exercise
  `./dist/limatree --help` and `./dist/limatree completion bash` (plus every
  command that exists at the time). `mise run build` writes the binary to
  `dist/limatree`; `dist/` is gitignored.

## Reference facts (checked against Lima 2.3.1 locally)

- `limactl clone OLD NEW --mount-none --start -y` — refuses a running source.
- `limactl shell [--start] INSTANCE [COMMAND...]` — with a command it runs the
  command non-interactively (the mechanism behind `limatree exec`).
- `limactl snapshot create|apply|delete|list INSTANCE` — in-place restore
  points inside one instance; *not* limatree's snapshot concept.
- `limactl list --format json` fields include `name,status,vmType,arch,cpus,memory,disk`.
- Lima provision modes: `boot` (pre-network, /bin/sh) → built-in → `dependency` →
  `data`/`yq` → `system` (root) → `user`; plus `probes` readiness. All per-boot.
- Templates live in `/opt/homebrew/share/lima/templates` on this machine.
