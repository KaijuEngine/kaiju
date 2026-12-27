// Package materials defines Kaiju's portable shading language and compiler.
// It has no editor, renderer or device dependency.
package materials

import "kaijuengine.com/matrix"

type Type string

const (
	Float          Type = "float"
	Bool           Type = "bool"
	Int            Type = "int"
	Vec2           Type = "vec2"
	Vec3           Type = "vec3"
	Vec4           Type = "vec4"
	Mat3           Type = "mat3"
	Mat4           Type = "mat4"
	Color          Type = "color" // linear RGB
	UV             Type = "uv"
	WorldNormal    Type = "normal.world"
	ObjectNormal   Type = "normal.object"
	TangentNormal  Type = "normal.tangent"
	WorldPosition  Type = "position.world"
	ObjectPosition Type = "position.object"
	WorldDirection Type = "direction.world"
	Texture2D      Type = "texture2d" // data
	ColorTexture   Type = "texture2d.srgb"
	Sampler        Type = "sampler"
	Surface        Type = "surface" // shaded RGB + opacity
	Light          Type = "light"   // direction towards light and RGB intensity
)

type Stage string

const (
	Vertex   Stage = "vertex"
	Fragment Stage = "fragment"
	Compute  Stage = "compute"
)

type Capability string

const (
	Derivatives     Capability = "derivatives"
	SceneColor      Capability = "scene_color"
	SceneDepth      Capability = "scene_depth"
	Storage         Capability = "storage"
	SurfaceLighting Capability = "surface_lighting"
)

// Instruction is a single typed result. Args are indices into the same
// module, and arguments precede their uses.
type Instruction struct {
	Op      string
	Type    Type
	Args    []int
	Value   []matrix.Float
	Name    string   // parameter or varying name
	Origins []string // qualified document paths
}
type Module struct {
	Stage        Stage
	Instructions []Instruction
	Outputs      map[string]int
}

// RendererInputs describes the group 1 bindings used by a single stage.
// Color and depth reads share a sampler. The renderer supplies these resources
// separately from group 0 material parameters.
type RendererInputs struct {
	Frame, SceneColor, SceneDepth bool
}

func (m Module) RendererInputs() RendererInputs {
	inputs := RendererInputs{Frame: m.Stage == Vertex}
	for _, ins := range m.Instructions {
		switch ins.Op {
		case "light", "view", "time", "world_position":
			inputs.Frame = true
		case "scene_color":
			inputs.SceneColor = true
		case "scene_depth":
			inputs.SceneDepth = true
		}
	}
	return inputs
}

type Field struct {
	Name         string
	Type         Type
	Offset, Size int // byte layout in uniform block
	Default      []matrix.Float
}
type Resource struct {
	Name    string
	Type    Type
	Binding int
	Asset   string
}
type Varying struct {
	Name     string
	Type     Type
	Location int
}
type Reflection struct {
	Fields         []Field // group 0, if nonempty
	UniformBinding int     // compute reserves binding 0 for storage
	UniformSize    int
	Resources      []Resource // group 0
	Varyings       []Varying
	Requirements   []Capability
}
type Program struct {
	Domain     Domain
	Modules    []Module
	Reflection Reflection
}
type Source struct {
	Stage Stage
	Code  string
	Lines map[int][]string // 1-based line -> instruction origins
}

// Backend receives a checked, optimized program. Implementations should treat
// it as read-only. Use Program.Emit to check capabilities before dispatch.
type Backend interface {
	Name() string
	Supports(Capability) bool
	Emit(Program) ([]Source, error)
}
