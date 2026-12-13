package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/lima"
)

var goldenCmd = &cobra.Command{
	Use:   "golden",
	Short: "Bake and inspect the golden VM",
	Long: `The golden VM is the warmed, stopped Lima instance every clone forks from.
Build it once: repo, dependencies, and service data (Postgres/Redis files) on
the instance disk, services shut down cleanly. Never boot it to serve agents —
clones boot from copies of its disk.`,
}

var goldenCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Start the golden VM from limatree.yaml (first boot)",
	Long: `Creates and starts the golden Lima instance from config's lima.template.

After it boots: shell in, run your warm steps (install deps, clone the repo
onto the instance disk, seed services), then STOP it:

  limatree shell <golden>        # or: limactl shell <golden>
  ... warm ...
  limactl stop <golden>

A stopped golden is immutable. Clones are forks of its stopped disk.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, _, _, err := loadProject()
		if err != nil {
			return err
		}
		if !lima.Available() {
			return fail("limactl not found on PATH — install Lima: https://lima-vm.io/docs/installation/")
		}
		name := cfg.GoldenInstance()
		if inst, _ := lima.Get(name); inst != nil {
			return fail("golden instance %q already exists (status: %s); use `golden status`, or `golden rebuild` to start over", name, inst.Status)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "creating golden instance %q from template %q...\n", name, cfg.Lima.Template)
		return lima.RunCmd("create", "--name", name, "-y", cfg.Lima.Template)
	},
}

var goldenStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show the golden instance status",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, _, _, err := loadProject()
		if err != nil {
			return err
		}
		inst, err := lima.Get(cfg.GoldenInstance())
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\tvmType=%s arch=%s cpus=%d\n",
			inst.Name, inst.Status, inst.VMType, inst.Arch, inst.CPUs)
		if inst.Status == "Running" {
			fmt.Fprintln(cmd.OutOrStdout(), "note: golden must be STOPPED before cloning (clean service shutdown, consistent disk)")
		}
		return nil
	},
}

var goldenRebuildCmd = &cobra.Command{
	Use:   "rebuild",
	Short: "Delete and recreate the golden VM (destructive)",
	Long: `Stops and deletes the golden instance, then recreates it fresh from the
template. Existing clones are NOT affected (they forked copies), but they no
longer share blocks with the new golden. Requires --yes.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !flagYes {
			return fail("refusing to delete the golden without --yes")
		}
		cfg, _, _, err := loadProject()
		if err != nil {
			return err
		}
		name := cfg.GoldenInstance()
		if inst, _ := lima.Get(name); inst != nil {
			if inst.Status == "Running" {
				if err := lima.Stop(name); err != nil {
					return err
				}
			}
			if err := lima.Delete(name); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted golden %q\n", name)
		}
		return goldenCreateCmd.RunE(cmd, args)
	},
}

var flagYes bool

func init() {
	goldenRebuildCmd.Flags().BoolVarP(&flagYes, "yes", "y", false, "confirm deleting the golden VM")
	goldenCmd.AddCommand(goldenCreateCmd, goldenStatusCmd, goldenRebuildCmd)
	rootCmd.AddCommand(goldenCmd)
}
