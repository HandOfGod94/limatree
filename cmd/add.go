package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var noStartFlagValue bool

var addCommand = &cobra.Command{
	Use:   "add <workspace>",
	Short: "Fork a workspace from the stopped base instance",
	Args:  cobra.ExactArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return addWorkspaceFromBaseInstance(executingCommand, arguments[0])
	},
}

func init() {
	addCommand.Flags().BoolVar(&noStartFlagValue, "no-start", false, "clone the workspace without starting it")
	if err := viper.BindPFlag("no-start", addCommand.Flags().Lookup("no-start")); err != nil {
		panic(fmt.Sprintf("bind --no-start flag into Viper: %v", err))
	}
	rootCommand.AddCommand(addCommand)
}

type workspaceRegistryEntry struct {
	InstanceName string `json:"instanceName"`
	Source       string `json:"source"`
	CreatedAt    string `json:"createdAt"`
}

type workspaceRegistryFileContent struct {
	Workspaces map[string]workspaceRegistryEntry `json:"workspaces"`
}

var workspaceNamePatternForAdd = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func addWorkspaceFromBaseInstance(executingCommand *cobra.Command, workspaceName string) error {
	if err := bindNoStartFlagIntoViper(executingCommand); err != nil {
		return err
	}
	if err := validateWorkspaceNameForAdd(workspaceName); err != nil {
		return err
	}

	projectName, err := projectNameFromLimatreeConfigInViper()
	if err != nil {
		return err
	}
	limatreeConfigDirectoryPath := directoryOfLimatreeConfigFileUsed(viper.ConfigFileUsed())

	baseInstanceName := baseVMInstanceNameFromProjectName(projectName)
	workspaceInstanceName := workspaceVMInstanceNameFromProjectNameAndWorkspaceName(projectName, workspaceName)

	baseInstanceSummary, baseInstanceFound, err := limaInstanceSummaryByName(baseInstanceName)
	if err != nil {
		return err
	}
	if !baseInstanceFound {
		return fmt.Errorf("base instance %s does not exist: run limatree bake first, then limatree add %s again", baseInstanceName, workspaceName)
	}
	if baseInstanceSummary.Status != "Stopped" {
		return fmt.Errorf("base instance %s is %s, not Stopped: run limactl stop %s first, then limatree add %s again", baseInstanceName, baseInstanceSummary.Status, baseInstanceName, workspaceName)
	}

	_, workspaceInstanceAlreadyExists, err := limaInstanceSummaryByName(workspaceInstanceName)
	if err != nil {
		return err
	}
	if workspaceInstanceAlreadyExists {
		return fmt.Errorf("workspace instance %s already exists: choose a different workspace name, or remove %s first", workspaceInstanceName, workspaceInstanceName)
	}

	repoEntriesForBake, err := repoEntriesFromLimatreeConfigInViper(limatreeConfigDirectoryPath)
	if err != nil {
		return err
	}
	workdirFromConfig, err := workdirFromLimatreeConfigInViper()
	if err != nil {
		return err
	}
	startProvisionSetArgumentsForLimactlClone, err := startProvisionSetArgumentsForLimactlClone(viper.GetString("start"), repoEntriesForBake, guestWorkdirShellExpressionFromWorkdir(workdirFromConfig))
	if err != nil {
		return err
	}

	cloneArgumentsForLimactl := []string{"clone", baseInstanceName, workspaceInstanceName, "--mount-none"}
	cloneArgumentsForLimactl = append(cloneArgumentsForLimactl, startProvisionSetArgumentsForLimactlClone...)
	if !viper.GetBool("no-start") {
		cloneArgumentsForLimactl = append(cloneArgumentsForLimactl, "--start")
	}
	cloneArgumentsForLimactl = append(cloneArgumentsForLimactl, "--tty=false")

	outputWriter := executingCommand.OutOrStdout()
	fmt.Fprintf(outputWriter, "adding workspace %s from base instance %s\n", workspaceName, baseInstanceName)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, cloneArgumentsForLimactl...); err != nil {
		return fmt.Errorf("clone base instance %s into workspace instance %s: %w", baseInstanceName, workspaceInstanceName, err)
	}

	if err := recordWorkspaceInRegistry(limatreeConfigDirectoryPath, workspaceName, workspaceInstanceName, baseInstanceName); err != nil {
		return err
	}

	fmt.Fprintf(outputWriter, "added workspace %s (instance %s, source %s)\nnext: limatree shell %s\n", workspaceName, workspaceInstanceName, baseInstanceName, workspaceName)
	return nil
}

