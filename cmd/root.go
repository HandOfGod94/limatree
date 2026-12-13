// Package cmd wires the limatree CLI (Cobra).
//
// Command map (see AGENTS.md / README.md for the concepts):
//
//	root
//	├── init        scaffold limatree.yaml in a project
//	├── doctor      check limactl / prerequisites
//	├── config      show effective config
//	├── golden      bake & inspect the golden VM
//	│   ├── create  start the golden instance from the config template
//	│   ├── status  limactl status of the golden instance
//	│   └── rebuild delete + recreate the golden (destructive)
//	├── new         fork golden -> clone for a branch (alias: clone, fork)
//	├── list        clones from the registry + limactl status
//	├── shell       open a shell / run a command inside a clone
//	├── start/stop  lifecycle for a clone
//	└── rm          delete a clone (never the golden)
//
// `completion` is provided by Cobra automatically.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/config"
	"github.com/handofgod94/limatree/internal/registry"
)

var (
	flagConfig string // explicit --config path
	flagDir    string // explicit project dir (default: find upward from cwd)
)

// rootCmd is the base command. RunE shows help when called bare.
var rootCmd = &cobra.Command{
	Use:   "limatree",
	Short: "Lima CoW copies of a git repo, for true parallel agent workspaces",
	Long: `limatree forks a warmed, stopped Lima VM (the "golden" image) into one
copy-on-write disk per agent/branch.

The golden VM holds the repo, dependencies, and service data files (Postgres,
Redis, ...) on its instance disk. Each clone boots its own VM on a clonefile
copy of that disk, so every clone has private localhost services — same ports,
no port offsets — while unchanged disk blocks stay shared on APFS.`,
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&flagConfig, "config", "", "path to limatree.yaml (default: search upward from cwd)")
	rootCmd.PersistentFlags().StringVar(&flagDir, "project", "", "project directory (default: search upward from cwd)")
	rootCmd.CompletionOptions.DisableDefaultCmd = false // keep `limatree completion`
}

// startDir is where config search begins.
func startDir() string {
	if flagDir != "" {
		return flagDir
	}
	dir, _ := os.Getwd()
	return dir
}

// loadProject finds + loads limatree.yaml and its project root.
func loadProject() (cfg *config.Config, path, root string, err error) {
	if flagConfig != "" {
		cfg, err = config.Load(flagConfig)
		if err != nil {
			return nil, "", "", err
		}
		dir := flagProjectDir(flagConfig)
		return cfg, flagConfig, dir, nil
	}
	path, root, err = config.Find(startDir())
	if err != nil {
		return nil, "", "", err
	}
	cfg, err = config.Load(path)
	return cfg, path, root, err
}

func flagProjectDir(cfgPath string) string {
	// Best-effort project root for an explicit --config: its directory.
	// (Config dir == project root in the normal layout.)
	for i := len(cfgPath) - 1; i >= 0; i-- {
		if cfgPath[i] == '/' {
			if i == 0 {
				return "/"
			}
			return cfgPath[:i]
		}
	}
	return "."
}

func loadRegistry(root string) (*registry.Registry, error) {
	return registry.Load(registry.Path(root))
}

func fail(format string, args ...any) error { return fmt.Errorf(format, args...) }
