package editor_plugin

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"kaijuengine.com/editor/project/project_file_system"
)

// Like the rawsrc editor's srcRoot, expose a checkout directly to Go.
type pluginCheckout struct {
	project_file_system.EngineFileSystemInterface
	root string
}

func (c pluginCheckout) Name() string { return c.root }

func TestCreatePluginProject(t *testing.T) {
	engine, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	original := project_file_system.EngineFS
	t.Cleanup(func() { project_file_system.EngineFS = original })
	project_file_system.EngineFS.EngineFileSystemInterface = pluginCheckout{root: engine}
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
			data, err = os.ReadFile(filepath.Join(dir, "go.work"))
			if err != nil {
				t.Fatal(err)
			}
			work, err := modfile.ParseWork("go.work", data, nil)
			if err != nil || work.Go == nil || mod.Go == nil || len(work.Use) != 2 || work.Use[0].Path != "." ||
				filepath.FromSlash(work.Use[1].Path) != engine || work.Go.Version != mod.Go.Version {
				t.Fatalf("invalid plugin workspace %q, %v", data, err)
			}
			ignore, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
			if err != nil || !strings.Contains(string(ignore), "/go.work\n/go.work.sum\n") {
				t.Fatalf("workspace paths should stay local: %q, %v", ignore, err)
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

func TestPluginBuildWithEditorSDK(t *testing.T) {
	if testing.Short() {
		t.Skip("exports editor sources and builds the generated plugin")
	}
	// Supply the same source tree without a local path, like a packaged
	// editor. Build outside the checkout so Go must use the generated files.
	original := project_file_system.EngineFS
	t.Cleanup(func() { project_file_system.EngineFS = original })
	project_file_system.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(project_file_system.EngineFileSystemInterface)
	// Keep the path short enough for the assembler's working directory on
	// Windows, including the SDK hash and nested engine package names.
	cache, err := os.MkdirTemp("", "SDK ")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(cache) })
	t.Setenv("KAIJU_SDK_ROOT", cache)
	dir := filepath.Join(t.TempDir(), "New Plugin")
	if err := CreatePluginProject(dir); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "./...")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0", "GOFLAGS=", "GOWORK=auto")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building generated plugin: %v\n%s", err, out)
	}
}
