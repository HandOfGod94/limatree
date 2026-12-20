package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var Version = "dev"

var versionCommand = &cobra.Command{
	Use:   "version",
	Short: "Print the limatree version",
	Args:  cobra.NoArgs,
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		_, err := fmt.Fprintf(executingCommand.OutOrStdout(), "limatree %s\n", Version)
		return err
	},
}

func init() {
	rootCommand.AddCommand(versionCommand)
}
