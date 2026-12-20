package data_binding_renderer

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/markers"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

var (
	soundKey = stageaudio.SoundBindingKey()
	musicKey = stageaudio.MusicBindingKey()
)

type audioRenderer map[*entity_data_binding.EntityDataEntry]*audioGizmo

// SoundRadiusLines exposes the drawn line pairs for viewport hit testing.
// The returned slice is owned by the renderer and valid for this frame.
func SoundRadiusLines(d *entity_data_binding.EntityDataEntry) []matrix.Vec3 {
	if g := renderers[soundKey].(audioRenderer)[d]; g != nil && g.update.IsValid() {
		return g.outline.drawn
	}
	return nil
}

type audioGizmo struct {
	manager *editor_stage_manager.StageManager
	update  engine.UpdateId
	outline audioWire
}

type audioWire struct {
	points, drawn []matrix.Vec3
	key           string
	version       int
	instance      rendering.DrawInstance
}

func init() {
	r := make(audioRenderer)
	for _, key := range []string{soundKey, musicKey} {
		AddRenderer(key, r)
	}
}

func (r audioRenderer) Attached(h *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r[d] != nil {
		return
	}
	g := &audioGizmo{manager: m}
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

func (r audioRenderer) Detatched(h *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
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

func (r audioRenderer) Show(h *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if d.Gen.RegisterKey == musicKey {
		return
	}
	if g := r[d]; g != nil && !g.update.IsValid() {
		// Other entities can move without changing the selected component.
		g.update = h.LateUpdater.AddUpdate(func(float64) { r.Update(h, e, d) })
		r.Update(h, e, d)
	}
}

func (r audioRenderer) Hide(h *engine.Host, _ *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if g := r[d]; g != nil && g.update.IsValid() {
		h.LateUpdater.RemoveUpdate(&g.update)
		g.outline.clear(h)
	}
}

func (r audioRenderer) Update(h *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if g := r[d]; g != nil && g.update.IsValid() {
		g.preview(e, d)
		g.outline.draw(h, matrix.NewColor(.08, 1, .8, 1))
	}
}

func (w *audioWire) clear(h *engine.Host) {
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

func (w *audioWire) draw(h *engine.Host, color matrix.Color) {
	if slices.Equal(w.drawn, w.points) {
		return
	}
	w.clear(h)
	if len(w.points) == 0 {
		return
	}
	w.version++
	w.key = fmt.Sprintf("audio_%p_%d", w, w.version)
	mesh := rendering.NewMeshGrid(h.MeshCache(), w.key, w.points, matrix.ColorWhite())
	w.instance, _ = addWireDrawing(h, mesh, nil, color)
	w.drawn = append(w.drawn, w.points...)
}

func (w *audioWire) line(a, b matrix.Vec2, y matrix.Float) {
	w.points = append(w.points, matrix.Vec3{a[0], y, a[1]}, matrix.Vec3{b[0], y, b[1]})
}

func (w *audioWire) ring(p matrix.Vec2, y, radius matrix.Float) {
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

func (g *audioGizmo) preview(e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	g.outline.points = g.outline.points[:0]
	if e.IsDeleted() || d.Gen.RegisterKey != soundKey || !g.manager.AudioMarkersVisible() {
		return
	}
	radius, _ := d.FieldValueByName("Radius").(float32)
	if radius <= 0 {
		return
	}
	v := e.Transform.WorldPosition()
	// Playback uses a world-space radius, independent of actor scale.
	g.outline.ring(matrix.Vec2{v[0], v[2]}, v[1], matrix.Float(radius))
	equator := g.outline.points
	for _, q := range equator {
		g.outline.points = append(g.outline.points, matrix.Vec3{q[0], v[1] + q[2] - v[2], v[2]})
	}
	for _, q := range equator {
		g.outline.points = append(g.outline.points, matrix.Vec3{v[0], v[1] + q[0] - v[0], q[2]})
	}
}
