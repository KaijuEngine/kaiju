package animation_workspace

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	sm "kaijuengine.com/editor/editor_stage_manager"
	tools "kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type Target = authoring.AnimationTarget
type Field = authoring.AnimationField
type Event = authoring.AnimationEvent

type pose struct{ p, r, s matrix.Vec3 }

func local(t *matrix.Transform) pose   { return pose{t.LocalPosition(), t.Rotation(), t.Scale()} }
func (p pose) set(t *matrix.Transform) { t.SetLocalPosition(p.p); t.SetRotation(p.r); t.SetScale(p.s) }

type previewNode struct {
	tr      matrix.Transform
	base    pose
	visible bool
	mesh    *rendering.Mesh
}
type previewScene struct {
	motion                motionView
	gizmo                 tools.TransformGizmo
	initialized, isolated bool
	nodes                 map[string]*previewNode
	restore               []func()
	pending               map[rendering.DrawInstance]*matrix.Transform
	slots                 map[string]*previewNode
	start                 pose
	world, rotation       matrix.Vec3
	last                  float64
	stage                 string
}

func (w *Workspace) refreshTargets() {
	d := w.stageDocument()
	var err error
	w.entities, err = d.AnimationTargets(context.Background(), "")
	if err != nil {
		w.fail(err)
		return
	}
	m := w.ed.StageView().Manager()
	w.syncStage(m.StageId())
	if w.owner == "" && len(m.Selection()) > 0 {
		w.owner = m.LastSelected().StageData.Description.Id
	}
	if w.owner != "" {
		links, e := d.AnimationLinks(w.owner)
		if e != nil {
			w.fail(e)
			w.owner = ""
			w.links = nil
		} else {
			if w.links[""] == links[""] {
				maps.Copy(links, w.links)
			}
			w.links = links
		}
	}
	if w.owner == "" {
		w.links = map[string]string{"": ""}
	}
	w.rebuildTargets()
}

func (w *Workspace) syncStage(id string) {
	if w.preview.stage == id {
		return
	}
	// Saving an untitled Stage gives it its first asset ID without
	// replacing its entities. Keep the player even when selection moved.
	if w.preview.stage != "" || !slices.ContainsFunc(w.entities, func(t Target) bool { return t.ID == w.owner }) {
		w.owner = ""
		w.links = nil
	}
	w.preview.stage = id
}

func (w *Workspace) rebuildTargets() {
	w.targets = nil
	for _, slot := range slices.Sorted(maps.Keys(w.links)) {
		id := w.links[slot]
		var target Target
		if id == "" {
			target.Name = "Self"
			for _, property := range []string{"position", "rotation", "scale"} {
				for _, axis := range "xyz" {
					f := Field{Channel: animation.Track{Property: property, Axis: string(axis)}}
					if property == "scale" {
						f.Value = 1
					}
					target.Fields = append(target.Fields, f)
				}
			}
		} else {
			i := slices.IndexFunc(w.entities, func(e Target) bool { return e.ID == id })
			if i < 0 {
				w.message(w.messages().FormatLabel("editor.animUI.missingTarget", "Missing target {slot}", localization.Args{"slot": slot}))
				continue
			}
			target = w.entities[i]
		}
		target.Slot = slot
		target.Fields = slices.Clone(target.Fields)
		for i := range target.Fields {
			target.Fields[i].Channel.Target = slot
		}
		w.targets = append(w.targets, target)
	}
	w.preview.clear()
}
func (w *Workspace) link(slot, id string) error {
	if !slices.ContainsFunc(w.entities, func(t Target) bool { return t.ID == id }) {
		return errors.New("choose a Stage entity")
	}
	if slot == "" {
		w.owner = id
		w.links = nil
		w.refreshTargets()
	} else {
		if animation.NormalizeTarget(slot) == "" {
			return errors.New("Self is reserved for the player")
		}
		w.links[slot] = id
		w.rebuildTargets()
	}
	w.target = slices.IndexFunc(w.targets, func(t Target) bool { return t.Slot == slot })
	w.changed()
	return nil
}

