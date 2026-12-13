package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var bakeCommand = &cobra.Command{
	Use:   "bake",
	Short: "Bake the base instance from lima-config and bake repos into it",
	Args:  cobra.NoArgs,
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return bakeBaseInstanceForProject(executingCommand)
	},
}

func init() {
	rootCommand.AddCommand(bakeCommand)
}

type repoEntryForBake struct {
	sourceHostPath      string
	destinationInGuest  string
	ref                 string
	bakeScriptInGuest   string
	startScriptInGuest  string
	absoluteSourcePath  string
	bundleFilePath      string
	bundleBaseName      string
	guestBundleFilePath string
}

type limaInstanceSummaryFromListJSON struct {
	Name     string `json:"name"`
	Hostname string `json:"hostname"`
	Status   string `json:"status"`
	Dir      string `json:"dir"`
	VMType   string `json:"vmType"`
	Arch     string `json:"arch"`
	CPUs     int    `json:"cpus"`
	Memory   int64  `json:"memory"`
	Disk     int64  `json:"disk"`
}

var projectNamePatternForBake = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

var workdirPathPatternForBake = regexp.MustCompile(`^[A-Za-z0-9._~/-]+$`)

var destinationPathSegmentPatternForBake = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func bakeBaseInstanceForProject(executingCommand *cobra.Command) error {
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
	limatreeConfigFileUsed := viper.ConfigFileUsed()
	limatreeConfigDirectoryPath := directoryOfLimatreeConfigFileUsed(limatreeConfigFileUsed)

	repoEntriesForBake, err := repoEntriesFromLimatreeConfigInViper(limatreeConfigDirectoryPath)
	if err != nil {
		return err
	}
	if err := validateRepoEntriesRefExistInHostRepositories(repoEntriesForBake); err != nil {
		return err
	}
	for repoEntryIndex := range repoEntriesForBake {
		prepareBundlePathsForRepoEntry(&repoEntriesForBake[repoEntryIndex], repoEntryIndex, limatreeConfigDirectoryPath)
	}

	baseInstanceName := baseVMInstanceNameFromProjectName(projectName)
	baseInstanceAlreadyExists, err := limaInstanceExistsByName(baseInstanceName)
	if err != nil {
		return err
	}
	if baseInstanceAlreadyExists {
		return fmt.Errorf("base instance %s already exists: rebuilding is deliberate, run limactl delete %s first, then limatree bake again", baseInstanceName, baseInstanceName)
	}

	limaConfigArgumentForCreate := limaConfigArgumentForLimactlCreate(limaConfigReference, limatreeConfigDirectoryPath)
	guestWorkdirExpression := guestWorkdirShellExpressionFromWorkdir(workdirFromConfig)

	outputWriter := executingCommand.OutOrStdout()
	fmt.Fprintf(outputWriter, "creating base instance %s from %s\n", baseInstanceName, limaConfigArgumentForCreate)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "create", "--name", baseInstanceName, limaConfigArgumentForCreate); err != nil {
		return fmt.Errorf("create base instance %s from %s: %w", baseInstanceName, limaConfigArgumentForCreate, err)
	}

	fmt.Fprintf(outputWriter, "starting base instance %s\n", baseInstanceName)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "start", baseInstanceName); err != nil {
		return fmt.Errorf("start base instance %s: %w", baseInstanceName, err)
	}

	topLevelBakeScriptFromConfig := viper.GetString("bake")
	if strings.TrimSpace(topLevelBakeScriptFromConfig) != "" {
		fmt.Fprintf(outputWriter, "baking base instance %s (top-level bake)\n", baseInstanceName)
		if err := runTopLevelBakeScriptInBaseInstance(executingCommand, baseInstanceName, topLevelBakeScriptFromConfig); err != nil {
			return stopBaseInstanceAfterBakeFailure(executingCommand, baseInstanceName, err)
		}
	}

	for _, repoEntryForBake := range repoEntriesForBake {
		if err := bakeRepoEntryIntoBaseInstance(executingCommand, baseInstanceName, repoEntryForBake, guestWorkdirExpression); err != nil {
			return stopBaseInstanceAfterBakeFailure(executingCommand, baseInstanceName, err)
		}
		fmt.Fprintf(outputWriter, "baked repo %s at %s/%s (ref %s)\n", repoEntryForBake.destinationInGuest, workdirFromConfig, repoEntryForBake.destinationInGuest, repoEntryForBake.ref)
	}

	fmt.Fprintf(outputWriter, "stopping base instance %s\n", baseInstanceName)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "stop", baseInstanceName); err != nil {
		return fmt.Errorf("stop base instance %s: %w", baseInstanceName, err)
	}

	fmt.Fprintf(outputWriter, "baked base instance %s (stopped)\nnext: limatree snapshot create v1\n", baseInstanceName)
	return nil
}

