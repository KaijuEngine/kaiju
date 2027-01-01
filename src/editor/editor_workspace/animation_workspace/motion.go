package animation_workspace

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"kaijuengine.com/editor/authoring"
	tools "kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// The path and the two onion skins belong to the preview. Only releasing
// a dragged handle writes the corresponding local translation keys.
type motionView struct {
	path, ghosts bool
	point        matrix.Vec3
	overlay      tools.ViewportOverlay
	node         *previewNode
	plan         *animation.Plan
	sample       func(float64) matrix.Mat4
	arc          motionArc
	skins        [2]*shader_data_registry.ShaderDataUnlit
	drag         motionDrag
	speedText    string
}

func (v *motionView) clear() {
	v.overlay.Hide()
	for i, skin := range v.skins {
		if skin != nil {
			skin.Destroy()
			v.skins[i] = nil
		}
	}
	v.node, v.sample, v.plan = nil, nil, nil
	v.arc = motionArc{}
	v.drag = motionDrag{}
}

func (w *Workspace) motionFuncs() map[string]func(*document.Element) {
	m := &w.preview.motion
	return map[string]func(*document.Element){
		"motionPath": func(*document.Element) {
			m.path = !m.path
			w.changed()
			if m.path {
				w.message(w.messages().Label("editor.anim.dragAPathDotToKeyIts", "Drag a path dot to key its pose. Shift-click to pick a point under the gizmo."))
			}
		},
		"motionGhost": func(*document.Element) { m.ghosts = !m.ghosts; w.changed() },
		"motionPoint": func(*document.Element) {
			var point matrix.Vec3
			for i, id := range []string{"pointX", "pointY", "pointZ"} {
				v, err := animParse(w.el(id).UI.ToInput().Text())
				if err != nil || math.Abs(v) > math.MaxFloat32 {
					w.message(w.messages().Label("editor.anim.enterAFiniteLocalPoint", "Enter a finite local point"))
					w.changed()
					return
				}
				point[i] = matrix.Float(v)
			}
			m.point = point
			m.path = true
			w.changed()
		},
	}
}

func (w *Workspace) refreshMotion() {
	m := &w.preview.motion
	for id, on := range map[string]bool{"motionPath": m.path, "motionGhost": m.ghosts} {
		classes := []string{"hint"}
		if on {
			classes = append(classes, "active")
		}
		w.Doc.SetElementClassesWithoutApply(w.el(id), classes...)
	}
	for i, id := range []string{"pointX", "pointY", "pointZ"} {
		w.setInput(id, strconv.FormatFloat(float64(m.point[i]), 'g', -1, 32))
	}
	if !m.path && !m.ghosts || w.currentTarget() == nil || w.currentTarget().ID == "" {
		m.clear()
		w.motionReadout("—")
	}
}
func (w *Workspace) motionReadout(text string) {
	m := &w.preview.motion
	if text != m.speedText {
		m.speedText = text
		w.el("motionSpeed").InnerLabel().SetText(text)
	}
}

type motionSample struct {
	at        float64
	world     matrix.Vec3
	speed     matrix.Float
	key, tick bool
}
type motionArc struct {
	point   matrix.Vec3
	samples []motionSample
	keys    []float64
	peak    matrix.Float
}