func (w *Workspace) assign() error {
	if w.asset.ID == "" || w.Dirty() {
		return errors.New("save this clip before assigning it")
	}
	if w.owner == "" {
		return errors.New("choose the player entity first")
	}
	h := w.ed.History()
	if h.IsInTransaction() {
		return errors.New("finish the current Stage edit first")
	}
	d := w.stageDocument().Clone()
	alias := strings.TrimSpace(w.el("clipAlias").UI.ToInput().Text())
	if alias == "" {
		alias = w.model.Clip().Name
	}
	if err := d.AssignAnimation(w.owner, w.asset.ID, alias, w.links); err != nil {
		return err
	}
	w.preview.clear()
	h.BeginTransaction()
	if err := w.ed.StageView().Manager().ApplyStage(w.ed.Project(), d.Stage); err != nil {
		h.RollbackTransaction()
		return err
	}
	h.CommitTransaction()
	w.refreshTargets()
	w.changed()
	return nil
}

func (p *previewScene) clear() {
	p.hideGuides()
	for _, f := range p.restore {
		f()
	}
	p.nodes, p.restore, p.slots, p.pending = nil, nil, nil, nil
}

func (p *previewScene) hideGuides() {
	p.motion.clear()
	if p.initialized {
		p.gizmo.Hide()
		p.gizmo.ResetPivot()
	}
}

func (w *Workspace) startPreview() {
	v := w.ed.StageView()
	v.SetViewportUI(w.el("view").UI)
	v.Open()
	p := &w.preview
	p.motion.overlay.Initialize(w.Host, v)
	if !p.initialized {
		p.gizmo.Initialize(w.Host, v, w.ed.Settings())
		p.initialized = true
	}
	p.last = w.Host.Runtime()
}
func (w *Workspace) closePreview() {
	w.preview.clear()
	w.preview.motion.overlay.Close()
	v := w.ed.StageView()
	v.SetViewportUI(nil)
	v.Close()
}

// A parallel transform hierarchy drives only the render instances. Stage
// snapshots, saves and gameplay component initialization never see this pose.
func (w *Workspace) buildPreview() {
	p := &w.preview
	p.clear()
	p.nodes = map[string]*previewNode{}
	p.slots = map[string]*previewNode{}
	p.pending = map[rendering.DrawInstance]*matrix.Transform{}
	p.isolated = w.isolated
	included := map[string]bool{}
	for _, t := range w.targets {
		included[t.ID] = true
	}
	var add func(*sm.StageEntity) *previewNode
	add = func(e *sm.StageEntity) *previewNode {
		id := e.StageData.Description.Id
		if n := p.nodes[id]; n != nil {
			return n
		}
		n := &previewNode{base: local(&e.Transform), visible: included[id], mesh: e.StageData.Mesh}
		p.nodes[id] = n
		n.tr.Initialize(w.Host.WorkGroup())
		if e.Parent != nil {
			parent := add(sm.EntityToStageEntity(e.Parent))
			n.tr.SetParent(&parent.tr)
			n.visible = n.visible || parent.visible
		}
		n.base.set(&n.tr)
		if sd := e.StageData.ShaderData; sd != nil && !sd.IsDestroyed() && (n.visible || w.isolated) {
			if n.visible {
				p.pending[sd] = &n.tr
			} else {
				p.restore = append(p.restore, rendering.PreviewTransform(sd, &n.tr, true))
			}
		}
		return n
	}
	for _, e := range w.ed.StageView().Manager().List() {
		add(e)
	}
	for _, t := range w.targets {
		p.slots[t.Slot] = p.nodes[t.ID]
	}
}