func projectNameFromLimatreeConfigInViper() (string, error) {
	projectName := strings.TrimSpace(viper.GetString("project"))
	if projectName == "" {
		return "", fmt.Errorf("limatree.yaml has no project: set project and run limatree bake again")
	}
	if !projectNamePatternForBake.MatchString(projectName) {
		return "", fmt.Errorf("project %q in limatree.yaml is not a valid project name slug: use lowercase letters, digits, and hyphens, then run limatree bake again", projectName)
	}
	return projectName, nil
}

func limaConfigReferenceFromLimatreeConfigInViper() (string, error) {
	limaConfigReference := strings.TrimSpace(viper.GetString("lima-config"))
	if limaConfigReference == "" {
		return "", fmt.Errorf("limatree.yaml has no lima-config: set lima-config to a Lima template reference, then run limatree bake again")
	}
	return limaConfigReference, nil
}

func workdirFromLimatreeConfigInViper() (string, error) {
	workdir := strings.TrimSpace(viper.GetString("workdir"))
	if workdir == "" {
		workdir = "~/workspace"
	}
	if !workdirPathPatternForBake.MatchString(workdir) {
		return "", fmt.Errorf("workdir %q in limatree.yaml contains unsupported characters: use a guest path like ~/workspace, then run limatree bake again", workdir)
	}
	if strings.Contains(workdir, "..") {
		return "", fmt.Errorf("workdir %q in limatree.yaml must not contain ..: fix workdir and run limatree bake again", workdir)
	}
	return workdir, nil
}

func directoryOfLimatreeConfigFileUsed(limatreeConfigFileUsed string) string {
	if limatreeConfigFileUsed == "" {
		return "."
	}
	return filepath.Dir(limatreeConfigFileUsed)
}

func repoEntriesFromLimatreeConfigInViper(limatreeConfigDirectoryPath string) ([]repoEntryForBake, error) {
	rawReposValue := viper.Get("repos")
	if rawReposValue == nil {
		return nil, nil
	}
	rawRepoEntries, ok := rawReposValue.([]interface{})
	if !ok {
		return nil, fmt.Errorf("repos in limatree.yaml must be a list of entries with source, destination, and ref: fix repos and run limatree bake again")
	}

	repoEntriesForBake := make([]repoEntryForBake, 0, len(rawRepoEntries))
	destinationsSeen := map[string]bool{}
	for _, rawRepoEntry := range rawRepoEntries {
		repoEntryMap, ok := rawRepoEntry.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("each repos entry in limatree.yaml must set source, destination, and ref: fix repos and run limatree bake again")
		}
		entryForBake := repoEntryForBake{
			sourceHostPath:     strings.TrimSpace(stringValueFromRepoEntryMap(repoEntryMap, "source")),
			destinationInGuest: strings.TrimSpace(stringValueFromRepoEntryMap(repoEntryMap, "destination")),
			ref:                strings.TrimSpace(stringValueFromRepoEntryMap(repoEntryMap, "ref")),
			bakeScriptInGuest:  stringValueFromRepoEntryMap(repoEntryMap, "bake"),
			startScriptInGuest: stringValueFromRepoEntryMap(repoEntryMap, "start"),
		}
		if entryForBake.sourceHostPath == "" {
			return nil, fmt.Errorf("a repos entry in limatree.yaml has no source: set source, then run limatree bake again")
		}
		if entryForBake.destinationInGuest == "" {
			return nil, fmt.Errorf("repos entry with source %s has no destination: set destination, then run limatree bake again", entryForBake.sourceHostPath)
		}
		if err := validateDestinationInGuest(entryForBake.destinationInGuest); err != nil {
			return nil, err
		}
		if destinationsSeen[entryForBake.destinationInGuest] {
			return nil, fmt.Errorf("destination %s is used by more than one repos entry: make destinations unique and run limatree bake again", entryForBake.destinationInGuest)
		}
		destinationsSeen[entryForBake.destinationInGuest] = true
		if entryForBake.ref == "" {
			return nil, fmt.Errorf("repos entry with destination %s has no ref: set ref, then run limatree bake again", entryForBake.destinationInGuest)
		}
		if strings.ContainsAny(entryForBake.ref, "\"'$\\;|&` \t\r\n") {
			return nil, fmt.Errorf("ref %q for destination %s contains unsupported characters: fix ref and run limatree bake again", entryForBake.ref, entryForBake.destinationInGuest)
		}
		entryForBake.absoluteSourcePath = absoluteSourcePathFromConfig(entryForBake.sourceHostPath, limatreeConfigDirectoryPath)
		repoEntriesForBake = append(repoEntriesForBake, entryForBake)
	}
	return repoEntriesForBake, nil
}

