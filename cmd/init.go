package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/handofgod94/limatree/tmpl"
	"github.com/spf13/cobra"
)

var initCommand = &cobra.Command{
	Use:   "init [dir]",
	Short: "Scaffold limatree.yaml and a starter Lima template in a project directory",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(executingCommand *cobra.Command, arguments []string) error {
		return initializeLimatreeProjectInTargetDirectory(executingCommand, arguments)
	},
}

func init() {
	rootCommand.AddCommand(initCommand)
}

func initializeLimatreeProjectInTargetDirectory(executingCommand *cobra.Command, initCommandArguments []string) error {
	targetDirectoryPath := "."
	if len(initCommandArguments) == 1 {
		targetDirectoryPath = initCommandArguments[0]
	}

	if err := os.MkdirAll(targetDirectoryPath, 0o755); err != nil {
		return fmt.Errorf("create target directory %s: %w", targetDirectoryPath, err)
	}

	absoluteTargetDirectoryPath, err := filepath.Abs(targetDirectoryPath)
	if err != nil {
		return fmt.Errorf("resolve target directory %s: %w", targetDirectoryPath, err)
	}

	projectNameForTargetDirectory, err := slugifyDirectoryBaseNameIntoProjectName(absoluteTargetDirectoryPath)
	if err != nil {
		return err
	}

	limatreeConfigFilePath := filepath.Join(absoluteTargetDirectoryPath, "limatree.yaml")
	limatreeStateDirectoryPath := filepath.Join(absoluteTargetDirectoryPath, ".limatree")
	starterLimaTemplateFilePath := filepath.Join(absoluteTargetDirectoryPath, "lima.yaml")
	starterBaseLimaTemplateFilePath := filepath.Join(absoluteTargetDirectoryPath, "base.yaml")

	if pathExistsOnFilesystem(limatreeConfigFilePath) {
		return fmt.Errorf("limatree.yaml already exists at %s: edit it, or remove it and run limatree init again", limatreeConfigFilePath)
	}
	if pathExistsOnFilesystem(limatreeStateDirectoryPath) {
		if stateDirectoryInfo, statErr := os.Stat(limatreeStateDirectoryPath); statErr != nil || !stateDirectoryInfo.IsDir() {
			return fmt.Errorf("state directory path %s exists and is not a directory: remove it and run limatree init again", limatreeStateDirectoryPath)
		}
	}
	starterLimaTemplateFileAlreadyExists := pathExistsOnFilesystem(starterLimaTemplateFilePath)
	if starterLimaTemplateFileAlreadyExists {
		if limaTemplateInfo, statErr := os.Stat(starterLimaTemplateFilePath); statErr != nil || limaTemplateInfo.IsDir() {
			return fmt.Errorf("lima template path %s exists and is not a file: remove it and run limatree init again", starterLimaTemplateFilePath)
		}
	}
	starterBaseLimaTemplateFileAlreadyExists := pathExistsOnFilesystem(starterBaseLimaTemplateFilePath)
	if starterBaseLimaTemplateFileAlreadyExists {
		if baseLimaTemplateInfo, statErr := os.Stat(starterBaseLimaTemplateFilePath); statErr != nil || baseLimaTemplateInfo.IsDir() {
			return fmt.Errorf("base Lima template path %s exists and is not a file: remove it and run limatree init again", starterBaseLimaTemplateFilePath)
		}
	}

	renderedLimatreeConfigFileContent, err := tmpl.RenderLimatreeConfigFileContent(projectNameForTargetDirectory)
	if err != nil {
		return fmt.Errorf("render limatree.yaml content: %w", err)
	}
	if err := os.WriteFile(limatreeConfigFilePath, []byte(renderedLimatreeConfigFileContent), 0o644); err != nil {
		return fmt.Errorf("write limatree.yaml to %s: %w", limatreeConfigFilePath, err)
	}
	if !starterLimaTemplateFileAlreadyExists {
		renderedStarterLimaTemplateFileContent, err := tmpl.RenderStarterLimaTemplateFileContent()
		if err != nil {
			return fmt.Errorf("render starter Lima template content: %w", err)
		}
		if err := os.WriteFile(starterLimaTemplateFilePath, []byte(renderedStarterLimaTemplateFileContent), 0o644); err != nil {
			return fmt.Errorf("write starter Lima template to %s: %w", starterLimaTemplateFilePath, err)
		}
	}
	if !starterBaseLimaTemplateFileAlreadyExists {
		renderedStarterBaseLimaTemplateFileContent, err := tmpl.RenderStarterBaseLimaTemplateFileContent()
		if err != nil {
			return fmt.Errorf("render starter base Lima template content: %w", err)
		}
		if err := os.WriteFile(starterBaseLimaTemplateFilePath, []byte(renderedStarterBaseLimaTemplateFileContent), 0o644); err != nil {
			return fmt.Errorf("write starter base Lima template to %s: %w", starterBaseLimaTemplateFilePath, err)
		}
	}
	if err := os.MkdirAll(limatreeStateDirectoryPath, 0o755); err != nil {
		return fmt.Errorf("create state directory %s: %w", limatreeStateDirectoryPath, err)
	}
	if err := appendStateDirectoryEntryToExistingGitignoreFileInDirectory(absoluteTargetDirectoryPath); err != nil {
		return err
	}

	outputWriter := executingCommand.OutOrStdout()
	fmt.Fprintf(outputWriter, "wrote %s\n", limatreeConfigFilePath)
	if starterLimaTemplateFileAlreadyExists {
		fmt.Fprintf(outputWriter, "kept existing %s\n", starterLimaTemplateFilePath)
	} else {
		fmt.Fprintf(outputWriter, "wrote %s\n", starterLimaTemplateFilePath)
	}
	if starterBaseLimaTemplateFileAlreadyExists {
		fmt.Fprintf(outputWriter, "kept existing %s\n", starterBaseLimaTemplateFilePath)
	} else {
		fmt.Fprintf(outputWriter, "wrote %s\n", starterBaseLimaTemplateFilePath)
	}
	fmt.Fprintf(outputWriter, "created %s\n", limatreeStateDirectoryPath)
	fmt.Fprintf(outputWriter, "next: edit the Lima template provision scripts, then run limatree setup\n")
	return nil
}

