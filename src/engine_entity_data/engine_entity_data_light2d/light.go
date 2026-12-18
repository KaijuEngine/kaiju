// Package engine_entity_data_light2d binds Stage lights and shadow casters
// to opt-in 2D material graphs. It has no dependency on simulation.
package engine_entity_data_light2d

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type Light2DEntityData struct {
	Kind      string       `default:"point" tip:"Global, point, cone or polygon. A cone faces local +X. Polygon uses Shape 2D on this entity."`
	Color     matrix.Color `default:"1,1,1,1" tip:"Light color. Alpha multiplies intensity."`
	Intensity matrix.Float `default:"1" tip:"Linear light strength on lit sprite materials."`
	Radius    matrix.Float `default:"5" tip:"Point and cone reach in world units."`
	Height    matrix.Float `default:"2" tip:"Light height above the XY plane for normal mapping."`
	Angle     matrix.Float `default:"60" tip:"Full cone angle in degrees, from 0 to 360."`
	Layers    string       `tip:"Sorting layer numbers, separated by commas. Empty affects all layers."`
	Shadows   bool         `tip:"Block local light with Shape 2D occluders."`
	Softness  matrix.Float `tip:"Emitter half-width in world units. Zero gives hard shadows."`
}

type Occluder2DEntityData struct {
	Layers  string       `tip:"Sorting layers receiving this shadow. Empty affects all layers."`
	Opacity matrix.Float `default:"1" clamp:"1,0,1" tip:"Fraction of the light blocked by the attached Shape 2D."`
}

func init() {
	engine.RegisterEntityData(Light2DEntityData{})
	engine.RegisterEntityData(Occluder2DEntityData{})
}
func BindingKey() string         { return pod.QualifiedNameForLayout(Light2DEntityData{}) }
func OccluderBindingKey() string { return pod.QualifiedNameForLayout(Occluder2DEntityData{}) }
func (Light2DEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhaseDefault + 10
}
func (Occluder2DEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhaseDefault + 10
}

func parseLayers(text string) ([]int32, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var out []int32
	for v := range strings.SplitSeq(text, ",") {
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("sorting layer %q must be an integer", v)
		}
		out = append(out, int32(n))
	}
	return out, nil
}

func finite(x matrix.Float) bool { return !matrix.IsNaN(x) && !matrix.IsInf(x, 0) }

type Source struct {
	value rendering.Light2D
	local []matrix.Vec2
}

func (s *Source) setShape(d *shape.ShapeEntityData, polygon bool) error {
	if d == nil {
		if polygon {
			return errors.New("polygon light2d requires shape2d")
		}
		return errors.New("occluder2d requires shape2d")
	}
	region, err := d.Shape()
	if err != nil {
		return err
	}
	if polygon && region.Kind != "polygon" {
		return errors.New("polygon light2d requires a polygon shape2d")
	}
	s.local = region.Outline(32)
	s.value.Closed = region.Closed()
	s.value.Points = make([]matrix.Vec2, len(s.local))
	return nil
}

func (d Light2DEntityData) Source(region *shape.ShapeEntityData) (Source, error) {
	var src Source
	switch d.Kind {
	case "global", "point", "cone":
	case "polygon":
		if err := src.setShape(region, true); err != nil {
			return src, err
		}
	default:
		return src, fmt.Errorf("invalid light2d kind %q", d.Kind)
	}
	for _, v := range d.Color {
		if v < 0 || v > 1 || !finite(v) {
			return src, errors.New("light2d color must be between zero and one")
		}
	}
	if !finite(d.Intensity) || d.Intensity < 0 {
		return src, errors.New("light2d intensity must be nonnegative")
	}
	if !finite(d.Radius) || ((d.Kind == "point" || d.Kind == "cone") && d.Radius <= 0) {
		return src, errors.New("point and cone lights require a positive radius")
	}
	if !finite(d.Height) || d.Kind != "global" && d.Height <= 0 {
		return src, errors.New("local lights require positive height")
	}
	if !finite(d.Angle) || d.Kind == "cone" && (d.Angle <= 0 || d.Angle > 360) {
		return src, errors.New("cone angle must be greater than zero and at most 360 degrees")
	}
	if !finite(d.Softness) || d.Softness < 0 {
		return src, errors.New("shadow softness must be nonnegative")
	}
	layers, err := parseLayers(d.Layers)
	if err != nil {
		return src, err
	}
	v := &src.value
	v.Kind, v.Layers = d.Kind, layers
	v.Color = matrix.Vec3{d.Color[0], d.Color[1], d.Color[2]}.Scale(d.Intensity * d.Color[3])
	v.Radius, v.Height, v.ConeCos = d.Radius, d.Height, matrix.Cos(matrix.Deg2Rad(d.Angle*.5))
	v.Shadows, v.Softness = d.Shadows, d.Softness
	return src, nil
}

func (d Occluder2DEntityData) Source(region *shape.ShapeEntityData) (Source, error) {
	var src Source
	if !finite(d.Opacity) || d.Opacity < 0 || d.Opacity > 1 {
		return src, errors.New("occluder2d opacity must be between zero and one")
	}
	layers, err := parseLayers(d.Layers)
	if err != nil {
		return src, err
	}
	src.value.Kind, src.value.Opacity, src.value.Layers = "occluder", d.Opacity, layers
	err = src.setShape(region, false)
	return src, err
}

func Validate(light *Light2DEntityData, caster *Occluder2DEntityData, region *shape.ShapeEntityData) error {
	if light != nil {
		if _, err := light.Source(region); err != nil {
			return err
		}
	}
	if caster != nil {
		if _, err := caster.Source(region); err != nil {
			return err
		}
	}
	return nil
}

// Read uses the current world transform. The points belong to the source
// until its next read, and are copied into the frame's storage buffer.
func (s *Source) Read(world matrix.Mat4) rendering.Light2D {
	v := s.value
	v.Position = world.ExtractPosition().AsVec2()
	if v.Kind == "cone" {
		dir := matrix.Mat4MultiplyVec4(world, matrix.Vec4{1, 0, 0, 0})
		v.Direction = matrix.Vec2{dir[0], dir[1]}.Normal()
	}
	for i, p := range s.local {
		v.Points[i] = world.TransformPoint(p.AsVec3()).AsVec2()
	}
	return v
}

func (d Light2DEntityData) Init(e *engine.Entity, h *engine.Host) {
	src, err := d.Source(shape.ShapeFor(e))
	attach(e, h, src, err, false)
}
func (d Occluder2DEntityData) Init(e *engine.Entity, h *engine.Host) {
	src, err := d.Source(shape.ShapeFor(e))
	attach(e, h, src, err, true)
}
func attach(e *engine.Entity, h *engine.Host, src Source, err error, caster bool) {
	if err != nil {
		slog.Error("loading 2D illumination", "entity", e.Name(), "error", err)
		return
	}
	release := h.Lights2D().Attach(string(e.Id()), caster, func() (rendering.Light2D, bool) {
		if e.IsDestroyed() || !e.IsActive() {
			return rendering.Light2D{}, false
		}
		return src.Read(e.Transform.WorldMatrix()), true
	})
	e.OnDestroy.Add(release)
}
