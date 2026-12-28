package project

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/filesystem"
)

func engineFixture(t *testing.T) fstest.MapFS {
	t.Helper()
	t.Setenv("KAIJU_SDK_ROOT", filepath.Join(t.TempDir(), "shared SDK"))
	t.Setenv("GOWORK", "off")
	original := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = original })
	src := fstest.MapFS{
		"go.mod":            {Data: []byte("module kaijuengine.com\ngo 1.26.0\n")},
		"engine/host.go":    {Data: []byte("package engine\ntype Entity struct{}; type Host struct{}; type EntityData interface{ Init(*Entity,*Host) }; func RegisterEntityData(EntityData) error { return nil }")},
		"build/raw_game.go": {Data: []byte("package build\ntype GameTitle string; var Title GameTitle; var ArchiveEncryptionKey string")},
		"engine_entity_data/sample/sample.go": {Data: []byte(`package sample
import "kaijuengine.com/engine"
type Example struct{}
func (Example) Init(*engine.Entity,*engine.Host){}`)},
		"file_templates/example.txt":                                    {Data: []byte("sdk template")},
		"editor/editor_embedded_content/editor_content/fonts/stock.ttf": {Data: []byte("sample")},
	}
	for _, name := range []string{"main.go", "main.std.go", "main.darwin.go", "main.android.go"} {
		src[name] = &fstest.MapFile{Data: []byte("package main\n")}
	}
	pfs.EngineFS.EngineFileSystemInterface = src
	return src
}

func testEngineProject(t *testing.T) *Project {
	t.Helper()
	p := new(Project)
	if err := p.Initialize(t.TempDir(), "", 1); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.FileSystem().Close() })
	return p
}

func readProjectFile(t *testing.T, p *Project, name string) string {
	t.Helper()
	data, err := p.fileSystem.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInitializeInGitRepository(t *testing.T) {
	engineFixture(t)
	for _, name := range []string{"blank", "legacy template"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, ".git"), 0755); err != nil {
				t.Fatal(err)
			}
			const head = "ref: refs/heads/main\n"
			if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(head), 0644); err != nil {
				t.Fatal(err)
			}
			path := ""
			if name == "legacy template" {
				// Older project templates could include the source repository.
				src := testEngineProject(t).FileSystem()
				if err := src.Mkdir(".git", 0755); err != nil {
					t.Fatal(err)
				}
				if err := src.WriteFile(".git/HEAD", []byte("ref: refs/heads/other\n"), 0644); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(t.TempDir(), "legacy.zip")
				if err := filesystem.Zip(src.Name(), path, nil, nil, nil); err != nil {
					t.Fatal(err)
				}
			}
			var p Project
			if err := p.Initialize(dir, path, 1); err != nil {
				t.Fatal(err)
			}
			defer p.FileSystem().Close()
			if got := readProjectFile(t, &p, ".git/HEAD"); got != head {
				t.Fatalf("project changed Git HEAD to %q", got)
			}
			if !p.FileSystem().Exists(pfs.ProjectConfigFile) {
				t.Fatal("missing project configuration")
			}
		})
	}
}

func TestNewProjectRejectsOtherEntries(t *testing.T) {
	for _, name := range []string{"README.md", ".gitignore", ".git"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if name != ".git" {
				if err := os.Mkdir(filepath.Join(dir, ".git"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0644); err != nil {
				t.Fatal(err)
			}
			if err := ensurePathIsNewOrEmpty(dir); err == nil {
				t.Fatalf("accepted directory containing file %q", name)
			}
		})
	}
}

func TestProjectTemplateRequiresRootContentDirectory(t *testing.T) {
	engineFixture(t)
	dir := t.TempDir()
	initialize := func(entry string) error {
		t.Helper()
		path := filepath.Join(t.TempDir(), "template.zip")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		w := zip.NewWriter(f)
		mod, err := w.Create("src/go.mod")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := mod.Write([]byte("module game\ngo 1.26.0\n")); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Create(entry); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		var p Project
		err = p.Initialize(dir, path, 1)
		if p.IsValid() {
			p.FileSystem().Close()
		}
		return err
	}

	for _, entry := range []string{"docs/examples/velvet/Content/", "src/game.go", "Content"} {
		err := initialize(entry)
		if err == nil || !strings.Contains(err.Error(), "Content/") || !strings.Contains(err.Error(), "ZIP root") {
			t.Fatalf("template containing %q: expected root Content/ guidance, got %v", entry, err)
		}
		if err := ensurePathIsNewOrEmpty(dir); err != nil {
			t.Fatalf("failed template left files behind: %v", err)
		}
	}

	// Retry in the same directory with an implicit Content/ directory.
	if err := initialize("Content/.gitignore"); err != nil {
		t.Fatal(err)
	}
}