func slugifyDirectoryBaseNameIntoProjectName(directoryPath string) (string, error) {
	directoryBaseName := filepath.Base(directoryPath)
	var projectNameSlugBuilder strings.Builder
	for _, nameRune := range directoryBaseName {
		lowercasedNameRune := unicode.ToLower(nameRune)
		if (lowercasedNameRune >= 'a' && lowercasedNameRune <= 'z') || (lowercasedNameRune >= '0' && lowercasedNameRune <= '9') {
			projectNameSlugBuilder.WriteRune(lowercasedNameRune)
			continue
		}
		if projectNameSlugBuilder.Len() > 0 && !strings.HasSuffix(projectNameSlugBuilder.String(), "-") {
			projectNameSlugBuilder.WriteRune('-')
		}
	}

	projectNameSlug := strings.Trim(projectNameSlugBuilder.String(), "-")
	if projectNameSlug == "" {
		return "", fmt.Errorf("directory name %q cannot become a project name: rename the directory and run limatree init again", directoryBaseName)
	}
	return projectNameSlug, nil
}

func pathExistsOnFilesystem(path string) bool {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false
	}
	return true
}

func appendStateDirectoryEntryToExistingGitignoreFileInDirectory(directoryPath string) error {
	gitignoreFilePath := filepath.Join(directoryPath, ".gitignore")
	gitignoreFileContent, err := os.ReadFile(gitignoreFilePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read existing .gitignore at %s: %w", gitignoreFilePath, err)
	}

	for _, gitignoreLine := range strings.Split(string(gitignoreFileContent), "\n") {
		trimmedGitignoreLine := strings.TrimSpace(gitignoreLine)
		if trimmedGitignoreLine == ".limatree/" || trimmedGitignoreLine == ".limatree" {
			return nil
		}
	}

	updatedGitignoreContent := string(gitignoreFileContent)
	if updatedGitignoreContent != "" && !strings.HasSuffix(updatedGitignoreContent, "\n") {
		updatedGitignoreContent += "\n"
	}
	updatedGitignoreContent += ".limatree/\n"
	if err := os.WriteFile(gitignoreFilePath, []byte(updatedGitignoreContent), 0o644); err != nil {
		return fmt.Errorf("append state directory entry to .gitignore at %s: %w", gitignoreFilePath, err)
	}
	return nil
}
