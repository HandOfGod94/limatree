package cmd

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var lsCommand = &cobra.Command{
	Use:   "ls",
	Short: "List workspaces with source instance, Lima status, and creation time",
	Args:  cobra.NoArgs,
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return listWorkspacesFromRegistryAndLima(executingCommand)
	},
}

func init() {
	rootCommand.AddCommand(lsCommand)
}

func listWorkspacesFromRegistryAndLima(executingCommand *cobra.Command) error {
	limatreeConfigDirectoryPath := directoryOfLimatreeConfigFileUsed(viper.ConfigFileUsed())
	registryFilePath := registryFilePathInLimatreeConfigDirectory(limatreeConfigDirectoryPath)
	registryContent, err := readWorkspaceRegistryFromFile(registryFilePath)
	if err != nil {
		return err
	}

	outputWriter := executingCommand.OutOrStdout()
	if len(registryContent.Workspaces) == 0 {
		fmt.Fprintln(outputWriter, "no workspaces registered (run limatree add <workspace> to create one)")
		return nil
	}

	limaInstancesFromList, err := allLimaInstancesFromListJSON()
	if err != nil {
		return err
	}
	limaStatusByInstanceName := map[string]string{}
	for _, limaInstanceFromList := range limaInstancesFromList {
		limaStatusByInstanceName[limaInstanceFromList.Name] = limaInstanceFromList.Status
	}

	workspaceNamesFromRegistry := make([]string, 0, len(registryContent.Workspaces))
	for workspaceName := range registryContent.Workspaces {
		workspaceNamesFromRegistry = append(workspaceNamesFromRegistry, workspaceName)
	}
	sort.Strings(workspaceNamesFromRegistry)

	fmt.Fprintf(outputWriter, "%-24s %-20s %-20s %-12s %s\n", "WORKSPACE", "INSTANCE", "SOURCE", "STATUS", "CREATED")
	for _, workspaceName := range workspaceNamesFromRegistry {
		workspaceEntry := registryContent.Workspaces[workspaceName]
		statusOfInstance, instanceIsInLimaList := limaStatusByInstanceName[workspaceEntry.InstanceName]
		if !instanceIsInLimaList {
			statusOfInstance = "Missing"
		}
		fmt.Fprintf(outputWriter, "%-24s %-20s %-20s %-12s %s\n", workspaceName, workspaceEntry.InstanceName, workspaceEntry.Source, statusOfInstance, workspaceEntry.CreatedAt)
	}
	return nil
}
