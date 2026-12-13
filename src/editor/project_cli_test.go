package editor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
)

func TestProjectCLI(t *testing.T) {
	if handled, err := projectCLI(engine.LaunchParameters{}); handled || err != nil {
		t.Fatalf("normal launch handled as CLI command: %t, %v", handled, err)
	}
	path := filepath.Join(t.TempDir(), "game")
	for _, tc := range []struct {
		params engine.LaunchParameters
		want   string
	}{
		{engine.LaunchParameters{EngineProject: path}, "-enginemode"},
		{engine.LaunchParameters{EngineMode: "managed"}, "-engineproject"},
		{engine.LaunchParameters{NewProject: path, EngineProject: path}, "only one"},
		{engine.LaunchParameters{NewProject: path, EngineMode: "other"}, "unknown"},
		{engine.LaunchParameters{NewProject: path, EngineMode: "custom"}, "-enginepath"},
		{engine.LaunchParameters{NewProject: path, EnginePath: "engine"}, "custom"},
		{engine.LaunchParameters{NewProject: path, EngineMode: "embedded", EngineVersion: "pin"}, "managed"},
	} {
		if handled, err := projectCLI(tc.params); !handled || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: got handled=%t err=%v, want error containing %q", tc.params, handled, err, tc.want)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid options should fail before creating a project")
	}
	if handled, err := projectCLI(engine.LaunchParameters{UpgradeProject: path}); !handled || err == nil {
		t.Fatalf("missing project upgrade: handled=%t err=%v", handled, err)
	}
}

func TestProjectCLIRespectsEditorLock(t *testing.T) {
	root := t.TempDir()
	release, err := authoring.AcquireEditorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	for _, params := range []engine.LaunchParameters{
		{UpgradeProject: root},
		{EngineProject: root, EngineMode: "managed"},
	} {
		if handled, err := projectCLI(params); !handled || err == nil || !strings.Contains(err.Error(), "project is busy") {
			t.Fatalf("expected busy project: handled=%t err=%v", handled, err)
		}
	}
}

func TestProjectCLIRepairsMissingCheckout(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"database/stock", "Content"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for file, data := range map[string]string{
		"database/project.json": `{"Name":"Demo"}`,
		"src/go.mod":            "module game\n\ngo 1.26.0\n",
		"engine.json":           `{"mode":"custom","path":"missing"}`,
		"go.work":               "go 1.26.0\nuse (\n./src\n./missing // kaiju:engine\n)\n",
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if handled, err := projectCLI(engine.LaunchParameters{UpgradeProject: root}); !handled || err == nil || !strings.Contains(err.Error(), "-engineproject") {
		t.Fatalf("upgrade with unavailable engine should explain recovery: handled=%t err=%v", handled, err)
	}
	checkout, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	handled, err := projectCLI(engine.LaunchParameters{
		EngineProject: root, EngineMode: "custom", EnginePath: checkout,
	})
	if !handled || err != nil {
		t.Fatalf("repair checkout: handled=%t err=%v", handled, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "engine.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg project.EngineConfig
	if err := json.Unmarshal(data, &cfg); err != nil || cfg.Mode != "custom" || cfg.Path != checkout {
		t.Fatalf("engine config: %+v err=%v", cfg, err)
	}
	work, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil || strings.Contains(string(work), "missing") || !strings.Contains(string(work), filepath.ToSlash(checkout)) {
		t.Fatalf("go.work: %s err=%v", work, err)
	}
}
