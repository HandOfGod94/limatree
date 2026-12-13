package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/handofgod94/limatree/internal/lima"
)

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls", "ps"},
	Short:   "List registered clones with branch and Lima status",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, _, root, err := loadProject()
		if err != nil {
			return err
		}
		reg, err := loadRegistry(root)
		if err != nil {
			return err
		}
		insts, _ := lima.List() // tolerated: registry still readable without Lima
		status := map[string]string{}
		for _, i := range insts {
			status[i.Name] = i.Status
		}

		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tBRANCH\tLIMA INSTANCE\tSTATUS\tCREATED")
		for _, c := range reg.Clones {
			st := status[c.LimaInstance]
			if st == "" {
				st = "?"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", c.Name, emptyDash(c.Branch), c.LimaInstance, st, c.CreatedAt.Format("2006-01-02 15:04"))
		}
		return w.Flush()
	},
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func init() { rootCmd.AddCommand(listCmd) }
