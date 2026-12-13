package tmpl

import (
	"bytes"
	"embed"
	"fmt"
	"text/template"
)

//go:embed limatree.yaml.tmpl lima.yaml.tmpl base.yaml.tmpl
var embeddedTemplateFiles embed.FS

type limatreeConfigFileTemplateData struct {
	ProjectName string
}

func RenderLimatreeConfigFileContent(projectName string) (string, error) {
	return executeEmbeddedTemplateFileIntoString("limatree.yaml.tmpl", limatreeConfigFileTemplateData{ProjectName: projectName})
}

func RenderStarterLimaTemplateFileContent() (string, error) {
	return executeEmbeddedTemplateFileIntoString("lima.yaml.tmpl", nil)
}

func RenderStarterBaseLimaTemplateFileContent() (string, error) {
	return executeEmbeddedTemplateFileIntoString("base.yaml.tmpl", nil)
}

func executeEmbeddedTemplateFileIntoString(templateFileName string, templateData any) (string, error) {
	parsedTemplate, err := template.ParseFS(embeddedTemplateFiles, templateFileName)
	if err != nil {
		return "", fmt.Errorf("parse embedded template file %s: %w", templateFileName, err)
	}

	var renderedTemplateContent bytes.Buffer
	if err := parsedTemplate.Execute(&renderedTemplateContent, templateData); err != nil {
		return "", fmt.Errorf("render embedded template file %s: %w", templateFileName, err)
	}
	return renderedTemplateContent.String(), nil
}
