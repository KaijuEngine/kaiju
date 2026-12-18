package editor_stage_view

import (
	"cmp"
	"slices"
	"weak"

	"kaijuengine.com/editor/composition"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/matrix"
)

type composePose struct {
	position, rotation, scale matrix.Vec3
	override                  bool
	pivot                     matrix.Vec2
}

type composeChange struct {
	sprite   composeSprite
	from, to composePose
	world    matrix.Vec3
}

type composeEdit struct {
	view    *StageView
	changes []composeChange
}

func (v *StageView) compositionEdit() *composeEdit {
	edit := &composeEdit{view: v}
	// A parent edit would also move a locked descendant. Reject the whole
	// gesture, just as the document operations do, instead of moving a subset.
	for _, locked := range v.manager.List() {
		if !locked.IsLocked() {
			continue
		}
		for _, selected := range v.manager.Selection() {
			if locked == selected || locked.HasParent(&selected.Entity) || selected.HasParent(&locked.Entity) {
				v.composition.message = "Unlock the selected hierarchy before editing"
				return nil
			}
		}
	}
	for _, e := range v.manager.Selection() {
		s, ok := v.composed(e, false)
		if !ok {
			continue
		}
		tr := &e.Transform
		pose := composePose{position: tr.LocalPosition(), rotation: tr.Rotation(), scale: tr.Scale()}
		if settings, valid := data_binding_renderer.SpriteSettings(s.binding); valid {
			pose.pivot, pose.override = settings.Pivot, settings.OverridePivot
		}
		edit.changes = append(edit.changes, composeChange{s, pose, pose, tr.WorldPosition()})
	}
	// Set parent world positions first so a common move never moves a child twice.
	slices.SortStableFunc(edit.changes, func(a, b composeChange) int { return cmp.Compare(a.sprite.e.Depth(), b.sprite.e.Depth()) })
	return edit
}

func (ed *composeEdit) changed() bool {
	for i := range ed.changes {
		if ed.changes[i].from != ed.changes[i].to {
			return true
		}
	}
	return false
}
func (ed *composeEdit) apply(undo bool) {
	for _, c := range ed.changes {
		pose := c.to
		if undo {
			pose = c.from
		}
		entity := c.sprite.e
		entity.Transform.SetScale(pose.scale)
		entity.Transform.SetRotation(pose.rotation)
		entity.Transform.SetLocalPosition(pose.position)
		if c.from.override != c.to.override || c.from.pivot != c.to.pivot {
			b := c.sprite.binding
			b.SetFieldByName("OverridePivot", pose.override)
			b.SetFieldByName("Pivot", pose.pivot)
			data_binding_renderer.Updated(b, weak.Make(ed.view.host), entity)
			if ed.view.OnCompositionPivotEdited != nil {
				ed.view.OnCompositionPivotEdited()
			}
		}
		ed.view.manager.RefitBVH(entity)
	}
	if len(ed.changes) > 0 {
		ed.view.manager.OnTransformsChanged.Execute()
	}
}
func (ed *composeEdit) Undo()   { ed.apply(true) }
func (ed *composeEdit) Redo()   { ed.apply(false) }
func (ed *composeEdit) Exit()   {}
func (ed *composeEdit) Delete() {}

func (ed *composeEdit) translate(delta func(*composeChange) matrix.Vec2) {
	for i := range ed.changes {
		c := &ed.changes[i]
		tr := &c.sprite.e.Transform
		tr.SetWorldPosition(c.world.Add(delta(c).AsVec3()))
		c.to.position = tr.LocalPosition()
	}
}

func (t *compositionTool) arrange(op string) {
	h := t.view.transformMan.history
	if h == nil || h.IsInTransaction() || h.AreAdditionsLocked() || t.view.ToolStrokeActive() {
		return
	}
	edit := t.view.compositionEdit()
	if edit == nil {
		return
	}
	items := make([]composition.Item, len(edit.changes))
	for i, c := range edit.changes {
		items[i] = composition.Item{ID: c.sprite.e.StageData.Description.Id, Bounds: c.sprite.bounds}
	}
	delta, err := composition.Arrange(items, op)
	if err != nil {
		t.message = err.Error()
		return
	}
	edit.translate(func(c *composeChange) matrix.Vec2 { return delta[c.sprite.e.StageData.Description.Id] })
	if edit.changed() {
		edit.Redo()
		h.Add(edit)
	}
	t.message = ""
}

