package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var infoCommand = &cobra.Command{
	Use:   "info [workspace]",
	Short: "Show limatree config, base/workspace instance, and Lima system info",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return showInfoForProjectAndOptionalWorkspace(executingCommand, arguments)
	},
}

func init() {
	rootCommand.AddCommand(infoCommand)
}

type limaSystemInfoFromLimactlInfoJSON struct {
	Version  string   `json:"version"`
	LimaHome string   `json:"limaHome"`
	HostOS   string   `json:"hostOS"`
	HostArch string   `json:"hostArch"`
	VMTypes  []string `json:"vmTypes"`
}

func showInfoForProjectAndOptionalWorkspace(executingCommand *cobra.Command, infoCommandArguments []string) error {
	projectName, err := projectNameFromLimatreeConfigInViper()
	if err != nil {
		return err
	}
	limaConfigReference, err := limaConfigReferenceFromLimatreeConfigInViper()
	if err != nil {
		return err
	}
	workdirFromConfig, err := workdirFromLimatreeConfigInViper()
	if err != nil {
		return err
	}
	limatreeConfigDirectoryPath := directoryOfLimatreeConfigFileUsed(viper.ConfigFileUsed())
	repoEntriesForInfo, err := repoEntriesFromLimatreeConfigInViper(limatreeConfigDirectoryPath)
	if err != nil {
		return err
	}

	var workspaceEntryForInfo *workspaceRegistryEntry
	var workspaceNameForInfo string
	if len(infoCommandArguments) == 1 {
		workspaceNameForInfo = infoCommandArguments[0]
		if err := validateWorkspaceNameForAdd(workspaceNameForInfo); err != nil {
			return err
		}
		_, registeredWorkspaceEntry, err := registeredWorkspaceInstanceNameByName(workspaceNameForInfo)
		if err != nil {
			return err
		}
		workspaceEntryForInfo = &registeredWorkspaceEntry
	}

	limaInstancesFromList, err := allLimaInstancesFromListJSON()
	if err != nil {
		return err
	}
	limaInstanceByName := map[string]limaInstanceSummaryFromListJSON{}
	for _, limaInstanceFromList := range limaInstancesFromList {
		limaInstanceByName[limaInstanceFromList.Name] = limaInstanceFromList
	}

	limaSystemInfo, err := limaSystemInfoFromLimactlInfo()
	if err != nil {
		return err
	}

	outputWriter := executingCommand.OutOrStdout()
	fmt.Fprintln(outputWriter, "limatree")
	fmt.Fprintf(outputWriter, "  project: %s\n", projectName)
	fmt.Fprintf(outputWriter, "  lima-config: %s\n", limaConfigReference)
	fmt.Fprintf(outputWriter, "  workdir: %s\n", workdirFromConfig)
	if len(repoEntriesForInfo) == 0 {
		fmt.Fprintln(outputWriter, "  repos: (none)")
	} else {
		fmt.Fprintln(outputWriter, "  repos:")
		for _, repoEntryForInfo := range repoEntriesForInfo {
			fmt.Fprintf(outputWriter, "    %s <- %s (ref %s)\n", repoEntryForInfo.destinationInGuest, repoEntryForInfo.sourceHostPath, repoEntryForInfo.ref)
		}
	}

	baseInstanceName := baseVMInstanceNameFromProjectName(projectName)
	fmt.Fprintf(outputWriter, "\nbase instance %s\n", baseInstanceName)
	if baseInstanceSummary, baseInstanceFound := limaInstanceByName[baseInstanceName]; baseInstanceFound {
		writeLimaInstanceSummaryForInfo(outputWriter, baseInstanceSummary)
	} else {
		fmt.Fprintf(outputWriter, "  not built: run limatree setup to build %s\n", baseInstanceName)
	}

	if workspaceEntryForInfo != nil {
		workspaceInstanceName := workspaceEntryForInfo.InstanceName
		if workspaceInstanceName == "" {
			workspaceInstanceName = workspaceVMInstanceNameFromProjectNameAndWorkspaceName(projectName, workspaceNameForInfo)
		}
		fmt.Fprintf(outputWriter, "\nworkspace %s\n", workspaceNameForInfo)
		fmt.Fprintf(outputWriter, "  instance: %s\n", workspaceInstanceName)
		fmt.Fprintf(outputWriter, "  source: %s\n", workspaceEntryForInfo.Source)
		fmt.Fprintf(outputWriter, "  created: %s\n", workspaceEntryForInfo.CreatedAt)
		if workspaceInstanceSummary, workspaceInstanceFound := limaInstanceByName[workspaceInstanceName]; workspaceInstanceFound {
			writeLimaInstanceSummaryForInfo(outputWriter, workspaceInstanceSummary)
		} else {
			fmt.Fprintln(outputWriter, "  status: Missing (instance does not exist in Lima)")
		}
	}

	fmt.Fprintln(outputWriter, "\nlima")
	fmt.Fprintf(outputWriter, "  version: %s\n", limaSystemInfo.Version)
	fmt.Fprintf(outputWriter, "  limaHome: %s\n", limaSystemInfo.LimaHome)
	fmt.Fprintf(outputWriter, "  host: %s/%s\n", limaSystemInfo.HostOS, limaSystemInfo.HostArch)
	fmt.Fprintf(outputWriter, "  vmTypes: %s\n", strings.Join(limaSystemInfo.VMTypes, ", "))
	return nil
}

