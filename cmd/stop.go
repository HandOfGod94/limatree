package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var stopCommand = &cobra.Command{
	Use:   "stop <workspace>",
	Short: "Cleanly shut down a running workspace",
	Args:  cobra.ExactArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return stopWorkspaceByName(executingCommand, arguments[0])
	},
}

func init() {
	rootCommand.AddCommand(stopCommand)
}

func stopWorkspaceByName(executingCommand *cobra.Command, workspaceName string) error {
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
		return fmt.Errorf("workspace instance %s does not exist in Lima: run limatree ls, then limatree rm %s --force to clear it", workspaceInstanceName, workspaceName)
	}
	if limaInstanceSummary.Status == "Stopped" {
		return fmt.Errorf("workspace %s (%s) is already stopped: run limatree start %s to start it", workspaceName, workspaceInstanceName, workspaceName)
	}

	outputWriter := executingCommand.OutOrStdout()
	fmt.Fprintf(outputWriter, "stopping workspace instance %s\n", workspaceInstanceName)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "stop", workspaceInstanceName); err != nil {
		return fmt.Errorf("stop workspace instance %s: %w", workspaceInstanceName, err)
	}
	fmt.Fprintf(outputWriter, "stopped workspace %s (instance %s)\n", workspaceName, workspaceInstanceName)
	return nil
}
