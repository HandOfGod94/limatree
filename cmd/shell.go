package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var shellCommand = &cobra.Command{
	Use:   "shell <workspace> [-- <command...>]",
	Short: "Open a shell (or run a command) inside a workspace",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return openShellInWorkspace(executingCommand, arguments)
	},
}

func init() {
	rootCommand.AddCommand(shellCommand)
}

func openShellInWorkspace(executingCommand *cobra.Command, shellCommandArguments []string) error {
	workspaceName := shellCommandArguments[0]
	commandArgumentsForGuest := shellCommandArguments[1:]

	if err := validateWorkspaceNameForAdd(workspaceName); err != nil {
		return err
	}
	workspaceInstanceName, _, err := registeredWorkspaceInstanceNameByName(workspaceName)
	if err != nil {
		return err
	}

	limactlShellArguments := append([]string{"shell", "--start", workspaceInstanceName}, commandArgumentsForGuest...)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, limactlShellArguments...); err != nil {
		return fmt.Errorf("open shell in workspace instance %s: %w", workspaceInstanceName, err)
	}
	return nil
}
