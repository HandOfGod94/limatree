package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/lima"
)

// resolveClone maps a registered clone name to its Lima instance.
func resolveClone(name string) (string, error) {
	_, _, root, err := loadProject()
	if err != nil {
		return "", err
	}
	reg, err := loadRegistry(root)
	if err != nil {
		return "", err
	}
	e, ok := reg.Get(name)
	if !ok {
		return "", fail("unknown clone %q — see `limatree list`", name)
	}
	return e.LimaInstance, nil
}

var shellCmd = &cobra.Command{
	Use:   "shell <name> [command...]",
	Short: "Open a shell (or run a command) inside a clone",
	Long:  "Examples:\n  limatree shell feat-login\n  limatree shell feat-login -- git status\n  limatree shell feat-login git status",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		inst, err := resolveClone(args[0])
		if err != nil {
			return err
		}
		return lima.Shell(inst, args[1:]...)
	},
}

var startCmd = &cobra.Command{
	Use:   "start <name>",
	Short: "Start a clone",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		inst, err := resolveClone(args[0])
		if err != nil {
			return err
		}
		return lima.Start(inst)
	},
}

var stopCmd = &cobra.Command{
	Use:   "stop <name>",
	Short: "Stop a clone (clean shutdown keeps its disk consistent)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		inst, err := resolveClone(args[0])
		if err != nil {
			return err
		}
		return lima.Stop(inst)
	},
}

var rmForce bool

var rmCmd = &cobra.Command{
	Use:   "rm <name>",
	Short: "Delete a clone and unregister it (never the golden)",
	Long:  "Stops the clone if running, deletes its Lima instance (freeing its\nprivate disk blocks), and removes it from the registry. Requires --force.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !rmForce {
			return fail("refusing to delete clone %q without --force", args[0])
		}
		cfg, _, root, err := loadProject()
		if err != nil {
			return err
		}
		if args[0] == cfg.GoldenInstance() {
			return fail("refusing to delete the golden via `rm` — use `golden rebuild`")
		}
		inst, err := resolveClone(args[0])
		if err != nil {
			return err
		}
		if li, _ := lima.Get(inst); li != nil && li.Status == "Running" {
			if err := lima.Stop(inst); err != nil {
				return err
			}
		}
		if err := lima.Delete(inst); err != nil {
			return err
		}
		reg, err := loadRegistry(root)
		if err != nil {
			return err
		}
		reg.Remove(args[0])
		if err := reg.Save(); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "deleted clone %q (%s)\n", args[0], inst)
		return nil
	},
}

func init() {
	rmCmd.Flags().BoolVar(&rmForce, "force", false, "confirm deletion")
	rootCmd.AddCommand(shellCmd, startCmd, stopCmd, rmCmd)
}
