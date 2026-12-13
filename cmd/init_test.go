package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func executeRootCommandWithArgumentsForInitTest(arguments []string, stdoutBuffer *bytes.Buffer) error {
	viper.Reset()
	rootCommand.SetArgs(arguments)
	rootCommand.SetOut(stdoutBuffer)
	rootCommand.SetErr(stdoutBuffer)
	rootCommand.SilenceErrors = true
	rootCommand.SilenceUsage = true
	return rootCommand.Execute()
}

func readLimatreeConfigFileWithFreshViperForInitTest(path string) *viper.Viper {
	freshViper := viper.New()
	freshViper.SetConfigFile(path)
	if err := freshViper.ReadInConfig(); err != nil {
		return nil
	}
	return freshViper
}

func TestInitCommandWritesLimatreeConfigStarterLimaTemplateAndStateDirectory(t *testing.T) {
	targetDirectoryPath := filepath.Join(t.TempDir(), "My App")
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init", targetDirectoryPath}, &stdoutBuffer); err != nil {
		t.Fatalf("init in missing target directory failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if !strings.Contains(stdoutBuffer.String(), "limatree setup") {
		t.Errorf("init output does not name limatree build as the next command:\n%s", stdoutBuffer.String())
	}
	if strings.Contains(stdoutBuffer.String(), "limatree build") {
		t.Errorf("init output still names the old limatree build command:\n%s", stdoutBuffer.String())
	}

	limatreeConfigFilePath := filepath.Join(targetDirectoryPath, "limatree.yaml")
	freshViper := readLimatreeConfigFileWithFreshViperForInitTest(limatreeConfigFilePath)
	if freshViper == nil {
		t.Fatalf("generated limatree.yaml did not parse: %s", limatreeConfigFilePath)
	}
	if got := freshViper.GetString("project"); got != "my-app" {
		t.Errorf("project = %q, want %q", got, "my-app")
	}
	if got := freshViper.GetString("lima-config"); got != "lima.yaml" {
		t.Errorf("lima-config = %q, want %q", got, "lima.yaml")
	}
	keys := freshViper.AllKeys()
	sort.Strings(keys)
	if strings.Join(keys, ",") != "lima-config,project" {
		t.Errorf("limatree.yaml keys = %v, want exactly [lima-config project]", keys)
	}

	starterLimaTemplatePath := filepath.Join(targetDirectoryPath, "lima.yaml")
	starterLimaTemplateContent, err := os.ReadFile(starterLimaTemplatePath)
	if err != nil {
		t.Fatalf("starter lima.yaml was not written: %v", err)
	}
	if !strings.Contains(string(starterLimaTemplateContent), "- ./base.yaml") {
		t.Errorf("starter lima.yaml does not base off the starter base.yaml:\n%s", starterLimaTemplateContent)
	}
	if strings.Contains(string(starterLimaTemplateContent), "template:_images/alpine-3.24") {
		t.Errorf("starter lima.yaml must not reference the alpine-3.24 images template directly, base.yaml owns it:\n%s", starterLimaTemplateContent)
	}
	if strings.Contains(string(starterLimaTemplateContent), "containerd:") {
		t.Errorf("starter lima.yaml must not disable containerd, base.yaml owns it:\n%s", starterLimaTemplateContent)
	}

	starterBaseLimaTemplatePath := filepath.Join(targetDirectoryPath, "base.yaml")
	starterBaseLimaTemplateContent, err := os.ReadFile(starterBaseLimaTemplatePath)
	if err != nil {
		t.Fatalf("starter base.yaml was not written: %v", err)
	}
	if !strings.Contains(string(starterBaseLimaTemplateContent), "template:_images/alpine-3.24") {
		t.Errorf("starter base.yaml does not reference the alpine-3.24 images template:\n%s", starterBaseLimaTemplateContent)
	}
	if !strings.Contains(string(starterBaseLimaTemplateContent), "containerd:") {
		t.Errorf("starter base.yaml does not disable Lima's unsupported-on-Alpine containerd installer:\n%s", starterBaseLimaTemplateContent)
	}
	for _, forbiddenStarterBaseLimaTemplateKey := range []string{"provision:", "cpus:", "memory:", "disk:", "mounts:"} {
		if strings.Contains(string(starterBaseLimaTemplateContent), forbiddenStarterBaseLimaTemplateKey) {
			t.Errorf("starter base.yaml must not contain %q:\n%s", forbiddenStarterBaseLimaTemplateKey, starterBaseLimaTemplateContent)
		}
	}
	if strings.Contains(string(starterBaseLimaTemplateContent), "#") {
		t.Errorf("starter base.yaml must not contain comments:\n%s", starterBaseLimaTemplateContent)
	}
	if !strings.Contains(string(starterLimaTemplateContent), "disk: 30GiB") {
		t.Errorf("starter lima.yaml does not default to a 30GiB disk:\n%s", starterLimaTemplateContent)
	}
	if strings.Contains(string(starterLimaTemplateContent), "mounts:") {
		t.Errorf("starter lima.yaml must not mount host directories:\n%s", starterLimaTemplateContent)
	}
	if !strings.Contains(string(starterLimaTemplateContent), "mode: system") || !strings.Contains(string(starterLimaTemplateContent), "apk add --no-cache git curl ca-certificates bash") {
		t.Errorf("starter lima.yaml provision does not install git, curl, ca-certificates and bash as root:\n%s", starterLimaTemplateContent)
	}
	if !strings.Contains(string(starterLimaTemplateContent), "mode: user") || !strings.Contains(string(starterLimaTemplateContent), `[ -x "$HOME/.local/bin/mise" ] || curl -fsSL https://mise.run | sh`) {
		t.Errorf("starter lima.yaml provision does not install mise guarded by an existence check:\n%s", starterLimaTemplateContent)
	}
	for _, starterLimaTemplateLine := range strings.Split(string(starterLimaTemplateContent), "\n") {
		trimmedStarterLimaTemplateLine := strings.TrimSpace(starterLimaTemplateLine)
		if strings.HasPrefix(trimmedStarterLimaTemplateLine, "#") && !strings.HasPrefix(trimmedStarterLimaTemplateLine, "#!") {
			t.Errorf("starter lima.yaml must not contain comments:\n%s", starterLimaTemplateContent)
			break
		}
	}

	stateDirectoryInfo, err := os.Stat(filepath.Join(targetDirectoryPath, ".limatree"))
	if err != nil || !stateDirectoryInfo.IsDir() {
		t.Errorf(".limatree state directory was not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDirectoryPath, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf("init must not create a .gitignore file, stat err = %v", err)
	}
}

func TestInitCommandDefaultsToCurrentDirectory(t *testing.T) {
	targetDirectoryPath := filepath.Join(t.TempDir(), "projx")
	if err := os.MkdirAll(targetDirectoryPath, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(targetDirectoryPath)
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init"}, &stdoutBuffer); err != nil {
		t.Fatalf("init in current directory failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if _, err := os.Stat(filepath.Join(targetDirectoryPath, "limatree.yaml")); err != nil {
		t.Errorf("limatree.yaml was not written to the current directory: %v", err)
	}
}

func TestInitCommandRefusesExistingLimatreeConfigFileAndLeavesItUnchanged(t *testing.T) {
	targetDirectoryPath := t.TempDir()
	existingLimatreeConfigPath := filepath.Join(targetDirectoryPath, "limatree.yaml")
	existingContent := []byte("project: sentinel\n")
	if err := os.WriteFile(existingLimatreeConfigPath, existingContent, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init", targetDirectoryPath}, &stdoutBuffer); err == nil {
		t.Fatalf("init over an existing limatree.yaml succeeded, want error (output: %s)", stdoutBuffer.String())
	}
	gotContent, err := os.ReadFile(existingLimatreeConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotContent, existingContent) {
		t.Errorf("existing limatree.yaml was modified:\n got %q\nwant %q", gotContent, existingContent)
	}
	if _, err := os.Stat(filepath.Join(targetDirectoryPath, ".limatree")); !os.IsNotExist(err) {
		t.Errorf("refused init must not create the state directory, stat err = %v", err)
	}
}

func TestInitCommandRefusesTargetPathThatIsAFile(t *testing.T) {
	targetFilePath := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(targetFilePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init", targetFilePath}, &stdoutBuffer); err == nil {
		t.Fatalf("init on a file target succeeded, want error (output: %s)", stdoutBuffer.String())
	}
}

func TestInitCommandRefusesDirectoryNameThatCannotBecomeAProjectName(t *testing.T) {
	targetDirectoryPath := filepath.Join(t.TempDir(), "___")
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init", targetDirectoryPath}, &stdoutBuffer); err == nil {
		t.Fatalf("init in directory %q whose name cannot slugify into a project name succeeded, want error (output: %s)", targetDirectoryPath, stdoutBuffer.String())
	}
	if _, err := os.Stat(filepath.Join(targetDirectoryPath, "limatree.yaml")); !os.IsNotExist(err) {
		t.Errorf("refused init must not write limatree.yaml, stat err = %v", err)
	}
}

func TestInitCommandKeepsExistingLimaTemplateFileUnchanged(t *testing.T) {
	targetDirectoryPath := filepath.Join(t.TempDir(), "projx")
	if err := os.MkdirAll(targetDirectoryPath, 0o755); err != nil {
		t.Fatal(err)
	}
	existingLimaTemplatePath := filepath.Join(targetDirectoryPath, "lima.yaml")
	existingContent := []byte("cpus: 2\n")
	if err := os.WriteFile(existingLimaTemplatePath, existingContent, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init", targetDirectoryPath}, &stdoutBuffer); err != nil {
		t.Fatalf("init with an existing lima.yaml failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	gotContent, err := os.ReadFile(existingLimaTemplatePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotContent, existingContent) {
		t.Errorf("existing lima.yaml was modified:\n got %q\nwant %q", gotContent, existingContent)
	}
}

func TestInitCommandAppendsStateDirectoryToExistingGitignoreFile(t *testing.T) {
	targetDirectoryPath := filepath.Join(t.TempDir(), "projx")
	if err := os.MkdirAll(targetDirectoryPath, 0o755); err != nil {
		t.Fatal(err)
	}
	gitignorePath := filepath.Join(targetDirectoryPath, ".gitignore")
	if err := os.WriteFile(gitignorePath, []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"init", targetDirectoryPath}, &stdoutBuffer); err != nil {
		t.Fatalf("init with an existing .gitignore failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	gotContent, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotContent), ".limatree/") {
		t.Errorf(".gitignore does not contain the state directory entry:\n%s", gotContent)
	}
	if strings.Count(string(gotContent), ".limatree/") != 1 {
		t.Errorf(".gitignore contains the state directory entry more than once:\n%s", gotContent)
	}
}

func TestRootCommandHelpDoesNotDescribeLimatreeAsCopyingAGitRepo(t *testing.T) {
	var stdoutBuffer bytes.Buffer

	if err := executeRootCommandWithArgumentsForInitTest([]string{"--help"}, &stdoutBuffer); err != nil {
		t.Fatalf("root --help failed: %v", err)
	}
	if strings.Contains(stdoutBuffer.String(), "git repo") {
		t.Errorf("root help still describes limatree in git terms:\n%s", stdoutBuffer.String())
	}
}
