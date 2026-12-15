package editor_plugin

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func TestCreatePluginProject(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Hello World", "3D-tools", "type", "main", "v2"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(root, name)
			if err := CreatePluginProject(dir); err != nil {
				t.Fatal(err)
			}
			cfg, err := loadPluginConfig(root, name)
			if err != nil || cfg.Name != name || cfg.Enabled || !IsPluginFolder(dir) {
				t.Fatalf("unexpected manifest %+v, %v", cfg, err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
			if err != nil {
				t.Fatal(err)
			}
			mod, err := modfile.Parse("go.mod", data, nil)
			if err != nil || mod.Module == nil {
				t.Fatalf("invalid module %q, %v", data, err)
			}
			key := mod.Module.Mod.Path
			if err := module.CheckPath(key); err != nil {
				t.Fatal(err)
			}
			source, err := os.ReadFile(filepath.Join(dir, pluginEntryPointFile))
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.ParseFile(token.NewFileSet(), pluginEntryPointFile, source, 0)
			if err != nil {
				t.Fatal(err)
			}
			if file.Name.Name == "main" || file.Name.Name != cfg.PackageName ||
				!strings.Contains(string(source), `const pluginKey = "`+key+`"`) {
				t.Fatalf("mismatched package or registration for %s: %s", key, source)
			}
			if err := CreatePluginProject(dir); err == nil {
				t.Fatal("accepted a nonempty folder")
			}
		})
	}
}
