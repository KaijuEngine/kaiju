package create_entity_data

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func componentProject(t *testing.T) *project_file_system.FileSystem {
	t.Helper()
	project, err := project_file_system.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { project.Close() })
	if err := project.Mkdir("src", 0755); err != nil {
		t.Fatal(err)
	}
	sdk, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	project.SetActiveEngineRoot(project_file_system.EngineConfig{Mode: "embedded"}, sdk)
	return &project
}

func TestCreateGoComponents(t *testing.T) {
	project := componentProject(t)
	if err := project.Mkdir("src/motion", 0755); err != nil {
		t.Fatal(err)
	}
	if err := project.WriteFile("src/motion/other.go", []byte("package movement\n"), 0644); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for dir, pkg := range map[string]string{
		"src": "main", "src/gameplay": "gameplay", project.FullPath("src/motion"): "movement",
	} {
		path, err := createComponent(project, "go", "PlayerController", dir)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil || file.Name.Name != pkg {
			t.Fatalf("wanted package %s in %s, got %v, %v", pkg, path, file, err)
		}
		id := strings.TrimPrefix(file.Comments[0].List[0].Text, "//kaiju:component ")
		if !strings.HasPrefix(id, "player-controller-") || ids[id] {
			t.Fatalf("unexpected or duplicate ID %q", id)
		}
		ids[id] = true
	}
}

func TestCreateLuaComponent(t *testing.T) {
	project := componentProject(t)
	path, err := createComponent(project, "lua", "Spinner", "src/gameplay")
	if err != nil {
		t.Fatal(err)
	}
	if path != project.FullPath("src/gameplay/spinner.component.lua") {
		t.Fatal(path)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `id = "spinner-`) {
		t.Fatalf("missing stable ID: %s %v", raw, err)
	}
	if _, err := createComponent(project, "lua", "Spinner", "src/gameplay"); err == nil {
		t.Fatal("duplicate unexpectedly succeeded")
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(raw) {
		t.Fatal("existing source changed")
	}
	host := engine.NewHost("template", nil, nil)
	ctx := engine.Context{Host: host, Entity: host.NewEntity()}
	var instance engine.LuaBehaviour
	instance.Start(ctx, string(raw), path, map[string]any{"speed": matrix.Float(30)})
	defer instance.Destroy(ctx)
	instance.Update(ctx, 0.5)
	if got := ctx.Entity.Transform.Rotation(); got != (matrix.Vec3{0, 15, 0}) {
		t.Fatalf("Lua template did not use authored speed: %v", got)
	}
}

func TestRejectInvalidComponentPathsAndNames(t *testing.T) {
	project := componentProject(t)
	for _, tc := range []struct{ language, name, dir string }{
		{"go", "hidden", "src"}, {"go", "Bad Name", "src"}, {"go", "Name", "src/bad-package"},
		{"lua", "../Spider", "src"}, {"lua", "Spider", "src/../other"}, {"go", "Name", project.Name()},
	} {
		if _, err := createComponent(project, tc.language, tc.name, tc.dir); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}
