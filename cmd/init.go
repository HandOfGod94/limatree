package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/config"
)

var initCmd = &cobra.Command{
	Use:   "init [dir]",
	Short: "Scaffold limatree.yaml in a project directory",
	Long: `Create limatree.yaml (and a gitignored .limatree/ state dir) in dir,
defaulting to the current directory. Refuses to overwrite an existing config.

Next steps after init:
  1. Edit the warm: steps with your install/service setup.
  2. limatree golden create   # boots the golden VM once
  3. Warm it, shut it down, then: limatree new <name> --branch <branch>`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := "."
		if len(args) == 1 {
			dir = args[0]
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return fail("%s is not a directory", abs)
		}

		project := filepath.Base(abs)
		guestPath := "/home/" + "agent" + "/" + project // refined when golden templating lands
		cfg := config.Default(config.Sanitize(project), guestPath)
		path := filepath.Join(abs, config.FileName)
		if err := config.Write(path, cfg); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)

		stateDir := filepath.Join(abs, config.StateDir)
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "created %s/ (registry + generated files)\n", stateDir)

		ensureGitignored(filepath.Join(abs, ".gitignore"), config.StateDir+"/")
		fmt.Fprintln(cmd.OutOrStdout(), "\nnext: edit `warm:` steps, then `limatree golden create`")
		return nil
	},
}

func ensureGitignored(path, entry string) {
	data, _ := os.ReadFile(path)
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == entry {
			return
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		fmt.Fprintln(f)
	}
	fmt.Fprintln(f, entry)
}

func init() { rootCmd.AddCommand(initCmd) }
