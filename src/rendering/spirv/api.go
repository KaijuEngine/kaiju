// Package spirv reads SPIR-V shader declarations without a graphics driver.
// It describes the compiled interface, including declarations that may be
// unused. It does not validate executable instructions or infer host layouts.
package spirv

// ExecutionModel is the SPIR-V execution model number.
type ExecutionModel uint32

const (
	Vertex                 ExecutionModel = executionModelVertex
	TessellationControl    ExecutionModel = executionModelTessellationControl
	TessellationEvaluation ExecutionModel = executionModelTessellationEvaluation
	Geometry               ExecutionModel = executionModelGeometry
	Fragment               ExecutionModel = executionModelFragment
	Compute                ExecutionModel = executionModelGLCompute
	RayGeneration          ExecutionModel = 5313
	AnyHit                 ExecutionModel = 5315
	ClosestHit             ExecutionModel = 5316
	Miss                   ExecutionModel = 5317
)

// EntryPoint identifies one function and the global IDs in its interface list.
type EntryPoint struct {
	Name       string
	Model      ExecutionModel
	ID         uint32
	Interfaces []uint32
}

// Dimension is a positive integer size. A specialization default is a
// provisional value. Unresolved expressions and runtime arrays have no value.
type Dimension struct {
	Value      uint32
	ID         uint32  // original constant ID, zero for a literal
	SpecID     *uint32 `json:",omitempty"`
	Runtime    bool    `json:",omitempty"`
	Unresolved bool    `json:",omitempty"`
}

// SpecializationConstant represents one configurable scalar declaration.
// Multiple result IDs can refer to the same external SpecID.
type SpecializationConstant struct {
	ID, SpecID  uint32
	Name        string
	Type        *Type
	DefaultBits uint64 // raw scalar bits, bool is 0 or 1
}

// TypeKind distinguishes scalar, aggregate and opaque type declarations.
type TypeKind string

const (
	Bool         TypeKind = "bool"
	Int          TypeKind = "int"
	Uint         TypeKind = "uint"
	Float        TypeKind = "float"
	Vector       TypeKind = "vector"
	Matrix       TypeKind = "matrix"
	Array        TypeKind = "array"
	Struct       TypeKind = "struct"
	ImageType    TypeKind = "image"
	SampledImage TypeKind = "sampled image"
	SamplerType  TypeKind = "sampler"

	AccelerationStructureType TypeKind = "acceleration structure"
)

// Type is a shared type declaration within a reflection result. For vectors,
// matrices and arrays Element points to the component, column or element.
// Each array dimension has a separate Type, outermost first.
type Type struct {
	ID          uint32
	Name        string `json:",omitempty"`
	Kind        TypeKind
	Width       uint32    `json:",omitempty"` // scalar bit width
	Element     *Type     `json:",omitempty"`
	Length      Dimension `json:",omitzero"`  // vector components, matrix columns or array elements
	ArrayStride uint32    `json:",omitempty"` // bytes, when decorated
	Members     []Member  `json:",omitempty"`
}

// Member describes a struct field. In a buffer, Extent is measured from
// Offset through the last byte occupied, excluding padding after the field.
// It is zero for a runtime array and a lower bound if Unresolved is true.
type Member struct {
	Name                     string `json:",omitempty"`
	Type                     *Type
	Offset                   *uint32 // byte offset when present
	Extent                   uint64
	Unresolved               bool   `json:",omitempty"`
	MatrixStride             uint32 `json:",omitempty"`
	RowMajor                 bool   `json:",omitempty"`
	NonReadable, NonWritable bool   `json:",omitempty"`
}

// Block describes the occupied byte range of a declared block. End excludes
// trailing padding and is a lower bound when Unresolved is true. A runtime
// array's payload starts at RuntimeOffset and is excluded from End.
type Block struct {
	Type                         *Type
	Start, End                   uint64 // [Start, End)
	RuntimeOffset, RuntimeStride uint64 `json:",omitempty"`
	Unresolved                   bool   `json:",omitempty"`
}

// DescriptorKind identifies a resource independently of any graphics API binding.
type DescriptorKind string

const (
	UniformBuffer        DescriptorKind = "uniform buffer"
	StorageBuffer        DescriptorKind = "storage buffer"
	CombinedImageSampler DescriptorKind = "combined image sampler"
	SampledTexture       DescriptorKind = "sampled image"
	Sampler              DescriptorKind = "sampler"
	StorageImage         DescriptorKind = "storage image"
	InputAttachment      DescriptorKind = "input attachment"
	UniformTexelBuffer   DescriptorKind = "uniform texel buffer"
	StorageTexelBuffer   DescriptorKind = "storage texel buffer"

	AccelerationStructure DescriptorKind = "acceleration structure"
)

// Image describes the texels and dimensions of a single image descriptor.
type Image struct {
	Dim                    string // 1D, 2D, 3D, Cube, Rect, Buffer or SubpassData
	Arrayed, Multisampled  bool
	Depth, Sampled, Format uint32 // raw OpTypeImage operands
	Scalar                 *Type
}

// Descriptor represents a binding in the reflected stage. Access flags
// report explicit restrictions, without attempting static access analysis.
type Descriptor struct {
	ID, Set, Binding         uint32
	Name                     string
	Kind                     DescriptorKind
	Dimensions               []Dimension // outermost first, excluding the image's layers
	Count                    uint32      // 1 for scalar, 0 for runtime or unresolved
	NonReadable, NonWritable bool
	InputAttachmentIndex     *uint32
	Block                    *Block
	Image                    *Image
}

// Variable is a stage input or output. Built-ins have no user location.
// Locations counts occupied slots for one vertex in per-vertex interfaces.
// For flattened per-vertex blocks, the synthetic array wrapper has Type.ID 0.
type Variable struct {
	MemberIndex                                  *uint32 // index within a flattened interface block, if any
	ID                                           uint32
	Name                                         string
	Type                                         *Type
	Location, BuiltIn                            *uint32
	Locations, Component, Index                  uint32
	Flat, NoPerspective, Centroid, Sample, Patch bool
}

// PushConstant reports the complete declared block without static use analysis.
type PushConstant struct {
	ID    uint32
	Name  string
	Block *Block
}

// ExecutionMode preserves a mode and its operands in declaration order.
type ExecutionMode struct {
	Mode     uint32
	Operands []uint32
	IDs      bool // operands are IDs instead of literals
}

// Interface is one stage's reflected declaration set. Inputs and outputs are
// sorted by location with built-ins last. Descriptors sort by set and binding.
type Interface struct {
	EntryPoint              EntryPoint
	Inputs, Outputs         []Variable
	Descriptors             []Descriptor
	PushConstants           []PushConstant
	ExecutionModes          []ExecutionMode
	LocalSize               [3]Dimension
	SpecializationConstants []SpecializationConstant // module scope
}