func writeLimaInstanceSummaryForInfo(outputWriter io.Writer, limaInstanceSummary limaInstanceSummaryFromListJSON) {
	fmt.Fprintf(outputWriter, "  status: %s\n", limaInstanceSummary.Status)
	if limaInstanceSummary.VMType != "" {
		fmt.Fprintf(outputWriter, "  vmType: %s\n", limaInstanceSummary.VMType)
	}
	if limaInstanceSummary.Arch != "" {
		fmt.Fprintf(outputWriter, "  arch: %s\n", limaInstanceSummary.Arch)
	}
	if limaInstanceSummary.CPUs > 0 {
		fmt.Fprintf(outputWriter, "  cpus: %d\n", limaInstanceSummary.CPUs)
	}
	if limaInstanceSummary.Memory > 0 {
		fmt.Fprintf(outputWriter, "  memory: %s\n", humanReadableGiBFromBytes(limaInstanceSummary.Memory))
	}
	if limaInstanceSummary.Disk > 0 {
		fmt.Fprintf(outputWriter, "  disk: %s\n", humanReadableGiBFromBytes(limaInstanceSummary.Disk))
	}
	if limaInstanceSummary.Dir != "" {
		fmt.Fprintf(outputWriter, "  dir: %s\n", limaInstanceSummary.Dir)
	}
}

func humanReadableGiBFromBytes(byteCount int64) string {
	gibibytes := float64(byteCount) / (1024 * 1024 * 1024)
	if gibibytes == float64(int64(gibibytes)) {
		return fmt.Sprintf("%dGiB", int64(gibibytes))
	}
	return fmt.Sprintf("%.1fGiB", gibibytes)
}

func limaSystemInfoFromLimactlInfo() (limaSystemInfoFromLimactlInfoJSON, error) {
	limactlInfoOutput, err := exec.Command("limactl", "info").Output()
	if err != nil {
		return limaSystemInfoFromLimactlInfoJSON{}, fmt.Errorf("run limactl info: run limactl info again: %w", err)
	}
	var limaSystemInfo limaSystemInfoFromLimactlInfoJSON
	if err := json.Unmarshal(limactlInfoOutput, &limaSystemInfo); err != nil {
		return limaSystemInfoFromLimactlInfoJSON{}, fmt.Errorf("parse limactl info output: %w", err)
	}
	return limaSystemInfo, nil
}
