# limatree — agent context & rules

Lima CoW copies of a git repo for true parallel agent workspaces.
One golden Lima VM, forked per agent/branch. Disk shared until written;
each clone is a separate machine with private `localhost` services.

## TL;DR model

```
~/.lima/<project>-golden/disk        ← golden VM, STOPPED, immutable
        │  limactl clone (APFS clonefile on macOS ⇒ CoW)
        ├─ ~/.lima/<project>-feat-login/disk   ← clone: own kernel, own RAM,
        ├─ ~/.lima/<project>-fix-tests/disk       own Postgres/Redis, port 5432
        └─ ...                                    is *its own* 5432 in each guest
```

- **Fork = `limactl clone` of a stopped golden.** Unchanged blocks are shared
  (APFS `clonefile` of the instance disk file). A write privatizes only the
  written blocks. Idle clones cost ~a header; active clones grow by what they change.
- **No port offsets, no compose-project tricks.** Each guest has its own network
  namespace, so Postgres/Redis/app use the *same* ports in every clone.
  Port-offsetting (Clove-style `CLOVE_PORT_OFFSET`) only names separate full
  copies; it saves no disk and is not what we do.
- **Not Clove.** Clove CoWs a repo *folder* on the host and hands you ids/ports
  to wire services yourself. limatree CoWs a whole *machine disk* instead.
  Do not extend `.clove.toml`-style config; our config is `limatree.yaml`, whose
  job is the golden recipe + VM sizing. The copy itself is Lima's.

## Hard rules (invariants — do not violate silently)

1. **Golden is stopped and immutable.** Clone only from a stopped golden
   (clean Postgres/Redis shutdown ⇒ consistent files; crash recovery replays
   WAL if not). Never boot the golden to serve agents. Rebuilding the golden
   is a deliberate, explicitly confirmed user action, never an implicit side
   effect of forking a clone.
2. **Everything that must fork lives on the instance disk**
   (`~/.lima/*/disk`): repo, `node_modules`/deps, Postgres `PGDATA`, Redis dir.
   Anything on a Lima host mount (default: your home dir via virtiofs) is
   *shared Mac files* — identical in every clone. Clones must use
   `--mount-none` unless a mount is deliberately read-only/host-shared.
   Docker volumes / bind mounts have the same problem: outside the disk, not forked.
3. **RAM is not shared.** Disk forks share blocks; memory does not. Each running
   clone pays guest OS + its services (Redis loads its dataset per guest).
   CPU is contended, not reserved. Design for few-running/many-stopped clones.
4. **Cloud-init/provision re-runs on every boot of every clone.** Lima provision
   scripts (`boot`/`system`/`user`/`data`) run via `scripts_per_boot`. They must
   be *idempotent*; `data` overwrites by default (`overwrite: false` to preserve).
   Warm steps that install packages must notice work already done, or they will
   re-write blocks and silently unshare the disk on each boot.
5. **Writes never flow back.** A clone's writes (migrations, `git fetch`, logs,
   Redis rewrite) privatize blocks in that clone only. Rewriting a whole file
   (editor tmp+rename, `git gc`, Redis dump rewrite) privatizes the whole file.
   Deleting inside the guest does not return blocks to the host until overwritten.
6. **Block granularity motto:** fork at the disk, not the file. (Docker overlay
   copies a whole file on first write — 2 GB DB file touched ⇒ 2 GB. Lima/APFS
   clonefile copies only written blocks. Prefer Lima route for DB-heavy fan-out.)

## Concepts & vocabulary

- **Golden VM / golden image** — warmed, stopped Lima instance (`<project>-golden`).
- **Clone** — a forked Lima instance + registry entry (`name → branch`).
- **Warm steps** (`warm:` in `limatree.yaml`) — run once while baking golden.
- **Setup steps** (`setup:`) — per-clone, after first boot (e.g. branch checkout).
  *Not yet automated* — see status below.
- **Branch-to-clone record** — undecided. The previous registry
  (`internal/registry`) was deleted on purpose; how (or whether) limatree
  records which branch each clone is for gets designed when the first
  commands land. Lima knows instances; only we would know the branch.
- **Guest path** — repo location *inside* the guest, on the instance disk.

## CLI map (Cobra, `cmd/`)

No subcommands exist yet. All previously scaffolded commands were removed
deliberately; commands are added one at a time as the user directs — do not
speculatively re-add a command surface.

| Command | Purpose | Status |
|---|---|---|
| `limatree` (root) | prints help; loads config into Viper on subcommand runs | ✅ |
| `limatree completion <shell>` | Cobra-generated | ✅ automatic |
| everything else | golden create/fork/list/shell/lifecycle/… | 🚧 not built — awaiting direction |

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
- **Setup automation** (branch checkout, installs in clones) — deferred.
  Install step stays manual unless a config step says otherwise; a clone
  already inherits golden's `node_modules` via the disk fork.
- **Sync/push of branches between clones** — deferred. Clones are separate
  repos on separate disks; merge happens on the remote. No shared object store.
- **Prune/GC of stale clones**, disk-usage reporting (`du` per clone), port
  publishing from guests to host — deferred, likely future subcommands.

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
  where — e.g. `readLimatreeConfigFileIntoViper`, `goldenVMInstanceName`,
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
- Instance names: `<sanitized-project>-golden`, `<project>-<sanitized-clone>`.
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
- `limactl shell [--start] INSTANCE [COMMAND...]`.
- `limactl list --format json` fields include `name,status,vmType,arch,cpus,memory,disk`.
- Lima provision modes: `boot` (pre-network, /bin/sh) → built-in → `dependency` →
  `data`/`yq` → `system` (root) → `user`; plus `probes` readiness. All per-boot.
- Templates live in `/opt/homebrew/share/lima/templates` on this machine.
