package data_binding_renderer

import (
	"cmp"
	"fmt"
	"slices"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/markers"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

var (
	patrolKey   = pod.QualifiedNameForLayout(gameplay.Patrol{})
	waypointKey = pod.QualifiedNameForLayout(gameplay.Waypoint{})
	coverKey    = pod.QualifiedNameForLayout(gameplay.Cover{})
	pickupKey   = pod.QualifiedNameForLayout(gameplay.Pickup{})
	soundKey    = stageaudio.SoundBindingKey()
	musicKey    = stageaudio.MusicBindingKey()
)

type gameplayRenderer map[*entity_data_binding.EntityDataEntry]*gameplayGizmo

// SoundRadiusLines exposes the drawn line pairs for viewport hit testing.
// The returned slice is owned by the renderer and valid for this frame.
func SoundRadiusLines(d *entity_data_binding.EntityDataEntry) []matrix.Vec3 {
	if g := renderers[soundKey].(gameplayRenderer)[d]; g != nil && g.update.IsValid() {
		return g.outline.drawn
	}
	return nil
}

type gameplayGizmo struct {
	manager        *editor_stage_manager.StageManager
	update         engine.UpdateId
	outline, sight gameplayWire
	stops          []gameplay.Stop
	walls          []gameplay.Box
	fan            []matrix.Vec2
}

type gameplayWire struct {
	points, drawn []matrix.Vec3
	key           string
	version       int
	instance      rendering.DrawInstance
}

func init() {
	r := make(gameplayRenderer)
	for _, key := range []string{patrolKey, waypointKey, coverKey, pickupKey, soundKey, musicKey} {
		AddRenderer(key, r)
	}
}

func (r gameplayRenderer) Attached(h *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r[d] != nil {
		return
	}
	g := &gameplayGizmo{manager: m}
	r[d] = g
	switch d.Gen.RegisterKey {
	case soundKey:
		m.AttachMarker(e, markers.Sound)
	case musicKey:
		m.AttachMarker(e, markers.Music)
	}
	e.OnDestroy.Add(func() {
		if r[d] == g {
			r.Detatched(h, m, e, d)
		}
	})
	// Undo can restore a removed component without changing selection.
	if m.IsSelected(e) {
		r.Show(h, e, d)
	}
}

func (r gameplayRenderer) Detatched(h *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	r.Hide(h, e, d)
	delete(r, d)
	key := d.Gen.RegisterKey
	if key != soundKey && key != musicKey {
		return
	}
	// Multiple sound components can share one marker on the same actor.
	for _, other := range e.DataBindings() {
		if other.Gen.RegisterKey == key && r[other] != nil {
			return
		}
	}
	if key == soundKey {
		m.DetachMarker(e, markers.Sound)
	} else {
		m.DetachMarker(e, markers.Music)
	}
}

func (r gameplayRenderer) Show(h *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if d.Gen.RegisterKey == musicKey {
		return
	}
	if g := r[d]; g != nil && !g.update.IsValid() {
		// Other entities can move without changing the selected component.
		g.update = h.LateUpdater.AddUpdate(func(float64) { r.Update(h, e, d) })
		r.Update(h, e, d)
	}
}

func (r gameplayRenderer) Hide(h *engine.Host, _ *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if g := r[d]; g != nil && g.update.IsValid() {
		h.LateUpdater.RemoveUpdate(&g.update)
		g.outline.clear(h)
		g.sight.clear(h)
	}
}

func (r gameplayRenderer) Update(h *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if g := r[d]; g != nil && g.update.IsValid() {
		g.preview(e, d)
		g.outline.draw(h, matrix.NewColor(.08, 1, .8, 1))
		g.sight.draw(h, matrix.NewColor(1, .6, .12, 1))
	}
}

func (w *gameplayWire) clear(h *engine.Host) {
	if w.instance != nil {
		w.instance.Destroy()
		w.instance = nil
	}
	if w.key != "" {
		h.MeshCache().RemoveMesh(w.key)
		w.key = ""
	}
	w.drawn = w.drawn[:0]
}

func (w *gameplayWire) draw(h *engine.Host, color matrix.Color) {
	if slices.Equal(w.drawn, w.points) {
		return
	}
	w.clear(h)
	if len(w.points) == 0 {
		return
	}
	w.version++
	w.key = fmt.Sprintf("gameplay_%p_%d", w, w.version)
	mesh := rendering.NewMeshGrid(h.MeshCache(), w.key, w.points, matrix.ColorWhite())
	w.instance, _ = addWireDrawing(h, mesh, nil, color)
	w.drawn = append(w.drawn, w.points...)
}

func (w *gameplayWire) line(a, b matrix.Vec2, y matrix.Float) {
	w.points = append(w.points, matrix.Vec3{a[0], y, a[1]}, matrix.Vec3{b[0], y, b[1]})
}

func (w *gameplayWire) ring(p matrix.Vec2, y, radius matrix.Float) {
	if radius <= 0 {
		return
	}
	last := p.Add(matrix.Vec2{radius, 0})
	for i := 1; i <= 32; i++ {
		a := matrix.Deg2Rad(matrix.Float(i) * 360 / 32)
		next := p.Add(matrix.Vec2{matrix.Cos(a), matrix.Sin(a)}.Scale(radius))
		w.line(last, next, y)
		last = next
	}
}

func previewCover(e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) gameplay.Box {
	var c gameplay.Cover
	c.Size, _ = d.FieldValueByName("Size").(matrix.Vec2)
	c.Offset, _ = d.FieldValueByName("Offset").(matrix.Vec2)
	return c.Box(&e.Transform)
}

func (g *gameplayGizmo) preview(e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	g.outline.points = g.outline.points[:0]
	g.sight.points = g.sight.points[:0]
	if e.IsDeleted() {
		return
	}
	if d.Gen.RegisterKey == waypointKey {
		e = editor_stage_manager.EntityToStageEntity(e.Parent)
		if e == nil || e.IsDeleted() {
			return
		}
		patrol := e.DataBindingsByKey(patrolKey)
		if len(patrol) == 0 {
			return
		}
		d = patrol[0]
	}
	v := e.Transform.WorldPosition()
	p, y := matrix.Vec2{v[0], v[2]}, v[1]+.12
	switch d.Gen.RegisterKey {
	case pickupKey:
		radius, _ := d.FieldValueByName("Radius").(float32)
		g.outline.ring(p, y, radius)
	case soundKey:
		radius, _ := d.FieldValueByName("Radius").(float32)
		if radius > 0 && g.manager.AudioMarkersVisible() {
			// Playback uses a world-space radius, independent of actor scale.
			g.outline.ring(p, v[1], radius)
			equator := g.outline.points
			for _, q := range equator {
				g.outline.points = append(g.outline.points, matrix.Vec3{q[0], v[1] + q[2] - v[2], v[2]})
			}
			for _, q := range equator {
				g.outline.points = append(g.outline.points, matrix.Vec3{v[0], v[1] + q[0] - v[0], q[2]})
			}
		}
	case coverKey:
		b := previewCover(e, d)
		corners := b.Corners()
		for i, a := range corners {
			g.outline.line(a, corners[(i+1)%4], y)
		}
	case patrolKey:
		g.previewPatrol(e, d, p, y)
	}
}

func (g *gameplayGizmo) previewPatrol(e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry, p matrix.Vec2, y matrix.Float) {
	g.stops = g.stops[:0]
	for _, child := range e.Children {
		c := editor_stage_manager.EntityToStageEntity(child)
		if c.IsDeleted() {
			continue
		}
		for _, w := range c.DataBindings() {
			if w.Gen.RegisterKey != waypointKey {
				continue
			}
			order, _ := w.FieldValueByName("Order").(int)
			v := c.Transform.WorldPosition()
			g.stops = append(g.stops, gameplay.Stop{Position: matrix.Vec2{v[0], v[2]}, Order: order})
			break
		}
	}
	slices.SortStableFunc(g.stops, func(a, b gameplay.Stop) int { return cmp.Compare(a.Order, b.Order) })
	last := p
	var forward matrix.Vec2
	for _, stop := range g.stops {
		if forward.Length() == 0 {
			forward = stop.Position.Subtract(p)
		}
		g.outline.line(last, stop.Position, y)
		g.outline.ring(stop.Position, y, .13)
		last = stop.Position
	}
	if len(g.stops) > 2 {
		g.outline.line(last, g.stops[0].Position, y)
	}
	if forward.Length() == 0 {
		v := e.Transform.Forward()
		forward = matrix.Vec2{v[0], v[2]}
	}
	g.walls = g.walls[:0]
	for _, obj := range g.manager.Entities() {
		if obj.IsDeleted() {
			continue
		}
		for _, entry := range obj.DataBindings() {
			if entry.Gen.RegisterKey == coverKey {
				g.walls = append(g.walls, previewCover(obj, entry))
			}
		}
	}
	var patrol gameplay.Patrol
	patrol.SightRange, _ = d.FieldValueByName("SightRange").(float32)
	patrol.SightAngle, _ = d.FieldValueByName("SightAngle").(float32)
	g.fan = patrol.Fan(g.fan[:0], p, forward, g.walls, 64)
	last = p
	for _, v := range g.fan {
		g.sight.line(last, v, y)
		last = v
	}
	if len(g.fan) > 0 {
		g.sight.line(last, p, y)
	}
}
