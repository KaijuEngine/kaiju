//go:build debug

package stage_workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

type inspectorEffect struct {
	Amount int `field:"amount" default:"5" clamp:"0,30"`
	Offset matrix.Vec3
	Target engine.EntityId
	Tint   matrix.Color `default:"1,0,0,1"`
}
type inspectorBook struct {
	Skills []struct {
		Name     string `default:"New"`
		Effects  []inspectorEffect
		Slots    [2]int
		Internal bool `visible:"false"`
	}
}

func (b inspectorBook) Init(e *engine.Entity, h *engine.Host) {
	e.Transform.SetPosition(matrix.Vec3{matrix.Float(b.Skills[0].Effects[0].Amount), 0, 0})
}

func TestNestedInspectorRoundTripAndPlay(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	ed := &motionDropEditor{propertyEditor: base}
	ed.project.LoadBuiltInBindings()
	w.ed = ed
	w.UiMan.Init(w.Host)
	var err error
	dui := &w.detailsUI
	funcs := dui.setupFuncs()
	w.detailsDoc, err = markup.DocumentFromHTMLAssetWithCSS(&w.UiMan, "editor/ui/workspace/stage_workspace_details.go.html", ":root { --ed-menu-bar-height: 0px; --ed-status-bar-height: 0px; }", nil, funcs, nil)
	if err != nil {
		t.Fatal(err)
	}
	dui.setup(w)
	dui.open()
	data := inspectorBook{}
	key := pod.QualifiedNameForLayout(data)
	if err := engine.RegisterEntityData(data); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { delete(engine.DebugEntityDataRegistry, key); pod.Unregister(data) })
	g := codegen.GeneratedTypeFromValue(key, data)
	m := w.stageView.Manager()
	entity := m.AddEntity("Book", matrix.Vec3{})
	entry := m.AttachEntityData(entity, g)
	m.SelectEntity(entity)
	row := func(path string, header bool) *document.Element {
		t.Helper()
		for el, r := range dui.nestedRows {
			if r.path == path && r.header == header {
				return el
			}
			if r.schema.Hidden {
				t.Fatal("hidden field exposed")
			}
		}
		t.Fatalf("missing row %q, %d rows", path, len(dui.nestedRows))
		return nil
	}
	click := func(path, op string) {
		t.Helper()
		for _, b := range row(path, true).Children[10].Children {
			if b.Attribute("data-op") == op && b.UI.IsActive() {
				funcs["nestedAction"](b)
				return
			}
		}
		t.Fatalf("missing %s on %s", op, path)
	}
	change := func(path, text string) {
		t.Helper()
		input := row(path, false).Children[1].Children[0]
		input.UI.ToInput().SetTextWithoutEvent(text)
		funcs["changeData"](input)
	}
	click("Skills", "add")
	click("Skills[1].Effects", "add")
	const amount = "Skills[1].Effects[1].amount"
	read := func() int { return entry.BoundData.(*inspectorBook).Skills[0].Effects[0].Amount }
	if read() != 5 {
		t.Fatal("default", read())
	}
	change(amount, "99")
	if read() != 5 {
		t.Fatal("invalid input mutated list")
	}
	change(amount, "12")
	if read() != 12 {
		t.Fatal(read())
	}
	ed.History().Undo()
	if read() != 5 {
		t.Fatal("undo", read())
	}
	ed.History().Redo()
	if read() != 12 {
		t.Fatal("redo", read())
	}
	click("Skills[1]", "duplicate")
	change(amount, "8")
	click("Skills[1]", "down")
	if read() != 12 {
		t.Fatal("duplicate aliased original", read())
	}
	click("Skills[2]", "remove")
	ed.History().Undo()
	if len(entry.BoundData.(*inspectorBook).Skills) != 2 {
		t.Fatal("undo remove")
	}
	ed.History().Redo()
	if len(entry.BoundData.(*inspectorBook).Skills) != 1 {
		t.Fatal("redo remove")
	}
	click("Skills", "toggle")
	if len(dui.nestedRows) != 1 {
		t.Fatal("collapse")
	}
	click("Skills", "toggle")
	change("Skills[1].Slots[1]", "6")
	click("Skills[1].Slots[1]", "down")
	if entry.BoundData.(*inspectorBook).Skills[0].Slots != [2]int{0, 6} {
		t.Fatal("array reorder")
	}
	vector := row("Skills[1].Effects[1].Offset", false).Children[4].Children[1]
	vector.UI.ToInput().SetTextWithoutEvent("2.5")
	funcs["changeData"](vector)
	target := row("Skills[1].Effects[1].Target", false).Children[9].Children[0]
	dui.setEntityIdInputValue(target, engine.EntityId(entity.StageData.Description.Id))
	funcs["changeData"](target)
	effect := entry.BoundData.(*inspectorBook).Skills[0].Effects[0]
	if effect.Offset[1] != 2.5 || effect.Target == "" || effect.Tint != matrix.ColorRed() {
		t.Fatal(effect)
	}
	if row("Skills[1].Slots", true).Children[10].Children[1].UI.IsActive() {
		t.Fatal("fixed array grew")
	}
	file := filepath.Join(t.TempDir(), "book.stage")
	for _, want := range []int{12, 5} {
		if want == 5 {
			change(amount, "5")
		}
		stage := stages.Stage{Entities: []stages.EntityDescription{{DataBinding: []stages.EntityDataBinding{{RegistraionKey: key, Fields: entry.SavedFields()}}}}}
		raw, err := json.Marshal(stage.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
		raw, err = os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := stages.Deserialize(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err = entry.LoadSaved(g, 0, saved.Entities[0].DataBinding[0].Fields, false); err != nil {
			t.Fatal(err)
		}
		dui.reload()
		if read() != want {
			t.Fatal("reopen", read())
		}
		result := saved.Load(engine.NewHost("nested play", nil, nil))
		if x := result.Entities[0].Transform.Position()[0]; x != matrix.Float(want) {
			t.Fatalf("Play position %v, want %v", x, want)
		}
	}
}
