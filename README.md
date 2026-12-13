# Limatree

Lima CoW copies of a git repo for true multi-agent parallelization.

Warm one Lima VM once — repo, dependencies, Postgres/Redis data files, all on
its disk. Stop it. Then fork it per agent/branch with `limactl clone`
(APFS copy-on-write on macOS). Each clone is a separate machine whose disk
blocks are shared with the golden until it writes, with its own
Postgres/Redis/app on the *same* localhost ports. No port offsets, no shared
database, no compose-project juggling.

```
golden VM (stopped, immutable)
  ~/.lima/<project>-golden/disk
        │ fork per agent/branch
        ├─ <project>-feat-login   disk: shared blocks until written · RAM: own
        └─ <project>-fix-tests    postgres :5432  ← its own, in every guest
```

RAM is **not** shared (each running VM pays for its OS + services). Disk is.
Idle clones cost almost nothing; a clone grows only where it writes.

## Status

Scaffold only: a Go + Cobra root command with Viper wired for flags, config
file, and environment. No subcommands yet — they land one at a time when
directed. See [AGENTS.md](AGENTS.md) for the full model, invariants, and
package rules.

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

> ⚠️ The repo and service data **must** live on the instance disk inside the
> guest. Anything on a Lima host mount (your home dir) is the same Mac files
> in every clone — shared, not forked. Clones must be created with
> `--mount-none`.

## How it differs from Clove / worktrees / Docker

- **vs git worktrees:** a worktree is only tracked files, one branch per
  checkout, services still shared on the host. A limatree clone is a whole
  machine: deps, DB files, and processes included, same ports everywhere.
- **vs Clove:** Clove CoWs a repo *folder* on the host (golden image mounted
  as a directory + worktree) and gives you `CLOVE_ID`/`CLOVE_PORT_OFFSET` to
  isolate services yourself. limatree CoWs a *VM disk*; isolation is real,
  not naming. Trade-off: no host folder — agents live inside the guest.
- **vs Docker:** a container is the same idea lighter (shared image layers,
  private netns), but its overlay copies whole files on first write and all
  containers share one kernel + one VM disk. Choose Lima when a 2 GB Postgres
  file should fork by blocks, not by file.

## Design docs

[AGENTS.md](AGENTS.md) — model, hard invariants (stopped immutable golden,
instance-disk-only data, per-boot cloud-init, RAM not shared), package layout,
and explicit non-goals. Read it before changing behaviour.