func stringValueFromRepoEntryMap(repoEntryMap map[string]interface{}, key string) string {
	if value, ok := repoEntryMap[key].(string); ok {
		return value
	}
	return ""
}

func validateDestinationInGuest(destinationInGuest string) error {
	if filepath.IsAbs(destinationInGuest) {
		return fmt.Errorf("destination %s must be relative to workdir, not absolute: fix destination and run limatree bake again", destinationInGuest)
	}
	cleanedDestination := filepath.Clean(destinationInGuest)
	if cleanedDestination == "." || cleanedDestination == ".." || strings.HasPrefix(cleanedDestination, "../") {
		return fmt.Errorf("destination %s must stay under workdir: remove .. and run limatree bake again", destinationInGuest)
	}
	for _, destinationPathSegment := range strings.Split(cleanedDestination, "/") {
		if !destinationPathSegmentPatternForBake.MatchString(destinationPathSegment) {
			return fmt.Errorf("destination %s contains unsupported path segment %q: use only letters, digits, dots, underscores, and hyphens, then run limatree bake again", destinationInGuest, destinationPathSegment)
		}
	}
	return nil
}

func absoluteSourcePathFromConfig(sourceHostPath string, limatreeConfigDirectoryPath string) string {
	if filepath.IsAbs(sourceHostPath) {
		return filepath.Clean(sourceHostPath)
	}
	absoluteSourcePath, err := filepath.Abs(filepath.Join(limatreeConfigDirectoryPath, sourceHostPath))
	if err != nil {
		return filepath.Clean(filepath.Join(limatreeConfigDirectoryPath, sourceHostPath))
	}
	return absoluteSourcePath
}

func validateRepoEntriesRefExistInHostRepositories(repoEntriesForBake []repoEntryForBake) error {
	for _, repoEntryForBake := range repoEntriesForBake {
		if _, err := os.Stat(repoEntryForBake.absoluteSourcePath); err != nil {
			return fmt.Errorf("source %s for destination %s does not exist: fix source and run limatree bake again", repoEntryForBake.sourceHostPath, repoEntryForBake.destinationInGuest)
		}
		verifyRefCommand := exec.Command("git", "-C", repoEntryForBake.absoluteSourcePath, "rev-parse", "--verify", repoEntryForBake.ref+"^{commit}")
		if output, err := verifyRefCommand.CombinedOutput(); err != nil {
			return fmt.Errorf("ref %s does not exist in source %s for destination %s: fix ref or source and run limatree bake again (%s)", repoEntryForBake.ref, repoEntryForBake.sourceHostPath, repoEntryForBake.destinationInGuest, strings.TrimSpace(string(output)))
		}
	}
	return nil
}

func prepareBundlePathsForRepoEntry(repoEntryForBake *repoEntryForBake, repoEntryIndex int, limatreeConfigDirectoryPath string) {
	repoEntryForBake.bundleBaseName = fmt.Sprintf("repo-%d.bundle", repoEntryIndex+1)
	repoEntryForBake.bundleFilePath = filepath.Join(limatreeConfigDirectoryPath, ".limatree", "bundles", repoEntryForBake.bundleBaseName)
	repoEntryForBake.guestBundleFilePath = "$HOME/" + repoEntryForBake.bundleBaseName
}

func baseVMInstanceNameFromProjectName(projectName string) string {
	return projectName + "-base"
}

