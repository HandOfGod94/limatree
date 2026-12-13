package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestLsCommandJoinsRegistryWithLimaStatusForProjectWorkspaces(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	registryFileContent := "{\"workspaces\":{\"feat-login\":{\"instanceName\":\"myapp-feat-login\",\"source\":\"myapp-base\",\"createdAt\":\"2026-12-14T01:00:00Z\"},\"fix-tests\":{\"instanceName\":\"myapp-fix-tests\",\"source\":\"myapp-base\",\"createdAt\":\"2026-12-14T01:05:00Z\"},\"ghost\":{\"instanceName\":\"myapp-ghost\",\"source\":\"myapp-base\",\"createdAt\":\"2026-12-14T01:10:00Z\"}}}\n"
	writeRegistryFileForRmTest(t, projectDirectoryPath, registryFileContent)
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	limaListJSONFilePath := filepath.Join(t.TempDir(), "limactl-list.json")
	writeFileForSetupTest(t, limaListJSONFilePath, "{\"name\":\"myapp-base\",\"status\":\"Stopped\"}\n{\"name\":\"myapp-feat-login\",\"status\":\"Stopped\"}\n{\"name\":\"myapp-fix-tests\",\"status\":\"Running\"}\n{\"name\":\"otherproj-feat\",\"status\":\"Running\"}\n")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, limaListJSONFilePath)

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "ls"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("ls failed: %v (output: %s)", err, stdoutBuffer.String())
	}

	output := stdoutBuffer.String()
	for _, expectedOutputFragment := range []string{
		"feat-login", "myapp-feat-login", "myapp-base", "Stopped", "2026-12-14T01:00:00Z",
		"fix-tests", "Running", "2026-12-14T01:05:00Z",
		"ghost", "Missing", "2026-12-14T01:10:00Z",
	} {
		if !strings.Contains(output, expectedOutputFragment) {
			t.Errorf("ls output does not contain %q:\n%s", expectedOutputFragment, output)
		}
	}
	if strings.Contains(output, "otherproj-feat") {
		t.Errorf("ls output contains another project's instance:\n%s", output)
	}
	for _, outputLine := range strings.Split(output, "\n") {
		outputFields := strings.Fields(outputLine)
		if len(outputFields) > 0 && outputFields[0] == "base" {
			t.Errorf("ls output lists the base instance as a workspace:\n%s", output)
		}
	}
}

func TestLsCommandWithNoRegisteredWorkspacesSucceedsWithEmptyMessage(t *testing.T) {
	projectDirectoryPath := t.TempDir()
	limatreeConfigFilePath := filepath.Join(projectDirectoryPath, "limatree.yaml")
	writeFileForSetupTest(t, limatreeConfigFilePath, "project: myapp\nlima-config: lima.yaml\n")
	limactlCallsFilePath := filepath.Join(t.TempDir(), "limactl-calls.txt")
	writeFakeLimactlExecutableForSetupTest(t, limactlCallsFilePath, filepath.Join(t.TempDir(), "limactl-list.json"))

	var stdoutBuffer bytes.Buffer
	err := executeRootCommandWithArgumentsForSetupTest([]string{"--config", limatreeConfigFilePath, "ls"}, &stdoutBuffer)
	if err != nil {
		t.Fatalf("ls with no workspaces failed: %v (output: %s)", err, stdoutBuffer.String())
	}
	if !strings.Contains(stdoutBuffer.String(), "no workspaces") {
		t.Errorf("ls output does not say there are no workspaces:\n%s", stdoutBuffer.String())
	}
}
