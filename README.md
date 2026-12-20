# Limatree

> Proof-of-concept work.
>
> This is still very much work in prgress.



Lima CoW forks of a started machine for true multi-agent parallelization.

Start one Lima VM once — repos, dependencies, Postgres/Redis data files, all on
its disk. Stop it, freeze it as a snapshot, then fork a workspace per agent
with `limactl clone` (APFS copy-on-write on macOS). Each workspace is a
separate machine — the container analogue, but a whole VM — whose disk blocks
are shared with the snapshot until it writes, with its own
Postgres/Redis/app on the *same* localhost ports. No port offsets, no shared
database, no compose-project juggling.

Limatree knows nothing about git inside a workspace: a workspace may hold
many repos on any branches, and checking those out there is work done
*inside* it. The one exception is `bake`, which bakes the host repos listed
under `repos:` in `limatree.yaml` into the base (under `workdir:`, default
`~/workspace`) so every workspace inherits them.

```
base VM (working instance, stopped before snapshotting)
  ~/.lima/<project>-base/disk
        │ snapshot create v1 (frozen, never booted)
        ▼
  ~/.lima/<project>-snapshot-v1/disk
        │ fork per workspace
        ├─ <project>-feat-login   disk: shared blocks until written · RAM: own
        └─ <project>-fix-tests    postgres :5432  ← its own, in every guest
```

RAM is **not** shared (each running VM pays for its OS + services). Disk is.
Idle workspaces cost almost nothing; a workspace grows only where it writes.

## Status

Scaffold only: a Go + Cobra root command with Viper wired for flags, config
file, and environment. No subcommands yet — they land one at a time when
directed, test-driven. See [AGENTS.md](AGENTS.md) for the full model,
invariants, and package rules.

## Commands (TODO)

- [x] `limatree init [dir]` — scaffold `limatree.yaml` + starter Lima template (`lima.yaml`) + `.limatree/` state dir
- [x] `limatree bake` — bake the base instance from `lima-config:` (starter `lima.yaml`), run top-level `bake:`, bake in each `repos:` entry (bundle → checkout under `workdir:` → run its `bake:`), stop it cleanly
- [ ] `limatree snapshot create <tag>` — freeze the stopped base disk as a named snapshot (deferred; `add` forks from base for now)
- [ ] `limatree snapshot list` — list snapshots
- [ ] `limatree snapshot delete <tag>` — delete a snapshot
- [x] `limatree add <workspace> [--no-start]` — fork a workspace from the stopped base instance, injecting `start:` scripts as provision at clone time
- [x] `limatree rm <workspace> --force` — stop (if running) and delete a workspace + registry entry
- [x] `limatree ls` — list workspaces with source instance and status
- [x] `limatree start <workspace>` — start a stopped workspace
- [x] `limatree stop <workspace>` — cleanly shut down a workspace
- [x] `limatree shell <workspace> [-- <command...>]` — interactive shell, or run one command, inside a workspace
- [x] `limatree info [workspace]` — limatree config + base/workspace instance + Lima system info

## Prerequisites

- [Lima](https://lima-vm.io/docs/installation/) (`limactl`) — on macOS the
  default driver is `vz` (Apple Virtualization.framework); QEMU is optional.
- Go 1.27+ via [mise](https://mise.jdx.dev/) (see `mise.toml`).

## Build and run

```sh
mise run build    # go build -o dist/limatree .
./dist/limatree --help
./dist/limatree completion bash
```

Global flag: `--config <path>` — path to the limatree config file. Without
it, Viper looks for `limatree.yaml` in the current directory and reads
`LIMATREE_*` environment variables. The config key schema is defined as
subcommands that consume keys land.

> ⚠️ Everything that must fork **must** live on the instance disk inside the
> guest. Anything on a Lima host mount (your home dir) is the same Mac files
> in every workspace — shared, not forked. Workspaces must be created with
> `--mount-none`.

## How it differs from Clove / Docker / worktrees

- **vs Docker:** a workspace is the container analogue — private network
  namespace, same ports everywhere — but a whole VM with a block-level disk
  fork instead of a file-level overlay. A 2 GB Postgres file touched in one
  workspace privatizes only the written blocks here; Docker's overlay copies
  the whole file on first write, and all containers share one kernel + one
  VM disk.
- **vs Clove:** Clove CoWs a repo *folder* on the host (mounted image +
  worktree) and gives you `CLOVE_ID`/`CLOVE_PORT_OFFSET` to isolate services
  yourself. limatree CoWs a *VM disk*; isolation is real, not naming.
  Trade-off: no host folder — agents live inside the guest.
- **vs git worktrees:** a worktree is a host-side, git-level concept (tracked
  files only, one branch per checkout, services still shared on the host).
  Limatree deliberately stays below git — it forks machines, and each
  workspace runs whatever repos/branches its workload wants.

## Design docs

[AGENTS.md](AGENTS.md) — model, hard invariants (stopped base, immutable
snapshots, instance-disk-only data, per-boot cloud-init, RAM not shared),
package layout, and explicit non-goals. Read it before changing behaviour.
