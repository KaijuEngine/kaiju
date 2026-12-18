// Package engine_entity_data_shape2d binds editable 2D shapes independently
// of physics. A shape can also supply geometry to a body on the same entity.
package engine_entity_data_shape2d

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/matrix"
)

type ShapeEntityData struct {
	Kind     string       `default:"rectangle" tip:"Rectangle, circle, capsule, polygon, edge or chain. Use the Shape tool for handles."`
	Center   matrix.Vec2  `tip:"Offset from the entity origin in local units."`
	Size     matrix.Vec2  `default:"1,1" tip:"Rectangle width and height."`
	Radius   matrix.Float `default:"0.5" tip:"Circle or capsule radius."`
	Height   matrix.Float `default:"2" tip:"Full upright capsule height, including both caps."`
	Points   string       `tip:"Polygon, edge or chain points relative to Center, for example [[0,0],[1,0],[0,1]]."`
	Priority int32        `tip:"Higher values win overlapping hits. Equal values use entity ID."`
}

func init()              { engine.RegisterEntityData(ShapeEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(ShapeEntityData{}) }

func FromShape(s shape2d.Shape) ShapeEntityData {
	d := ShapeEntityData{Kind: s.Kind, Center: s.Center, Size: s.Size, Radius: s.Radius, Height: s.Height}
	if len(s.Points) > 0 {
		raw, _ := json.Marshal(s.Points)
		d.Points = string(raw)
	}
	return d
}

func (d ShapeEntityData) Shape() (shape2d.Shape, error) {
	s := shape2d.Shape{Kind: d.Kind, Center: d.Center, Size: d.Size, Radius: d.Radius, Height: d.Height}
	if s.Kind == "" {
		s.Kind = "rectangle"
		if s.Size == (matrix.Vec2{}) {
			s.Size = matrix.Vec2{1, 1}
		}
	}
	if d.Points != "" {
		var values [][]*matrix.Float
		if err := json.Unmarshal([]byte(d.Points), &values); err != nil || values == nil {
			return s, errors.New("shape points must be a JSON list of [x,y] pairs")
		}
		for i, v := range values {
			if len(v) != 2 || v[0] == nil || v[1] == nil {
				return s, fmt.Errorf("shape point %d needs exactly two numbers", i+1)
			}
			s.Points = append(s.Points, matrix.Vec2{*v[0], *v[1]})
		}
	}
	return s, s.Validate()
}

func (d ShapeEntityData) Validate() error { _, err := d.Shape(); return err }

func (d ShapeEntityData) Instance(id string, world matrix.Mat4) (shape2d.Instance, error) {
	s, err := d.Shape()
	return shape2d.Instance{ID: id, Shape: s, World: world, Priority: d.Priority}, err
}

// Keep the validated contour separately from serialized component data.
// Point queries should not parse JSON or repeat path intersection checks.
type runtimeShape struct {
	settings, source ShapeEntityData
	geometry         shape2d.Shape
}

func (d ShapeEntityData) Init(e *engine.Entity, _ *engine.Host) {
	s, err := d.Shape()
	if err != nil {
		slog.Error("invalid 2D shape", "entity", e.Name(), "error", err)
		return
	}
	e.AddNamedData(BindingKey(), &runtimeShape{settings: d, source: d, geometry: s})
}

func attached(e *engine.Entity) *runtimeShape {
	if e != nil {
		for _, value := range e.NamedData(BindingKey()) {
			if d, ok := value.(*runtimeShape); ok {
				return d
			}
		}
	}
	return nil
}

func ShapeFor(e *engine.Entity) *ShapeEntityData {
	if s := attached(e); s != nil {
		return &s.settings
	}
	return nil
}

// Instances returns active, registered Stage shapes on the host thread.
// Treat the shared point slices as read-only.
func Instances(h *engine.Host) []shape2d.Instance {
	var out []shape2d.Instance
	for _, id := range h.EntityIDs() {
		e := h.EntityById(id)
		if e == nil || e.IsDestroyed() || !e.IsActive() {
			continue
		}
		s := attached(e)
		if s == nil {
			continue
		}
		if s.source != s.settings {
			g, err := s.settings.Shape()
			if err != nil {
				continue
			}
			s.source, s.geometry = s.settings, g
		}
		out = append(out, shape2d.Instance{ID: string(id), World: e.Transform.WorldMatrix(), Shape: s.geometry, Priority: s.settings.Priority})
	}
	return out
}

func Pointer(h *engine.Host, tolerance matrix.Float) []shape2d.Hit {
	cam := h.Cameras.Primary.Camera
	if h.Window == nil || cam == nil {
		return nil
	}
	p, v := h.Window.Cursor.ScreenPosition(), cam.Viewport()
	if p[0] < v[0] || p[1] < v[1] || p[0] >= v[0]+v[2] || p[1] >= v[1]+v[3] {
		return nil
	}
	return shape2d.Pointer(Instances(h), cam.RayCast(p), tolerance)
}
