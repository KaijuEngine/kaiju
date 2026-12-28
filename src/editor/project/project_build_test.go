package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/stages"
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
		"go.work":    fmt.Sprintf("go 1.27.0\nuse ./src\nuse %q\n", filepath.ToSlash(engineDir)),
		"src/go.mod": "module example.org/test-game\ngo 1.27.0\n",
		"src/game.go": `package main
import (
    "kaijuengine.com/bootstrap"
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/stages"
    "os"
)
func getGame() bootstrap.GameInterface {
    file:=os.Getenv("KAIJU_TEST_STAGE")
    if file=="" {panic("inspection launched gameplay")}
    raw,err:=os.ReadFile(file)
    if err!=nil {panic(err)}
    s,err:=stages.Deserialize(raw)
    if err!=nil {panic(err)}
    h:=engine.NewHost("lua",nil,nil)
    e:=s.Load(h).Entities[0]
    if engine.MustGetComponent[Health](e).Maximum!=42 {panic("Go migration")}
    h.AdvanceSimulation(1.0/60)
    if y:=e.Transform.Rotation()[1]; y<1.999 || y>2.001 {panic("Lua rotation")}
    h.DestroyEntity(e)
    h.AdvanceSimulation(1.0/60)
    os.Exit(0)
    return nil
}
type Local struct{}
func (Local) Init(*engine.Entity, *engine.Host) {}
//kaiju:component player-health
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"hp":"max"}}
type Health struct { Maximum int "field:\"max\""; scratch chan int }
type LocalBehaviour struct{}
func (*LocalBehaviour) Start(engine.Context) {}
`,
		"src/motion/spin.component.lua": `return {
    id="lua-spin", name="Spin", version=2,
    migrations={{from=1,rename={Speed="speed"},convert={speed="float"}}},
    fields={speed={type="float",default=90}, axis={type="vec3",default={0,1,0}},
        texture={type="content",contentType="Texture"}, target={type="entity"}},
    update=function(self,dt) self.entity:rotate(0,self.axis[2]*self.speed*dt,0) end
}`,
		"src/main/example.go": `package example
import "kaijuengine.com/engine"
type Library struct{}
func (Library) Init(*engine.Entity, *engine.Host) {}
`,
		"src/motion/components.go": `package movement
import (
    k "kaijuengine.com/engine"
    m "kaijuengine.com/matrix"
)
type Mode uint8
const ( Idle Mode = iota; Run )
type Spinner struct { X, Y int; Mode Mode }
func (*Spinner) Init(*k.Entity, *k.Host) {}
//kaiju:component manual-camera
type Legacy struct { Target k.EntityId }
func (Legacy) Init(*k.Entity, *k.Host) {}
func (*Legacy) Start(k.Context) {}
func init() { println("registering legacy"); k.RegisterEntityData(Legacy{}) }
type Behaviour struct { Speed m.Float; runtime chan int }
func (b *Behaviour) Start(k.Context) { b.Speed++ }
func (b *Behaviour) Update(k.Context, m.Float) { b.Speed+=2 }
func (b *Behaviour) FixedUpdate(k.Context, m.Float) { b.Speed+=4 }
func (b *Behaviour) LateUpdate(k.Context, m.Float) { b.Speed+=8 }
func (b *Behaviour) Destroy(c k.Context) { c.Host.SetGame(b.Speed) }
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
	spin, err := p.ComponentSchema("lua-spin")
	if err != nil || spin.Language != "lua" || spin.Version != 2 || spin.Name != "Spin" {
		t.Fatalf("Lua discovery: %+v %v", spin, err)
	}
	health, err := p.ComponentSchema("player-health")
	if err != nil || len(health.Fields) != 1 || health.Fields[0].Name != "max" || health.Name != "Health" {
		t.Fatalf("stable stage keys = %+v, error = %v", health, err)
	}
	schema, err := p.ComponentSchema("motion.Spinner")
	if err != nil || len(schema.Fields) != 3 || string(schema.Fields[2].Enum["Run"]) != "1" {
		t.Fatalf("game schema = %+v, error = %v", schema, err)
	}
	for _, id := range []string{"motion.Extra", "manual-camera", "motion.Behaviour", "player-health", "main.Local", "main.LocalBehaviour", "main.Library", "engine_entity_data_light.LightEntityData"} {
		if _, ok := p.EntityDataBinding(id); !ok {
			t.Fatal("missing component", id)
		}
	}
	// A source edit made through an attached session need not move window
	// focus. Building should publish the new inspector fields on its own.
	const extra = "src/motion/extra.go"
	src, err := root.ReadFile(extra)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(extra, bytes.Replace(src, []byte("struct{}"), []byte("struct{ Range int }"), 1), 0644); err != nil {
		t.Fatal(err)
	}
	started := false
	var binary string
	err = p.BuildDesktop(nil, func(path string) error { started = true; binary = path; return nil }, "debug")
	if err != nil || !started {
		t.Fatalf("debug launch: %v, started = %v", err, started)
	}
	if current, err := p.ComponentSchema("motion.Extra"); err != nil || len(current.Fields) != 1 || current.Fields[0].Name != "Range" {
		t.Fatalf("stale inspector after debug build: %+v, error = %v", current, err)
	}
	generated, err := root.ReadFile(pfs.EntityDataBindingInit)
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []string{"Update", "FixedUpdate", "LateUpdate"} {
		if !strings.Contains(string(generated), "b.Values[i]."+call+"(") {
			t.Fatalf("missing typed %s loop in generated registry:\n%s", call, generated)
		}
	}
	// Process the same pre-migration data through source and archive loading.
	old := stages.Stage{Entities: []stages.EntityDescription{{DataBinding: []stages.EntityDataBinding{
		{RegistraionKey: "player-health", Fields: map[string]any{"hp": 42}},
		{RegistraionKey: "lua-spin", Fields: map[string]any{"Speed": "120"}},
	}}}}
	raw, err := json.Marshal(old.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	packed, err := bindingsByID(p.EntityData()).stageArchiveSerializer(nil, bytes.Clone(raw))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"src/legacy.json": raw, "src/legacy.pod": packed} {
		if err := root.WriteFile(name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	// A Go test binary uses the module path for package main. Run the
	// actual game so the archive exercises the deployed POD identities.
	runGame := func(stage string) {
		cmd := exec.Command(binary)
		cmd.Dir = root.Name()
		cmd.Env = append(os.Environ(), "KAIJU_TEST_STAGE=src/"+stage)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", stage, err, out)
		}
	}
	runGame("legacy.json")
	// Run the emitted code on a real stage without opening a renderer.
	if err := root.WriteFile("src/lifecycle_test.go", []byte(`package main
