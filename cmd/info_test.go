package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

const limatreeConfigWithRepoForInfoTest = "project: myapp\nlima-config: lima.yaml\nworkdir: ~/workspace\nrepos:\n  - source: .\n    destination: myapp\n    ref: HEAD\n    setup: |\n      mise install\n"

func TestInfoCommandWithoutWorkspaceShowsConfigBaseAndLimaInfo(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, limatreeConfigWithRepoForInfoTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"hostname\":\"lima-myapp-base\",\"status\":\"Stopped\",\"dir\":\"/fake/.lima/myapp-base\",\"vmType\":\"vz\",\"arch\":\"aarch64\",\"cpus\":4,\"memory\":4294967296,\"disk\":32212254720}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "info"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("info failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	output := stdoutBuffer.String()
	for _, expectedOutputFragment := range []string{
		"project: myapp",
		"lima-config: lima.yaml",
		"workdir: ~/workspace",
		"myapp",
		"HEAD",
		"myapp-base",
		"Stopped",
		"vz",
		"aarch64",
		"/fake/.lima/myapp-base",
		"2.3.1",
		"/fake/.lima",
		"darwin",
		"aarch64",
		"vz, qemu",
	} {
		if !strings.Contains(output, expectedOutputFragment) {
			t.Errorf("info output does not contain %q:\n%s", expectedOutputFragment, output)
		}
	}
	limactlCalls := readLimactlCallsFileForSetupTest(t, limactlCallsFilePath)
	if !strings.Contains(limactlCalls, "info") {
		t.Errorf("info did not call limactl info:\n%s", limactlCalls)
	}
}

func TestInfoCommandWithWorkspaceShowsRegistryEntryAndWorkspaceInstance(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, limatreeConfigWithRepoForInfoTest)
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\",\"vmType\":\"vz\",\"arch\":\"aarch64\",\"cpus\":4,\"memory\":4294967296,\"disk\":32212254720}\n{\"name\":\"myapp-feat-login\",\"status\":\"Running\",\"vmType\":\"vz\",\"arch\":\"aarch64\",\"cpus\":4,\"memory\":4294967296,\"disk\":32212254720}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "info", "feat-login"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("info feat-login failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	output := stdoutBuffer.String()
	for _, expectedOutputFragment := range []string{
		"feat-login",
		"myapp-feat-login",
		"myapp-base",
		"2026-12-14T00:00:00Z",
		"Running",
	} {
		if !strings.Contains(output, expectedOutputFragment) {
			t.Errorf("info output does not contain %q:\n%s", expectedOutputFragment, output)
		}
	}
}

func TestInfoCommandWithoutBuiltBaseSaysBaseIsNotBuilt(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, limatreeConfigWithRepoForInfoTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "info"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("info without a built base failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	output := stdoutBuffer.String()
	if !strings.Contains(output, "myapp-base") || !strings.Contains(output, "limatree setup") {
		t.Errorf("info output does not say the base is not built and name limatree setup:\n%s", output)
	}
}

func TestInfoCommandRefusesUnregisteredWorkspace(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, limatreeConfigWithRepoForInfoTest)
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryWithFeatLoginForRmTest)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "info", "no-such-workspace"}, &stdoutBuffer)
	if err == nil {
		t.Fatalf("info succeeded for an unregistered workspace (output: %s)", stdoutBuffer.String())
	}
	if !strings.Contains(err.Error(), "no-such-workspace") {
		t.Errorf("refusal does not name the unregistered workspace: %v", err)
	}
}
