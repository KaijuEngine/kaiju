package material_workspace

import (
	"image"
	"runtime"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func canvasFixture(t testing.TB) *graphView {
	t.Helper()
	w := new(Workspace)
	d := m.New("Canvas", m.DomainUnlit)
	d.Nodes = []m.Node{
		m.Constant("red", m.Color, 1, 0, 0),
		m.Constant("blue", m.Color, 0, 0, 1),
		m.Constant("weight", m.Float, .5),
		m.Apply("blend", "mix", "red", "blue", "weight"),
	}
	d.Outputs["color"] = "blend"
	ms.Arrange(&d)
	w.state.Doc = d
	v := &w.graph
	v.Bind(w)
	v.size = matrix.Vec2{1024, 550}
	v.fitAll()
	t.Cleanup(v.Close)
	return v
}

func TestCameraEffectGraphWiring(t *testing.T) {
	s, err := ms.FromPreset("camera-effect")
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{state: s, baseline: s}
	v := &w.graph
	v.Bind(w)
	t.Cleanup(v.Close)
	v.size = matrix.Vec2{1024, 550}
	v.fitAll()
	v.Select("current")
	v.Add(m.Node{Op: "one_minus"})
	invert := w.selected
	if invert == "" || v.model.Nodes[invert].Args[0] != "current" {
		t.Fatal("did not connect previous pass to inversion")
	}
	v.Arrange()
	v.fitAll()
	mouse := hid.NewMouse()
	var keys hid.Keyboard
	mouse.SetDown(hid.MouseButtonLeft)
	v.pointer(v.screen(v.point(graphHit{invert, -1})), &mouse, &keys)
	mouse.EndUpdate()
	mouse.SetUp(hid.MouseButtonLeft)
	v.pointer(v.screen(v.point(graphHit{outputID, 0})), &mouse, &keys)
	if w.state.Doc.Outputs["color"] != invert {
		t.Fatal("could not wire display output", w.message)
	}
	program, err := m.Compile(w.state.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := program.Emit(m.CameraGLSL{}); err != nil {
		t.Fatal(err)
	}
	w.Undo()
	if w.state.Doc.Outputs["color"] != "current" {
		t.Fatal("undo lost original pass-through")
	}
	w.Redo()
	if w.state.Doc.Outputs["color"] != invert {
		t.Fatal("redo lost graph connection")
	}
}

func TestGraphDrawAndNavigation(t *testing.T) {
	v := canvasFixture(t)
	v.draw()
	if v.img.Rect != image.Rect(0, 0, 1024, 550) {
		t.Fatal(v.img.Rect)
	}
	swatch := v.screen(v.position("red").Add(matrix.Vec2{25, 40}))
	if c := v.img.RGBAAt(int(swatch[0]), int(swatch[1])); c.R < 250 || c.G+c.B != 0 {
		t.Fatalf("red node has unexpected color %v", c)
	}
	for _, h := range []graphHit{{"blend", 2}, {"red", -1}, {outputID, 0}} {
		p := v.screen(v.point(h))
		if got := v.hit(p); got != h {
			t.Errorf("hit test for %v returned %v", h, got)
		}
		v.zoomAt(p, 1.15)
		if d := v.screen(v.point(h)).Distance(p); d > .001 {
			t.Errorf("anchor shifted %f", d)
		}
	}
	v.recenter(v.mapOrigin().Add(matrix.Vec2{63, 37}))
	lo, hi := v.bounds(v.model.Order)
	if pos := v.screen(lo.Add(hi).Scale(.5)); pos.Distance(v.size.Scale(.5)) > .01 {
		t.Fatal("minimap centering", pos)
	}
}

func TestGraphGestureHistory(t *testing.T) {
	v := canvasFixture(t)
	mouse := hid.NewMouse()
	var keys hid.Keyboard
	press := func(pt matrix.Vec2) {
		mouse.SetDown(hid.MouseButtonLeft)
		v.pointer(pt, &mouse, &keys)
		mouse.EndUpdate()
	}
	release := func(pt matrix.Vec2) {
		mouse.SetUp(hid.MouseButtonLeft)
		v.pointer(pt, &mouse, &keys)
		mouse.EndUpdate()
	}
	p := v.screen(v.position("red").Add(matrix.Vec2{24, 10}))
	press(p)
	delta := matrix.Vec2{6, 13}
	v.pointer(p.Add(delta), &mouse, &keys)
	if v.w.history.CanUndo() {
		t.Fatal("move recorded before mouse up")
	}
	release(p.Add(delta))
	if !v.w.history.CanUndo() || v.w.selected != "red" {
		t.Fatal("no recorded movement")
	}
	v.w.Undo()
	if v.w.history.CanUndo() {
		t.Fatal("drag recorded twice")
	}
	a, b := graphHit{"red", -1}, graphHit{"blend", 1}
	press(v.screen(v.point(a)))
	release(v.screen(v.point(b)))
	if v.model.Nodes["blend"].Args[1] != "red" {
		t.Fatal("wire did not connect")
	}
	v.w.Undo()
	if v.model.Nodes["blend"].Args[1] != "blue" {
		t.Fatal("undo did not restore edge")
	}
	p = v.screen(v.position("weight").Add(matrix.Vec2{22, 40}))
	press(p)
	release(p.Add(matrix.Vec2{25, 0}))
	if v.model.Nodes["weight"].Value[0] != .75 {
		t.Fatal("inline scalar scrub failed")
	}
}

func TestGraphGroupRerouteAndFunction(t *testing.T) {
	v := canvasFixture(t)
	v.selectIDs([]string{"blue", "red"})
	v.Group("Color pair")
	if len(v.w.state.Frames) != 1 {
		t.Fatal("missing frame")
	}
	h := graphHit{"blend", 1}
	mid := v.screen(v.point(h).Add(v.point(graphHit{"blue", -1})).Scale(.5))
	if got := v.hitWire(mid); got != h {
		t.Fatalf("wire hit returned %v", got)
	}
	v.setRoute(h, mid, false)
	v.draw()
	if len(v.routes) != 1 {
		t.Fatal("wire route missing")
	}
	v.Ungroup()
	v.selectIDs([]string{"blue", "blend"})
	v.Collapse()
	if v.model.Nodes["blend"].Op != "call" || len(v.routes) != 0 {
		t.Fatal("failed to collapse")
	}
	v.Enter(v.model.Nodes["blend"].Ref)
	if v.Scope() == "" || v.model.Nodes["red"] != nil || v.model.Nodes["blue"] == nil {
		t.Fatal("failed to enter nested scope")
	}
	v.Up()
	if v.Scope() != "" || v.model.Nodes["red"] == nil {
		t.Fatal("failed to navigate back")
	}
	if _, err := m.Compile(v.w.state.Doc); err != nil {
		t.Fatal(err)
	}
}

func TestGraphNestedFunctionOutputRecovery(t *testing.T) {
	v := canvasFixture(t)
	v.w.tab = "graph"
	v.selectIDs([]string{"blend"})
	v.Collapse()
	parent := v.model.Nodes["blend"].Ref
	v.Enter(parent)
	v.selectIDs([]string{"blend"})
	v.Collapse()
	child := v.model.Nodes["blend"].Ref
	v.Enter(child)
	if v.Scope() != child || parent == child {
		t.Fatal("failed to navigate two levels")
	}
	result := graphHit{outputID, 0}
	v.connect("", result)
	if v.issue != outputID || v.model.Nodes[outputID].Args[0] != "" {
		t.Fatal("missing result not shown on output card")
	}
	keys := hid.NewKeyboard()
	keys.SetKeyDown(hid.KeyboardKeyHome)
	v.keys(&keys)
	if h := v.hit(v.size.Scale(.5)); h.id != outputID {
		t.Fatal("Home did not reveal result", h)
	}
	v.Up()
	if v.Scope() != parent || v.issue != "blend" {
		t.Fatal("missing result not shown on caller", v.Scope(), v.issue)
	}
	v.Enter(child)
	v.connect("blend", result)
	v.Up()
	v.Up()
	if _, err := m.Compile(v.w.state.Doc); err != nil {
		t.Fatal(err)
	}
}

func TestGraphClipboardAndAlignment(t *testing.T) {
	v := canvasFixture(t)
	v.selectIDs([]string{"weight", "blend"})
	v.Copy()
	v.Paste()
	if len(v.selected) != 2 || v.model.Nodes["blend2"].Args[2] != "weight2" {
		t.Fatal("invalid paste")
	}
	v.Align()
	if v.model.Nodes["blend2"].Position[0] != v.model.Nodes["weight2"].Position[0] {
		t.Fatal("alignment")
	}
	v.Duplicate()
	if len(v.w.state.Doc.Nodes) != 8 {
		t.Fatal("duplicate")
	}
	v.Delete()
	if len(v.w.state.Doc.Nodes) != 6 {
		t.Fatal("delete")
	}
	v.w.Undo()
	if len(v.w.state.Doc.Nodes) != 8 {
		t.Fatal("undo")
	}
}

func TestGraphInlineThumbnails(t *testing.T) {
	v := canvasFixture(t)
	if got := v.thumbnail("blend"); got == nil || got[0] != (matrix.Vec3{.5, 0, .5}) {
		t.Fatal("missing mixed color")
	}
	v.w.state.Doc.Nodes = append(v.w.state.Doc.Nodes,
		m.Apply("uv", "uv"), m.Apply("ramp", "gradient", "uv"),
		m.Apply("pattern", "noise", "uv"), m.Apply("view", "view"),
		m.Apply("cycle", "one_minus", "cycle"))
	v.w.state.Doc.Nodes[2].Value[0] = 1
	v.Refresh()
	if got := v.thumbnail("blend"); got == nil || got[0] != (matrix.Vec3{0, 0, 1}) {
		t.Fatal("edit did not invalidate swatch")
	}
	for _, id := range []string{"ramp", "pattern"} {
		if got := v.thumbnail(id); got == nil || got[0] == got[thumbSide-1] {
			t.Fatalf("%s preview unavailable or flat", id)
		}
	}
	if v.thumbnail("view") != nil || v.thumbnail("cycle") != nil {
		t.Fatal("unsupported or invalid branch should not be previewed")
	}
}

func BenchmarkGraphPan(b *testing.B) {
	v := canvasFixture(b)
	for i := 0; i < 8; i++ {
		v.selectIDs(v.model.Order)
		v.Duplicate()
	}
	v.Arrange()
	v.zoom = 1
	v.draw()
	b.ResetTimer()
	for b.Loop() {
		v.pan[0] = matrix.Mod(v.pan[0]+1, 500)
		v.draw()
	}
}

func TestGraphTapDoesNotDrag(t *testing.T) {
	for _, target := range []string{"move", "scrub", "wire", "pan"} {
		t.Run(target, func(t *testing.T) {
			v := canvasFixture(t)
			m, k := hid.NewMouse(), hid.NewKeyboard()
			p := v.screen(v.position("red").Add(matrix.Vec2{24, 10}))
			button := hid.MouseButtonLeft
			switch target {
			case "scrub":
				p = v.screen(v.position("weight").Add(matrix.Vec2{22, 40}))
			case "wire":
				p = v.screen(v.point(graphHit{"red", -1}))
			case "pan":
				button = hid.MouseButtonMiddle
			}
			pan := v.pan
			m.SetDown(button)
			m.SetUp(button)
			v.pointer(p, &m, &k)
			if v.drag != "" {
				t.Errorf("tap left %s drag active", v.drag)
			}
			if target == "scrub" && v.w.selected != "weight" {
				t.Error("tap failed to select node")
			}
			m.EndUpdate()
			v.pointer(p.Add(matrix.Vec2{20, 0}), &m, &k)
			if v.model.Nodes["weight"].Value[0] != .5 || v.w.history.CanUndo() || v.pan != pan {
				t.Fatal("pointer movement after release changed the graph")
			}
		})
	}
}

func TestGraphTapShortcutUsesPressModifiers(t *testing.T) {
	v := canvasFixture(t)
	k := hid.NewKeyboard()
	modifier := hid.KeyboardKeyLeftCtrl
	if runtime.GOOS == "darwin" {
		modifier = hid.KeyboardKeyLeftMeta
	}
	k.SetKeyDown(modifier)
	k.SetKeyDown(hid.KeyboardKeyA)
	k.SetKeyUp(hid.KeyboardKeyA)
	k.SetKeyUp(modifier)
	v.keys(&k)
	if !v.selected["red"] || !v.selected["blue"] {
		t.Fatal("completed Select All shortcut lost its modifier")
	}
}
