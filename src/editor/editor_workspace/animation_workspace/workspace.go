// Package animation_workspace edits Stage-owned sequence clips. The viewport
// shares Stage's camera, but never accepts Stage placement gestures.
package animation_workspace

import (
	"cmp"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/engine/ui/markup/document"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/rendering"
)

const ID = "animation"

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	common_workspace.CommonWorkspace
	ed              editor_workspace.WorkspaceEditorInterface
	owner, raw      string
	doc             sequence.Document
	clip, track     int
	cursor, elapsed float64
	playing, open   bool
	preview         *preview
	markers         []*document.Element
	releaseCamera   func()
}

func (*Workspace) ID() string                                    { return ID }
func (*Workspace) DisplayName() string                           { return "Animation" }
func (*Workspace) IsRequired() bool                              { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey            { return nil }
func (w *Workspace) el(id string) *document.Element              { e, _ := w.Doc.GetElementById(id); return e }
func (w *Workspace) status(msg string)                           { w.el("status").InnerLabel().SetText(msg) }
func (w *Workspace) manager() *editor_stage_manager.StageManager { return w.ed.StageView().Manager() }
func (w *Workspace) input(id string) string                      { return strings.TrimSpace(w.el(id).UI.ToInput().Text()) }
func (w *Workspace) set(id, value string)                        { w.el(id).UI.ToInput().SetTextWithoutEvent(value) }
func (w *Workspace) pick(id string) string                       { return w.el(id).UI.ToSelect().Value() }
func (w *Workspace) options(id string, labels, values []string, value string) {
	s := w.el(id).UI.ToSelect()
	s.ClearOptions()
	if len(values) == 0 {
		values = labels
	}
	for i, label := range labels {
		s.AddOption(label, values[i])
	}
	if len(labels) > 0 {
		s.PickOptionWithoutEvent(max(0, slices.Index(values, value)))
	}
}
func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	callbacks := map[string]func(*document.Element){
		"owner":   func(*document.Element) { w.owner = w.pick("owner"); w.track = 0; w.Refresh() },
		"refresh": func(*document.Element) { w.Refresh() },
		"clip": func(*document.Element) {
			w.stop()
			w.clip = slices.IndexFunc(w.doc.Clips, func(c sequence.Clip) bool { return c.ID == w.pick("clip") })
			w.track = 0
			w.showClip()
		},
		"track":     func(*document.Element) { w.stop(); w.track, _ = strconv.Atoi(w.pick("track")); w.showTrack() },
		"newTrack":  func(*document.Element) { w.stop(); w.track = -1; w.showClip() },
		"child":     func(*document.Element) { w.selectChild() },
		"target":    func(*document.Element) { w.properties(w.pick("property")); w.defaultValue() },
		"property":  func(*document.Element) { w.defaultValue() },
		"play":      func(*document.Element) { w.play() },
		"stop":      func(*document.Element) { w.stop(); w.readout(0); w.status("Stage pose restored.") },
		"scrub":     func(e *document.Element) { w.pause(); w.seek(float64(e.UI.ToSlider().Value()) * w.current().Duration) },
		"selectKey": func(e *document.Element) { i, _ := strconv.Atoi(e.Attribute("data-key")); w.selectKey(i, true) },
		"undo":      func(*document.Element) { w.Undo() },
		"redo":      func(*document.Element) { w.Redo() },
		"save":      func(*document.Element) { w.Save() },
	}
	for _, op := range []string{"settings", "root", "rebind", "key", "removeKey", "removeTrack", "extract", "nest", "moveChild", "dropChild"} {
		callbacks[op] = func(*document.Element) {
			if err := w.edit(op); err != nil {
				w.status(err.Error())
			}
		}
	}
	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/animation_workspace.go.html", nil, callbacks); err != nil {
		return err
	}
	w.el("marker").UI.Hide()
	return nil
}

