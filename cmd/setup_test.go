package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func executeRootCommandWithArgumentsForSetupTest(arguments []string, stdoutBuffer *bytes.Buffer) error {
	viper.Reset()
	configFilePathFlagValue = ""
	rootCommand.SetArgs(arguments)
	rootCommand.SetOut(stdoutBuffer)
	rootCommand.SetErr(stdoutBuffer)
	rootCommand.SilenceErrors = true
	rootCommand.SilenceUsage = true
	return rootCommand.Execute()
}

func writeFakeLimactlExecutableForSetupTest(t *testing.T, limactlCallsFilePath string, limactlListJSONFilePath string) string {
	t.Helper()
	fakeLimactlDirectoryPath := t.TempDir()
	fakeLimactlExecutablePath := filepath.Join(fakeLimactlDirectoryPath, "limactl")
	fakeLimactlExecutableContent := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$FAKE_LIMACTL_CALLS_FILE\"\n" +
		"if [ \"$1\" = \"list\" ]; then\n" +
		"  if [ -f \"$FAKE_LIMACTL_LIST_JSON_FILE\" ]; then cat \"$FAKE_LIMACTL_LIST_JSON_FILE\"; fi\n" +
		"fi\n" +
		"if [ -n \"$FAKE_LIMACTL_FAIL_SHELL_CONTAINING\" ]; then case \"$*\" in *\"$FAKE_LIMACTL_FAIL_SHELL_CONTAINING\"*) exit 3;; esac; fi\n" +
		"if [ \"$1\" = \"info\" ]; then\n" +
		"  printf '%s\\n' '{\"version\":\"2.3.1\",\"limaHome\":\"/fake/.lima\",\"hostOS\":\"darwin\",\"hostArch\":\"aarch64\",\"vmTypes\":[\"vz\",\"qemu\"]}'\n" +
		"fi\n" +
		"exit 0\n"
	if err := os.WriteFile(fakeLimactlExecutablePath, []byte(fakeLimactlExecutableContent), 0o755); err != nil {
		t.Fatalf("write fake limactl executable: %v", err)
	}
	t.Setenv("FAKE_LIMACTL_CALLS_FILE", limactlCallsFilePath)
	t.Setenv("FAKE_LIMACTL_LIST_JSON_FILE", limactlListJSONFilePath)
	t.Setenv("PATH", fakeLimactlDirectoryPath+string(os.PathListSeparator)+os.Getenv("PATH"))
	return fakeLimactlExecutablePath
}

func createHostGitRepositoryForSetupTest(t *testing.T, repositoryDirectoryPath string) {
	t.Helper()
	if err := os.MkdirAll(repositoryDirectoryPath, 0o755); err != nil {
		t.Fatalf("create host git repository directory: %v", err)
	}
	for _, gitArguments := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.email", "setup-test@limatree.invalid"},
		{"config", "user.name", "Setup Test"},
	} {
		gitCommand := exec.Command("git", gitArguments...)
		gitCommand.Dir = repositoryDirectoryPath
		if output, err := gitCommand.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", gitArguments, err, output)
		}
	}
	if err := os.WriteFile(filepath.Join(repositoryDirectoryPath, "README.md"), []byte("host repo\n"), 0o644); err != nil {
		t.Fatalf("write host repository file: %v", err)
	}
	for _, gitArguments := range [][]string{{"add", "README.md"}, {"commit", "-m", "initial commit"}} {
		gitCommand := exec.Command("git", gitArguments...)
		gitCommand.Dir = repositoryDirectoryPath
		if output, err := gitCommand.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", gitArguments, err, output)
		}
	}
}

func writeLimatreeConfigFileForSetupTest(t *testing.T, projectDirectoryPath string, limatreeConfigFileContent string) string {
	t.Helper()
	writeFileForSetupTest(t, filepath.Join(projectDirectoryPath, "lima.yaml"), "minimumLimaVersion: 2.0.0\n")
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, limatreeConfigFileContent)
	return limatreeConfigFilePath
}

func writeFileForSetupTest(t *testing.T, filePath string, fileContent string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", filePath, err)
	}
	if err := os.WriteFile(filePath, []byte(fileContent), 0o644); err != nil {
		t.Fatalf("write %s: %v", filePath, err)
	}
}

func readLimactlCallsFileForSetupTest(t *testing.T, limactlCallsFilePath string) string {
	t.Helper()
	limactlCallsFileContent, err := os.ReadFile(limactlCallsFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read fake limactl calls file: %v", err)
	}
	return string(limactlCallsFileContent)
}

