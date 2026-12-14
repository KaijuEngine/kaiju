package vfx_workspace

import (
	"bytes"
	"errors"
	"slices"
	"strconv"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

type draftEditor struct {
	editor_workspace.WorkspaceEditorInterface
	cache *db.Cache
	fs    *pfs.FileSystem
}

func (e draftEditor) Cache() *db.Cache                   { return e.cache }
func (e draftEditor) ProjectFileSystem() *pfs.FileSystem { return e.fs }

func TestArtistSavesDraftAtRequestedPath(t *testing.T) {
	w := headlessWorkspace(t)
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	cache := db.New()
	w.ed = draftEditor{w.ed, &cache, &fs}
	const path = "Content/Spells/Twin.vfx"
	w.pendingPath = path
	if err = w.Save(false); err != nil || w.sourcePath() != path || w.assetID == "" || w.pendingPath != "" {
		t.Fatal("first save lost the intended path or ID", err)
	}
	disk, err := fs.ReadFile(path)
	if err != nil || !bytes.Equal(w.model.Data(), disk) {
		t.Fatal("saved a different draft", err)
	}
	w.assetID, w.pendingPath = "", path
	if err = w.Save(false); err == nil || w.pendingPath != path {
		t.Fatal("overwrote concurrent file")
	}
}

func TestPrivateSourceIsOneUndoStep(t *testing.T) {
	doc, err := vfxdoc.NewDraft(vfx.CampfireSource())
	if err != nil || !doc.Dirty() {
		t.Fatal("new preview should be unsaved", err)
	}
	doc.MarkSaved()
	if err := doc.AddRecipe("builtin/spiral", "Previous"); err != nil || !doc.Undo() {
		t.Fatal("failed to create redo branch", err)
	}
	before := bytes.Clone(doc.Data())
	next := []byte(`{"version":1,"name":"New","layers":[{"name":"A","recipe":"builtin/spiral"},{"name":"B","recipe":"builtin/shockwave"}]}`)
	binds := 0
	doc.SetCheck(func(*vfx.Plan) error { binds++; return nil })
	if _, err := doc.WithSource([]byte("invalid")); err == nil {
		t.Fatal("accepted invalid replacement")
	}
	draft, err := doc.WithSource(next)
	if err != nil || !draft.Dirty() || binds != 0 {
		t.Fatal("candidate bound before publication", err, binds)
	}
	clear(next)
	if !doc.Redo() || doc.Recipe(doc.Plan().Layers()-1) != "builtin/spiral" || !doc.Undo() {
		t.Fatal("preparing a private edit mutated live redo history")
	}
	if !draft.Undo() || draft.CanUndo() || !bytes.Equal(before, draft.Data()) || !draft.Redo() ||
		draft.Recipe(1) != "builtin/shockwave" || binds != 4 {
		t.Fatal("authored source, history, or binder lost")
	}
}

func TestLiveDraftSafetyAndControls(t *testing.T) {
	w := headlessWorkspace(t)
	p := bindPreview(t, &w.player, *w.model.Effect(), true)
	w.baseline = w.model.Data()
	state, err := w.AutomationState(true)
	if err != nil || state["baseline"] != nil {
		t.Fatal("unexpected disk baseline", err)
	}
	if state["execution"].(map[string]any)["Smoke"] != "cpu" {
		t.Fatal("missing execution path for live layer")
	}
	clear(state["data"].([]byte))
	if !bytes.Equal(w.model.Data(), vfx.CampfireSource()) {
		t.Fatal("snapshot borrowed live bytes")
	}
	if err := w.model.Edit(func(e *vfx.Effect) { e.Name = "Artist" }); err != nil {
		t.Fatal(err)
	}
	d := authoring.VFXDraft{Data: bytes.Clone(w.model.Data())}
	publish := func(o PreviewOptions) error { return w.Publish(&d, o, nil) }
	if publish(PreviewOptions{}) == nil || publish(PreviewOptions{Revision: state["revision"].(string)}) == nil {
		t.Fatal("overwrote unacknowledged or stale edits")
	}
	rev := w.revision()
	o := PreviewOptions{Revision: rev, Time: new(2.0), Moving: new(true), Solo: []string{"Smoke", "Sparks"}}
	w.shift = w.element("scrub")
	if publish(o) == nil {
		t.Fatal("published over an active drag")
	}
	w.shift = nil
	if err := publish(o); err != nil {
		t.Fatal(err)
	}
	settle(t, &w.player)
	if state, err := w.AutomationState(false); err != nil || state["moving"] != true {
		t.Fatal("missing moving preview state", err)
	}
	if !w.player.paused || w.player.frame != 120 {
		t.Fatal("wrong playhead")
	}
	for i, visible := range p.visible {
		if visible != slices.Contains(o.Solo, w.model.Plan().LayerName(i)) {
			t.Fatal("solo visibility not applied", i)
		}
	}
	if publish(PreviewOptions{Revision: rev, Time: new(-1.0)}) == nil ||
		publish(PreviewOptions{Revision: rev, Solo: []string{"No such layer"}}) == nil ||
		w.player.frame != 120 || !w.player.paused {
		t.Fatal("invalid playback request changed preview")
	}
	if err := w.Publish(&authoring.VFXDraft{}, PreviewOptions{Playing: new(true), Solo: []string{}}, nil); err != nil ||
		w.player.paused || !w.player.moving || slices.Contains(p.visible, false) || w.revision() != rev {
		t.Fatal("playback controls modified the document", err)
	}
	conflict := errors.New("conflict")
	if err := w.Publish(&d, o, func() error { return conflict }); !errors.Is(err, conflict) ||
		!w.model.Dirty() || w.revision() != rev || w.player.paused {
		t.Fatal("failed write was published", err)
	}
	if err := w.Publish(&d, o, func() error { d.ID = "asset"; return nil }); err != nil ||
		w.model.Dirty() || w.assetID != "asset" || !bytes.Equal(w.baseline, d.Data) {
		t.Fatal("save did not become new baseline", err)
	}
}

type litPreview struct {
	previewPlayback
	layer int
}

func (p litPreview) LayerLightingPercent(i int) int {
	if p.layer == i {
		return 50
	}
	return 0
}

func TestLivePreviewLighting(t *testing.T) {
	w := headlessWorkspace(t)
	p := bindPreview(t, &w.player, *w.model.Effect(), true)
	w.player.preview = litPreview{p, 0}
	state, err := w.AutomationState(false)
	if err != nil {
		t.Fatal(err)
	}
	tiers := state["layerLightingPercent"].(map[string]any)
	if len(tiers) != 1 || tiers[w.player.plan.LayerName(0)] != 50 {
		t.Fatalf("expected only lit layers with their actual tier, got %v", tiers)
	}
}

func TestLivePreviewRendering(t *testing.T) {
	w := headlessWorkspace(t)
	rev := w.revision()
	for i, name := range []string{"full", "half", "quarter", "adaptive"} {
		percent := (i + 1) * 25
		opts := PreviewOptions{Resolution: &name, Overdraw: new(true), QualityPercent: &percent}
		budget, err := opts.renderBudget(effects.Budget{})
		if err != nil {
			t.Fatal(err)
		}
		w.player.budget = budget
		bindPreview(t, &w.player, *w.model.Effect(), true)
		w.syncRenderSettings()
		if err := w.Publish(&authoring.VFXDraft{}, opts, nil); err != nil {
			t.Fatal(err)
		}
		state, err := w.AutomationState(false)
		if err != nil || state["resolution"] != name || state["overdraw"] != true ||
			state["qualityPercent"] != percent || state["layerQualityPercent"].(map[string]any)["Smoke"] != 100 ||
			len(state["layerLightingPercent"].(map[string]any)) != 0 ||
			w.element("previewQuality").UI.ToSelect().Value() != strconv.Itoa(percent) ||
			w.element("previewResolution").UI.ToSelect().Value() != name ||
			!w.element("previewOverdraw").UI.ToCheckbox().IsChecked() || w.revision() != rev {
			t.Fatalf("settings lost after resetting preview: %+v %v", state, err)
		}
	}
	if err := w.Publish(&authoring.VFXDraft{}, PreviewOptions{Resolution: new("invalid")}, nil); err == nil {
		t.Fatal("accepted invalid resolution")
	}
	if err := w.Publish(&authoring.VFXDraft{}, PreviewOptions{QualityPercent: new(52)}, nil); err == nil {
		t.Fatal("accepted invalid quality")
	}
	b, err := (PreviewOptions{Overdraw: new(false)}).renderBudget(w.player.budget)
	if err != nil || b.Overdraw || b.Resolution != effects.VFXAdaptive {
		t.Fatal("turning off overdraw reset the requested resolution")
	}
}

func TestCapturePreservesLivePreview(t *testing.T) {
	w := headlessWorkspace(t)
	budget := effects.Budget{Resolution: effects.VFXHalf, Overdraw: true, FixedPercent: 50}
	w.player.budget = budget
	p := bindPreview(t, &w.player, *w.model.Effect(), true)
	w.player.seek(2.2)
	w.player.setMoving(true)
	w.player.reverseWind()
	w.player.toggleMute(1)
	settle(t, &w.player)
	w.player.fraction = .58
	live := slices.Clone(p.Sprites(0))
	visible := slices.Clone(p.visible)
	plan, err := vfx.Compile(vfx.NewEffect("Private", vfx.Shockwave("A"), vfx.Spiral("B")))
	if err != nil {
		t.Fatal(err)
	}
	pool := plan.NewPool(1)
	player, _ := pool.Acquire()
	copy := &testPreview{player, make([]bool, plan.Layers())}
	c := w.beginCapture(copy, plan, 3, []string{"A"})
	w.element("previewResolution").UI.ToSelect().PickOptionByLabel("quarter")
	if c.player.budget != budget || w.player.budget != budget ||
		w.element("previewResolution").UI.ToSelect().Value() != "half" {
		t.Fatal("capture must preserve and lock preview render settings")
	}
	if slices.Contains(p.visible, true) || !slices.Equal(copy.visible, []bool{true, false}) {
		t.Fatal("mixed artist and temporary drawings")
	}
	if sample, err := c.Sample(new(1.0)); sample != nil || err != nil {
		t.Fatal("captured before seek settled", err)
	}
	settle(t, &c.player)
	if sample, err := c.Sample(nil); err != nil || sample["tick"] != 60 || sample["name"] != "Private" || sample["moving"] != true ||
		sample["resolution"] != "half" || sample["overdraw"] != true || sample["qualityPercent"] != 50 {
		t.Fatal(sample, err)
	}
	c.SetMoving(false)
	if _, err := c.Sample(new(0.0)); err != nil {
		t.Fatal(err)
	}
	c.player.update(0, matrix.Vec3{})
	if sample, err := c.Sample(nil); err != nil || sample["tick"] != 0 || sample["visible"] != 1 || sample["moving"] != false {
		t.Fatal(sample, err)
	}
	c.Close()
	c.Close()
	if _, err := c.Sample(nil); err == nil || copy.Valid() || !p.Valid() ||
		w.player.fraction != .58 || w.player.target != 132 || !w.player.paused || !w.player.moving ||
		!slices.Equal(live, p.Sprites(0)) || !slices.Equal(visible, p.visible) {
		t.Fatal("capture leaked or changed the artist's transport")
	}
}

func TestLiveParameterSnapshot(t *testing.T) {
	w := headlessWorkspace(t)
	if err := w.model.Edit(func(e *vfx.Effect) {
		e.Parameters = []vfx.Parameter{{Name: "tint", Type: "color", Color: matrix.ColorWhite()}}
		l := vfx.Shockwave("Ring")
		l.Bindings = []vfx.Binding{{Parameter: "tint", Target: "color"}}
		e.Layers = []vfx.Layer{l}
	}); err != nil {
		t.Fatal(err)
	}
	active := bindPreview(t, &w.player, *w.model.Effect(), true)
	rev := w.revision()
	publish := func(values vfx.ParameterValues) error {
		return w.Publish(&authoring.VFXDraft{}, PreviewOptions{Time: new(.25), Parameters: values}, nil)
	}
	values := vfx.ParameterValues{"tint": []any{1, 0, 0, 1}}
	if err := publish(values); err != nil {
		t.Fatal(err)
	}
	settle(t, &w.player)
	red := active.Sprites(0)[0]
	if red.Color[0] <= 0 || red.Color[1] != 0 || red.Color[2] != 0 {
		t.Fatal("override missing", red)
	}
	state, err := w.AutomationState(false)
	if err != nil {
		t.Fatal(err)
	}
	values["tint"].([]any)[0] = 0
	state["overrides"].(vfx.ParameterValues)["tint"].([]any)[1] = 1
	if publish(vfx.ParameterValues{"missing": 2}) == nil || w.player.seeking() ||
		!slices.Equal(w.player.parameters["tint"].([]any), []any{1, 0, 0, 1}) {
		t.Fatal("rejected input or a borrowed array changed the preview")
	}
	plan := w.model.Plan()
	player, _ := plan.NewPool(1).Acquire()
	c := w.beginCapture(&testPreview{player, make([]bool, 1)}, plan, w.player.duration, nil)
	if err := c.SetParameters(vfx.ParameterValues{"tint": matrix.ColorBlue()}); err != nil {
		t.Fatal(err)
	}
	settle(t, &c.player)
	if player.Sprites(0)[0].Color[2] <= 0 || player.Sprites(0)[0].Color[0] != 0 {
		t.Fatal("capture did not isolate the new tint")
	}
	c.Close()
	if c.SetParameters(nil) == nil || active.Sprites(0)[0] != red || w.revision() != rev {
		t.Fatal("capture changed the artist's revision or playback")
	}
	if err := publish(vfx.ParameterValues{}); err != nil {
		t.Fatal(err)
	}
	settle(t, &w.player)
	if active.Sprites(0)[0] == red || w.revision() != rev {
		t.Fatal("reset must restore the original appearance without editing")
	}
}
