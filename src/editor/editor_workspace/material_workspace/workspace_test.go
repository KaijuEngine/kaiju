package material_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestAuthorFromPalette(t *testing.T) {
	w := &Workspace{tab: "graph"}
	w.state.Doc = m.New("Dusk Glaze", m.DomainSurface)
	w.graph.Bind(w)
	t.Cleanup(w.graph.Close)
	w.graph.size = matrix.Vec2{840, 550}
	pick := func(category, name string) {
		t.Helper()
		w.catalog = category
		for _, item := range w.items() {
			if item.name == name {
				item.pick()
				return
			}
		}
		t.Fatalf("missing %s / %s", category, name)
	}
	pick("Nodes", "uv")
	pick("Nodes", "x")
	x := w.selected
	if w.graph.model.Types[x] != m.Float {
		t.Fatal("coordinate not connected", w.message, w.state.Doc)
	}
	pick("Values", "Gradient")
	id := w.selected
	if !w.graph.edit(func(g *ms.Graph, _ *ms.State) error { return g.Connect(id, ms.GraphOutput, 0) }) {
		t.Fatal(w.message)
	}
	d := w.state.Doc
	if _, err := m.Compile(d); err != nil {
		t.Fatal(err)
	}
	if len(d.Functions) != 1 || ms.FindNode(&d, "", id).Args[0] != x {
		t.Fatal("gradient inputs lost")
	}
	w.graph.Enter(d.Functions[0].ID)
	w.graph.Up()
	if w.graph.Scope() != "" {
		t.Fatal("did not return to material")
	}
	w.Undo()
	if _, err := m.Compile(w.state.Doc); err == nil {
		t.Fatal("expected undone connection")
	}
	w.Redo()
	if _, err := m.Compile(w.state.Doc); err != nil {
		t.Fatal(err)
	}
	pick("Parameters", "+ texture2d.srgb")
	if p := ms.Parameter(&w.state.Doc, w.graph.model.Nodes[w.selected].Ref); p == nil || p.Asset == "" {
		t.Fatal("missing texture slot")
	}
}

func TestStudioNumbersAndBounds(t *testing.T) {
	for _, v := range []string{"1 2 3", "1, 2, 3", "1e0 2.0 3"} {
		if got, err := numbers(v, 3); err != nil || !slices.Equal(got, []matrix.Float{1, 2, 3}) {
			t.Fatal(v, got, err)
		}
	}
	for _, s := range []string{"", "1 2", "x", "NaN", "+Inf", "1e400"} {
		if _, err := numbers(s, 1); err == nil {
			t.Fatal("invalid scalar", s)
		}
	}
	p := paneLayout{left: 600, right: 700, split: 90}
	p.fit(1280)
	if p.width-p.left-p.right < 480 || p.split > 68 {
		t.Fatal("collapsed workspace", p)
	}
	p.fit(1024)
	if p.width-p.left-p.right < 480 || p.left < 190 || p.right < 280 {
		t.Fatal("resize lost tools", p)
	}
}
func TestControlResetAndStudioBuildOptions(t *testing.T) {
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	q := *ms.Parameter(&s.Doc, "opacity")
	q.Default = []matrix.Float{.22}
	resetParam(&q, &s.Doc)
	if q.Default[0] != .37 {
		t.Fatal("incorrect baseline")
	}
	q.Default[0] = .9
	if ms.Parameter(&s.Doc, "opacity").Default[0] != .37 {
		t.Fatal("reset aliased history")
	}
	s.PBR, s.Shadows, s.Skinned = true, true, true
	s.Blend = "masked"
	o := authoring.StudioOptions(s, "project-key")
	if o.ID != "project-key" || !o.Picking || !o.CastShadows || !o.Skinned || !o.PBR || o.Blend != "masked" || o.AlphaCutoff != s.Cutoff {
		t.Fatal(o)
	}
}
