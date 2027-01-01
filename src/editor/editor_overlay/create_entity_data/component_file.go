package create_entity_data

import (
	"crypto/rand"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
)

type FileTemplateData struct {
	FolderName  string
	StructName  string
	ComponentID string
}

// Generate the ID once, in the source file that travels with the project.
// Its prefix is only a hint. Moving a file or renaming a type never changes it.
func createComponent(project *project_file_system.FileSystem, language, name, folder string) (string, error) {
	return createComponentLocalized(nil, project, language, name, folder)
}

func createComponentLocalized(m *localization.Messages, project *project_file_system.FileSystem, language, name, folder string) (string, error) {
	name, folder = strings.TrimSpace(name), strings.TrimSpace(folder)
	if !token.IsIdentifier(name) || name == "_" {
		return "", errors.New(m.Label("editor.dialog.componentRequired", "Enter a component name such as PlayerController"))
	}
	base := klib.ToSnakeCase(name)
	var file string
	switch language {
	case "go":
		if !ast.IsExported(name) {
			return "", errors.New(m.Label("editor.dialog.componentUpper", "Go component names must start with an uppercase letter"))
		}
		file = base + ".go"
		if strings.HasSuffix(file, "_test.go") {
			file = base + "_component.go"
		}
	case "lua":
		file = base + ".component.lua"
	default:
		return "", errors.New(m.Label("editor.dialog.componentLanguage", "Select Go or Lua"))
	}
	if !filepath.IsAbs(folder) {
		folder = project.FullPath(folder)
	}
	dir, err := filepath.Rel(project.FullPath(project_file_system.ProjectCodeFolder), folder)
	if err != nil || !filepath.IsLocal(dir) {
		return "", errors.New(m.Label("editor.dialog.componentSrc", "Choose a folder inside the project's src directory"))
	}
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if part != "." && (strings.HasPrefix(part, ".") || part == "vendor" ||
			language == "go" && (strings.HasPrefix(part, "_") || part == "testdata")) {
			if m != nil {
				return "", errors.New(m.Format("editor.dialog.componentSkip", localization.Args{"folder": part}))
			}
			return "", fmt.Errorf("Component discovery skips folder %q", part)
		}
	}
	src, err := project.OpenRoot(project_file_system.ProjectCodeFolder)
	if err != nil {
		return "", err
	}
	defer src.Close()
	data := FileTemplateData{
		StructName:  name,
		ComponentID: strings.ReplaceAll(base, "_", "-") + "-" + strings.ToLower(rand.Text()),
	}
	if language == "go" {
		data.FolderName, err = componentPackage(src, dir, m)
		if err != nil {
			return "", err
		}
	}
	path := filepath.Join(project_file_system.ProjectFileTemplates, "entity_data_file_template."+language+".txt")
	raw, err := project.ReadEngineFile(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", m.Label("editor.dialog.componentRead", "read component template from project SDK"), err)
	}
	tpl, err := template.New(path).Parse(string(raw))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	if err := tpl.Execute(&out, data); err != nil {
		return "", err
	}
	if !strings.Contains(out.String(), data.ComponentID) {
		return "", errors.New(m.Label("editor.dialog.componentTemplate", "Update the project SDK's component template to include a stable ID"))
	}
	if err := src.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	rel := filepath.Join(dir, file)
	f, err := src.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		if m != nil {
			return "", errors.New(m.Format("editor.dialog.fileExists", localization.Args{"file": file}))
		}
		return "", fmt.Errorf("%s already exists", file)
	}
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(out.String())
	if err := errors.Join(err, f.Close()); err != nil {
		src.Remove(rel)
		return "", err
	}
	return filepath.Join(folder, file), nil
}

// A package name need not match the directory name. In particular src is
// the game's main package, while nested commands are skipped by discovery.
func componentPackage(src *os.Root, dir string, m *localization.Messages) (string, error) {
	if dir == "." {
		return "main", nil
	}
	pkg := filepath.Base(dir)
	entries, err := fs.ReadDir(src.FS(), filepath.ToSlash(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
			continue
		}
		source, err := src.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.PackageClauseOnly)
		if err != nil {
			return "", err
		}
		pkg = file.Name.Name
		break
	}
	if !token.IsIdentifier(pkg) || pkg == "_" || pkg == "main" {
		return "", errors.New(m.Label("editor.dialog.componentPackage", "Choose src or a Go package folder such as src/gameplay"))
	}
	return pkg, nil
}