func TestSetupCommandCreatesBakesAndStopsBaseInstance(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	hostRepositoryDirectoryPath := filepath.Join(t.TempDir(), "host-repo")
	createHostGitRepositoryForSetupTest(t, hostRepositoryDirectoryPath)
	limatreeConfigFileContent := fmt.Sprintf("project: myapp\nlima-config: lima.yaml\nworkdir: ~/workspace\nbake: |\n  apk add postgresql-top-bake\nrepos:\n  - source: %s\n    destination: myapp\n    ref: HEAD\n    bake: |\n      mise install\n", hostRepositoryDirectoryPath)
	limatreeConfigFilePath := writeLimatreeConfigFileForSetupTest(t, projectDirectoryPath, limatreeConfigFileContent)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "setup"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("setup failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	for _, expectedLimactlCall := range []string{
		"list --format json",
		"create --name myapp-base " + filepath.Join(projectDirectoryPath, "lima.yaml"),
		"start myapp-base",
		"copy ",
		"myapp-base:~/",
		"shell myapp-base sh -c",
		"git clone",
		"$HOME/workspace/myapp",
		"checkout",
		"HEAD",
		"export PATH=\"$HOME/.local/bin:$PATH\"",
		"apk add postgresql-top-bake",
		"mise install",
		"stop myapp-base",
	} {
		if !strings.Contains(limactlCalls, expectedLimactlCall) {
			t.Errorf("fake limactl calls do not contain %q:\n%s", expectedLimactlCall, limactlCalls)
		}
	}
	if strings.Index(limactlCalls, "create --name") > strings.Index(limactlCalls, "start myapp-base") {
		t.Errorf("limactl create must run before limactl start:\n%s", limactlCalls)
	}
	if strings.Index(limactlCalls, "apk add postgresql-top-bake") > strings.Index(limactlCalls, "copy ") {
		t.Errorf("top-level bake must run before repo baking copies bundles in:\n%s", limactlCalls)
	}
	if strings.Index(limactlCalls, "shell myapp-base") > strings.Index(limactlCalls, "stop myapp-base") {
		t.Errorf("repo baking must run before limactl stop:\n%s", limactlCalls)
	}
	if !strings.Contains(stdoutBuffer.String(), "myapp-base") {
		t.Errorf("setup output does not name the base instance:\n%s", stdoutBuffer.String())
	}
}

func TestSetupCommandRefusesWhenBaseInstanceAlreadyExists(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := writeLimatreeConfigFileForSetupTest(t, projectDirectoryPath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limactlListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limactlListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limactlListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "setup"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("setup succeeded with existing base, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "myapp-base") || !strings.Contains(err.Error(), "limactl delete") {
		t.Errorf("refusal does not name the base and the deliberate delete step: %v", err)
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if strings.Contains(limactlCalls, "create --name") {
		t.Errorf("setup created a base that already exists:\n%s", limactlCalls)
	}
}

func TestSetupCommandRefusesDuplicateRepoDestinationBeforeCallingLimactl(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	hostRepositoryDirectoryPath := filepath.Join(t.TempDir(), "host-repo")
	createHostGitRepositoryForSetupTest(t, hostRepositoryDirectoryPath)
	limatreeConfigFileContent := fmt.Sprintf("project: myapp\nlima-config: lima.yaml\nrepos:\n  - source: %s\n    destination: same\n    ref: HEAD\n  - source: %s\n    destination: same\n    ref: HEAD\n", hostRepositoryDirectoryPath, hostRepositoryDirectoryPath)
	limatreeConfigFilePath := writeLimatreeConfigFileForSetupTest(t, projectDirectoryPath, limatreeConfigFileContent)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "setup"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("setup succeeded with duplicate destinations, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "same") {
		t.Errorf("refusal does not name the duplicate destination: %v", err)
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if strings.Contains(limactlCalls, "create --name") {
		t.Errorf("setup called limactl create despite invalid repos config:\n%s", limactlCalls)
	}
}

func TestSetupCommandRefusesRepoDestinationEscapingWorkdir(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	hostRepositoryDirectoryPath := filepath.Join(t.TempDir(), "host-repo")
	createHostGitRepositoryForSetupTest(t, hostRepositoryDirectoryPath)
	limatreeConfigFileContent := fmt.Sprintf("project: myapp\nlima-config: lima.yaml\nrepos:\n  - source: %s\n    destination: ../outside\n    ref: HEAD\n", hostRepositoryDirectoryPath)
	limatreeConfigFilePath := writeLimatreeConfigFileForSetupTest(t, projectDirectoryPath, limatreeConfigFileContent)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "setup"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("setup succeeded with escaping destination, want refusal (output: %s)", stdoutBuffer.String())
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "create --name") {
		t.Errorf("setup called limactl create despite escaping destination")
	}
}

func TestSetupCommandRefusesMissingProjectAndLimaConfig(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := writeLimatreeConfigFileForSetupTest(t, projectDirectoryPath, "workdir: ~/workspace\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "setup"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("setup succeeded without project/lima-config, want refusal (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "project") {
		t.Errorf("refusal does not name the missing project key: %v", err)
	}
	if strings.Contains(readLimactlCallsFileForSetupTest(t, limactlCallsFilePath), "create --name") {
		t.Errorf("setup called limactl create despite missing config keys")
	}
}

func TestSetupCommandStopsBaseWhenTopLevelBakeFails(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := writeLimatreeConfigFileForSetupTest(t, projectDirectoryPath, "project: myapp\nlima-config: lima.yaml\nbake: |\n  FAIL_TOP_BAKE_MARKER\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))
	t.Setenv("FAKE_LIMACTL_FAIL_SHELL_CONTAINING", "FAIL_TOP_BAKE_MARKER")

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "setup"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("setup succeeded despite failing top-level bake (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "bake") {
		t.Errorf("bake failure error does not name bake: %v", err)
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "stop myapp-base") {
		t.Errorf("setup did not stop the base after top-level bake failure:\n%s", limactlCalls)
	}
}
