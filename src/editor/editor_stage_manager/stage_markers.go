package editor_stage_manager

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Markers are independent of the mesh. A light binding on a mesh must leave
// its BVH, selection bounds, and geometry picking drawing intact.
type stageMarker struct {
	*markers.Marker
	kind markers.Kind
}

type stageMarkers struct {
	byEntity map[*StageEntity][]stageMarker
	display  rendering.ViewportMarkers
	hovered  *StageEntity
}

func markerPickID(e *StageEntity) uint32 {
	if e.IsLocked() {
		return 0
	}
	return e.PickID
}

func (m *StageManager) AttachMarker(e *StageEntity, kind markers.Kind) {
	s := &m.markers
	for _, icon := range s.byEntity[e] {
		if icon.kind == kind {
			return
		}
	}
	icon := markers.AttachEditor(m.host, &e.Entity, kind, m.AssignPickID(e))
	if icon == nil {
		return
	}
	icon.SetDisplay(s.display)
	icon.SetPickID(markerPickID(e))
	icon.SetSelected(m.IsSelected(e))
	if s.byEntity == nil {
		s.byEntity = make(map[*StageEntity][]stageMarker)
	}
	s.byEntity[e] = append(s.byEntity[e], stageMarker{icon, kind})
}

func (m *StageManager) DetachMarker(e *StageEntity, kind markers.Kind) {
	s := &m.markers
	icons := s.byEntity[e]
	for i, icon := range icons {
		if icon.kind == kind {
			icon.Destroy()
			if len(icons) == 1 {
				delete(s.byEntity, e)
				if s.hovered == e {
					s.hovered = nil
				}
			} else {
				s.byEntity[e] = slices.Delete(icons, i, i+1)
			}
			return
		}
	}
}

func (s *stageMarkers) clear() {
	for _, icons := range s.byEntity {
		for _, icon := range icons {
			icon.Destroy()
		}
	}
	clear(s.byEntity)
	s.hovered = nil
}

// SetMarkerDisplay converts logical pixels once for both marker rendering
// and pointer tests. The picking view has no editor-layer visibility mask.
func (m *StageManager) SetMarkerDisplay(d rendering.ViewportDisplay) {
	next := d.Markers
	next.Enabled = d.Helpers && next.Enabled
	if m.host != nil && m.host.Window != nil {
		next.Size = m.host.Window.ScalePixels(next.Size)
	}
	s := &m.markers
	if s.display == next {
		return
	}
	s.display = next
	m.HoverMarker(nil)
	for _, icons := range s.byEntity {
		for _, icon := range icons {
			icon.SetDisplay(next)
		}
	}
}

func (m *StageManager) HoverMarker(e *StageEntity) {
	s := &m.markers
	if s.hovered != e {
		for _, icon := range s.byEntity[s.hovered] {
			icon.SetHovered(false)
		}
		for _, icon := range s.byEntity[e] {
			icon.SetHovered(true)
		}
		s.hovered = e
	}
}

func (m *StageManager) AudioMarkersVisible() bool {
	return markers.Enabled(markers.Sound, m.markers.display)
}

// AudioMarkerStack resolves coincident anchors on demand instead of moving
// global sounds away from their authored position. Return one row per actor.
func (m *StageManager) AudioMarkerStack(anchor *StageEntity) []*StageEntity {
	if anchor == nil || !m.AudioMarkersVisible() {
		return nil
	}
	hasAudio := func(e *StageEntity) bool {
		for _, icon := range m.markers.byEntity[e] {
			if icon.kind == markers.Sound || icon.kind == markers.Music {
				return true
			}
		}
		return false
	}
	if !hasAudio(anchor) {
		return nil
	}
	var stack []*StageEntity
	pos := anchor.Transform.WorldPosition()
	for e := range m.markers.byEntity {
		if !e.IsDeleted() && !e.IsDestroyed() && !e.IsLocked() && e.IsActive() && hasAudio(e) && e.Transform.WorldPosition().Equals(pos) {
			stack = append(stack, e)
		}
	}
	slices.SortFunc(stack, func(a, b *StageEntity) int {
		return cmp.Or(cmp.Compare(a.Name(), b.Name()), cmp.Compare(a.PickID, b.PickID))
	})
	return stack
}

// MarkerAtPoint uses the same atlas coverage as the picking pass. Hovering
// needs no GPU readback, and only a hit in occluded mode needs a scene ray.
// point is local to the pane, measured from its top left.
func (m *StageManager) MarkerAtPoint(cam cameras.Camera, point matrix.Vec2) *StageEntity {
	s := &m.markers
	d := s.display
	if !d.Enabled || len(s.byEntity) == 0 || cam == nil {
		return nil
	}
	view, proj, viewport := cam.View(), cam.Projection(), cam.Viewport()
	var nearest *StageEntity
	bestZ := float32(1)
	for e, icons := range s.byEntity {
		if !e.IsActive() || e.IsDeleted() || e.IsLocked() || e.IsDestroyed() {
			continue
		}
		screen, ok := matrix.Mat4ToScreenSpace(e.Transform.WorldPosition(), view, proj, viewport)
		if !ok || screen.Z() < 0 || screen.Z() > matrix.Float(bestZ) {
			continue
		}
		offset := point.Subtract(screen.AsVec2())
		if matrix.Abs(offset.X()) > matrix.Float(d.Size)*matrix.Float(.675) || matrix.Abs(offset.Y()) > matrix.Float(d.Size)*matrix.Float(.675) {
			continue
		}
		for _, icon := range icons {
			if markers.Enabled(icon.kind, d) && markers.HitSelected(icon.kind, offset, d.Size, m.IsSelected(e)) {
				if nearest == nil || screen.Z() < matrix.Float(bestZ) || e.PickID < nearest.PickID {
					nearest, bestZ = e, float32(screen.Z())
				}
				break
			}
		}
	}
	if nearest != nil && d.Occlusion == "occluded" && m.worldBVH != nil {
		// Perspective rays use a bottom-left origin. Orthographic rays
		// start at the cursor's position on the camera plane.
		if !cam.IsOrthographic() {
			point[1] = viewport.W() - point.Y()
		}
		if _, hit, ok := m.worldBVH.RayIntersect(cam.RayCast(point), matrix.Float(cam.FarPlane())); ok {
			if front, ok := matrix.Mat4ToScreenSpace(hit, view, proj, viewport); ok && front.Z() < matrix.Float(bestZ) {
				return nil
			}
		}
	}
	return nearest
}
