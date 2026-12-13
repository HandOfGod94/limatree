# limatree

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
        │ limatree new feat-login --branch feat/login
        ├─ <project>-feat-login   disk: shared blocks until written · RAM: own
        └─ <project>-fix-tests    postgres :5432  ← its own, in every guest
```

RAM is **not** shared (each running VM pays for its OS + services). Disk is.
Idle clones cost almost nothing; a clone grows only where it writes.

## Status

Scaffold: Cobra CLI with the command skeleton wired to `limactl`
(create/clone/list/shell/start/stop/rm), config + registry plumbing.
Branch checkout / setup automation inside clones is **not automated yet** —
see [AGENTS.md](AGENTS.md) for the full model, invariants, and roadmap.

## Prerequisites

- [Lima](https://lima-vm.io/docs/installation/) (`limactl`) — on macOS the
  default driver is `vz` (Apple Virtualization.framework); QEMU is optional.
- Go 1.27+ (see `mise.toml`, or just `go build`).

## Usage

```sh
go build -o limatree .          # or: go install .

limatree init                   # write limatree.yaml + .limatree/ in this repo
$EDITOR limatree.yaml          # set template, sizing, warm: steps
limatree doctor                 # check limactl / platform / config

limatree golden create          # boot the golden VM once
limatree shell <project>-golden # warm it: install deps, clone repo onto the
                                # instance disk, seed Postgres/Redis …
limactl stop <project>-golden   # clean stop ⇒ consistent, immutable golden

limatree new feat-login --branch feat/login   # CoW fork + start + register
limatree list                                 # name · branch · status
limatree shell feat-login                     # work inside the guest
limatree stop feat-login
limatree rm feat-login --force                # delete clone + unregister
```

### Commands

| Command | What it does |
|---|---|
| `init [dir]` | Scaffold `limatree.yaml` (refuses to overwrite) |
| `doctor` | limactl / platform / config checks |
| `config` | Print effective `limatree.yaml` |
| `golden create` | Create golden instance from `lima.template` |
| `golden status` | Golden status (warns if it must be stopped before cloning) |
| `golden rebuild --yes` | Delete + recreate golden (existing clones unaffected) |
| `new <name> --branch <b>` | Fork stopped golden → clone (aliases: `clone`, `fork`, `create`) |
| `list` (`ls`, `ps`) | Registered clones with branch + Lima status |
| `shell <name> [cmd...]` | Shell / one-off command inside a clone |
| `start` / `stop <name>` | Clone lifecycle |
| `rm <name> --force` | Stop + delete clone, unregister (never deletes golden) |
| `completion <shell>` | Cobra-generated shell completion |

Global flags: `--config <path>`, `--project <dir>` (both default to searching
upward from cwd for `limatree.yaml`).

### Config (`limatree.yaml`)

```yaml
project: limatree
repo:
  guestPath: /home/agent/limatree   # inside the guest, ON the instance disk
  defaultBranch: main
lima:
  template: ubuntu                  # ubuntu | alpine | debian | … (needs cloud-init)
  vmType: vz                         # macOS default; qemu optional
  cpus: 4
  memory: 4GiB
  disk: 100GiB
warm:                                # run once while baking the golden
  - sudo apt-get install -y postgresql redis-server
setup: []                            # per-clone steps (planned, not automated yet)
```

> ⚠️ The repo and service data **must** live on the instance disk inside the
> guest. Anything on a Lima host mount (your home dir) is the same Mac files
> in every clone — shared, not forked. Clones are created with `--mount-none`.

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