func startProvisionSetArgumentsForLimactlClone(topLevelStartScript string, repoEntriesForBake []repoEntryForBake, guestWorkdirExpression string) ([]string, error) {
	provisionEntryJSONStrings := []string{}
	if strings.TrimSpace(topLevelStartScript) != "" {
		provisionEntryJSONString, err := marshalStartProvisionEntryIntoJSONString(map[string]string{"mode": "system", "script": startProvisionScriptForTopLevelStartScript(topLevelStartScript)})
		if err != nil {
			return nil, fmt.Errorf("render top-level start provision entry for limactl clone: %w", err)
		}
		provisionEntryJSONStrings = append(provisionEntryJSONStrings, provisionEntryJSONString)
	}
	for _, repoEntryForBake := range repoEntriesForBake {
		if strings.TrimSpace(repoEntryForBake.startScriptInGuest) == "" {
			continue
		}
		provisionEntryJSONString, err := marshalStartProvisionEntryIntoJSONString(map[string]string{"mode": "user", "script": startProvisionScriptForRepoEntryStartScript(repoEntryForBake, guestWorkdirExpression)})
		if err != nil {
			return nil, fmt.Errorf("render start provision entry for destination %s for limactl clone: %w", repoEntryForBake.destinationInGuest, err)
		}
		provisionEntryJSONStrings = append(provisionEntryJSONStrings, provisionEntryJSONString)
	}
	if len(provisionEntryJSONStrings) == 0 {
		return nil, nil
	}
	return []string{"--set", ".provision += [" + strings.Join(provisionEntryJSONStrings, ",") + "]"}, nil
}

func marshalStartProvisionEntryIntoJSONString(startProvisionEntry map[string]string) (string, error) {
	var startProvisionEntryJSONBuffer bytes.Buffer
	startProvisionEntryJSONEncoder := json.NewEncoder(&startProvisionEntryJSONBuffer)
	startProvisionEntryJSONEncoder.SetEscapeHTML(false)
	if err := startProvisionEntryJSONEncoder.Encode(startProvisionEntry); err != nil {
		return "", err
	}
	return strings.TrimSpace(startProvisionEntryJSONBuffer.String()), nil
}

func startProvisionScriptForTopLevelStartScript(topLevelStartScript string) string {
	var startProvisionScriptBuilder strings.Builder
	startProvisionScriptBuilder.WriteString("#!/bin/sh\nset -eu\n")
	startProvisionScriptBuilder.WriteString(strings.TrimSuffix(topLevelStartScript, "\n"))
	startProvisionScriptBuilder.WriteString("\n")
	return startProvisionScriptBuilder.String()
}

func startProvisionScriptForRepoEntryStartScript(repoEntryForBake repoEntryForBake, guestWorkdirExpression string) string {
	guestDestinationPath := guestWorkdirExpression + "/" + repoEntryForBake.destinationInGuest
	var startProvisionScriptBuilder strings.Builder
	startProvisionScriptBuilder.WriteString("#!/bin/sh\nset -eu\n")
	startProvisionScriptBuilder.WriteString("export PATH=\"$HOME/.local/bin:$PATH\"\n")
	startProvisionScriptBuilder.WriteString(fmt.Sprintf("cd \"%s\"\n", guestDestinationPath))
	startProvisionScriptBuilder.WriteString(strings.TrimSuffix(repoEntryForBake.startScriptInGuest, "\n"))
	startProvisionScriptBuilder.WriteString("\n")
	return startProvisionScriptBuilder.String()
}

