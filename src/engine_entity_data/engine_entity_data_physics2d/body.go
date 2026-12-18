// Package engine_entity_data_physics2d connects a Stage shape to the fixed XY solver.
package engine_entity_data_physics2d

import (
	"errors"
	"log/slog"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/engine/systems/shape2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

type BodyEntityData struct {
	Kind         string       `default:"static" tip:"Static stays fixed. Kinematic follows velocity. Dynamic responds to gravity and collisions."`
	Layer        uint32       `default:"1" tip:"Collision layer bits for this body. Use powers of two for distinct layers."`
	Mask         uint32       `default:"4294967295" tip:"Only interact with bodies on these layer bits. Zero ignores all layers."`
	Trigger      bool         `tip:"Report overlaps without blocking movement."`
	OneWay       bool         `tip:"Block only downward approaches to upward-facing surfaces."`
	GravityScale matrix.Float `default:"1" tip:"Dynamic gravity multiplier. Zero disables gravity on this body."`
	Mass         matrix.Float `default:"1" tip:"Relative mass for dynamic contacts."`
	Friction     matrix.Float `default:"0.3" tip:"Sliding resistance. Zero keeps tangential velocity."`
	Restitution  matrix.Float `tip:"Bounce from zero to one."`
	Velocity     matrix.Vec2  `tip:"Starting velocity in world units per second for moving bodies."`
}

func init()              { engine.RegisterEntityData(BodyEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(BodyEntityData{}) }
func (BodyEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhaseDefault + 10
}

func (d BodyEntityData) Settings() physics2d.Settings {
	return physics2d.Settings{Kind: d.Kind, Layer: d.Layer, Mask: d.Mask, Trigger: d.Trigger, OneWay: d.OneWay, GravityScale: d.GravityScale, Mass: d.Mass, Friction: d.Friction, Restitution: d.Restitution, Velocity: d.Velocity}
}

func (d BodyEntityData) Validate() error { return d.Settings().Validate() }
func (d BodyEntityData) ValidateShape(s shape2d.Shape) error {
	if err := d.Validate(); err != nil {
		return err
	}
	if err := s.Validate(); err != nil {
		return err
	}
	b := physics2d.Body{Settings: d.Settings()}
	return b.Replace([]physics2d.Contour{{Points: s.Outline(32), Closed: s.Closed()}})
}

func outline(s shape2d.Shape, world matrix.Mat4) ([]physics2d.Contour, error) {
	// Use directions (w=0) to keep translation out of small edge lengths.
	right := matrix.Mat4MultiplyVec4(world, matrix.Vec4{1, 0, 0, 0})
	up := matrix.Mat4MultiplyVec4(world, matrix.Vec4{0, 1, 0, 0})
	x, y := matrix.Vec2{right[0], right[1]}, matrix.Vec2{up[0], up[1]}
	det := x[0]*y[1] - x[1]*y[0]
	if det == 0 {
		return nil, errors.New("2D body has a singular XY transform")
	}
	points := s.Outline(32)
	for i, p := range points {
		points[i] = x.Scale(p[0]).Add(y.Scale(p[1]))
	}
	if s.Closed() && det < 0 {
		slices.Reverse(points)
	}
	return []physics2d.Contour{{Points: points, Closed: s.Closed()}}, nil
}

func (d BodyEntityData) Init(e *engine.Entity, h *engine.Host) {
	if err := d.attach(e, h); err != nil {
		slog.Error("initializing 2D body", "entity", e.Name(), "error", err)
	}
}
func (d BodyEntityData) attach(e *engine.Entity, h *engine.Host) error {
	source := shape.ShapeFor(e)
	if source == nil {
		return errors.New("2D body requires a Shape2D component on the same entity")
	}
	s, err := source.Shape()
	if err != nil {
		return err
	}
	world := e.Transform.WorldMatrix()
	contours, err := outline(s, world)
	if err != nil {
		return err
	}
	w, id := h.Physics2D(), string(e.Id())
	b, err := w.Add(id, d.Settings(), contours)
	if err != nil {
		return err
	}
	b.Position = world.ExtractPosition().AsVec2()
	b.Enabled = e.IsActive()
	previous := b.Position
	b.BeforeStep = func() {
		if e.IsDestroyed() {
			b.Enabled = false
			return
		}
		current := e.Transform.WorldMatrix()
		pos := current.ExtractPosition().AsVec2()
		if pos != previous {
			b.Position = pos
		}
		previous = pos
		// Translation does not change the local contour. Rotation, scale and
		// shear inherited from a parent do require a refresh.
		if current.Right() != world.Right() || current.Up() != world.Up() {
			contours, err := outline(s, current)
			if err == nil {
				err = b.Replace(contours)
			}
			if err != nil {
				slog.Warn("updating 2D body", "entity", id, "error", err)
				b.Enabled = false
			} else {
				b.Enabled = e.IsActive()
			}
			world = current
		}
	}
	b.AfterStep = func() {
		if b.Position != previous {
			e.Transform.SetWorldPosition(matrix.Vec3{b.Position[0], b.Position[1], e.Transform.WorldPosition()[2]})
			previous = e.Transform.WorldPosition().AsVec2()
		}
	}
	e.OnActivate.Add(func() { b.Enabled = true })
	e.OnDeactivate.Add(func() { b.Enabled = false })
	e.OnDestroy.Add(func() {
		if w.Body(id) == b {
			w.Remove(id)
		}
	})
	return nil
}