func TestWebLauncherUpgrade(t *testing.T) {
	src := engineFixture(t)
	p := testEngineProject(t)
	custom := testEngineProject(t)
	conflict := testEngineProject(t)
	const std, web = "src/main.std.go", "src/main_js.go"
	const user = "package main\n// my own launcher\n"
	for project, path := range map[*Project]string{custom: std, conflict: web} {
		if err := project.FileSystem().WriteFile(path, []byte(user), 0644); err != nil {
			t.Fatal(err)
		}
	}
	// The game was created with a pre-split SDK. Also cover Windows checkouts.
	const native = "//go:build !js\r\n\r\npackage main\r\n"
	const browser = "package main\n// web\n"
	src["main.std.go"].Data = []byte(native)
	src["main_js.go"] = &fstest.MapFile{Data: []byte(browser)}
	for _, game := range []*Project{p, custom, conflict} {
		if err := game.TryUpgrade(); err != nil {
			t.Fatal(err)
		}
	}
	if readProjectFile(t, p, std) != native || readProjectFile(t, p, web) != browser {
		t.Fatal("stock launcher was not upgraded")
	}
	if readProjectFile(t, custom, std) != user || custom.FileSystem().Exists(web) ||
		readProjectFile(t, conflict, web) != user || readProjectFile(t, conflict, std) != "package main\n" {
		t.Fatal("custom launcher was modified")
	}
}

func TestWebLauncherUpgradeBeforeBenchmarkFlag(t *testing.T) {
	src := engineFixture(t)
	const old = "package main\nfunc run() { if build.Debug && engine.LaunchParams.IntegrationTest != \"\" {} }\n"
	const native = "//go:build !js\n\npackage main\nfunc run() { if (build.Debug || build.RendererBenchmark) && engine.LaunchParams.IntegrationTest != \"\" {} }\n"
	src["main.std.go"].Data = []byte(old)
	p := testEngineProject(t)
	src["main.std.go"].Data = []byte(strings.TrimPrefix(native, "//go:build !js\n\n"))
	stripped := testEngineProject(t)
	src["main.std.go"].Data = []byte(native)
	src["main_js.go"] = &fstest.MapFile{Data: []byte("package main\n")}
	for _, game := range []*Project{p, stripped} {
		if err := game.TryUpgrade(); err != nil {
			t.Fatal(err)
		}
		if readProjectFile(t, game, "src/main.std.go") != native || !game.FileSystem().Exists("src/main_js.go") {
			t.Fatal("pre-split launcher was not migrated")
		}
	}
}

func TestManagedProjectsShareOnlyRuntime(t *testing.T) {
	source := engineFixture(t)
	one, two := testEngineProject(t), testEngineProject(t)
	pin, err := one.EngineConfig()
	if err != nil || pin.Mode != "managed" || len(pin.Version) != 64 || one.fileSystem.Exists("kaiju") {
		t.Fatalf("new project: %+v %v", pin, err)
	}
	one.Settings.ArchiveEncryptionKey = "secret"
	one.SetName("Game \"One\"")
	two.SetName("Game Two")
	if !strings.Contains(readProjectFile(t, one, gameConfigFile), "secret") || strings.Contains(readProjectFile(t, two, gameConfigFile), "secret") {
		t.Fatal("game configuration leaked between projects")
	}
	a, err := one.fileSystem.EngineRoot()
	if err != nil {
		t.Fatal(err)
	}
	b, err := two.fileSystem.EngineRoot()
	if err != nil || a != b {
		t.Fatalf("shared runtime: %q %q %v", a, b, err)
	}
	if _, err := os.Stat(filepath.Join(a, "build/title.go")); !os.IsNotExist(err) {
		t.Fatal("project title written into SDK")
	}
	source["engine/host.go"].Data = append(source["engine/host.go"].Data, []byte("\n// next version")...)
	if err := one.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	newPin, err := one.EngineConfig()
	if err != nil || newPin == pin {
		t.Fatalf("upgrade: %+v %v", newPin, err)
	}
	if got, err := two.EngineConfig(); err != nil || got != pin {
		t.Fatalf("unrelated pin changed: %+v %v", got, err)
	}
	if err := two.fileSystem.Remove("go.work"); err != nil {
		t.Fatal(err)
	}
	var reopened Project
	if err := reopened.Open(two.fileSystem.Name()); err != nil {
		t.Fatal(err)
	}
	defer reopened.FileSystem().Close()
	if !strings.Contains(readProjectFile(t, &reopened, "go.work"), pin.Version) {
		t.Fatal("opening changed the SDK pin")
	}
}

