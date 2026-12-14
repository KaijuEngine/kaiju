package rendering

import (
	"fmt"
	"slices"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
)

// A shader publishes a new immutable schema only after its replacement
// pipeline succeeds. Instances keep their own values, including slots that
// optimization removed, and pick up new labels and controls without copying.
type propertySource struct {
	current atomic.Pointer[propertySchema]
}

type propertySchema struct {
	revision uint64
	fields   []ShaderProperty
	offsets  []int // in 32-bit words
	defaults []uint32
}

func (sd *ShaderDataCompiled) propertySchema() (*propertySchema, error) {
	if sd.PropertyVersion == 0 {
		return nil, fmt.Errorf("%s has no custom property record", sd.Name)
	}
	if err := sd.validateProperties(); err != nil {
		return nil, err
	}
	schema := &propertySchema{
		revision: 1,
		fields:   cloneProperties(sd.Properties),
		offsets:  make([]int, len(sd.Properties)),
		defaults: make([]uint32, sd.InstanceLayout.Stride/4),
	}
	for i, p := range schema.fields {
		for _, a := range sd.InstanceLayout.Attributes {
			if a.Location == p.Location {
				at := int(a.Offset / 4)
				schema.offsets[i] = at
				words, _ := p.encode(p.Default) // checked by validateProperties
				copy(schema.defaults[at:], words[:propertyWidth(p.Type)])
				break
			}
		}
	}
	return schema, nil
}

func (s *Shader) publishProperties() {
	if !s.data.UsesProperties() {
		s.properties = nil
		return
	}
	schema, err := s.data.propertySchema()
	if err != nil {
		// The asset validator reports the offending property before drawing.
		s.properties = nil
		return
	}
	if s.properties == nil || len(s.properties.current.Load().defaults) != len(schema.defaults) {
		s.properties = &propertySource{}
	} else {
		schema.revision = s.properties.current.Load().revision + 1
	}
	s.properties.current.Store(schema)
}

// UsesProperties includes malformed property assets so callers never try to
// upload a fallback Go struct into a dynamic record of a different size.
func (sd *ShaderDataCompiled) UsesProperties() bool {
	return sd.PropertyVersion != 0 || len(sd.Properties) != 0
}

func (s *Shader) UsesProperties() bool { return s.data.UsesProperties() }

// PropertyDrawInstance stores a model-first record for shaders without a
// registered Go type. Only this draw allocates variable-length vertex data.
type PropertyDrawInstance struct {
	ShaderDataBase `visible:"false"`
	source         *propertySource
	record         []uint32
}

// NewPropertyDrawInstance constructs an independent instance for offline
// editing or serialization. Use Shader.NewPropertyDrawInstance for live draws.
func NewPropertyDrawInstance(data ShaderDataCompiled) (*PropertyDrawInstance, error) {
	schema, err := data.propertySchema()
	if err != nil {
		return nil, err
	}
	source := &propertySource{}
	source.current.Store(schema)
	return source.instance(), nil
}

func (s *propertySource) instance() *PropertyDrawInstance {
	return &PropertyDrawInstance{
		ShaderDataBase: NewShaderDataBase(),
		source:         s,
		record:         slices.Clone(s.current.Load().defaults),
	}
}

// NewPropertyDrawInstance returns nil for a shader using a Go draw type.
func (s *Shader) NewPropertyDrawInstance() *PropertyDrawInstance {
	if s.properties == nil {
		return nil
	}
	return s.properties.instance()
}

func (d *PropertyDrawInstance) Size() int { return len(d.record) * 4 }

func (d *PropertyDrawInstance) DataPointer() unsafe.Pointer {
	// Culling and transform updates use ShaderDataBase directly. Synchronize
	// its current model at capture time, including model changes via ModelPtr.
	ptr := unsafe.Pointer(&d.record[0])
	*(*matrix.Mat4)(ptr) = d.model
	return ptr
}

func (d *PropertyDrawInstance) PropertyRevision() uint64 {
	return d.source.current.Load().revision
}

func (d *PropertyDrawInstance) Properties() []ShaderProperty {
	return cloneProperties(d.source.current.Load().fields)
}

func (d *PropertyDrawInstance) property(id string) (ShaderProperty, []uint32) {
	s := d.source.current.Load()
	for i, p := range s.fields {
		if p.ID == id {
			offset := s.offsets[i]
			return p, d.record[offset : offset+propertyWidth(p.Type)]
		}
	}
	return ShaderProperty{}, nil
}

func (d *PropertyDrawInstance) Property(id string) (any, bool) {
	p, words := d.property(id)
	if words == nil {
		return nil, false
	}
	return p.decode(words), true
}

func (d *PropertyDrawInstance) SetProperty(id string, value any) error {
	p, dst := d.property(id)
	if dst == nil {
		return fmt.Errorf("unknown shader property %q", id)
	}
	words, err := p.encode(value)
	if err != nil {
		return err
	}
	if !slices.Equal(dst, words[:len(dst)]) {
		copy(dst, words[:])
		d.MarkDataChanged()
	}
	return nil
}
