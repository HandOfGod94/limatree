package cmd

import (
	"fmt"

	"github.com/spf13/viper"
)

func registeredWorkspaceEntryByName(workspaceName string) (workspaceRegistryEntry, string, error) {
	limatreeConfigDirectoryPath := directoryOfLimatreeConfigFileUsed(viper.ConfigFileUsed())
	registryFilePath := registryFilePathInLimatreeConfigDirectory(limatreeConfigDirectoryPath)
	registryContent, err := readWorkspaceRegistryFromFile(registryFilePath)
	if err != nil {
		return workspaceRegistryEntry{}, registryFilePath, err
	}
	workspaceEntry, workspaceIsRegistered := registryContent.Workspaces[workspaceName]
	if !workspaceIsRegistered {
		return workspaceRegistryEntry{}, registryFilePath, fmt.Errorf("workspace %s is not registered: run limatree ls to see workspace names, or limatree add %s to create it", workspaceName, workspaceName)
	}
	return workspaceEntry, registryFilePath, nil
}

func registeredWorkspaceInstanceNameByName(workspaceName string) (string, workspaceRegistryEntry, error) {
	workspaceEntry, _, err := registeredWorkspaceEntryByName(workspaceName)
	if err != nil {
		return "", workspaceRegistryEntry{}, err
	}
	workspaceInstanceName := workspaceEntry.InstanceName
	if workspaceInstanceName == "" {
		projectName, projectNameErr := projectNameFromLimatreeConfigInViper()
		if projectNameErr != nil {
			return "", workspaceRegistryEntry{}, projectNameErr
		}
		workspaceInstanceName = workspaceVMInstanceNameFromProjectNameAndWorkspaceName(projectName, workspaceName)
	}
	return workspaceInstanceName, workspaceEntry, nil
}
