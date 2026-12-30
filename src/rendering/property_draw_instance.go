package rendering

import (
	"fmt"
	"slices"
	"sync/atomic"
	"unsafe"
)

// A shader publishes a new immutable schema only after its replacement
// pipeline succeeds. Instances keep their own values, including slots that
// optimization removed, and lazily adopt new defaults on first access.
type propertySource struct {
	current atomic.Pointer[propertySchema]
}

type propertySchema struct {
	revision      uint64
	fields        []ShaderProperty
	offsets       []int // in 32-bit words
	defaults      []uint32
	byID          map[string]int
	skinned       bool
	receiverFlags bool
	responses     []Response
}

func (sd *ShaderDataCompiled) propertySchema() (*propertySchema, error) {
	if sd.PropertyVersion == 0 {
		return nil, fmt.Errorf("%s has no custom property record", sd.Name)
	}
	if err := sd.validateProperties(); err != nil {
		return nil, err
	}
	schema := &propertySchema{
		responses:     sd.Responses,
		revision:      1,
		fields:        cloneProperties(sd.Properties),
		offsets:       make([]int, len(sd.Properties)),
		defaults:      make([]uint32, sd.InstanceLayout.Stride/4),
		byID:          make(map[string]int, len(sd.Properties)),
		skinned:       len(sd.DrawBuffers()) != 0,
		receiverFlags: sd.InstanceLayout.ReceiverFlags,
	}
	for i, p := range schema.fields {
		schema.byID[p.ID] = i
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
	if s.properties == nil || len(s.properties.current.Load().defaults) != len(schema.defaults) ||
		s.properties.current.Load().skinned != schema.skinned {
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
	ShaderDataBase         `visible:"false"`
	ReceiverFlags          uint32 `visible:"false"`
	source                 *propertySource
	schema                 *propertySchema
	record                 []uint32
	skin                   *SkinnedShaderDataHeader
	picking                *Material
	selection              *materialPickingInstance
	boundMaterial          *Material
	parent                 *PropertyDrawInstance
	version, parentVersion uint64
	revisionBase           uint64
	overrides              [maxAttributeSlots / 64]uint64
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
	schema := s.current.Load()
	d := &PropertyDrawInstance{
		ShaderDataBase: NewShaderDataBase(),
		source:         s,
		schema:         schema,
		record:         slices.Clone(schema.defaults),
	}
	if schema.skinned {
		d.skin = &SkinnedShaderDataHeader{}
	}
	return d
}

// NewPropertyDrawInstance returns nil for a shader using a Go draw type.
func (s *Shader) NewPropertyDrawInstance() *PropertyDrawInstance {
	if s.properties == nil {
		return nil
	}
	return s.properties.instance()
}

func (d *PropertyDrawInstance) Size() int { return len(d.record) * 4 }

func (d *PropertyDrawInstance) SkinningHeader() *SkinnedShaderDataHeader { return d.skin }

func (d *PropertyDrawInstance) InstanceBoundDataSize() int {
	if d.skin == nil {
		return 0
	}
	return d.skin.SkinNamedDataInstanceSize()
}

func (d *PropertyDrawInstance) BoundDataPointer() unsafe.Pointer {
	if d.skin == nil {
		return nil
	}
	return d.skin.SkinNamedDataPointer()
}

func (d *PropertyDrawInstance) UpdateBoundData() bool {
	return d.skin != nil && d.skin.SkinUpdateNamedData()
}

func (d *PropertyDrawInstance) DataPointer() unsafe.Pointer {
	d.refresh(d.source.current.Load())
	// Culling and transform updates use ShaderDataBase directly. Synchronize
	// its current model at capture time, including model changes via ModelPtr.
	ptr := unsafe.Pointer(&d.record[0])
	*(*gpuMat4)(ptr) = packMat4(d.model)
	if d.schema.receiverFlags {
		d.record[len(d.record)-1] = d.ReceiverFlags
	}
	return ptr
}

func (d *PropertyDrawInstance) PropertyRevision() uint64 {
	return d.revisionBase + d.source.current.Load().revision
}

// PropertyValueVersion changes with inherited or overridden values as well
// as shader schema changes. Query it on the same thread as SetProperty.
func (d *PropertyDrawInstance) PropertyValueVersion() uint64 {
	d.refresh(d.source.current.Load())
	return d.version
}

func (d *PropertyDrawInstance) Properties() []ShaderProperty {
	return cloneProperties(d.source.current.Load().fields)
}

// NewChild inherits live parameters, never transforms, skeletons or lifecycle.
// Children retain their parent and independently override any field. As with
// SetModel, update this tree on the game thread before capture.
func (d *PropertyDrawInstance) NewChild() *PropertyDrawInstance {
	child := d.source.instance()
	child.parent = d
	d.refresh(child.schema)
	child.parentVersion = d.version
	for i := range child.schema.fields {
		copy(child.words(i), d.words(i))
	}
	return child
}

func (d *PropertyDrawInstance) words(i int) []uint32 {
	at := d.schema.offsets[i]
	return d.record[at : at+propertyWidth(d.schema.fields[i].Type)]
}

func (d *PropertyDrawInstance) overridden(i int) bool {
	return d.overrides[i/64]&(1<<(i%64)) != 0
}

// A schema may move two same-typed parameters between locations without
// changing the GPU record. Migrate explicit overrides by ID, even if a new
// default equals the old override. Untouched slots follow the new defaults.
func (d *PropertyDrawInstance) remap(s *propertySchema) ([]uint32, [maxAttributeSlots / 64]uint64) {
	next := slices.Clone(s.defaults)
	var overrides [maxAttributeSlots / 64]uint64
	for i, field := range s.fields {
		prev, ok := d.schema.match(field)
		if ok && d.overridden(prev) {
			overrides[i/64] |= 1 << (i % 64)
			copy(next[s.offsets[i]:], d.words(prev))
		}
	}
	return next, overrides
}

func (s *propertySchema) match(field ShaderProperty) (int, bool) {
	i, ok := s.byID[field.ID]
	if !ok {
		return 0, false
	}
	old := &s.fields[i]
	// Color is display metadata on legacy shaders, a distinct type in graphs.
	return i, old.Type == field.Type && old.Boolean == field.Boolean &&
		old.Parameter == field.Parameter && (!old.Parameter || old.Color == field.Color)
}

// A structural reload can migrate a child while its parent still belongs
// to another program. Inherit explicit values by ID across that boundary,
// never the previous program's defaults or its packed record offsets.
func (d *PropertyDrawInstance) inherited(i int) []uint32 {
	if d.parent != nil && d.parent.schema == d.schema {
		return d.parent.words(i)
	}
	for p := d.parent; p != nil; p = p.parent {
		j, ok := p.schema.match(d.schema.fields[i])
		if !ok {
			break
		}
		if p.overridden(j) {
			return p.words(j)
		}
	}
	return d.schema.defaults[d.schema.offsets[i]:]
}

func (d *PropertyDrawInstance) inherit(changed bool) {
	s := d.schema
	if d.parent.source != d.source {
		s = d.parent.source.current.Load()
	}
	d.parent.refresh(s)
	if !changed && d.parentVersion == d.parent.version {
		return
	}
	for i := range d.schema.fields {
		if !d.overridden(i) {
			copy(d.words(i), d.inherited(i))
		}
	}
	d.parentVersion = d.parent.version
	if !changed {
		d.version++
	}
}

func (d *PropertyDrawInstance) refresh(s *propertySchema) {
	changed := s != d.schema
	if changed {
		next, overrides := d.remap(s)
		// Preserve the model and pointer identity for consumers of DataPointer.
		copy(d.record[ShaderBaseDataSize/4:], next[ShaderBaseDataSize/4:])
		d.schema, d.overrides = s, overrides
		d.version++
	}
	if d.parent != nil {
		d.inherit(changed)
	}
}

func (d *PropertyDrawInstance) lookup(id string) (int, bool) {
	d.refresh(d.source.current.Load())
	i, ok := d.schema.byID[id]
	return i, ok
}

func (d *PropertyDrawInstance) PropertyOverridden(id string) bool {
	i, ok := d.lookup(id)
	return ok && d.overridden(i)
}

// ResetProperty resumes inheritance for one reflected field.
func (d *PropertyDrawInstance) ResetProperty(id string) error {
	i, ok := d.lookup(id)
	if !ok {
		return fmt.Errorf("unknown shader property %q", id)
	}
	if d.overridden(i) {
		d.overrides[i/64] &^= 1 << (i % 64)
		d.version++
	}
	d.write(i, d.inherited(i))
	return nil
}

func (d *PropertyDrawInstance) Property(id string) (any, bool) {
	i, ok := d.lookup(id)
	if !ok {
		return nil, false
	}
	return d.schema.fields[i].decode(d.words(i)), true
}

func (d *PropertyDrawInstance) SetProperty(id string, value any) error {
	i, ok := d.lookup(id)
	if !ok {
		return fmt.Errorf("unknown shader property %q", id)
	}
	words, err := d.schema.fields[i].encode(value)
	if err != nil {
		return err
	}
	d.override(i, words[:])
	return nil
}

func (d *PropertyDrawInstance) override(i int, words []uint32) {
	// Pinning this shader's default can change a child's inherited value
	// even if the parent's GPU bytes are unchanged after a structural edit.
	if !d.overridden(i) {
		d.overrides[i/64] |= 1 << (i % 64)
		d.version++
	}
	d.write(i, words)
}

func (d *PropertyDrawInstance) write(i int, words []uint32) {
	dst := d.words(i)
	if !slices.Equal(dst, words[:len(dst)]) {
		copy(dst, words)
		d.version++
		d.MarkDataChanged()
	}
}