func limaInstanceExistsByName(instanceName string) (bool, error) {
	_, instanceFound, err := limaInstanceSummaryByName(instanceName)
	return instanceFound, err
}

func limaInstanceSummaryByName(instanceName string) (limaInstanceSummaryFromListJSON, bool, error) {
	limaInstancesFromList, err := allLimaInstancesFromListJSON()
	if err != nil {
		return limaInstanceSummaryFromListJSON{}, false, err
	}
	for _, limaInstanceFromListJSON := range limaInstancesFromList {
		if limaInstanceFromListJSON.Name == instanceName {
			return limaInstanceFromListJSON, true, nil
		}
	}
	return limaInstanceSummaryFromListJSON{}, false, nil
}

func allLimaInstancesFromListJSON() ([]limaInstanceSummaryFromListJSON, error) {
	listOutput, err := exec.Command("limactl", "list", "--format", "json").Output()
	if err != nil {
		return nil, fmt.Errorf("list Lima instances: run limactl list again: %w", err)
	}
	var limaInstancesFromListJSON []limaInstanceSummaryFromListJSON
	for _, limaInstanceJSONLine := range strings.Split(string(listOutput), "\n") {
		trimmedLimaInstanceJSONLine := strings.TrimSpace(limaInstanceJSONLine)
		if trimmedLimaInstanceJSONLine == "" {
			continue
		}
		var limaInstanceFromListJSON limaInstanceSummaryFromListJSON
		if err := json.Unmarshal([]byte(trimmedLimaInstanceJSONLine), &limaInstanceFromListJSON); err != nil {
			return nil, fmt.Errorf("parse limactl list output: %w", err)
		}
		limaInstancesFromListJSON = append(limaInstancesFromListJSON, limaInstanceFromListJSON)
	}
	return limaInstancesFromListJSON, nil
}

func limaConfigArgumentForLimactlCreate(limaConfigReference string, limatreeConfigDirectoryPath string) string {
	if strings.HasPrefix(limaConfigReference, "template:") || strings.Contains(limaConfigReference, "://") {
		return limaConfigReference
	}
	if filepath.IsAbs(limaConfigReference) {
		return limaConfigReference
	}
	absoluteLimaConfigPath, err := filepath.Abs(filepath.Join(limatreeConfigDirectoryPath, limaConfigReference))
	if err != nil {
		return filepath.Join(limatreeConfigDirectoryPath, limaConfigReference)
	}
	return absoluteLimaConfigPath
}

func guestWorkdirShellExpressionFromWorkdir(workdir string) string {
	if workdir == "~" {
		return "$HOME"
	}
	if strings.HasPrefix(workdir, "~/") {
		return "$HOME/" + strings.TrimPrefix(workdir, "~/")
	}
	if strings.HasPrefix(workdir, "/") {
		return workdir
	}
	return "$HOME/" + workdir
}

func bakeRepoEntryIntoBaseInstance(executingCommand *cobra.Command, baseInstanceName string, repoEntryForBake repoEntryForBake, guestWorkdirExpression string) error {
	if err := os.MkdirAll(filepath.Dir(repoEntryForBake.bundleFilePath), 0o755); err != nil {
		return fmt.Errorf("create bundle directory for destination %s: %w", repoEntryForBake.destinationInGuest, err)
	}
	bundleCreateCommand := exec.Command("git", "-C", repoEntryForBake.absoluteSourcePath, "bundle", "create", repoEntryForBake.bundleFilePath, repoEntryForBake.ref)
	bundleCreateCommand.Stdout = executingCommand.OutOrStdout()
	bundleCreateCommand.Stderr = executingCommand.ErrOrStderr()
	bundleCreateCommand.Stdin = executingCommand.InOrStdin()
	if err := bundleCreateCommand.Run(); err != nil {
		return fmt.Errorf("bundle source %s at ref %s for destination %s: %w", repoEntryForBake.sourceHostPath, repoEntryForBake.ref, repoEntryForBake.destinationInGuest, err)
	}
	defer func() {
		_ = os.Remove(repoEntryForBake.bundleFilePath)
	}()

	guestBundleCopyTarget := baseInstanceName + ":~/" + repoEntryForBake.bundleBaseName
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "copy", repoEntryForBake.bundleFilePath, guestBundleCopyTarget); err != nil {
		return fmt.Errorf("copy bundle for destination %s into base instance %s: %w", repoEntryForBake.destinationInGuest, baseInstanceName, err)
	}

	guestCloneScript := guestCloneScriptForRepoEntry(repoEntryForBake, guestWorkdirExpression)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "shell", baseInstanceName, "sh", "-c", guestCloneScript); err != nil {
		return fmt.Errorf("clone destination %s from bundle at ref %s inside base instance %s: %w", repoEntryForBake.destinationInGuest, repoEntryForBake.ref, baseInstanceName, err)
	}
	return nil
}