func (w *Workspace) Open() {
	w.CommonOpen()
	w.open = true
	v := w.ed.StageView()
	world := w.el("world").UI
	// A main camera follows authored motion. Stages without one keep
	// the editor's navigable viewport instead.
	for _, e := range v.Manager().List() {
		for _, b := range e.DataBindings() {
			if b.Gen.RegisterKey == camera.BindingKey() && b.FieldValueByName("IsMainCamera") == true {
				w.releaseCamera = v.UseCameraPreview(world)
				break
			}
		}
		if w.releaseCamera != nil {
			break
		}
	}
	if w.releaseCamera == nil {
		world.Show()
		v.SetViewportUI(world)
	}
	v.Open()
	if v.Manager().HasSelection() {
		w.owner = v.Manager().LastSelected().StageData.Description.Id
	}
	w.Refresh()
}
func (w *Workspace) Blur() { w.stop(); w.CommonWorkspace.Blur() }
func (w *Workspace) Close() {
	w.stop()
	w.open = false
	v := w.ed.StageView()
	v.Close()
	if w.releaseCamera != nil {
		w.releaseCamera()
		w.releaseCamera = nil
	} else {
		v.SetViewportUI(nil)
	}
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	if w.open {
		w.Close()
	}
	w.CommonShutdown()
}
func (w *Workspace) Undo() { w.stop(); w.ed.History().Undo(); w.Refresh() }
func (w *Workspace) Redo() { w.stop(); w.ed.History().Redo(); w.Refresh() }
func (w *Workspace) Save() {
	w.stop()
	// Use Stage's name prompt, content notifications and entry point update.
	saver, ok := w.ed.(interface{ SaveCurrentStageWithCallback(func(bool)) })
	if !ok {
		w.status("Stage saving is unavailable.")
		return
	}
	saver.SaveCurrentStageWithCallback(func(saved bool) {
		if saved {
			w.status("Stage saved.")
		} else {
			w.status("Stage save cancelled or failed.")
		}
	})
}
func (w *Workspace) snapshot() *authoring.Document {
	return (&authoring.Document{Stage: w.manager().Snapshot(), Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache(), Bindings: w.ed.Project().EntityData()}).Clone()
}
func rawSequence(e *editor_stage_manager.StageEntity) string {
	if e == nil {
		return ""
	}
	for _, b := range e.DataBindings() {
		if b.Gen.RegisterKey == sequence.BindingKey {
			raw, _ := b.FieldValueByName("Sequence").(string)
			return raw
		}
	}
	return ""
}
func (w *Workspace) SelectController(id string) {
	if w.owner != id {
		w.owner = id
		w.track = 0
		w.Refresh()
	}
}

