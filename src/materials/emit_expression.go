// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"fmt"
	"strconv"
	"strings"
)

func callExpr(name string, args ...string) string {
	return name + "(" + strings.Join(args, ", ") + ")"
}

func (e *emitter) literal(ins Instruction) (string, error) {
	if err := checkValue("constant", ins.Type, ins.Value); err != nil {
		return "", err
	}
	switch ins.Type {
	case Bool:
		return strconv.FormatBool(ins.Value[0] != 0), nil
	case Int:
		if ins.Value[0] == -2147483648 {
			return "(-2147483647 - 1)", nil
		}
		return strconv.FormatInt(int64(ins.Value[0]), 10), nil
	}
	values := make([]string, len(ins.Value))
	for i, x := range ins.Value {
		s := strconv.FormatFloat(float64(x), 'g', -1, 32)
		if !strings.ContainsAny(s, ".e") {
			s += ".0"
		}
		values[i] = s
	}
	if ins.Type == Float {
		return values[0], nil
	}
	// Both targets use column-major matrices. Spell out columns rather than
	// relying on matrix constructor overloads that differ across targets.
	if ins.Type == Mat3 || ins.Type == Mat4 {
		column, width := Vec3, 3
		if ins.Type == Mat4 {
			column, width = Vec4, 4
		}
		cols := make([]string, width)
		for i := range cols {
			cols[i] = callExpr(e.typ(column), values[i*width:(i+1)*width]...)
		}
		values = cols
	}
	return callExpr(e.typ(ins.Type), values...), nil
}

func (e *emitter) sample(tex, sampler, uv, lod string) string {
	if e.wgsl {
		if lod != "" {
			return callExpr("textureSampleLevel", tex, sampler, uv, lod)
		}
		return callExpr("textureSample", tex, sampler, uv)
	}
	combined := callExpr("sampler2D", tex, sampler)
	if lod != "" {
		return callExpr("textureLod", combined, uv, lod)
	}
	return callExpr("texture", combined, uv)
}

var infix = map[string]string{
	"add": "+", "sub": "-", "mul": "*", "div": "/",
	"less": "<", "greater": ">", "equal": "==", "and": "&&", "or": "||",
}