func (w *Workspace) updatePreview() {
	p := &w.preview
	if w.review.visible {
		p.hideGuides()
		return
	}
	v := w.ed.StageView()
	v.SyncStageViewport()
	if p.nodes == nil || p.isolated != w.isolated {
		w.buildPreview()
	}
	// Registering a new drawing sets its original transform in PreparePending.
	// Wait for registration before overriding it or recording the restore pose.
	for sd, tr := range p.pending {
		if sd.IsDestroyed() {
			delete(p.pending, sd)
			continue
		}
		if sd.Base().Transform() != nil {
			p.restore = append(p.restore, rendering.PreviewTransform(sd, tr, false))
			delete(p.pending, sd)
		}
	}
	now := w.Host.Runtime()
	dt := min(now-p.last, .1)
	p.last = now
	xy, size := v.ViewportCursorScreenPosition(&w.Host.Window.Cursor), v.ViewportSize()
	active := !w.timeline.drag.active && xy[0] >= 0 && xy[1] >= 0 && xy[0] < size[0] && xy[1] < size[1] && !w.IsFocusedOnInput() && !w.UiMan.Group.HasRequests()
	if !p.gizmo.Busy() && !p.motion.drag.active && active && v.Camera().Update(w.Host, dt) {
		active = false
	}
	// An arc click can seek to another pose. Sample that pose before
	// solving the drag in parent space, including any keyed ancestors.
	motionInput := w.updateMotion(active && !p.gizmo.Busy())
	for _, n := range p.slots {
		if n != nil {
			n.base.set(&n.tr)
		}
	}
	plan := w.timelineView().Plan()
	for i, t := range w.model.Clip().Tracks {
		n := p.slots[t.Target]
		if n == nil || t.Component != "" || !w.model.Enabled(i) {
			continue
		}
		pose := local(&n.tr)
		authoring.SampleTransform(t, plan.Sample(i, w.time), &pose.p, &pose.r, &pose.s)
		pose.set(&n.tr)
	}
	if w.target < 0 || w.target >= len(w.targets) || w.playing {
		p.gizmo.Hide()
		return
	}
	target := w.targets[w.target]
	n := p.slots[target.Slot]
	if n == nil {
		p.gizmo.Hide()
		return
	}
	mode := tools.ToolStateMove
	switch w.gizmo {
	case "rotation":
		mode = tools.ToolStateRotate
	case "scale":
		mode = tools.ToolStateScale
	}
	t := &n.tr
	if motionInput {
		p.gizmo.Hide()
		w.applyMotionDrag(target, t)
		return
	}
	edit := p.gizmo.Update(mode, t.WorldPosition(), active)
	if edit.Cancel || edit.Rotation.IsZero() {
		return
	}
	if edit.Start {
		p.start = local(t)
		p.world = t.WorldPosition()
		p.rotation = t.WorldRotation()
	}
	switch mode {
	case tools.ToolStateMove:
		t.SetWorldPosition(p.world.Add(edit.Delta))
	case tools.ToolStateRotate:
		if edit.Rotation != matrix.QuaternionIdentity() {
			t.SetWorldRotation(edit.Rotation.Multiply(matrix.QuaternionFromEuler(p.rotation)).Normal().ToEuler())
			r := t.Rotation()
			for i := range r {
				r[i] += 360 * matrix.Float(math.Round(float64(p.start.r[i]-r[i])/360))
			}
			t.SetRotation(r)
		}
	case tools.ToolStateScale:
		t.SetScale(p.start.s.Multiply(edit.Scale))
	}
	if !edit.Commit {
		return
	}
	w.commitPose(target, p.start, local(t), w.autoKey)
}

func (w *Workspace) commitPose(target Target, start, end pose, record bool) {
	before, after := []matrix.Vec3{start.p, start.r, start.s}, []matrix.Vec3{end.p, end.r, end.s}
	var ops []animationdoc.Op
	for i, f := range target.Fields {
		if i >= 9 {
			break
		}
		x := after[i/3][i%3]
		if math.Abs(float64(x-before[i/3][i%3])) < 1e-5 {
			continue
		}
		if !record {
			w.pendingValue(f, float64(x))
			continue
		}
		o, err := w.keyOps(f, float64(x))
		if err != nil {
			w.fail(&displayError{fmt.Errorf("pose: %w", err), func(w *Workspace) string {
				return w.messages().FormatLabel("editor.animUI.error.PoseReason", "pose: {reason}", localization.Args{"reason": w.errorText(err)})
			}})
			return
		}
		ops = append(ops, o...)
	}
	if len(ops) > 0 {
		w.edit(ops...)
	}
}