func TestEngineSwitchProtectsProjectAndEmbeddedEdits(t *testing.T) {
	engineFixture(t)
	p := testEngineProject(t)
	fs := p.FileSystem()
	owned := map[string]string{"src/go.mod": "module game\ngo 1.26.0\n// keep\n", "src/game.go": "package main\n// keep", ".gitignore": "user rules\n", ".vscode/launch.json": "user settings", "src/main.go": "package main\n// custom entry"}
	for path, data := range owned {
		if err := fs.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	work := readProjectFile(t, p, "go.work") + "\nreplace example.org/lib => ./lib\n"
	if err := fs.WriteFile("go.work", []byte(work), 0644); err != nil {
		t.Fatal(err)
	}
	change := func(c EngineConfig) {
		t.Helper()
		if err := ConfigureEngine(fs.Name(), c); err != nil {
			t.Fatal(err)
		}
		w := readProjectFile(t, p, "go.work")
		if strings.Count(w, "kaiju:engine") != 1 || !strings.Contains(w, "replace example.org/lib => ./lib") {
			t.Fatal(w)
		}
	}
	change(EngineConfig{Mode: "embedded"})
	if err := fs.WriteFile("kaiju/file_templates/example.txt", []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	change(EngineConfig{Mode: "managed"})
	if data, err := fs.ReadEngineFile("file_templates/example.txt"); err != nil || string(data) != "sdk template" {
		t.Fatalf("managed template: %s %v", data, err)
	}
	checkout := "my checkout"
	if err := os.CopyFS(fs.FullPath(checkout+"/src"), os.DirFS(fs.FullPath("kaiju"))); err != nil {
		t.Fatal(err)
	}
	change(EngineConfig{Mode: "custom", Path: checkout})
	if !strings.Contains(readProjectFile(t, p, "go.work"), "my checkout/src") {
		t.Fatal("missing checkout module")
	}
	before := readProjectFile(t, p, "go.work")
	if err := ConfigureEngine(fs.Name(), EngineConfig{Mode: "custom", Path: "src"}); err == nil {
		t.Fatal("accepted non-engine module")
	}
	if got, _ := p.EngineConfig(); got.Path != checkout || readProjectFile(t, p, "go.work") != before {
		t.Fatal("failed switch changed selected engine")
	}
	change(EngineConfig{Mode: "embedded"})
	if data, err := fs.ReadEngineFile("file_templates/example.txt"); err != nil || string(data) != "mine" {
		t.Fatalf("embedded edit lost: %s %v", data, err)
	}
	for path, want := range owned {
		if got := readProjectFile(t, p, path); got != want {
			t.Errorf("changed %s: %q", path, got)
		}
	}
}

func TestManagedHeadlessDiscoveryWithoutWorkspace(t *testing.T) {
	engineFixture(t)
	p := testEngineProject(t)
	fs := p.FileSystem()
	for _, name := range []string{"src/game.go", "src/game_host/game_host.go", "go.work", gameConfigFile} {
		if err := fs.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	bindings, err := DiscoverComponentBindings(t.Context(), fs)
	if err != nil || len(bindings) != 1 || bindings[0].RegisterKey != "sample.Example" {
		t.Fatalf("bindings: %v %v", bindings, err)
	}
	if fs.Exists("go.work") || fs.Exists(gameConfigFile) || fs.Exists("go.work.sum") {
		t.Fatal("inspection generated project files")
	}
}

func TestLegacyEngineUpgradeKeepsDeveloperFiles(t *testing.T) {
	engineFixture(t)
	p := testEngineProject(t)
	fs := p.FileSystem()
	if err := ConfigureEngine(fs.Name(), EngineConfig{Mode: "embedded"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{pfs.EngineConfigFile, gameConfigFile, "kaiju/build/raw_game.go"} {
		if err := fs.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	owned := map[string]string{
		"kaiju/build/title.go": "package build\n// my custom title\nconst Title = GameTitle(\"Old\")\nconst ArchiveEncryptionKey = \"\"\n",
		"kaiju/engine/host.go": "package engine\n// custom engine",
		"src/game.go":          "package main\n// custom game",
	}
	for name, source := range owned {
		if err := fs.WriteFile(name, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if cfg, err := p.EngineConfig(); err != nil || cfg.Mode != "embedded" {
		t.Fatalf("legacy: %+v %v", cfg, err)
	}
	if err := p.TryUpgrade(); err != nil {
		t.Fatal(err)
	}
	for name, source := range owned {
		if got := readProjectFile(t, p, name); got != source {
			t.Errorf("legacy upgrade replaced %s", name)
		}
	}
}

func TestEngineTemplateRebindsWithoutLocalSettings(t *testing.T) {
	engineFixture(t)
	p := testEngineProject(t)
	if err := p.FileSystem().Mkdir(".git", 0755); err != nil {
		t.Fatal(err)
	}
	p.Settings.ArchiveEncryptionKey = "private-key"
	p.SetName("Original")
	path := t.TempDir()
	if err := p.ExportAsTemplate(path, "sample"); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(filepath.Join(path, "sample.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, f := range archive.File {
		switch f.Name {
		case ".git/", pfs.ProjectConfigFile, pfs.EngineConfigFile, pfs.ProjectWorkFile, pfs.ProjectWorkFile + ".sum", gameConfigFile:
			t.Fatalf("template included local file %s", f.Name)
		}
	}
	var other Project
	if err := other.InitializeWithEngine(t.TempDir(), filepath.Join(path, "sample.zip"), 2, EngineConfig{Mode: "embedded"}); err != nil {
		t.Fatal(err)
	}
	defer other.FileSystem().Close()
	if other.Settings.ArchiveEncryptionKey != "" || strings.Contains(readProjectFile(t, &other, gameConfigFile), "private-key") {
		t.Fatal("template copied archive settings")
	}
	if work := readProjectFile(t, &other, pfs.ProjectWorkFile); !strings.Contains(work, "./kaiju") || strings.Contains(work, "shared SDK") {
		t.Fatal(work)
	}
}