func (e *emitter) expression(ins Instruction, a []string) (string, error) {
	if symbol, ok := infix[ins.Op]; ok {
		return a[0] + " " + symbol + " " + a[1], nil
	}
	typ := e.typ(ins.Type)
	prefix := e.syntax("", "fin.")
	switch ins.Op {
	case "rvt_sample", "rvt_attributes", "rvt_extra":
		return e.emitRVT(ins.Op, a, nil)
	case "rvt_valid":
		return "step(-2.0e38, " + a[0] + ".w)", nil
	case "rvt_world_normal":
		return "normalize(" + a[0] + ")", nil
	case "rvt_normal":
		return e.emitRVTNormal(a[0]), nil
	case "const":
		return e.literal(ins)
	case "param":
		if p, ok := e.params[ins.Name]; ok {
			return p, nil
		}
		return "", fmt.Errorf("unknown binding %q", ins.Name)
	case "varying":
		for _, v := range e.Varyings {
			if v.Name == ins.Name {
				val := prefix + "io" + strconv.Itoa(v.Location)
				if v.Type == Bool {
					val += " != 0u"
				}
				return val, nil
			}
		}
		return "", fmt.Errorf("unknown varying %q", ins.Name)
	case "uv1":
		return "meshUV1", nil
	case "transform_uv":
		c, s := "cos("+a[2]+")", "sin("+a[2]+")"
		// KHR_texture_transform uses a top-left UV origin. Matrix
		// constructors take columns, so the first column is (cos, -sin).
		rot := callExpr(e.syntax("mat2", "mat2x2f"), callExpr(typ, c, "-"+s), callExpr(typ, s, c))
		return rot + " * (" + a[0] + " * " + a[1] + ") + " + a[3], nil
	case "scale_normal_map":
		return callExpr(typ, "("+a[0]+".xy - "+e.typ(Vec2)+"(0.5)) * "+a[1]+" + "+e.typ(Vec2)+"(0.5)", a[0]+".zw"), nil
	case "uv":
		if e.Stage == Vertex {
			return "meshUV", nil
		}
		return prefix + "uv0", nil
	case "vertex_color":
		if e.Stage == Vertex {
			return "meshColor", nil
		}
		return prefix + "meshTint", nil
	case "srgb_to_linear":
		return e.decodeColor(a[0]), nil
	case "normal":
		if e.Stage == Vertex {
			return "normalize(frame.normalMatrix * meshNormal)", nil
		}
		return "normalize(" + prefix + "worldNormal)", nil
	case "object_normal":
		if e.Stage == Vertex {
			return "normalize(meshNormal)", nil
		}
		return "normalize(" + prefix + "objNormal)", nil
	case "view", "position", "world_position":
		pos := prefix + "objPos"
		if e.Stage == Vertex {
			pos = "meshPosition"
		}
		if ins.Op == "position" {
			return pos, nil
		}
		world := "(frame.model * " + e.typ(Vec4) + "(" + pos + ", 1.0)).xyz"
		if ins.Op == "world_position" {
			return world, nil
		}
		return "normalize(frame.eyeTime.xyz - " + world + ")", nil
	case "time":
		return "frame.eyeTime.w", nil
	case "light":
		return "KaijuLight(normalize(frame.lightDirection.xyz), frame.lightIntensity.xyz)", nil
	case "index":
		return e.syntax("float(gl_GlobalInvocationID.x)", "f32(gid.x)"), nil
	case "atan2":
		return e.atan2(a[0], a[1]), nil
	case "pow", "sin", "cos", "abs", "floor", "fract", "sqrt", "exp", "log", "min", "max", "clamp", "mix", "step", "smoothstep",
		"dot", "normalize", "cross", "length", "reflect", "refract", "fwidth":
		return callExpr(ins.Op, a...), nil
	case "not":
		return "!" + a[0], nil
	case "select":
		return e.syntax(a[0]+" ? "+a[1]+" : "+a[2], callExpr("select", a[2], a[1], a[0])), nil
	case "saturate":
		return callExpr("clamp", a[0], callExpr(typ, "0.0"), callExpr(typ, "1.0")), nil
	case "one_minus":
		return callExpr(typ, "1.0") + " - " + a[0], nil
	case "vec2", "vec3", "vec4", "color", "make_uv", "surface":
		return callExpr(typ, a...), nil
	case "rgb", "xyz", "x", "y", "z", "w":
		return a[0] + "." + ins.Op, nil
	case "sample", "sample_level":
		lod := ""
		if ins.Op == "sample_level" {
			lod = a[3]
		}
		val := e.sample(a[0], a[1], a[2], lod)
		if ins.Type == Color {
			val += ".rgb"
		}
		return val, nil
	case "scene_color":
		return e.sample("sceneColor", "sceneSampler", a[0], "0.0") + ".rgb", nil
	case "scene_depth":
		return e.sample("sceneDepth", "sceneSampler", a[0], "0.0") + ".r", nil
	case "ddx":
		return callExpr(e.syntax("dFdx", "dpdx"), a...), nil
	case "ddy":
		return callExpr(e.syntax("dFdy", "dpdy"), a...), nil
	case "light_direction":
		return a[0] + ".direction", nil
	case "light_intensity":
		return a[0] + ".intensity", nil
	case "fresnel":
		return "pow(1.0 - clamp(" + callExpr("dot", a[0], a[1]) + ", 0.0, 1.0), " + a[2] + ")", nil
	case "project", "transform_position":
		val := a[0] + " * " + callExpr(e.typ(Vec4), a[1], "1.0")
		if ins.Op == "transform_position" {
			val = "(" + val + ").xyz"
		}
		return val, nil
	case "transform_normal":
		return "normalize(" + a[0] + " * " + a[1] + ")", nil
	case "decode_normal", "decode_object_normal":
		return "normalize(" + a[0] + ".xyz * 2.0 - " + typ + "(1.0))", nil
	case "checker":
		return "fract(0.5 * (floor(" + a[0] + ".x) + floor(" + a[0] + ".y))) * 2.0", nil
	case "noise":
		return callExpr("kaijuNoise", a[0]), nil
	case "polar_uv":
		offset := "(" + a[0] + " - " + typ + "(0.5))"
		angle := e.atan2(offset+".y", offset+".x")
		return callExpr(typ, "("+angle+") / 6.283185307179586 + 0.5", callExpr("length", offset)), nil
	case "rotate_uv":
		c, s := "cos("+a[1]+")", "sin("+a[1]+")"
		rot := callExpr(e.syntax("mat2", "mat2x2f"), callExpr(typ, c, s), callExpr(typ, "-"+s, c))
		return rot + " * (" + a[0] + " - " + typ + "(0.5)) + " + typ + "(0.5)", nil
	case "gradient":
		return "clamp(" + a[0] + ".x, 0.0, 1.0)", nil
	case "luminance":
		return callExpr("dot", a[0], e.typ(Vec3)+"(0.2126, 0.7152, 0.0722)"), nil
	}
	return "", fmt.Errorf("unsupported operation")
}

