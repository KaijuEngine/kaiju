package scripting_workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

func TestWrapHelpArgs(t *testing.T) {
	const usage = `stage:create('A,B',{name="a\",b",position=vec3(0,1, 2)})`
	const want = `stage:create('A,B', {name="a\",b", position=vec3(0, 1, 2)})`
	if got := wrapHelpArgs(usage); got != want {
		t.Fatalf("help = %q, want %q", got, want)
	}
}

func TestHistory(t *testing.T) {
	var w Workspace
	for i := 0; i < 40; i++ {
		w.remember(fmt.Sprint(i))
	}
	w.remember("39")
	if len(w.history) != 32 || w.cursor != 32 || w.history[0] != "8" || w.history[31] != "39" {
		t.Fatalf("unexpected history %#v at %d", w.history, w.cursor)
	}
}

func TestToolFieldValue(t *testing.T) {
	for _, c := range []struct {
		kind, input string
		want        any
	}{
		{"int", " 017 ", int64(17)},
		{"int", "1.5", nil},
		{"int", "123456789012345678901234567890", nil},
		{"int", "3) end", nil},
		{"float", "-3e-2", -0.03},
		{"float", "NaN", nil},
		{"float", "-Inf", nil},
		{"float", "", nil},
		{"string", " quoted \"\n ", " quoted \"\n "},
		{"material", "mat-123", "mat-123"},
	} {
		got, err := session.ToolFieldValue(c.kind, c.input)
		if got != c.want || (err != nil) != (c.want == nil) {
			t.Errorf("%s %q: got %v, %v, want %v", c.kind, c.input, got, err, c.want)
		}
	}
}

func TestRecordSuccessfulSpawn(t *testing.T) {
	var manager editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(10)
	manager.Initialize(engine.NewHost("test", nil, nil), &history, nil)
	e := manager.AddEntityWithId("test-object", "initial", matrix.Vec3Zero())
	service := editor_action.NewService()
	var rec recording
	id := service.OnExecuted.Add(rec.observe)
	for _, action := range []editor_action.ActionID{"stage.spawnPrimitive", "stage.spawnLight", "editor.build"} {
		err := service.Register(editor_action.Definition{ID: action, Label: string(action)}, func(_ editor_action.Context, req editor_action.Request) editor_action.Result {
			return editor_action.Result{OK: req.ID != "stage.spawnLight", AffectedEntityIDs: []string{"test-object"}}
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := editor_action.Request{ID: "stage.spawnPrimitive", Source: editor_action.SourceMenu, Params: map[string]string{"primitive": "cube"}}
	service.Run(req)
	service.Run(editor_action.Request{ID: "stage.spawnLight"})
	service.Run(editor_action.Request{ID: "editor.build"})
	service.Run(editor_action.Request{ID: "stage.spawnPrimitive", Source: editor_action.SourceMCP, Params: req.Params})
	service.OnExecuted.Remove(id)
	service.Run(req)
	e.SetName("My \"cube\"")
	e.Transform.SetPosition(matrix.Vec3{1, 2, 3})
	got := rec.script(&manager)
	if len(rec.spawns) != 1 || !strings.Contains(got, `stage:create("cube"`) || !strings.Contains(got, `name = "My \"cube\""`) || !strings.Contains(got, "vec3(1, 2, 3)") {
		t.Fatalf("unexpected recording %q", got)
	}
	ext, err := editor_plugin.ScaffoldLuaExtension(t.Context(), filepath.Join(t.TempDir(), "spawn"), "local.spawn", "Recorded Spawn", got)
	if err != nil || !strings.Contains(ext.Source, got) {
		t.Fatalf("could not turn recorded Lua into an extension: %v", err)
	}
}

func TestLocalizedVariationSummaryPreservesScript(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	v := variation{Name: "Variation {title}", Script: "-- Added {value}\nreturn 'Source'", Changes: map[string][]string{"added": {"entity.id"}}}
	en := v.summary(m)
	if err := m.SetLocale("de"); err != nil {
		t.Fatal(err)
	}
	got := v.summary(m)
	if got == en || !strings.Contains(got, v.Name) || !strings.Contains(got, "entity.id") || !strings.HasSuffix(got, v.Script) {
		t.Fatal(got)
	}
}

func TestLocalizedParameterHints(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("de"); err != nil {
		t.Fatal(err)
	}
	if got := fieldHint(m, session.Args{"type": "material"}); got == "Material ID" || strings.Contains(got, "editor.studio.") {
		t.Fatal(got)
	}
	if got := fieldHint(m, session.Args{"type": "float", "min": 0.25}); !strings.Contains(got, "0.25") {
		t.Fatal(got)
	}
}

func TestLocalizedReferencePreservesExamples(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("fr-CA"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, example string }{
		{"params", "kaiju.params()"},
		{"viewport.configure", "kaiju.viewport.configure{grid={visible=true, color={1,1,1}}}"},
		{"history", "kaiju.history.transaction('label',function() ... end)."},
	} {
		source := tc.example + " English text"
		if got := referenceUsage(m, tc.name, source); !strings.Contains(got, tc.example) || strings.Contains(got, "English text") {
			t.Errorf("%s reference: %q", tc.name, got)
		}
	}
	const capture = "kaiju.render.capture(options) or kaiju.test.capture(options) requests one PNG after commit."
	if got := referenceUsage(m, "render.capture", capture); !strings.Contains(got, "kaiju.render.capture(options) ou kaiju.test.capture(options)") {
		t.Fatal(got)
	}
	if got := referenceUsage(m, "custom.capture", capture); got != capture {
		t.Fatal(got)
	}
}
