package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var rmForceFlagValue bool

var rmCommand = &cobra.Command{
	Use:   "rm <workspace>",
	Short: "Stop (if running) and delete a workspace",
	Args:  cobra.ExactArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return removeWorkspaceByName(executingCommand, arguments[0])
	},
}

func init() {
	rmCommand.Flags().BoolVar(&rmForceFlagValue, "force", false, "confirm deleting the workspace instance and discarding its disk")
	if err := viper.BindPFlag("force", rmCommand.Flags().Lookup("force")); err != nil {
		panic(fmt.Sprintf("bind --force flag into Viper: %v", err))
	}
	rootCommand.AddCommand(rmCommand)
}

func removeWorkspaceByName(executingCommand *cobra.Command, workspaceName string) error {
	if err := bindRmForceFlagIntoViper(executingCommand); err != nil {
		return err
	}
	if err := validateWorkspaceNameForAdd(workspaceName); err != nil {
		return err
	}
	if !viper.GetBool("force") {
		return fmt.Errorf("refusing to delete workspace %s without --force: rerun as limatree rm %s --force to delete its instance and discard its disk", workspaceName, workspaceName)
	}

	projectName, err := projectNameFromLimatreeConfigInViper()
	if err != nil {
		return err
	}
	limatreeConfigDirectoryPath := directoryOfLimatreeConfigFileUsed(viper.ConfigFileUsed())
	registryFilePath := registryFilePathInLimatreeConfigDirectory(limatreeConfigDirectoryPath)

	registryContent, err := readWorkspaceRegistryFromFile(registryFilePath)
	if err != nil {
		return err
	}
	workspaceRegistryEntry, workspaceIsRegistered := registryContent.Workspaces[workspaceName]
	if !workspaceIsRegistered {
		return fmt.Errorf("workspace %s is not registered: run limatree ls to see workspace names, or limatree add %s to create it", workspaceName, workspaceName)
	}
	workspaceInstanceName := workspaceRegistryEntry.InstanceName
	if workspaceInstanceName == "" {
		workspaceInstanceName = workspaceVMInstanceNameFromProjectNameAndWorkspaceName(projectName, workspaceName)
	}

	limaInstanceSummary, limaInstanceFound, err := limaInstanceSummaryByName(workspaceInstanceName)
	if err != nil {
		return err
	}

	outputWriter := executingCommand.OutOrStdout()
	if !limaInstanceFound {
		delete(registryContent.Workspaces, workspaceName)
		if err := writeWorkspaceRegistryToFile(registryFilePath, registryContent); err != nil {
			return fmt.Errorf("remove stale registry entry for workspace %s from %s: %w", workspaceName, registryFilePath, err)
		}
		fmt.Fprintf(outputWriter, "removed stale registry entry for workspace %s (instance %s no longer exists)\n", workspaceName, workspaceInstanceName)
		return nil
	}

	if limaInstanceSummary.Status == "Running" {
		fmt.Fprintf(outputWriter, "stopping workspace instance %s\n", workspaceInstanceName)
		if err := runLimactlCommandWithStdioPassthrough(executingCommand, "stop", workspaceInstanceName); err != nil {
			return fmt.Errorf("stop workspace instance %s before deleting it: %w", workspaceInstanceName, err)
		}
	}

	fmt.Fprintf(outputWriter, "deleting workspace instance %s\n", workspaceInstanceName)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "delete", "--tty=false", workspaceInstanceName); err != nil {
		return fmt.Errorf("delete workspace instance %s: %w", workspaceInstanceName, err)
	}

	delete(registryContent.Workspaces, workspaceName)
	if err := writeWorkspaceRegistryToFile(registryFilePath, registryContent); err != nil {
		return fmt.Errorf("remove workspace %s from registry %s: %w", workspaceName, registryFilePath, err)
	}

	fmt.Fprintf(outputWriter, "removed workspace %s (instance %s)\n", workspaceName, workspaceInstanceName)
	return nil
}

func bindRmForceFlagIntoViper(executingCommand *cobra.Command) error {
	if err := viper.BindPFlag("force", executingCommand.Flags().Lookup("force")); err != nil {
		return fmt.Errorf("bind --force flag into Viper: %w", err)
	}
	return nil
}