func guestCloneScriptForRepoEntry(repoEntryForBake repoEntryForBake, guestWorkdirExpression string) string {
	guestDestinationPath := guestWorkdirExpression + "/" + repoEntryForBake.destinationInGuest
	var guestCloneScriptBuilder strings.Builder
	guestCloneScriptBuilder.WriteString("set -eu\n")
	guestCloneScriptBuilder.WriteString(fmt.Sprintf("mkdir -p \"%s\"\n", guestWorkdirExpression))
	guestCloneScriptBuilder.WriteString(fmt.Sprintf("git clone \"%s\" \"%s\"\n", repoEntryForBake.guestBundleFilePath, guestDestinationPath))
	guestCloneScriptBuilder.WriteString(fmt.Sprintf("git -C \"%s\" checkout \"%s\"\n", guestDestinationPath, repoEntryForBake.ref))
	if strings.TrimSpace(repoEntryForBake.bakeScriptInGuest) != "" {
		bakeScriptInGuest := strings.TrimSuffix(repoEntryForBake.bakeScriptInGuest, "\n")
		guestCloneScriptBuilder.WriteString("export PATH=\"$HOME/.local/bin:$PATH\"\n")
		guestCloneScriptBuilder.WriteString(fmt.Sprintf("(\ncd \"%s\"\n%s\n)\n", guestDestinationPath, bakeScriptInGuest))
	}
	guestCloneScriptBuilder.WriteString(fmt.Sprintf("rm -f \"%s\"\n", repoEntryForBake.guestBundleFilePath))
	return guestCloneScriptBuilder.String()
}

func runTopLevelBakeScriptInBaseInstance(executingCommand *cobra.Command, baseInstanceName string, topLevelBakeScript string) error {
	guestBakeScript := guestShellScriptRunningBakeScriptInGuestHomeDirectory(topLevelBakeScript)
	if err := runLimactlCommandWithStdioPassthrough(executingCommand, "shell", baseInstanceName, "sh", "-c", guestBakeScript); err != nil {
		return fmt.Errorf("run top-level bake inside base instance %s: %w", baseInstanceName, err)
	}
	return nil
}

func guestShellScriptRunningBakeScriptInGuestHomeDirectory(bakeScript string) string {
	trimmedBakeScript := strings.TrimSuffix(bakeScript, "\n")
	var guestBakeScriptBuilder strings.Builder
	guestBakeScriptBuilder.WriteString("set -eu\n")
	guestBakeScriptBuilder.WriteString("export PATH=\"$HOME/.local/bin:$PATH\"\n")
	guestBakeScriptBuilder.WriteString("(\ncd \"$HOME\"\n")
	guestBakeScriptBuilder.WriteString(trimmedBakeScript)
	guestBakeScriptBuilder.WriteString("\n)\n")
	return guestBakeScriptBuilder.String()
}

func stopBaseInstanceAfterBakeFailure(executingCommand *cobra.Command, baseInstanceName string, bakeError error) error {
	stopError := runLimactlCommandWithStdioPassthrough(executingCommand, "stop", baseInstanceName)
	if stopError != nil {
		return fmt.Errorf("%w (also failed to stop base instance %s after bake failure: %v)", bakeError, baseInstanceName, stopError)
	}
	return fmt.Errorf("%w (base instance %s was stopped after the bake failure)", bakeError, baseInstanceName)
}

func runLimactlCommandWithStdioPassthrough(executingCommand *cobra.Command, limactlArguments ...string) error {
	limactlCommand := exec.Command("limactl", limactlArguments...)
	limactlCommand.Stdout = executingCommand.OutOrStdout()
	limactlCommand.Stderr = executingCommand.ErrOrStderr()
	limactlCommand.Stdin = executingCommand.InOrStdin()
	if err := limactlCommand.Run(); err != nil {
		return err
	}
	return nil
}