import (
    "testing"
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/stages"
    "kaijuengine.com/matrix"
    "example.org/test-game/motion"
)
func TestGeneratedLifecycle(t *testing.T) {
    h := engine.NewHost("generated", nil, nil)
    s := stages.Stage{Entities: []stages.EntityDescription{{DataBinding: []stages.EntityDataBinding{
        {RegistraionKey:"motion.Behaviour"},
        {RegistraionKey:"player-health", Fields:map[string]any{"max":42}},
    }}}}
    e := s.Load(h).Entities[0]
    b := engine.MustGetComponent[movement.Behaviour](e)
    if b.Speed != 1 || engine.MustGetComponent[Health](e).Maximum != 42 { t.Fatal("stage registration") }
    frame := func(){ h.AdvanceSimulation(h.FixedClock().FixedTimeStep()) }
    frame()
    if b.Speed != 15 { t.Fatalf("first frame: %v",b.Speed) }
    if n:=testing.AllocsPerRun(100,frame); n!=0 { t.Fatalf("generated dispatch: %v allocations",n) }
    want:=b.Speed
    h.DestroyEntity(e)
    frame()
    if got,ok:=h.Game().(matrix.Float); !ok || got!=want { t.Fatalf("destroy: %v",h.Game()) }
}
`), 0644); err != nil {
		t.Fatal(err)
	}
	check := exec.Command("go", "test", "-tags=debug", "./src")
	check.Dir = root.Name()
	if out, err := check.CombinedOutput(); err != nil {
		t.Fatalf("generated gameplay: %v\n%s", err, out)
	}
	if err := p.CompileChecked(); err != nil {
		t.Fatalf("release compile with a debug-only component: %v", err)
	}
	runGame("legacy.pod")
	if _, ok := p.EntityDataBinding("motion.Extra"); !ok {
		t.Fatal("release build replaced the editor's debug bindings")
	}
	// Port the script to Go without touching the original stage. A stale
	// generated Lua wrapper must not shadow the replacement implementation.
	if err := root.Remove("src/motion/spin.component.lua"); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("src/motion/rotor.go", []byte(`package movement