func bindNoStartFlagIntoViper(executingCommand *cobra.Command) error {
	if err := viper.BindPFlag("no-start", executingCommand.Flags().Lookup("no-start")); err != nil {
		return fmt.Errorf("bind --no-start flag into Viper: %w", err)
	}
	return nil
}

func validateWorkspaceNameForAdd(workspaceName string) error {
	if workspaceName == "base" || strings.HasPrefix(workspaceName, "snapshot-") {
		return fmt.Errorf("workspace name %s is reserved for limatree instances: choose a different workspace name", workspaceName)
	}
	if !workspaceNamePatternForAdd.MatchString(workspaceName) {
		return fmt.Errorf("workspace name %q is not a valid workspace name: use lowercase letters, digits, and hyphens starting with a letter or digit", workspaceName)
	}
	return nil
}

func workspaceVMInstanceNameFromProjectNameAndWorkspaceName(projectName string, workspaceName string) string {
	return projectName + "-" + workspaceName
}

func registryFilePathInLimatreeConfigDirectory(limatreeConfigDirectoryPath string) string {
	return filepath.Join(limatreeConfigDirectoryPath, ".limatree", "registry.json")
}

func recordWorkspaceInRegistry(limatreeConfigDirectoryPath string, workspaceName string, workspaceInstanceName string, baseInstanceName string) error {
	registryFilePath := registryFilePathInLimatreeConfigDirectory(limatreeConfigDirectoryPath)
	registryContent, err := readWorkspaceRegistryFromFile(registryFilePath)
	if err != nil {
		return err
	}
	if registryContent.Workspaces == nil {
		registryContent.Workspaces = map[string]workspaceRegistryEntry{}
	}
	registryContent.Workspaces[workspaceName] = workspaceRegistryEntry{
		InstanceName: workspaceInstanceName,
		Source:       baseInstanceName,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	if err := writeWorkspaceRegistryToFile(registryFilePath, registryContent); err != nil {
		return fmt.Errorf("record workspace %s in registry %s: %w", workspaceName, registryFilePath, err)
	}
	return nil
}

func readWorkspaceRegistryFromFile(registryFilePath string) (workspaceRegistryFileContent, error) {
	registryFileContentBytes, err := os.ReadFile(registryFilePath)
	if errors.Is(err, os.ErrNotExist) {
		return workspaceRegistryFileContent{Workspaces: map[string]workspaceRegistryEntry{}}, nil
	}
	if err != nil {
		return workspaceRegistryFileContent{}, fmt.Errorf("read registry %s: %w", registryFilePath, err)
	}
	var registryContent workspaceRegistryFileContent
	if err := json.Unmarshal(registryFileContentBytes, &registryContent); err != nil {
		return workspaceRegistryFileContent{}, fmt.Errorf("parse registry %s: %w", registryFilePath, err)
	}
	if registryContent.Workspaces == nil {
		registryContent.Workspaces = map[string]workspaceRegistryEntry{}
	}
	return registryContent, nil
}

func writeWorkspaceRegistryToFile(registryFilePath string, registryContent workspaceRegistryFileContent) error {
	if err := os.MkdirAll(filepath.Dir(registryFilePath), 0o755); err != nil {
		return fmt.Errorf("create registry directory for %s: %w", registryFilePath, err)
	}
	registryFileContentBytes, err := json.MarshalIndent(registryContent, "", "  ")
	if err != nil {
		return fmt.Errorf("render registry %s: %w", registryFilePath, err)
	}
	registryFileContentBytes = append(registryFileContentBytes, '\n')
	if err := os.WriteFile(registryFilePath, registryFileContentBytes, 0o644); err != nil {
		return fmt.Errorf("write registry %s: %w", registryFilePath, err)
	}
	return nil
}
