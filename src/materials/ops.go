package materials

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// Operation describes a portable primitive. Name is the stable document key.
// Aliases are search terms, never alternative spellings in saved graphs.
type Operation struct {
	Domain      Domain       `json:"domain,omitempty"`
	Name        string       `json:"name"`
	Category    string       `json:"category"`
	Description string       `json:"description"`
	Aliases     []string     `json:"aliases,omitempty"`
	Inputs      []Pin        `json:"inputs,omitempty"`
	Signatures  []Signature  `json:"signatures"`
	Stages      []Stage      `json:"stages"`
	Requires    []Capability `json:"requires,omitempty"`
}

// Pin defaults are suggestions for authoring a new literal. All inputs
// must be connected in a compiled document.
type Pin struct {
	Name    string        `json:"name"`
	Default *matrix.Float `json:"default,omitempty"`
}

// Signature describes one exact overload. For example, the result of
// sampling depends on whether the texture contains color or raw data.
type Signature struct {
	Inputs []Type `json:"inputs,omitempty"`
	Output Type   `json:"output"`
}

var operationTable = buildOperations()

// Operations returns the portable library sorted by stable name. Callers
// can edit the returned metadata without affecting compilation.
func Operations() []Operation {
	result := make([]Operation, 0, len(operationTable))
	for _, name := range slices.Sorted(maps.Keys(operationTable)) {
		op, _ := Lookup(name)
		result = append(result, op)
	}
	return result
}

// Lookup returns an independent copy of the operation's metadata.
func Lookup(name string) (Operation, bool) {
	op, ok := operationTable[name]
	if !ok {
		return Operation{}, false
	}
	op.Inputs = slices.Clone(op.Inputs)
	for i, pin := range op.Inputs {
		if pin.Default != nil {
			op.Inputs[i].Default = new(*pin.Default)
		}
	}
	op.Signatures = slices.Clone(op.Signatures)
	for i, sig := range op.Signatures {
		op.Signatures[i].Inputs = slices.Clone(sig.Inputs)
	}
	op.Aliases = slices.Clone(op.Aliases)
	op.Stages = slices.Clone(op.Stages)
	op.Requires = slices.Clone(op.Requires)
	return op, true
}

// Infer checks an operation using the same signatures exposed to authoring
// tools. Matching physical layouts do not imply matching semantic types.
func Infer(name string, stage Stage, args []Type) (Type, error) {
	op, ok := operationTable[name]
	if !ok {
		return "", fmt.Errorf("unknown operation %q", name)
	}
	if !slices.Contains(op.Stages, stage) {
		return "", fmt.Errorf("%s unavailable in %s stage (allowed: %v)", name, stage, op.Stages)
	}
	if len(op.Inputs) != len(args) {
		return "", fmt.Errorf("%s expects %d inputs, got %d", name, len(op.Inputs), len(args))
	}
	// Locate the first pin at which no signature can accept the prefix.
	// Only allocate a list of alternatives if no full signature matches.
	prefix := 0
	for _, sig := range op.Signatures {
		i := 0
		for i < len(args) && args[i] == sig.Inputs[i] {
			i++
		}
		if i == len(args) {
			return sig.Output, nil
		}
		prefix = max(prefix, i)
	}
	var expected []Type
	for _, sig := range op.Signatures {
		if slices.Equal(sig.Inputs[:prefix], args[:prefix]) && !slices.Contains(expected, sig.Inputs[prefix]) {
			expected = append(expected, sig.Inputs[prefix])
		}
	}
	return "", fmt.Errorf("%s input %d (%s): got %s, expected one of %v", name, prefix+1, op.Inputs[prefix].Name, args[prefix], expected)
}

func sig(output Type, inputs ...Type) Signature {
	return Signature{Inputs: inputs, Output: output}
}

// homogeneous expands operations that preserve a single input type.
func homogeneous(arity int, types ...Type) []Signature {
	result := make([]Signature, 0, len(types))
	for _, t := range types {
		result = append(result, sig(t, slices.Repeat([]Type{t}, arity)...))
	}
	return result
}

func (op *Operation) stages(stages ...Stage) *Operation {
	op.Stages = stages
	return op
}