import (
    "kaijuengine.com/engine"
    "kaijuengine.com/matrix"
)
//kaiju:component lua-spin
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"Speed":"speed"},"convert":{"speed":"float"}}
type Rotor struct { Degrees matrix.Float "field:\"speed\" default:\"90\"" }
func (r *Rotor) Update(ctx engine.Context, dt matrix.Float) {
    ctx.Entity.Transform.AddRotation(matrix.Vec3{0,r.Degrees*dt,0})
}
`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := p.BuildDesktop(nil, func(path string) error { binary = path; return nil }, "debug"); err != nil {
		t.Fatal(err)
	}
	runGame("legacy.json")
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

func TestPublishDesktopRollsBackOnExecutableFailure(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "game.dat")
	stage := filepath.Join(dir, "staged.dat")
	exe := filepath.Join(dir, "game")
	for file, data := range map[string]string{old: "old archive", stage: "new archive", exe: "old executable"} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	err := publishDesktop(filepath.Join(dir, "absent"), exe, stage, old)
	if err == nil || !strings.Contains(err.Error(), "publish game executable") {
		t.Fatal(err)
	}
	for file, want := range map[string]string{old: "old archive", exe: "old executable"} {
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Fatalf("%s lost after failure: %s %v", file, got, err)
		}
	}
}

func TestBuildInputRevision(t *testing.T) {
	p := buildTestProject(t)
	root := p.FileSystem()
	for _, dir := range []string{"database", "Content"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		t.Helper()
		if err := root.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	revision := func() string {
		t.Helper()
		rev, err := p.buildRevision()
		if err != nil || len(rev) != 64 {
			t.Fatal(rev, err)
		}
		return rev
	}
	first := revision()
	write(pfs.EntityDataBindingInit, "different per target")
	if revision() != first {
		t.Fatal("target-specific bindings changed revision")
	}
	write("database/lighting.json", "{}")
	second := revision()
	if second == first {
		t.Fatal("ignored lighting change")
	}
	const material = "Content/Gold.material"
	write(material, `{"ContentID":"gold"}`)
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	third := revision()
	if third == second {
		t.Fatal("ignored material change")
	}
	write(material, `{"ContentID":"gold","label":"new"}`)
	if _, err := p.buildRevision(); err == nil || !strings.Contains(err.Error(), material) {
		t.Fatalf("stale asset was not identified: %v", err)
	}
	if err := p.cacheDatabase.Build(root); err != nil {
		t.Fatal(err)
	}
	if revision() == third {
		t.Fatal("did not pick up the new material")
	}
	p.Settings.EntryPointStage = "missing"
	if err := p.packageDebugBuild(nil); err == nil || !strings.Contains(err.Error(), "missing entry stage") {
		t.Fatal(err)
	}
}

func buildOutputProject(t *testing.T) *Project {
	t.Helper()
	p := buildTestProject(t)
	p.cacheDatabase = db.New()
	p.Settings.EntryPointStage = "main"
	guidAsset(t, p, "Stage", "main", `{"Id":"main"}`, "")
	if err := p.fileSystem.MkdirAll(pfs.StockFolder, 0755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildStageTo(t *testing.T) {
	p := buildOutputProject(t)
	for _, tags := range [][]string{{"debug"}, nil} {
		out := t.TempDir()
		result, err := p.BuildStageTo(nil, p.Settings.EntryPointStage, out, nil, tags...)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(result.Executable) != out || p.fileSystem.Exists("build/"+filepath.Base(result.Executable)) {
			t.Fatal(result)
		}
		if _, err := os.Stat(result.Executable); err != nil {
			t.Fatal(err)
		}
		if tags == nil {
			if result.Archive != filepath.Join(out, "game.dat") || p.fileSystem.Exists("build/game.dat") {
				t.Fatal(result)
			}
			if _, err := os.Stat(result.Archive); err != nil {
				t.Fatal(err)
			}
		} else if result.Archive != "" || !p.fileSystem.Exists(pfs.DebugFolder+"/paths.json") {
			t.Fatal(result)
		}
	}
}

func TestBuildWebTo(t *testing.T) {
	p := buildOutputProject(t)
	p.fileSystem.SetActiveEngineRoot(pfs.EngineConfig{Mode: "embedded"}, "../..")
	out := t.TempDir()
	desktop := filepath.Join(out, "game.dat")
	if err := os.WriteFile(desktop, []byte("desktop"), 0644); err != nil {
		t.Fatal(err)
	}
	result, err := p.BuildWebTo(nil, out)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(result.Executable) != out || filepath.Dir(result.Archive) != out || p.fileSystem.Exists("build/web") {
		t.Fatal(result)
	}
	for _, path := range []string{result.Executable, result.Archive, filepath.Join(out, "index.html")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(desktop); err != nil || string(data) != "desktop" {
		t.Fatal("web export removed the desktop archive", err)
	}
}

func TestExportAPKs(t *testing.T) {
	src, out := t.TempDir(), t.TempDir()
	for _, name := range []string{"app-debug.apk", "output-metadata.json"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("built"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := exportAPKs(src, t.TempDir(), out); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(out, "app-debug.apk")); err != nil || string(data) != "built" {
		t.Fatal(string(data), err)
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestAndroidAPKFolder(t *testing.T) {
	p := buildTestProject(t)
	for mode, tags := range map[string][]string{"debug": {"debug"}, "release": nil} {
		want := p.fileSystem.FullPath(filepath.Join("build", "android", "app", "build", "outputs", "apk", mode))
		if got := p.AndroidAPKFolder(tags); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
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