// Resize along the original sprite axes and keep the opposite corner fixed.
// The renderer size remains untouched, including its Fit and trim settings.
func (s composeSprite) resize(index int, target matrix.Vec2, uniform bool) (scale, offset matrix.Vec2) {
	p := s.local(target)
	anchor := []matrix.Vec2{{1, 1}, {0, 1}, {0, 0}, {1, 0}}[index]
	for i := range 2 {
		scale[i] = max(.001, (p[i]-anchor[i])*(1-2*anchor[i]))
	}
	if uniform {
		scale[0] = max(scale[0], scale[1])
		scale[1] = scale[0]
	}
	pivot := s.local(s.pivot)
	newPivot := anchor.Add(pivot.Subtract(anchor).Multiply(scale))
	return scale, s.world(newPivot).Subtract(s.pivot)
}

func (t *compositionTool) drag(to matrix.Vec2, release bool) {
	d := &t.gesture
	edit := d.edit
	if d.mode == "box" {
		d.end = to
		if release {
			t.view.CancelToolStroke()
			if d.start.Equals(to) {
				t.view.manager.SelectEntities(nil, d.selection)
			} else {
				t.boxSelect(d.start, to, d.selection)
			}
		}
		return
	}
	// A click must never change an off-grid transform, even with snapping on.
	if !d.moved && d.start.Distance(to) < 2*t.pixelSize()[0] {
		if release {
			t.view.CancelToolStroke()
		}
		return
	}
	d.moved = true
	c := &edit.changes[0]
	s := c.sprite
	kb := &t.view.host.Window.Keyboard
	settings := d.settings
	if kb.HasCtrlOrMeta() {
		settings = composition.Snapping{}
	}
	delta := to.Subtract(d.start)
	snap := func(box composition.Box) matrix.Vec2 {
		d.match = composition.MatchGuides(box, d.targets, settings)
		return d.match.Delta
	}
	switch d.mode {
	case "move":
		delta = delta.Add(snap(d.bounds.Translate(delta)))
		edit.translate(func(*composeChange) matrix.Vec2 { return delta })
	case "resize":
		point := s.corners()[d.handle].Add(delta)
		point = point.Add(snap(composition.Box{Min: point, Max: point}))
		scale, offset := s.resize(d.handle, point, kb.HasShift())
		c.to.scale = c.from.scale.Multiply(matrix.Vec3{scale[0], scale[1], 1})
		s.e.Transform.SetScale(c.to.scale)
		edit.translate(func(*composeChange) matrix.Vec2 { return offset })
	case "pivot":
		p := s.pivot.Add(delta)
		p = p.Add(snap(composition.Box{Min: p, Max: p}))
		d.end = p
		// Commit the component and transform together only on release. During
		// preview the artwork stays put and only the pivot cross follows the cursor.
		if release && !p.Equals(s.pivot) {
			pivot, ok := data_binding_renderer.SpriteLogicalPoint(s.e, s.local(p))
			if !ok {
				t.view.CancelToolStroke()
				return
			}
			c.to.override = true
			c.to.pivot = pivot
			edit.translate(func(*composeChange) matrix.Vec2 { return p.Subtract(s.pivot) })
		}
	case "rotate":
		angle := func(p matrix.Vec2) matrix.Float {
			p = p.Subtract(s.pivot)
			return matrix.Rad2Deg(matrix.Atan2(p[1], p[0]))
		}
		turn := angle(to) - angle(d.start)
		if cross2(s.u, s.v)*c.from.scale[0]*c.from.scale[1] < 0 {
			turn = -turn
		}
		c.to.rotation[2] = composition.SnapRotation(c.from.rotation[2]+turn, settings)
		s.e.Transform.SetRotation(c.to.rotation)
	}
	if release {
		if edit.changed() {
			edit.Redo()
		} else {
			t.view.CancelToolStroke()
		}
	}
}
