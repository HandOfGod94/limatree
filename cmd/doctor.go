package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/config"
	"github.com/handofgod94/limatree/internal/lima"
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check prerequisites (limactl, platform, config)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		out := cmd.OutOrStdout()
		ok := true
		check := func(name string, passed bool, detail string) {
			mark := "ok  "
			if !passed {
				mark = "FAIL"
				ok = false
			}
			fmt.Fprintf(out, "%s %-18s %s\n", mark, name, detail)
		}

		if lima.Available() {
			v, _ := lima.Version()
			check("limactl", true, v)
		} else {
			check("limactl", false, "not on PATH — install Lima: https://lima-vm.io/docs/installation/")
		}

		check("platform", runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" || runtime.GOOS == "linux",
			fmt.Sprintf("%s/%s (vz clonefile CoW on macOS arm64; qemu elsewhere)", runtime.GOOS, runtime.GOARCH))

		if path, root, err := config.Find(startDir()); err == nil {
			if _, lerr := config.Load(path); lerr == nil {
				check("config", true, path+" (project root "+root+")")
			} else {
				check("config", false, lerr.Error())
			}
		} else {
			check("config", false, "no limatree.yaml found — run `limatree init`")
		}

		if !ok {
			return fail("doctor found problems (see above)")
		}
		fmt.Fprintln(out, "\nall checks passed")
		return nil
	},
}

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show the effective limatree.yaml",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, path, _, err := loadProject()
		if err != nil {
			return err
		}
		data, err := cfg.Marshal()
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "# %s\n%s", path, data)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(doctorCmd, configCmd)
}
