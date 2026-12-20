// Package markers attaches screen-sized icons to world positions. Ordinary
// sprites and particles still participate in lighting and atmosphere.
package markers

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/markers/icons"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type Kind uint8

const (
	Light Kind = iota
	Camera
	Effect
	Pin
	Sound
	Music
)

type Marker struct {
	entity                        *engine.Entity
	draw, pick                    *shader_data_registry.ShaderDataWorldMarker
	activate, deactivate, destroy events.Id
	enabled, active               bool
}

// Attach adds a game marker. All markers on one layer share an instanced quad
// and an atlas. Only translation is taken from the entity's world transform.
func Attach(host *engine.Host, entity *engine.Entity, kind Kind) (*Marker, error) {
	return attach(host, entity, kind, rendering.RenderLayerWorld, 0)
}

// AttachEditor puts a helper on the editor layer. A zero ID omits the picking
// draw entirely for headless preview captures.
func AttachEditor(host *engine.Host, entity *engine.Entity, kind Kind, pickID uint32) *Marker {
	m, err := attach(host, entity, kind, rendering.RenderLayerEditor, pickID)
	if err != nil {
		slog.Error("attaching editor marker", "error", err)
	}
	return m
}

func attach(host *engine.Host, entity *engine.Entity, kind Kind, layer rendering.RenderLayerMask, id uint32) (*Marker, error) {
	if int(kind) >= icons.Count || host == nil || entity == nil || entity.IsDestroyed() {
		return nil, fmt.Errorf("invalid marker anchor or kind %d", kind)
	}
	// The overlay reads the current view's depth, even for an empty stage.
	base, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		return nil, err
	}
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionWorldMarker)
	if err != nil {
		return nil, err
	}
	var pick *rendering.Material
	if id != 0 {
		pick, err = host.MaterialCache().Material(assets.MaterialDefinitionMarkerPick)
		if err != nil {
			return nil, err
		}
	}
	host.Drawings.RequireWorldPass(base)
	mesh := rendering.NewMeshQuad(host.MeshCache())
	add := func(material *rendering.Material, layer rendering.RenderLayerMask) *shader_data_registry.ShaderDataWorldMarker {
		sd := &shader_data_registry.ShaderDataWorldMarker{
			ShaderDataBase: rendering.NewShaderDataBase(),
			Color:          matrix.ColorWhite(), Style: matrix.Vec4{matrix.Float(kind), 24, 1, 0}, PickID: id,
		}
		host.Drawings.AddDrawing(rendering.Drawing{Material: material, Mesh: mesh, ShaderData: sd,
			Transform: &entity.Transform, Layer: layer})
		return sd
	}
	m := &Marker{draw: add(mat, layer), enabled: true, active: true}
	if pick != nil {
		m.pick = add(pick, rendering.RenderLayerEditorPicking)
	}
	m.bind(entity)
	return m, nil
}

func (m *Marker) bind(e *engine.Entity) {
	m.entity = e
	m.activate = e.OnActivate.Add(m.refresh)
	m.deactivate = e.OnDeactivate.Add(m.refresh)
	m.destroy = e.OnDestroy.Add(m.release)
	m.refresh()
}

func (m *Marker) refresh() {
	if m == nil || m.entity == nil {
		return
	}
	if m.enabled && m.active && m.entity.IsActive() {
		m.draw.Activate()
	} else {
		m.draw.Deactivate()
	}
	if m.pick != nil {
		m.pick.Style, m.pick.Color = m.draw.Style, m.draw.Color
		if m.enabled && m.active && m.entity.IsActive() && m.pick.PickID != 0 {
			m.pick.Activate()
		} else {
			m.pick.Deactivate()
		}
	}
}

func (m *Marker) Activate() {
	if m != nil {
		m.active = true
		m.refresh()
	}
}
func (m *Marker) Deactivate() {
	if m != nil {
		m.active = false
		m.refresh()
	}
}

// Destroy detaches a marker early. Destroying the anchor also releases it.
func (m *Marker) Destroy() {
	if m == nil || m.entity == nil {
		return
	}
	e := m.entity
	if !e.IsDestroyed() {
		e.OnActivate.Remove(m.activate)
		e.OnDeactivate.Remove(m.deactivate)
		e.OnDestroy.Remove(m.destroy)
	}
	m.release()
}

func (m *Marker) release() {
	m.entity = nil
	m.draw.Destroy()
	if m.pick != nil {
		m.pick.Destroy()
	}
}

func (m *Marker) SetPickID(id uint32) {
	if m != nil && m.pick != nil && m.pick.PickID != id {
		m.pick.PickID = id
		m.refresh()
	}
}

func (m *Marker) SetColor(color matrix.Color) {
	if m != nil {
		m.draw.Color = color
		m.refresh()
	}
}

// SetSize takes physical pixels, independent of camera zoom.
func (m *Marker) SetSize(pixels float32) {
	if m != nil && pixels > 0 && pixels <= 4096 {
		m.draw.Style[1] = matrix.Float(pixels)
		m.refresh()
	}
}

func (m *Marker) SetOcclusion(mode string) {
	if m == nil {
		return
	}
	switch mode {
	case "visible":
		m.draw.Style[2] = 0
	case "ghost":
		m.draw.Style[2] = 1
	case "occluded":
		m.draw.Style[2] = 2
	default:
		return
	}
	m.refresh()
}

func (m *Marker) SetSelected(on bool) { m.setFlag(1, on) }
func (m *Marker) SetHovered(on bool)  { m.setFlag(2, on) }
func (m *Marker) setFlag(bit int, on bool) {
	if m == nil {
		return
	}
	state := int(m.draw.Style[3]) &^ bit
	if on {
		state |= bit
	}
	m.draw.Style[3] = matrix.Float(state)
	m.refresh()
}

// SetDisplay applies the viewport's category filters. Callers scale Size to
// the pane's pixel density before applying it.
func (m *Marker) SetDisplay(d rendering.ViewportMarkers) {
	if m == nil {
		return
	}
	m.enabled = Enabled(Kind(m.draw.Style[0]), d)
	m.SetSize(d.Size)
	m.SetOcclusion(d.Occlusion)
}

func Enabled(kind Kind, d rendering.ViewportMarkers) bool {
	return d.Enabled && int(kind) < icons.Count && [icons.Count]bool{d.Lights, d.Cameras, d.Effects, true, d.Audio, d.Audio}[kind]
}

// Hit uses the same silhouette and outline as the GPU pick shader. Offset is
// measured in pixels from the projected anchor, with positive Y down.
func Hit(kind Kind, offset matrix.Vec2, size float32) bool {
	return HitSelected(kind, offset, size, false)
}

func HitSelected(kind Kind, offset matrix.Vec2, size float32, selected bool) bool {
	if size <= 0 || int(kind) >= icons.Count {
		return false
	}
	if selected && matrix.Abs(offset.Length()-matrix.Float(size*.55)) <= matrix.Float(max(.8, size*.035)) {
		return true
	}
	scale := float64(size) / 24
	x, y := float64(offset.X())/scale+12, float64(offset.Y())/scale+12
	return x >= 0 && x < 24 && y >= 0 && y < 24 &&
		icons.Distance(int(kind), x, y)*scale >= -max(1.0, scale)
}