func (op *Operation) aliases(aliases ...string) *Operation {
	op.Aliases = aliases
	return op
}

func (op *Operation) defaultAt(index int, value matrix.Float) *Operation {
	op.Inputs[index].Default = &value
	return op
}

func buildOperations() map[string]Operation {
	var catalog []*Operation
	define := func(name, category, description, inputs string, signatures ...Signature) *Operation {
		op := &Operation{
			Name: name, Category: category, Description: description,
			Stages: []Stage{Vertex, Fragment, Compute}, Signatures: signatures,
		}
		for _, input := range strings.Fields(inputs) {
			op.Inputs = append(op.Inputs, Pin{Name: input})
		}
		catalog = append(catalog, op)
		return op
	}
	define("uv", "UV", "Primary mesh texture coordinates.", "", sig(UV)).stages(Vertex, Fragment).aliases("texcoord")
	define("uv1", "UV", "Secondary mesh texture coordinates. Interpolate for fragment sampling.", "", sig(UV)).stages(Vertex).aliases("texcoord1")
	define("transform_uv", "UV", "Scale, rotate about the origin and offset texture coordinates.", "uv scale radians offset", sig(UV, UV, Vec2, Float, Vec2))
	define("scale_normal_map", "Texture", "Adjust tangent-space X and Y before decoding.", "sample strength", sig(Vec4, Vec4, Float)).defaultAt(1, 1)
	define("vertex_color", "Geometry", "Mesh vertex tint and opacity.", "", sig(Vec4)).stages(Vertex, Fragment)
	define("srgb_to_linear", "Color", "Convert sRGB channels from a raw texture to linear RGB.", "rgb", sig(Color, Color))
	define("normal", "Geometry", "World-space surface normal.", "", sig(WorldNormal)).stages(Vertex, Fragment)
	define("object_normal", "Geometry", "Unit mesh normal before skinning and world transforms. Multiply by a distance to offset position.", "", sig(ObjectNormal)).stages(Vertex, Fragment).aliases("local normal", "extrude")
	define("view", "Camera", "World-space direction toward the viewer.", "", sig(WorldDirection)).stages(Vertex, Fragment)
	define("position", "Geometry", "Object-space mesh position.", "", sig(ObjectPosition)).stages(Vertex, Fragment)
	define("world_position", "Geometry", "World position of the surface. Vertex reads the transformed input. Fragment reads the displaced surface.", "", sig(WorldPosition)).stages(Vertex, Fragment).aliases("world position", "world space", "world projection")
	define("time", "Time", "Elapsed time in seconds.", "", sig(Float))
	camera := func(key, description string, result Type, sample bool) {
		var op *Operation
		if sample {
			op = define(key, "Camera Effect", description, "uv", sig(result, UV))
		} else {
			op = define(key, "Camera Effect", description, "", sig(result))
		}
		op.stages(Compute).Domain = DomainCamera
	}
	camera("screen_uv", "Normalized pixel center. Top left is (0,0).", UV, false)
	camera("pixel_size", "One pixel in normalized screen coordinates.", UV, false)
	camera("previous_pass", "Bilinear display RGB from the preceding camera pass. Coordinates clamp at edges.", Color, true)
	camera("camera_depth", "Linear eye depth in world units at the original opaque pixel. Sky returns zero.", Float, true)
	camera("history_color", "Previous frame's complete camera stack at this UV. Falls back to previous_pass when history is invalid.", Color, true)
	camera("history_valid", "True when a previous frame is available for this view.", Bool, false)
	camera("frame_delta", "Elapsed shader seconds since the previous frame. Zero on reset.", Float, false)
	define("light", "Lighting", "Incident light direction and intensity.", "", sig(Light))
	define("index", "Compute", "Global invocation X index as a float.", "", sig(Float)).stages(Compute)

	numeric := []Type{Float, Vec2, Vec3, Vec4, Color}
	unary := homogeneous(1, numeric...)
	binary := homogeneous(2, numeric...)
	offset := append(homogeneous(2, Int, UV), sig(ObjectPosition, ObjectPosition, Vec3), sig(WorldPosition, WorldPosition, WorldDirection))
	define("add", "Math", "Add components or translate a position.", "a b", append(binary, offset...)...).aliases("+", "sum")
	define("sub", "Math", "Subtract components or find a displacement.", "a b", append(slices.Concat(binary, offset), sig(WorldDirection, WorldPosition, WorldPosition), sig(Vec3, ObjectPosition, ObjectPosition))...).aliases("-", "subtract")
	prod, quot := slices.Clone(binary), slices.Clone(binary)
	for _, t := range []Type{Vec2, Vec3, Vec4, Color, UV, WorldDirection} {
		prod = append(prod, sig(t, t, Float), sig(t, Float, t))
		quot = append(quot, sig(t, t, Float))
	}
	prod = append(prod, sig(Int, Int, Int), sig(Mat3, Mat3, Mat3), sig(Mat4, Mat4, Mat4), sig(Vec3, Mat3, Vec3), sig(Vec4, Mat4, Vec4))
	prod = append(prod, sig(Vec3, ObjectNormal, Float), sig(Vec3, Float, ObjectNormal))
	define("mul", "Math", "Multiply components, scale a vector or apply a matrix.", "a b", prod...).aliases("*", "multiply", "scale")
	define("div", "Math", "Divide by nonzero components or by a scalar.", "numerator denominator", quot...).aliases("/", "divide")
	define("pow", "Math", "Raise each nonnegative base to its exponent.", "base exponent", binary...).aliases("power")
	define("min", "Math", "Component-wise minimum.", "a b", binary...)
	define("max", "Math", "Component-wise maximum.", "a b", binary...)
	define("clamp", "Math", "Limit components to the ordered bounds.", "value low high", homogeneous(3, numeric...)...)
	define("saturate", "Math", "Clamp components to zero through one.", "value", unary...)
	define("one_minus", "Math", "Subtract each component from one.", "value", unary...).aliases("invert")
	define("sin", "Trigonometry", "Sine of angles in radians.", "radians", unary...)
	define("cos", "Trigonometry", "Cosine of angles in radians.", "radians", unary...)
	define("atan2", "Trigonometry", "Signed angle from the positive X axis in radians. Returns zero at the origin.", "y x", sig(Float, Float, Float)).aliases("polar", "arctangent")
	define("abs", "Math", "Component-wise absolute value.", "value", unary...)
	define("floor", "Math", "Round down to integral values.", "value", unary...)
	define("fract", "Math", "Distance above the next lower or equal integer.", "value", unary...).aliases("fraction")
	define("sqrt", "Math", "Square root of nonnegative components.", "value", unary...)
	define("exp", "Math", "Natural exponential of each component.", "value", unary...)
	define("log", "Math", "Natural logarithm of positive components.", "value", unary...)
	var mix []Signature
	for _, t := range append(numeric, UV) {
		mix = append(mix, sig(t, t, t, Float))
	}
	define("mix", "Interpolation", "Linear interpolation by a scalar weight.", "a b weight", mix...).defaultAt(2, 0.5).aliases("lerp", "blend")
	define("step", "Interpolation", "One where value reaches or exceeds edge, zero otherwise.", "edge value", binary...)
	define("smoothstep", "Interpolation", "Smooth transition from zero to one between increasing edges.", "low high value", homogeneous(3, numeric...)...)

	comparisons := []Signature{sig(Bool, Float, Float), sig(Bool, Int, Int)}
	define("less", "Logic", "Test whether a is less than b.", "a b", comparisons...).aliases("<")
	define("greater", "Logic", "Test whether a exceeds b.", "a b", comparisons...).aliases(">")
	define("equal", "Logic", "Test for exact equality.", "a b", append(comparisons, sig(Bool, Bool, Bool))...).aliases("==")
	define("and", "Logic", "True when both inputs are true.", "a b", sig(Bool, Bool, Bool))
	define("or", "Logic", "True when at least one input is true.", "a b", sig(Bool, Bool, Bool))
	define("not", "Logic", "Reverse a boolean.", "value", sig(Bool, Bool))
	var alternatives []Signature
	for _, t := range []Type{Float, Int, Bool, Vec2, Vec3, Vec4, UV, Color, WorldDirection, WorldNormal, ObjectNormal, TangentNormal, ObjectPosition, WorldPosition} {
		alternatives = append(alternatives, sig(t, Bool, t, t))
	}
	define("select", "Logic", "Choose between two evaluated values of the same type.", "condition ifTrue ifFalse", alternatives...).aliases("if", "branch")

	vectors := []Type{Vec2, Vec3, Vec4, WorldDirection}
	var dot, length, reflect, refract []Signature
	for _, t := range vectors {
		dot = append(dot, sig(Float, t, t))
		length = append(length, sig(Float, t))
		if t != WorldDirection {
			reflect = append(reflect, sig(t, t, t))
			refract = append(refract, sig(t, t, t, Float))
		}
	}
	dot = append(dot, sig(Float, WorldNormal, WorldDirection), sig(Float, WorldDirection, WorldNormal), sig(Float, WorldNormal, WorldNormal), sig(Float, TangentNormal, TangentNormal), sig(Float, ObjectNormal, ObjectNormal))
	define("dot", "Vector", "Inner product of vectors in matching spaces.", "a b", dot...)
	define("normalize", "Vector", "Unit vector along a nonzero direction.", "vector", homogeneous(1, vectors...)...)
	define("length", "Vector", "Euclidean vector length.", "vector", length...)
	define("cross", "Vector", "Right-handed perpendicular vector.", "a b", homogeneous(2, Vec3, WorldDirection)...)
	define("reflect", "Reflection", "Reflect an incident ray around a unit normal.", "incident normal", append(reflect, sig(WorldDirection, WorldDirection, WorldNormal))...)
	define("refract", "Transmission", "Refract an incoming ray using the ratio of refractive indices.", "incident normal ratio", append(refract, sig(WorldDirection, WorldDirection, WorldNormal, Float))...).defaultAt(2, 1/1.5)
	define("vec2", "Vector", "Make a two-component vector.", "x y", sig(Vec2, Float, Float))
	define("vec3", "Vector", "Make a three-component vector.", "x y z", sig(Vec3, Float, Float, Float))
	define("vec4", "Vector", "Make a four-component vector.", "x y z w", sig(Vec4, Float, Float, Float, Float))
	define("color", "Color", "Make linear RGB from three channels.", "red green blue", sig(Color, Float, Float, Float))
	define("make_uv", "UV", "Make texture coordinates from two scalars.", "u v", sig(UV, Float, Float))
	define("rgb", "Color", "Interpret the first three components as linear RGB.", "value", sig(Color, Vec3), sig(Color, Vec4))
	var xyz []Signature
	for _, t := range []Type{Vec4, Color, WorldDirection, WorldNormal, ObjectNormal, TangentNormal, ObjectPosition, WorldPosition} {
		xyz = append(xyz, sig(Vec3, t))
	}
	define("xyz", "Vector", "Extract the first three raw components, dropping semantic information.", "value", xyz...)
	for i, name := range []string{"x", "y", "z", "w"} {
		inputs := []Signature{sig(Float, Vec4)}
		if i < 3 {
			for _, t := range []Type{Vec3, Color, WorldDirection, WorldNormal, ObjectNormal, TangentNormal, ObjectPosition, WorldPosition} {
				inputs = append(inputs, sig(Float, t))
			}
		}
		if i < 2 {
			inputs = append(inputs, sig(Float, Vec2), sig(Float, UV))
		}
		define(name, "Vector", "Extract component "+name+".", "value", inputs...).aliases([]string{"red", "green", "blue", "alpha"}[i])
	}
	define("luminance", "Color", "Rec. 709 luminance of a linear color.", "color", sig(Float, Color))
	define("rotate_uv", "UV", "Rotate coordinates around (0.5, 0.5).", "uv radians", sig(UV, UV, Float)).defaultAt(1, 0)
	define("polar_uv", "UV", "Around (0.5, 0.5), U is the angle in turns plus 0.5 and V is the distance from the center.", "uv", sig(UV, UV)).aliases("radial")
	define("gradient", "Gradients", "Horizontal gradient clamped to zero through one.", "uv", sig(Float, UV))
	define("noise", "Noise", "Smooth two-dimensional lattice value noise.", "uv", sig(Float, UV))
	define("checker", "Patterns", "Alternating unit squares of zero and one.", "uv", sig(Float, UV)).aliases("checkerboard")

	define("transform_position", "Coordinates", "Transform an object position to world space.", "model position", sig(WorldPosition, Mat4, ObjectPosition))
	define("project", "Coordinates", "Transform a world position to homogeneous clip space.", "viewProjection position", sig(Vec4, Mat4, WorldPosition))
	define("transform_normal", "Coordinates", "Apply a tangent-to-world basis and normalize.", "basis normal", sig(WorldNormal, Mat3, TangentNormal)).aliases("TBN")
	define("decode_normal", "Texture", "Decode a tangent-space normal from a data texture sample.", "sample", sig(TangentNormal, Vec4)).aliases("normal map")
	define("decode_object_normal", "Texture", "Decode an object-space normal from a data texture sample.", "sample", sig(ObjectNormal, Vec4))
	define("light_direction", "Lighting", "World-space direction toward the light.", "light", sig(WorldDirection, Light))
	define("light_intensity", "Lighting", "Linear RGB light intensity.", "light", sig(Color, Light))
	define("fresnel", "Reflection", "View-dependent rim mask with an adjustable exponent.", "normal view power", sig(Float, WorldNormal, WorldDirection, Float)).defaultAt(2, 5).aliases("rim")
	define("surface", "Surface", "Combine shaded linear RGB with opacity.", "color opacity", sig(Surface, Color, Float)).defaultAt(1, 1)
	define("sample", "Texture", "Sample with implicit screen derivatives.", "texture sampler uv", sig(Vec4, Texture2D, Sampler, UV), sig(Color, ColorTexture, Sampler, UV)).stages(Fragment).Requires = []Capability{Derivatives}
	define("sample_level", "Texture", "Sample at an explicit mip level.", "texture sampler uv level", sig(Vec4, Texture2D, Sampler, UV, Float), sig(Color, ColorTexture, Sampler, UV, Float)).defaultAt(3, 0).aliases("lod")
	for _, op := range []struct{ name, description string }{
		{"rvt_sample", "Sample runtime virtual texture color in RGB and world height in W. Check RVT Valid before blending."},
		{"rvt_attributes", "Sample runtime virtual texture attributes. Decode XY with RVT Normal. Z is roughness and W is specular."},
		{"rvt_extra", "Sample a runtime virtual texture's mask in X and normalized displacement in Y."},
	} {
		define(op.name, "Runtime Virtual Texture", op.description, "table nearest atlas linear position", sig(Vec4, Texture2D, Sampler, Texture2D, Sampler, WorldPosition)).stages(Fragment).aliases("runtime virtual texture", "RVT sample")
	}
	define("rvt_valid", "Runtime Virtual Texture", "One for a covered point inside the volume, zero for a miss.", "sample", sig(Float, Vec4)).stages(Fragment)
	define("rvt_normal", "Runtime Virtual Texture", "Decode the world normal in an RVT Attributes sample.", "attributes", sig(WorldNormal, Vec4)).stages(Fragment)
	define("rvt_world_normal", "Runtime Virtual Texture", "Normalize a world-space vector for the RVT or surface normal output.", "vector", sig(WorldNormal, Vec3)).stages(Fragment)
	define("scene_color", "Scene", "Read linear scene color at screen coordinates.", "uv", sig(Color, UV)).stages(Fragment).Requires = []Capability{SceneColor}
	define("scene_depth", "Scene", "Read scene depth at screen coordinates.", "uv", sig(Float, UV)).stages(Fragment).Requires = []Capability{SceneDepth}
	define("ddx", "Math", "Screen-space horizontal derivative.", "value", unary...).stages(Fragment).Requires = []Capability{Derivatives}
	define("ddy", "Math", "Screen-space vertical derivative.", "value", unary...).stages(Fragment).Requires = []Capability{Derivatives}
	define("fwidth", "Math", "Sum of the absolute screen derivatives.", "value", unary...).stages(Fragment).Requires = []Capability{Derivatives}

	result := make(map[string]Operation, len(catalog))
	for _, op := range catalog {
		result[op.Name] = *op
	}
	return result
}
