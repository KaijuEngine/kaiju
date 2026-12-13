package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Exercise the real entry point and runtime in a two-module game workspace.
// A window or an attempt to launch gameplay would hit the panic in getGame.
func TestDebugGameRegistry(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a debug game")
	}
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "")
	t.Setenv("CGO_ENABLED", "0")
	engineDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var p Project
	p.fileSystem.Root = root
	for _, dir := range []string{"kaiju/build", "src/motion", "src/main", "build"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"main.go", "main.std.go", "main.darwin.go"} {
		data, err := os.ReadFile(filepath.Join(engineDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := root.WriteFile("src/"+name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{
		"go.work":    fmt.Sprintf("go 1.26.0\nuse ./src\nuse %q\n", filepath.ToSlash(engineDir)),
		"src/go.mod": "module example.org/test-game\ngo 1.26.0\n",
		"src/game.go": `package main
import (
    "kaijuengine.com/bootstrap"
    "kaijuengine.com/engine"
)
func getGame() bootstrap.GameInterface { panic("inspection launched gameplay") }
type Local struct{}
func (Local) Init(*engine.Entity, *engine.Host) {}
`,
		"src/main/example.go": `package example
import "kaijuengine.com/engine"
type Library struct{}
func (Library) Init(*engine.Entity, *engine.Host) {}
`,
		"src/motion/components.go": `package movement
import k "kaijuengine.com/engine"
type Mode uint8
const ( Idle Mode = iota; Run )
type Spinner struct { X, Y int; Mode Mode }
func (*Spinner) Init(*k.Entity, *k.Host) {}
type Legacy struct { Target k.EntityId }
func (Legacy) Init(*k.Entity, *k.Host) {}
func init() { println("registering legacy"); k.RegisterEntityData(Legacy{}) }
`,
		"src/motion/extra.go": `//go:build debug

package movement
import "kaijuengine.com/engine"
type Extra struct{}
func (Extra) Init(*engine.Entity, *engine.Host) {}
`,
	} {
		if err := root.WriteFile(name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	p.ReadSourceCode()
	schema, err := p.ComponentSchema("motion.Spinner")
	if err != nil || len(schema.Fields) != 3 || string(schema.Fields[2].Enum["Run"]) != "1" {
		t.Fatalf("game schema = %+v, error = %v", schema, err)
	}
	for _, id := range []string{"motion.Extra", "motion.Legacy", "main.Local", "main.Library", "engine_entity_data_light.LightEntityData"} {
		if _, ok := p.EntityDataBinding(id); !ok {
			t.Fatal("missing component", id)
		}
	}
	started := false
	err = p.BuildDesktop(nil, func(string) error { started = true; return nil }, "debug")
	if err != nil || !started {
		t.Fatalf("debug launch: %v, started = %v", err, started)
	}
	if err := p.CompileChecked(); err != nil {
		t.Fatalf("release compile with a debug-only component: %v", err)
	}
	if _, ok := p.EntityDataBinding("motion.Extra"); !ok {
		t.Fatal("release build replaced the editor's debug bindings")
	}
	// A registration in a conditional init can compile but be absent at
	// runtime. This must stop Play before the start callback is invoked.
	if err := root.WriteFile("src/motion/conditional.go", []byte(`package movement
import "kaijuengine.com/engine"
func init() { if false { engine.RegisterEntityData(&Spinner{}) } }
`), 0644); err != nil {
		t.Fatal(err)
	}
	err = p.BuildDesktop(nil, func(string) error {
		t.Fatal("launched with an incomplete runtime registry")
		return nil
	}, "debug")
	if err == nil || !strings.Contains(err.Error(), "motion.Spinner") {
		t.Fatalf("missing registration error = %v", err)
	}
}

func buildTestProject(t *testing.T) *Project {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOOS", runtime.GOOS)
	t.Setenv("GOARCH", runtime.GOARCH)
	p := new(Project)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	p.fileSystem.Root = root
	for _, dir := range []string{"src", "kaiju/build", "build", "build/android", "engine", "engine_entity_data"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"go.mod": "module kaijuengine.com\n\ngo 1.26.0\n",
		"engine/engine.go": `package engine
type Entity struct{}
type Host struct{}
type EntityData interface { Init(*Entity, *Host) }
func RegisterEntityData(EntityData) error { return nil }
`,
		"engine_entity_data/data.go": "package engine_entity_data\n",
		"src/main.go": `package main
import ("flag"; "os")
func main() {
	flag.String("generate", "", "")
	path := flag.String("schema-output", "", "")
	flag.Parse()
	if err := os.WriteFile(*path, []byte("[]"), 0600); err != nil { panic(err) }
}
`,
		"build/zz-unrelated": "do not launch",
	} {
		if err := root.WriteFile(name, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestBuildDesktopLaunchesOnlyTheSuccessfulBuild(t *testing.T) {
	p := buildTestProject(t)
	want := p.fileSystem.FullPath(filepath.Join("build", "game"))
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	startErr := errors.New("test launch failure")
	starts := 0
	start := func(path string) error {
		starts++
		if path != want {
			t.Fatalf("start path = %q, want %q", path, want)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		if !p.fileSystem.Exists(pfs.DebugFolder + "/paths.json") {
			t.Fatal("start before packaging completed")
		}
		return startErr
	}
	if err := p.BuildDesktop(nil, start, "debug"); !errors.Is(err, startErr) || starts != 1 {
		t.Fatalf("start error = %v, launch count = %d", err, starts)
	}

	// Leave the last executable in place while a subsequent build fails.
	t.Setenv("GOFLAGS", "-n")
	if err := p.BuildDesktop(nil, start, "debug"); err == nil || !strings.Contains(err.Error(), "publish game executable") || starts != 1 {
		t.Fatalf("dry run error = %v, launch count = %d", err, starts)
	}
	t.Setenv("GOFLAGS", "")
	if err := p.fileSystem.WriteFile("src/main.go", []byte("package main\nfunc main() { broken() }"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.BuildDesktop(nil, start, "debug"); err == nil || !strings.Contains(err.Error(), "broken") || starts != 1 {
		t.Fatalf("compile error = %v, launch count = %d", err, starts)
	}
}

func TestBuildDesktopSkipsLaunchOnGenerationOrPackagingErrors(t *testing.T) {
	for _, tc := range []struct{ name, blocked, want string }{
		{"title", pfs.ProjectCodeGameTitle, "write project title"},
		{"registry", pfs.EntityDataBindingInit, "write data binding registry"},
		{"debug index", pfs.DebugFolder + "/paths.json", "package game content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := buildTestProject(t)
			if tc.name == "title" {
				// Block creation of the title's parent directory.
				if err := p.fileSystem.Remove(filepath.Dir(tc.blocked)); err != nil {
					t.Fatal(err)
				}
			} else if err := p.fileSystem.MkdirAll(tc.blocked, 0755); err != nil {
				t.Fatal(err)
			}
			err := p.BuildDesktop(nil, func(string) error {
				t.Fatal("launched game after failed build")
				return nil
			}, "debug")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}
