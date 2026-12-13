package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/lima"
	"github.com/handofgod94/limatree/internal/registry"
)

var newBranch string
var newNoStart bool

var newCmd = &cobra.Command{
	Use:     "new <name>",
	Aliases: []string{"clone", "fork", "create"},
	Short:   "Fork a new clone from the stopped golden VM",
	Long: `Fork the golden disk into a new Lima instance (APFS copy-on-write on macOS),
register name -> branch, and start it.

Inside the clone, localhost is private: Postgres/Redis/the app all use their
normal ports. Disk blocks stay shared with the golden until the clone writes.

The branch checkout inside the guest (setup: steps) is not automated yet —
after start, run: limatree shell <name> -- git -C <repo> checkout <branch>
(or wire config setup: steps; see AGENTS.md).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		cfg, _, root, err := loadProject()
		if err != nil {
			return err
		}
		reg, err := loadRegistry(root)
		if err != nil {
			return err
		}
		if _, exists := reg.Get(name); exists {
			return fail("clone %q already registered — see `limatree list`", name)
		}

		golden := cfg.GoldenInstance()
		inst, err := lima.Get(golden)
		if err != nil {
			return fail("golden %q: %v\nbake it first: limatree golden create", golden, err)
		}
		if inst.Status == "Running" {
			return fail("golden %q is running — stop it first (clean shutdown = consistent disk): limactl stop %s", golden, golden)
		}

		cloneInst := cfg.CloneInstance(name)
		fmt.Fprintf(cmd.OutOrStdout(), "forking %q -> %q (branch %q)...\n", golden, cloneInst, newBranch)
		if err := lima.Clone(golden, cloneInst, !newNoStart); err != nil {
			return err
		}
		reg.Add(registry.Entry{
			Name: name, Branch: newBranch, LimaInstance: cloneInst, Golden: golden,
		})
		if err := reg.Save(); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "registered clone %q — enter it with: limatree shell %s\n", name, name)
		return nil
	},
}

func init() {
	newCmd.Flags().StringVar(&newBranch, "branch", "", "git branch this clone is for (recorded in the registry)")
	newCmd.Flags().BoolVar(&newNoStart, "no-start", false, "clone without starting the instance")
	rootCmd.AddCommand(newCmd)
}