// Probe only the channels in the selected object's parent chain. The path
// has uniform time ticks plus exact key times, even between frame numbers.
// Keep the paint and pick workloads bounded for dense imported clips.
func buildArc(model authoring.AnimationView, chain map[string]bool, point matrix.Vec3, sample func(float64) matrix.Mat4) motionArc {
	c := model.Clip()
	arc := motionArc{point: point}
	for i, ch := range c.Tracks {
		if ch.Component != "" || !model.Enabled(i) || !chain[ch.Target] {
			continue
		}
		for _, k := range ch.Keys {
			arc.keys = append(arc.keys, k.Time)
		}
	}
	slices.Sort(arc.keys)
	arc.keys = slices.Compact(arc.keys)
	steps := max(48, min(384, int(math.Ceil(c.Duration*c.FPS))))
	steps = (steps + 23) / 24 * 24
	times := map[float64]motionSample{}
	for i := 0; i <= steps; i++ {
		t := c.Duration * float64(i) / float64(steps)
		if i == steps {
			t = c.Duration
		}
		times[t] = motionSample{at: t, tick: i%(steps/24) == 0}
	}
	stride := max(1, (len(arc.keys)+255)/256)
	for i, t := range arc.keys {
		if i%stride != 0 && i != len(arc.keys)-1 {
			continue
		}
		s := times[t]
		s.at, s.key = t, true
		times[t] = s
	}
	for _, s := range times {
		arc.samples = append(arc.samples, s)
	}
	slices.SortFunc(arc.samples, func(a, b motionSample) int {
		if a.at < b.at {
			return -1
		}
		if a.at > b.at {
			return 1
		}
		return 0
	})
	for i := range arc.samples {
		s := &arc.samples[i]
		s.world = sample(s.at).TransformPoint(point)
		if i > 0 {
			prev := arc.samples[i-1]
			if dt := s.at - prev.at; dt > 1e-9 {
				s.speed = s.world.Subtract(prev.world).Length() / matrix.Float(dt)
				arc.peak = max(arc.peak, s.speed)
			}
		}
	}
	return arc
}

func (m *motionView) speed(at, duration, fps float64) matrix.Float {
	dt := min(.5/fps, duration*.01)
	a, b := max(0, at-dt), min(duration, at+dt)
	if b <= a {
		return 0
	}
	x, y := m.sample(a).TransformPoint(m.point), m.sample(b).TransformPoint(m.point)
	return y.Subtract(x).Length() / matrix.Float(b-a)
}

func (a *motionArc) neighbors(at float64) [2]float64 {
	out := [2]float64{-1, -1}
	i, exact := slices.BinarySearch(a.keys, at)
	if i > 0 {
		out[0] = a.keys[i-1]
	}
	if exact {
		i++
	}
	if i < len(a.keys) {
		out[1] = a.keys[i]
	}
	return out
}

func (w *Workspace) prepareMotion(t *Target, n *previewNode) bool {
	m := &w.preview.motion
	if m.node != n {
		m.clear()
		m.node = n
	}
	view := w.timelineView()
	if m.plan != view.Plan() || m.arc.point != m.point {
		m.plan = view.Plan()
		m.drag = motionDrag{}
		var err error
		m.sample, err = w.stageDocument().AnimationProbeMatrix(view, w.links, t.Slot)
		if err != nil {
			m.arc.point = m.point
			w.fail(err)
			return false
		}
		chain := map[string]bool{}
		for parent := &n.tr; parent != nil; parent = parent.Parent() {
			for slot, node := range w.preview.slots {
				if node != nil && &node.tr == parent {
					chain[slot] = true
				}
			}
		}
		m.arc = buildArc(view, chain, m.point, m.sample)
	}
	if m.sample == nil {
		return false
	}
	if m.ghosts && n.mesh != nil && m.skins[0] == nil {
		if err := w.makeGhosts(n.mesh); err != nil {
			w.fail(err)
			m.ghosts = false
			w.changed()
		}
	}
	return true
}

var ghostColors = [2]matrix.Color{{.22, .75, 1, .28}, {1, .52, .15, .28}}

func (w *Workspace) makeGhosts(mesh *rendering.Mesh) error {
	material, err := w.Host.MaterialCache().Material(assets.MaterialDefinitionUnlitTransparent)
	if err != nil {
		return err
	}
	white, err := w.Host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		return err
	}
	mat := material.CreateInstance([]*rendering.Texture{white})
	for i, c := range ghostColors {
		sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
		sd.Color = c
		sd.UVs = matrix.Vec4{0, 0, 1, 1}
		w.Host.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: mesh, ShaderData: sd, Layer: rendering.RenderLayerEditor})
		w.preview.motion.skins[i] = sd
	}
	return nil
}

func (w *Workspace) updateMotion(active bool) bool {
	m := &w.preview.motion
	t := w.currentTarget()
	if !m.path && !m.ghosts || t == nil || t.ID == "" {
		if m.node != nil {
			m.clear()
		}
		return false
	}
	n := w.preview.slots[t.Slot]
	if n == nil || !w.prepareMotion(t, n) {
		return false
	}
	clip := w.model.Clip()
	w.motionReadout(fmt.Sprintf("%.3g u/s", m.speed(w.time, clip.Duration, clip.FPS)))
	return w.drawMotion(active)
}
