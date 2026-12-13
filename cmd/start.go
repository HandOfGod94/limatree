package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var startCommand = &cobra.Command{
	Use:   "start <workspace>",
	Short: "Start a stopped workspace",
	Args:  cobra.ExactArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return startWorkspaceByName(executingCommand, arguments[0])
	},
}

func init() {
	rootCommand.AddCommand(startCommand)
}

func startWorkspaceByName(executingCommand *cobra.Command, workspaceName string) error {
	if err := validateWorkspaceNameForAdd(workspaceName); err != nil {
		return err
	}
	workspaceInstanceName, _, err := registeredWorkspaceInstanceNameByName(workspaceName)
	if err != nil {
		return err
	}

	limaInstanceSummary, limaInstanceFound, err := limaInstanceSummaryByName(workspaceInstanceName)
	if err != nil {
		return err
	}
	if !limaInstanceFound {
		return fmt.Errorf("workspace instance %s does not exist in Lima: run limatree ls, then limatree rm %s --force and limatree add %s again", workspaceInstanceName, workspaceName, workspaceName)
	}
	if limaInstanceSummary.Status == "Running" {
		return fmt.Errorf("workspace %s (%s) is already running: run limatree shell %s to work in it", workspaceName, workspaceInstanceName, workspaceName)
	}

	outputWriter := executingCommand.OutOrStdout()
	fmt.Fprintf(outputWriter, "starting workspace instance %s\n", workspaceInstanceName)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "start", workspaceInstanceName); err != nil {
		return fmt.Errorf("start workspace instance %s: %w", workspaceInstanceName, err)
	}
	fmt.Fprintf(outputWriter, "started workspace %s (instance %s)\n", workspaceName, workspaceInstanceName)
	return nil
}
