package rendering

import (
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// ParameterValue lists the values accepted by resolved material parameters.
type ParameterValue interface {
	matrix.Float | int32 | uint32 | bool | matrix.Color | matrix.Vec2 | matrix.Vec3 | matrix.Vec4 | matrix.Mat3 | matrix.Mat4
}

// Parameter resolves the document ID once and writes packed instance data
// directly. Handles retain their instance. Set rebinds after a shader reload,
// returning an error if the named parameter has disappeared or changed type.
type Parameter[T ParameterValue] struct {
	draw    *PropertyDrawInstance
	schema  *propertySchema
	id      string
	indices [4]int
}

// ResolveParameter type checks a field, including every column of a matrix.
// Use the returned handle for repeated updates on the game thread.
func ResolveParameter[T ParameterValue](d *PropertyDrawInstance, id string) (Parameter[T], error) {
	var p Parameter[T]
	if d == nil {
		return p, fmt.Errorf("cannot resolve %q on a nil draw", id)
	}
	p.draw, p.id = d, id
	if err := p.bind(d.source.current.Load()); err != nil {
		return Parameter[T]{}, err
	}
	return p, nil
}

func (p *Parameter[T]) bind(s *propertySchema) error {
	var zero T
	var typ string
	columns := 1
	var rgb, boolean bool
	switch any(zero).(type) {
	case matrix.Float:
		typ = "float"
	case int32:
		typ = "int"
	case uint32:
		typ = "uint"
	case bool:
		typ, boolean = "uint", true
	case matrix.Color:
		typ, rgb = "vec4", true
	case matrix.Vec2:
		typ = "vec2"
	case matrix.Vec3:
		typ = "vec3"
	case matrix.Vec4:
		typ = "vec4"
	case matrix.Mat3:
		typ, columns = "vec3", 3
	case matrix.Mat4:
		typ, columns = "vec4", 4
	}
	for column := range columns {
		id := p.id
		if columns > 1 {
			id += [...]string{"[0]", "[1]", "[2]", "[3]"}[column]
		}
		i, ok := s.byID[id]
		if !ok {
			return fmt.Errorf("unknown shader property %q", id)
		}
		field := &s.fields[i]
		if field.Boolean != boolean || field.Color != rgb || field.Type != typ && !(rgb && field.Type == "vec3") {
			return fmt.Errorf("shader property %q (%s) does not accept %T", id, field.Type, zero)
		}
		p.indices[column] = i
	}
	p.schema = s
	return nil
}

// Set checks every component before modifying any slot. The steady-state
// path has no string lookup, allocation, reflection, or shader rebuild.
func (p *Parameter[T]) Set(value T) error {
	d := p.draw
	if d == nil {
		return fmt.Errorf("uninitialized material parameter")
	}
	s := d.source.current.Load()
	if s != p.schema {
		if err := p.bind(s); err != nil {
			return err
		}
	}
	d.refresh(s)
	var words [16]uint32
	var values []matrix.Float
	columns := 1
	switch v := any(value).(type) {
	case matrix.Float:
		values = []matrix.Float{v}
	case bool:
		if v {
			words[0] = 1
		}
	case uint32:
		words[0] = v
	case int32:
		words[0] = uint32(v)
	case matrix.Color:
		for i := range propertyWidth(s.fields[p.indices[0]].Type) {
			words[i] = math.Float32bits(v[i])
			if words[i]&0x7f800000 == 0x7f800000 {
				return fmt.Errorf("%s component %d must be a finite 32-bit float", p.id, i)
			}
		}
	case matrix.Vec2:
		values = v[:]
	case matrix.Vec3:
		values = v[:]
	case matrix.Vec4:
		values = v[:]
	case matrix.Mat3:
		values, columns = v[:], 3
	case matrix.Mat4:
		values, columns = v[:], 4
	}
	for i, v := range values {
		words[i] = math.Float32bits(float32(v))
		if words[i]&0x7f800000 == 0x7f800000 {
			return fmt.Errorf("%s component %d must be a finite 32-bit float", p.id, i)
		}
	}
	for i := range columns {
		d.override(p.indices[i], words[i*columns:])
	}
	return nil
}

func (d *PropertyDrawInstance) FloatParameter(id string) (Parameter[matrix.Float], error) {
	return ResolveParameter[matrix.Float](d, id)
}

func (d *PropertyDrawInstance) SetFloat(id string, value matrix.Float) error {
	p, err := d.FloatParameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) ColorParameter(id string) (Parameter[matrix.Color], error) {
	return ResolveParameter[matrix.Color](d, id)
}

func (d *PropertyDrawInstance) SetColor(id string, value matrix.Color) error {
	p, err := d.ColorParameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) BoolParameter(id string) (Parameter[bool], error) {
	return ResolveParameter[bool](d, id)
}

func (d *PropertyDrawInstance) SetBool(id string, value bool) error {
	p, err := d.BoolParameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) IntParameter(id string) (Parameter[int32], error) {
	return ResolveParameter[int32](d, id)
}

func (d *PropertyDrawInstance) SetInt(id string, value int32) error {
	p, err := d.IntParameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) UintParameter(id string) (Parameter[uint32], error) {
	return ResolveParameter[uint32](d, id)
}

func (d *PropertyDrawInstance) SetUint(id string, value uint32) error {
	p, err := d.UintParameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) Vec2Parameter(id string) (Parameter[matrix.Vec2], error) {
	return ResolveParameter[matrix.Vec2](d, id)
}

func (d *PropertyDrawInstance) SetVec2(id string, value matrix.Vec2) error {
	p, err := d.Vec2Parameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) Vec3Parameter(id string) (Parameter[matrix.Vec3], error) {
	return ResolveParameter[matrix.Vec3](d, id)
}

func (d *PropertyDrawInstance) SetVec3(id string, value matrix.Vec3) error {
	p, err := d.Vec3Parameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) Vec4Parameter(id string) (Parameter[matrix.Vec4], error) {
	return ResolveParameter[matrix.Vec4](d, id)
}

func (d *PropertyDrawInstance) SetVec4(id string, value matrix.Vec4) error {
	p, err := d.Vec4Parameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) Mat3Parameter(id string) (Parameter[matrix.Mat3], error) {
	return ResolveParameter[matrix.Mat3](d, id)
}

func (d *PropertyDrawInstance) SetMat3(id string, value matrix.Mat3) error {
	p, err := d.Mat3Parameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}

func (d *PropertyDrawInstance) Mat4Parameter(id string) (Parameter[matrix.Mat4], error) {
	return ResolveParameter[matrix.Mat4](d, id)
}

func (d *PropertyDrawInstance) SetMat4(id string, value matrix.Mat4) error {
	p, err := d.Mat4Parameter(id)
	if err != nil {
		return err
	}
	return p.Set(value)
}
