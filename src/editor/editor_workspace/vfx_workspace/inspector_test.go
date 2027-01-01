package vfx_workspace

import (
	"os"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

type inspectorEditor struct {
	editor_workspace.WorkspaceEditorInterface
	host    *engine.Host
	events  editor_events.EditorEvents
	blurred bool
}

func (ed *inspectorEditor) Host() *engine.Host                  { return ed.host }
func (ed *inspectorEditor) Events() *editor_events.EditorEvents { return &ed.events }
func (ed *inspectorEditor) BlurInterface()                      { ed.blurred = true }
func (ed *inspectorEditor) FocusInterface()                     { ed.blurred = false }

// Drive the production template and native event handlers without Vulkan.
func headlessWorkspace(t *testing.T) *Workspace {
	t.Helper()
	return headlessWorkspaceWithMessages(t, nil)
}

func headlessWorkspaceWithMessages(t *testing.T, messages *localization.Messages) *Workspace {
	t.Helper()
	const path = "editor/ui/workspace/effect_preview.go.html"
	html, err := os.ReadFile("../../editor_embedded_content/editor_content/" + path)
	if err != nil {
		t.Fatal(err)
	}
	const base = "editor/ui/base.css"
	css, err := os.ReadFile("../../editor_embedded_content/editor_content/" + base)
	if err != nil {
		t.Fatal(err)
	}
	host := engine.NewHost("VFX inspector", nil, assets.NewMockDB(map[string][]byte{path: html, base: css}))
	host.Messages = messages
	*host.TextureCache() = rendering.NewTextureCache(nil, host.AssetDatabase())
	if _, err := host.TextureCache().InsertRawTexture("editor/ui/workspace/square.png", []byte{255, 255, 255, 255}, 1, 1, textures.TextureFilterLinear); err != nil {
		t.Fatal(err)
	}
	host.Window = windowing.NewHeadless(1280, 720)
	w := &Workspace{}
	if err := w.Initialize(&inspectorEditor{host: host}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Shutdown)
	w.CommonOpen()
	w.model, err = vfxdoc.New(vfx.CampfireSource())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestLibraryProtectsUnsavedChanges(t *testing.T) {
	w := headlessWorkspace(t)
	// Stop at the discard prompt. The mock host has no renderer for a
	// replacement source, so no drawing should be requested yet.
	w.Host.AssetDatabase().(*assets.MockDatabase).AddFile("editor/ui/overlay/confirm_prompt.go.html",
		[]byte(`<html><body><button onclick="cancel">Cancel</button></body></html>`))
	w.edit(func(f *vfx.Effect) { f.Name = "My edit" })
	picker := w.element("vfxPreset").UI.ToSelect()
	picker.PickOptionByLabel("violet-ascension")
	if !w.ed.(*inspectorEditor).blurred || !w.model.Dirty() || w.model.Effect().Name != "My edit" || picker.Value() != "" {
		t.Fatal("choosing a preset must ask before replacing unsaved work and reset the menu")
	}
}

func TestLocalizedInspectorPreservesAuthoredValues(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("de-DE"); err != nil {
		t.Fatal(err)
	}
	w := headlessWorkspaceWithMessages(t, messages)
	w.refreshInspector()
	if got := w.element("saveEffect").InnerLabel().Text(); got != "Speichern" {
		t.Fatalf("unexpected localized toolbar label %q", got)
	}
	picker := w.fx("QualityPriority").UI.ToSelect()
	picker.PickOptionByLabel("Kritisch")
	w.refreshInspector()
	if picker.Name() != "Kritisch" || picker.Value() != "critical" || w.inspectedLayer().QualityPriority != "critical" {
		t.Fatalf("priority label %q, value %q, authored %q", picker.Name(), picker.Value(), w.inspectedLayer().QualityPriority)
	}
	w.Undo()
	w.refreshInspector()
	if picker.Value() != "normal" || w.model.Recipe(0) != "builtin/smoke" {
		t.Fatal("undo failed to restore the original priority or recipe")
	}
	bindPreview(t, &w.player, *w.model.Effect(), true)
	w.refreshPlayback()
	stats := w.element("vfxStats").InnerLabel().Text()
	if !strings.Contains(stats, "aktiv") || !strings.Contains(stats, "verworfen") {
		t.Fatalf("unexpected localized playback statistics %q", stats)
	}
}

func TestLocalizedVFXMetadataAndDiagnostics(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.SetLocale("de"); err != nil {
		t.Fatal(err)
	}
	w := headlessWorkspaceWithMessages(t, messages)
	for _, preset := range vfx.Library() {
		got := w.displayPreset(preset)
		if got.ID != preset.ID || got.Description == preset.Description || got.Category == preset.Category {
			t.Fatalf("preset metadata for %q lost its identity or translation: %+v", preset.ID, got)
		}
	}
	picker := w.element("vfxPreset").UI.ToSelect()
	picker.PickOptionByLabelWithoutEvent("Lagerfeuer im Wind")
	if picker.Value() != "campfire" {
		t.Fatalf("localized name resolved to %q", picker.Value())
	}
	layer := vfx.Smoke("100% {name}")
	layer.Lifetime = matrix.Vec2{2, 1}
	_, err = vfx.Compile(vfx.NewEffect("Validation", layer))
	if err == nil || !strings.Contains(err.Error(), "lifetime must be") {
		t.Fatalf("unexpected source error: %v", err)
	}
	got := w.diagnostic(err)
	if !strings.Contains(got, "Lebensdauer") || !strings.Contains(got, layer.Name) || !strings.Contains(got, "Ebene 0") {
		t.Fatalf("localized validation failed to preserve context: %q", got)
	}
}

func TestInspectorQualityPriority(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	picker := w.fx("QualityPriority").UI.ToSelect()
	if picker.Value() != "normal" || w.model.Dirty() {
		t.Fatal("omitted priority must display normal without editing")
	}
	for _, value := range []string{"high", "background", "critical", "normal"} {
		picker.PickOptionByLabel(value)
		w.refreshInspector()
		if w.inspectedLayer().QualityPriority != value || w.model.Plan().LayerQualityPriority(0) != value || w.model.Recipe(0) != "builtin/smoke" {
			t.Fatalf("lost priority or recipe after picking %q", value)
		}
	}
	w.Undo()
	w.refreshInspector()
	if picker.Value() != "critical" {
		t.Fatal("undo did not restore critical priority")
	}
}

func TestBuiltinTexturePicker(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	picker := w.fx("Texture").UI.ToSelect()
	w.fx("Shape").UI.ToSelect().PickOptionByLabel("sprite")
	w.refreshInspector()
	if picker.Value() != "builtin/vfx/soft_glow" || w.inspectedLayer().Appearance.Shape != "sprite" {
		t.Fatal("sprite should work with no project textures")
	}
	for _, tex := range vfx.BuiltinTextures() {
		picker.PickOptionByLabel(tex.ID)
		w.refreshInspector()
		a := w.inspectedLayer().Appearance
		if a.Texture != tex.ID || a.Flipbook != tex.Flipbook || picker.Name() != tex.Name {
			t.Fatalf("texture picker failed to apply %q", tex.ID)
		}
	}
	picker.PickOptionByLabel("builtin/vfx/flame_turbulent")
	w.refreshInspector()
	if !w.fx("Columns").UI.IsDisabled() || w.fx("Rows").UI.ToInput().Text() != "4" {
		t.Fatal("expected a fixed 4-row sheet")
	}
	w.editLayer(func(l *vfx.Layer) { setTexture(l, "project") })
	w.refreshInspector()
	if picker.Caption().Text() != "project" || w.fx("Columns").UI.IsDisabled() || w.inspectedLayer().Appearance.Flipbook != (vfx.Flipbook{}) {
		t.Fatal("project asset retained the built-in layer's sheet")
	}
	w.Undo()
	w.refreshInspector()
	if picker.Value() != "builtin/vfx/flame_turbulent" || w.inspectedLayer().Appearance.Flipbook.Columns != 4 {
		t.Fatal("undo did not restore both texture and sheet layout")
	}
	picker.PickOptionByLabel("")
	w.refreshInspector()
	if a := w.inspectedLayer().Appearance; a.Shape != "glow" || a.Texture != "" || a.Flipbook != (vfx.Flipbook{}) {
		t.Fatal("clearing the sprite texture should restore the procedural glow")
	}
}

func TestInspectorEdits(t *testing.T) {
	w := headlessWorkspace(t)
	for i := range w.model.Effect().Layers {
		w.selected = i
		w.refreshInspector()
		if w.fx("Name").UI.ToInput().Text() != w.inspectedLayer().Name {
			t.Fatalf("did not select layer %d", i)
		}
	}
	if w.model.Dirty() {
		t.Fatal("opening the inspector changed the effect")
	}
	if got := len(w.fx("Graph").Children); got < 2 {
		t.Fatal("missing graph samples")
	}
	graph := w.fx("Graph")
	first, _ := graph.Children[0].UIPanel.PaintTransform()
	last, _ := graph.Children[len(graph.Children)-1].UIPanel.PaintTransform()
	if first.Y() <= last.Y() {
		t.Fatal("size graph should show sparks shrinking")
	}
	submit := func(id, value string) {
		t.Helper()
		field := w.fx(id).UI
		field.ToInput().SetTextWithoutEvent(value)
		field.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	submit("VelocityY", "4.25")
	submit("BurstSize", "18")
	if l := w.inspectedLayer(); l.Velocity.Y() != 4.25 || l.Emission.Bursts[0].Count != 18 || w.model.Recipe(w.selected) != "builtin/sparks" {
		t.Fatalf("incorrect recipe overrides: %+v", l)
	}
	submit("VelocityY", "Inf")
	submit("Min", "-1")
	if w.fx("VelocityY").UI.ToInput().Text() != "4.25" || w.inspectedLayer().Lifetime[0] <= 0 {
		t.Fatal("invalid submissions replaced valid layer data")
	}
	w.fx("Type").UI.ToSelect().PickOptionByLabel("vortex")
	w.refreshInspector()
	submit("AxisX", "2")
	if m := w.inspectedLayer().Motion[0]; m.Type != "vortex" || m.Axis != (matrix.Vec3{2, 1, 0}) || m.Frequency != 0 {
		t.Fatalf("switching motion left incompatible parameters: %+v", m)
	}
	w.fx("Channel").UI.ToSelect().PickOptionByLabel("color")
	keys := w.fx("KeyCount").Parent.Value()
	keys.Children[3].UI.ExecuteEvent(ui.EventTypeClick)
	w.refreshInspector()
	submit("Value", "#55aaff")
	if a := w.inspectedLayer().Appearance; len(a.Color) != 4 || a.Color[1] != "#55aaff" {
		t.Fatalf("edited gradient = %v", a.Color)
	}
	w.Undo()
	w.Undo()
	w.refreshInspector()
	if !slices.Equal(w.inspectedLayer().Appearance.Color, vfx.Sparks("").Appearance.Color) {
		t.Fatal("undo failed to restore the gradient")
	}
}

func TestInspectorPathSpawn(t *testing.T) {
	w := headlessWorkspace(t)
	w.refreshInspector()
	pick := func(shape string) {
		w.fx("Spawn").UI.ToSelect().PickOptionByLabel(shape)
		w.refreshInspector()
	}
	buttons := w.fx("PointCount").Parent.Value().Children
	click := func(i int) {
		buttons[i].UI.ExecuteEvent(ui.EventTypeClick)
		w.refreshInspector()
	}
	submit := func(axis, value string) {
		u := w.fx("Point" + axis).UI
		u.ToInput().SetTextWithoutEvent(value)
		u.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	points := func() []matrix.Vec3 { return w.inspectedLayer().Emission.Path }
	pick("path")
	if !w.fx("Path").UI.IsActive() || w.fx("RadiusRow").UI.IsActive() || !buttons[4].UI.IsDisabled() ||
		!slices.Equal(points(), []matrix.Vec3{{-.5, 0, 0}, {.5, 0, 0}}) {
		t.Fatalf("incorrect initial path %v", points())
	}
	submit("X", ".5")
	if points()[0][0] != -.5 || w.fx("PointX").UI.ToInput().Text() != "-0.5" {
		t.Fatal("a zero-length segment replaced a valid path")
	}
	click(3) // Split the current segment.
	if len(points()) != 3 || w.inspector.point != 1 || points()[1] != (matrix.Vec3{}) {
		t.Fatal(points())
	}
	submit("Y", "1.25")
	submit("Z", "-.25")
	click(2)
	click(3) // Extend the last segment.
	if !slices.Equal(points(), []matrix.Vec3{{-.5, 0, 0}, {0, 1.25, -.25}, {.5, 0, 0}, {1, -1.25, .25}}) {
		t.Fatalf("incorrect path extension %v", points())
	}
	click(0)
	click(4)
	want := []matrix.Vec3{{-.5, 0, 0}, {0, 1.25, -.25}, {1, -1.25, .25}}
	if !slices.Equal(points(), want) {
		t.Fatal(points())
	}
	pick("ring")
	if len(points()) != 0 || w.fx("Path").UI.IsActive() || !w.fx("RadiusRow").UI.IsActive() {
		t.Fatal("switching spawn did not clear path data and controls")
	}
	w.Undo()
	w.refreshInspector()
	if !slices.Equal(points(), want) || w.fx("Spawn").UI.ToSelect().Value() != "path" {
		t.Fatal("undo failed to restore the edited path")
	}
	w.editLayer(func(l *vfx.Layer) {
		l.Emission.Path = make([]matrix.Vec3, vfx.MaxPathPoints)
		for i := range l.Emission.Path {
			l.Emission.Path[i][0] = matrix.Float(i)
		}
	})
	w.refreshInspector()
	if !buttons[3].UI.IsDisabled() || buttons[4].UI.IsDisabled() {
		t.Fatal("incorrect point controls at maximum path length")
	}
}

func TestInspectorLargePopulation(t *testing.T) {
	w := headlessWorkspace(t)
	w.selected = len(w.model.Effect().Layers) - 1
	w.refreshInspector()
	for _, edit := range [][2]string{{"Capacity", "4000000"}, {"Rate", "3999999.5"}, {"BurstSize", "4194304"}} {
		field := w.fx(edit[0]).UI
		field.ToInput().SetTextWithoutEvent(edit[1])
		field.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
		if got := field.ToInput().Text(); got != edit[1] {
			t.Errorf("%s showed %q instead of %q", edit[0], got, edit[1])
		}
	}
	if l := w.inspectedLayer(); l.Capacity != 4_000_000 || l.Rate != 3_999_999.5 || l.Emission.Bursts[0].Count != 4_194_304 {
		t.Fatal("multi-million edits changed during compilation")
	}
}

func TestAdvancedInspector(t *testing.T) {
	w := headlessWorkspace(t)
	w.selected = 0
	w.refreshInspector()
	selectShape := func(value string) {
		t.Helper()
		w.fx("Shape").UI.ToSelect().PickOptionByLabel(value)
		w.refreshInspector()
		if w.inspectedLayer().Appearance.Shape != value {
			t.Fatalf("could not switch to %q", value)
		}
	}
	selectShape("beam")
	for _, input := range [][2]string{{"TargetY", "3"}, {"Coil", "0.25"}, {"Turns", "-2"}, {"Segments", "36"}} {
		field := w.fx(input[0]).UI
		field.ToInput().SetTextWithoutEvent(input[1])
		field.ExecuteEvent(ui.EventTypeSubmit)
		w.refreshInspector()
	}
	if a := w.inspectedLayer().Appearance; a.Target[1] != 3 || a.Coil != .25 || a.Turns != -2 || a.Segments != 36 {
		t.Fatal(a)
	}
	selectShape("ribbon")
	selectShape("mesh")
	w.editLayer(func(l *vfx.Layer) { l.Appearance.Mesh = "sphere" })
	w.refreshInspector()
	if w.fx("Mesh").InnerLabel().Text() != "sphere" {
		t.Fatal("mesh field missing")
	}
	selectShape("decal")
	selectShape("distortion")
	selectShape("light")
	if l := w.inspectedLayer(); l.Capacity != 1 || l.Appearance.Mesh != "" || l.Appearance.SoftDistance != 0 {
		t.Fatal(l)
	}
}

func TestInspectorCurveKeys(t *testing.T) {
	l := vfx.Shockwave("Pulse")
	l.Appearance.Opacity = nil
	l.Appearance.Size = []matrix.Float{0, 2}
	s := inspectorState{channel: "opacity"}
	if s.keyCount(&l) != 1 || s.values(&l)[0] != 1 || l.Appearance.Opacity != nil {
		t.Fatal("implicit opacity should stay implicit")
	}
	s.resizeCurve(&l, true)
	s.setScalar(&l, .5)
	if !slices.Equal(l.Appearance.Opacity, []matrix.Float{1, .5}) {
		t.Fatal(l.Appearance.Opacity)
	}
	s.channel, s.key = "size", 0
	s.resizeCurve(&l, true)
	if !slices.Equal(l.Appearance.Size, []matrix.Float{0, 1, 2}) || s.key != 1 {
		t.Fatal("new key should split the selected interval")
	}
	s.resizeCurve(&l, false)
	s.resizeCurve(&l, false)
	s.resizeCurve(&l, false)
	if s.key != 0 || len(l.Appearance.Size) != 1 || s.curveMax(&l) == 0 {
		t.Fatal("single zero-valued key must stay editable")
	}
	for _, text := range []string{"1,25", "1.25"} {
		if n, err := inspectorNumber(text); err != nil || n != 1.25 {
			t.Fatalf("decimal %q parsed as %v, %v", text, n, err)
		}
	}
	for _, text := range []string{"NaN", "-Inf", "1.5.1", "1,5.1", "1,5,1", "", "1e70"} {
		if _, err := inspectorNumber(text); err == nil {
			t.Fatalf("accepted %q", text)
		}
	}
}