// GLSL leaves atan(y, 0) undefined. Handle the vertical axis and the
// polar origin consistently, including a zero angle at the UV center.
func (e *emitter) atan2(y, x string) string {
	axis := "sign(" + y + ") * 1.5707963267948966"
	vertical := x + " == 0.0"
	if e.wgsl {
		safeX := callExpr("select", x, "1.0", vertical)
		return callExpr("select", callExpr("atan2", y, safeX), axis, vertical)
	}
	return vertical + " ? " + axis + " : " + callExpr("atan", y, x)
}

// Kaiju stores the native color and alpha map in a single UNORM image.
// Leave alpha untouched and decode just the RGB portion of that sample.
func (e *emitter) decodeColor(rgb string) string {
	zero := callExpr(e.typ(Vec3), "0.0")
	v := func(s string) string { return callExpr(e.typ(Vec3), s) }
	c := callExpr("max", rgb, zero)
	low := c + " / " + v("12.92")
	high := callExpr("pow", "("+c+" + "+v("0.055")+") / "+v("1.055"), v("2.4"))
	if e.wgsl {
		return callExpr("select", high, low, c+" <= "+v("0.04045"))
	}
	return callExpr("mix", high, low, callExpr("lessThanEqual", c, v("0.04045")))
}

// Smoothly interpolate four integer lattice hashes. A uint hash avoids
// magnifying target-specific trigonometric approximation errors.
func (e *emitter) noiseHelpers() {
	v := e.typ(Vec2)
	e.write("%s", e.syntax("float kaijuHash(vec2 p) {", "fn kaijuHash(p: vec2f) -> f32 {"))
	e.write("%s", e.syntax("    uint h = uint(int(p.x)) * 1597334677u + uint(int(p.y)) * 3812015801u;",
		"    var h = u32(i32(p.x)) * 1597334677u + u32(i32(p.y)) * 3812015801u;"))
	e.write("    h = (h ^ (h >> 16u)) * 2246822519u;")
	e.write("    return %s((h ^ (h >> 13u)) >> 8u) / 16777216.0;", e.typ(Float))
	e.write("}")
	e.write("%s", e.syntax("float kaijuNoise(vec2 p) {", "fn kaijuNoise(p: vec2f) -> f32 {"))
	local := e.syntax(v, "let")
	e.write("    %s cell = floor(p);", local)
	e.write("    %s f = smoothstep(%s(0.0), %s(1.0), fract(p));", local, v, v)
	e.write("    return mix(mix(kaijuHash(cell), kaijuHash(cell + %s(1.0, 0.0)), f.x),", v)
	e.write("               mix(kaijuHash(cell + %s(0.0, 1.0)), kaijuHash(cell + %s(1.0)), f.x), f.y);", v, v)
	e.write("}")
}