func (w *Workspace) Refresh() {
	w.stop()
	var ids, names []string
	for _, e := range w.manager().List() {
		label := e.Name()
		if rawSequence(e) != "" {
			label = "• " + label
		}
		ids = append(ids, e.StageData.Description.Id)
		names = append(names, label)
	}
	w.options("owner", names, ids, w.owner)
	w.owner = w.pick("owner")
	w.options("target", append([]string{"Self"}, names...), append([]string{""}, ids...), "")
	e, _ := w.manager().EntityById(w.owner)
	w.raw = rawSequence(e)
	doc, err := sequence.Decode(w.raw)
	if err != nil {
		doc = sequence.Document{Root: "main", Autoplay: true, Clips: []sequence.Clip{{ID: "main", Name: "Main", Speed: 1, Mode: "once", Duration: 2}}}
	}
	w.doc = doc
	w.clip = slices.IndexFunc(doc.Clips, func(c sequence.Clip) bool { return c.ID == doc.Root })
	w.showClip()
	switch {
	case e == nil:
		w.status("Create a controller or select an object in Stage.")
	case w.raw == "":
		w.status("Add a key to start a sequence on " + e.Name() + ".")
	case err != nil:
		w.status(err.Error())
	default:
		w.status("Scrub to preview. Sound and events run in Play.")
	}
}
func (w *Workspace) current() *sequence.Clip { return &w.doc.Clips[w.clip] }
func (w *Workspace) showClip() {
	var ids, names []string
	for _, c := range w.doc.Clips {
		name := c.Name
		if w.doc.Root == c.ID {
			name += " (root)"
		}
		names = append(names, name)
		ids = append(ids, c.ID)
	}
	c := w.current()
	w.options("clip", names, ids, c.ID)
	w.set("name", c.Name)
	w.set("duration", number(c.Duration))
	w.set("speed", number(c.Speed))
	w.options("mode", []string{"once", "loop", "pingpong"}, nil, c.Mode)
	w.el("autoplay").UI.ToCheckbox().SetCheckedWithoutEvent(w.doc.Autoplay)
	names, ids = []string{"New track"}, []string{"-1"}
	for i, t := range c.Tracks {
		label := "Self"
		if t.Target != "" {
			label = t.Target
			if e, ok := w.manager().EntityById(t.Target); ok {
				label = e.Name()
			}
		}
		names = append(names, label+" / "+t.Property)
		ids = append(ids, strconv.Itoa(i))
	}
	if w.track >= len(c.Tracks) {
		w.track = len(c.Tracks) - 1
	}
	w.options("track", names, ids, strconv.Itoa(w.track))
	w.el("reuse").UI.SetVisibility(w.raw != "")
	w.el("hint").UI.SetVisibility(w.raw == "")
	w.showChildren()
	w.showTrack()
}
func number(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
func (w *Workspace) showTrack() {
	t := sequence.Track{Property: "transform.position"}
	if w.track >= 0 {
		t = w.current().Tracks[w.track]
	}
	w.el("target").UI.ToSelect().PickOptionWithoutEvent(0)
	w.el("target").UI.ToSelect().PickOptionByLabelWithoutEvent(t.Target)
	w.properties(t.Property)
	w.defaultValue()
	w.readout(0)
	for _, e := range w.markers {
		w.Doc.RemoveElementWithoutApplyStyles(e)
	}
	w.markers = nil
	if len(t.Keys) == 0 {
		return
	}
	w.markers = w.Doc.DuplicateElementRepeatWithoutApplyStyles(w.el("marker"), len(t.Keys))
	for i, e := range w.markers {
		e.SetAttribute("data-key", strconv.Itoa(i))
		e.InnerLabel().SetText(number(t.Keys[i].Time) + " s")
		e.UI.Show()
		w.Doc.ApplySubtreeStyles(e)
	}
	w.selectKey(0, false)
}
func (w *Workspace) properties(active string) {
	list := []string{"transform.position", "transform.rotation", "transform.scale", "event"}
	e, ok := w.manager().EntityById(cmp.Or(w.pick("target"), w.owner))
	if ok {
		list = append(list, w.uiProperties(e)...)
		if draw, ok := e.StageData.ShaderData.(*rendering.PropertyDrawInstance); ok {
			for _, f := range draw.Properties() {
				if f.Active && f.Visible {
					list = append(list, "material."+f.ID)
				}
			}
		}
		for _, b := range e.DataBindings() {
			if _, ok := authoring.SequenceField("sprite.rigClip", b.Gen.RegisterKey); ok {
				if s, ok := data_binding_renderer.SpriteSettings(b); ok && s.Sprite != "" && s.Clip == "" {
					if doc, err := s.Source(w.Host.AssetDatabase().Read); err == nil && doc.Rig != nil {
						list = append(list, "sprite.rigClip", "sprite.rigPose", "sprite.rigTime", "sprite.rigBlend", "sprite.rigAdditive")
					}
				}
			}
			for _, name := range []string{"sprite.region", "sprite.tint", "sprite.opacity", "sprite.variation", "sprite.layer", "sprite.material", "camera.fov", "camera.width", "camera.height", "light.color", "light.intensity", "audio.play", "audio.volume"} {
				if _, ok := authoring.SequenceField(name, b.Gen.RegisterKey); ok && !slices.Contains(list, name) {
					list = append(list, name)
				}
			}
			for _, f := range b.Fields {
				if f.Schema.Animatable {
					list = append(list, "component."+b.Gen.RegisterKey+"."+f.Name)
				}
			}
		}
	}
	const custom = "Other property"
	list = append(list, custom)
	if !slices.Contains(list, active) {
		w.set("custom", active)
		active = custom
	}
	w.options("property", list, nil, active)
}
func (w *Workspace) property() string {
	if p := w.pick("property"); p != "Other property" {
		return p
	}
	return w.input("custom")
}
func (w *Workspace) defaultValue() {
	w.el("customRow").UI.SetVisibility(w.pick("property") == "Other property")
	prop := w.property()
	w.el("outRow").UI.SetVisibility(prop == "transform.position")
	w.el("inRow").UI.SetVisibility(prop == "transform.position")
	w.options("curve", []string{"Auto", "Step", "Linear", "Smooth", "Bezier"}, []string{"", "step", "linear", "smooth", "bezier"}, "")
	var value any = 1
	if e, ok := w.manager().EntityById(cmp.Or(w.pick("target"), w.owner)); ok {
		switch prop {
		case "transform.position":
			value = e.Transform.Position()
		case "transform.rotation":
			value = e.Transform.Rotation()
		case "transform.scale":
			value = e.Transform.Scale()
		case "event":
			value = "Cue"
		default:
			if key, material := strings.CutPrefix(prop, "material."); material {
				if draw, ok := e.StageData.ShaderData.(*rendering.PropertyDrawInstance); ok {
					value, _ = draw.Property(key)
				}
				break
			}
			for _, b := range e.DataBindings() {
				if f, ok := authoring.SequenceField(prop, b.Gen.RegisterKey); ok && f != "" {
					if prop == "audio.play" {
						f = "Trigger"
					}
					value = b.FieldValueByName(f)
					break
				}
			}
		}
	}
	w.set("value", displayValue(value))
	w.set("in", "")
	w.set("out", "")
}
func displayValue(value any) string {
	if value == nil {
		return ""
	}
	b, _ := json.Marshal(value)
	var s string
	if json.Unmarshal(b, &s) == nil {
		return s
	}
	return string(b)
}
func (w *Workspace) selectKey(index int, preview bool) {
	if w.track < 0 {
		return
	}
	keys := w.current().Tracks[w.track].Keys
	if index < 0 || index >= len(keys) {
		return
	}
	k := keys[index]
	w.pause()
	w.readout(k.Time)
	w.set("value", displayValue(k.Value))
	w.set("out", displayValue(k.Out))
	w.set("in", "")
	if index+1 < len(keys) {
		w.set("in", displayValue(keys[index+1].In))
	}
	w.el("curve").UI.ToSelect().PickOptionWithoutEvent(slices.Index([]string{"", "step", "linear", "smooth", "bezier"}, k.Interpolation))
	for i, e := range w.markers {
		if i == index {
			w.Doc.SetElementClasses(e, "active")
		} else if e.HasClass("active") {
			w.Doc.SetElementClasses(e)
		}
	}
	if preview {
		w.seek(k.Time)
	}
}
