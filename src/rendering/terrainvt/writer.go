// Copyright (c) 2015-present Brent Farris. MIT License.
package terrainvt

import (
	"fmt"
	"math"
	"sync"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// TextureSample reads the bound material texture with its own filtering.
type TextureSample func(uv matrix.Vec2, level matrix.Float) matrix.Vec4

type writerOp struct {
	op         string
	dst, width int
	arg        [4]int
	srgb       bool
	sample     TextureSample
}

// CompileWriter snapshots uniforms once per writer. Scratch registers are
// private to a raster job, even when multiple pages are rasterized at once.
func CompileWriter(p *m.RVTProgram, parameter func(string) (any, bool), textures []TextureSample) (Writer, error) {
	w, _, err := CompileWriters(p, parameter, textures, nil)
	return w, err
}

// CompileWriters shares the uniform snapshot with the compute program. A
// nil image list skips packing for CPU-only jobs such as offline baking.
func CompileWriters(p *m.RVTProgram, parameter func(string) (any, bool), textures []TextureSample, images []GPUWriterTexture) (Writer, *GPUWriter, error) {
	if p == nil {
		return nil, nil, nil
	}
	if err := p.Validate(len(textures)); err != nil {
		return nil, nil, err
	}
	initial, ops, err := prepareWriter(p, parameter, textures)
	if err != nil {
		return nil, nil, err
	}
	return pageWriter(p, initial, ops, textures, images)
}

func prepareWriter(p *m.RVTProgram, parameter func(string) (any, bool), textures []TextureSample) ([]matrix.Vec4, []writerOp, error) {
	initial := make([]matrix.Vec4, len(p.Instructions))
	ops := make([]writerOp, 0, len(initial))
	for i, ins := range p.Instructions {
		switch ins.Op {
		case "const":
			copy(initial[i][:], ins.Value)
		case "param":
			if ins.Type == m.Texture2D || ins.Type == m.ColorTexture || ins.Type == m.Sampler {
				continue
			}
			if parameter == nil {
				return nil, nil, fmt.Errorf("RVT Output needs %s", ins.Name)
			}
			value, ok := parameter(ins.Name)
			if !ok {
				return nil, nil, fmt.Errorf("RVT Output missing parameter %q", ins.Name)
			}
			switch x := value.(type) {
			case float32:
				// Shader properties decode GPU words as float32 even in F64 builds.
				initial[i][0] = matrix.Float(x)
			case float64:
				initial[i][0] = matrix.Float(x)
			case matrix.Vec2:
				copy(initial[i][:], x[:])
			case matrix.Vec3:
				copy(initial[i][:], x[:])
			case matrix.Vec4:
				initial[i] = x
			case matrix.Color:
				initial[i] = matrix.Vec4FromArray(x)
			case bool:
				if x {
					initial[i][0] = 1
				}
			case uint32:
				initial[i][0] = matrix.Float(x)
			case int32:
				initial[i][0] = matrix.Float(x)
			default:
				return nil, nil, fmt.Errorf("RVT Output parameter %q has incompatible value %T", ins.Name, value)
			}
		default:
			insOp := writerOp{op: ins.Op, dst: i, width: componentCount(ins.Type)}
			copy(insOp.arg[:], ins.Args)
			if ins.Op == "sample" || ins.Op == "sample_level" {
				insOp.sample = textures[p.Samples[i]]
				if insOp.sample == nil {
					return nil, nil, fmt.Errorf("RVT Output missing texture slot %d", p.Samples[i])
				}
				insOp.srgb = ins.Type == m.Color
			}
			if ins.Op == "dot" || ins.Op == "length" {
				insOp.width = componentCount(p.Instructions[ins.Args[0]].Type)
			}
			ops = append(ops, insOp)
			continue
		}
		if ins.Type == m.Float {
			initial[i] = splat(initial[i][0])
		}
	}
	return initial, ops, nil
}

func pageWriter(p *m.RVTProgram, initial []matrix.Vec4, ops []writerOp, textures []TextureSample, images []GPUWriterTexture) (Writer, *GPUWriter, error) {
	var gpu *GPUWriter
	if images != nil {
		gpu = packGPUWriter(p, initial, textures, images)
	}
	pool := sync.Pool{New: func() any { x := append([]matrix.Vec4(nil), initial...); return &x }}
	color, hasColor := p.Outputs["rvt_color"]
	normal, hasNormal := p.Outputs["rvt_normal"]
	height, hasHeight := p.Outputs["rvt_height"]
	rough, hasRough := p.Outputs["rvt_roughness"]
	spec, hasSpec := p.Outputs["rvt_specular"]
	mask, hasMask := p.Outputs["rvt_mask"]
	displacement, hasDisplacement := p.Outputs["rvt_displacement"]
	return func(s Sample) Sample {
		registers := pool.Get().(*[]matrix.Vec4)
		v := *registers
		for i := range ops {
			o := &ops[i]
			v[o.dst] = o.eval(v, s)
		}
		if hasColor {
			for i := range 3 {
				s.Color[i] = float32(unit(v[color][i], matrix.Float(s.Color[i])))
			}
		}
		if hasNormal {
			n := matrix.Vec3(v[normal][:3])
			if d := n.Length(); d > 0 && !matrix.IsInf(d, 0) {
				s.Normal = n.Scale(1 / d)
			}
		}
		if hasHeight {
			y := v[height][0]
			if !matrix.IsNaN(y) && !matrix.IsInf(y, 0) {
				s.Position[1] = y
			}
		}
		if hasRough {
			s.Roughness = unit(v[rough][0], s.Roughness)
		}
		if hasSpec {
			s.Specular = unit(v[spec][0], s.Specular)
		}
		if hasMask {
			s.Mask = unit(v[mask][0], s.Mask)
		}
		if hasDisplacement {
			s.Displacement = unit(v[displacement][0], s.Displacement)
		}
		pool.Put(registers)
		return s
	}, gpu, nil
}

func componentCount(t m.Type) int {
	switch t {
	case m.Float, m.Bool:
		return 1
	case m.Vec2, m.UV:
		return 2
	case m.Vec4:
		return 4
	}
	return 3
}
func unit(x, fallback matrix.Float) matrix.Float {
	if matrix.IsNaN(x) || matrix.IsInf(x, 0) {
		return fallback
	}
	return min(max(0, x), 1)
}
func splat(v matrix.Float) matrix.Vec4 { return matrix.Vec4{v, v, v, v} }
func truth(v bool) matrix.Vec4 {
	if v {
		return splat(1)
	}
	return matrix.Vec4{}
}
func writerLinear(v matrix.Vec4) matrix.Vec4 {
	for i := range 3 {
		x := max(0, v[i])
		if x <= .04045 {
			v[i] = x / 12.92
		} else {
			v[i] = matrix.Pow((x+.055)/1.055, 2.4)
		}
	}
	return v
}

func (o *writerOp) eval(v []matrix.Vec4, s Sample) matrix.Vec4 {
	var out matrix.Vec4
	a, b, c := v[o.arg[0]], v[o.arg[1]], v[o.arg[2]]
	switch o.op {
	case "world_position":
		copy(out[:], s.Position[:])
	case "normal":
		copy(out[:], s.Normal[:])
	case "view":
		// The writer sees the projecting orthographic camera, so
		// highlights remain stable when the scene camera moves.
		out[1] = 1
	case "vertex_color":
		return matrix.Vec4FromArray(s.Color)
	case "uv":
		copy(out[:], s.UV[:])
	case "vec2", "vec3", "vec4", "make_uv", "color":
		for i := range o.width {
			out[i] = v[o.arg[i]][0]
		}
	case "rgb", "xyz":
		return a
	case "x":
		return splat(a[0])
	case "y":
		return splat(a[1])
	case "z":
		return splat(a[2])
	case "w":
		return splat(a[3])
	case "rvt_world_normal":
		n := matrix.Vec3(a[:3]).Normal()
		copy(out[:], n[:])
	case "decode_normal", "decode_object_normal":
		n := matrix.Vec3(a[:3]).Scale(2).Subtract(matrix.Vec3One()).Normal()
		copy(out[:], n[:])
	case "fresnel":
		d := matrix.Vec3(a[:3]).Dot(matrix.Vec3(b[:3]))
		return splat(matrix.Pow(1-unit(d, 0), c[0]))
	case "reflect", "refract":
		var d matrix.Float
		for i := range o.width {
			d += a[i] * b[i]
		}
		if o.op == "reflect" {
			return a.Subtract(b.Scale(2 * d))
		}
		k := 1 - c[0]*c[0]*(1-d*d)
		if k >= 0 {
			return a.Scale(c[0]).Subtract(b.Scale(c[0]*d + matrix.Sqrt(k)))
		}
	case "sample", "sample_level":
		var lod matrix.Float
		if o.op == "sample_level" {
			lod = v[o.arg[3]][0]
		}
		out = o.sample(matrix.Vec2(c[:2]), lod)
		if o.srgb {
			return writerLinear(out)
		}
	case "srgb_to_linear":
		return writerLinear(a)
	case "luminance":
		return splat(a[0]*.2126 + a[1]*.7152 + a[2]*.0722)
	case "rotate_uv":
		cs, sn := matrix.Cos(b[0]), matrix.Sin(b[0])
		x, y := a[0]-.5, a[1]-.5
		out[0], out[1] = x*cs-y*sn+.5, x*sn+y*cs+.5
	case "polar_uv":
		x, y := a[0]-.5, a[1]-.5
		out[0], out[1] = matrix.Atan2(y, x)/(2*math.Pi)+.5, matrix.Sqrt(x*x+y*y)
	case "atan2":
		return splat(matrix.Atan2(a[0], b[0]))
	case "gradient":
		return splat(unit(a[0], 0))
	case "noise":
		return splat(m.Noise(a[0], a[1]))
	case "checker":
		x := (matrix.Floor(a[0]) + matrix.Floor(a[1])) * .5
		return splat((x - matrix.Floor(x)) * 2)
	case "greater":
		return truth(a[0] > b[0])
	case "less":
		return truth(a[0] < b[0])
	case "equal":
		return truth(a[0] == b[0])
	case "and":
		return truth(a[0] != 0 && b[0] != 0)
	case "or":
		return truth(a[0] != 0 || b[0] != 0)
	case "not":
		return truth(a[0] == 0)
	case "select":
		if a[0] != 0 {
			return b
		}
		return c
	case "cross":
		n := matrix.Vec3(a[:3]).Cross(matrix.Vec3(b[:3]))
		copy(out[:], n[:])
	case "dot", "length", "normalize":
		if o.op != "dot" {
			b = a
		}
		var d matrix.Float
		for i := range o.width {
			d += a[i] * b[i]
		}
		if o.op == "dot" {
			return splat(d)
		}
		length := matrix.Sqrt(d)
		if o.op == "length" {
			return splat(length)
		}
		if length > 0 {
			return a.Scale(1 / length)
		}
	default:
		for i := range o.width {
			x, y, z := a[i], b[i], c[i]
			switch o.op {
			case "add":
				out[i] = x + y
			case "sub":
				out[i] = x - y
			case "mul":
				out[i] = x * y
			case "div":
				out[i] = x / y
			case "pow":
				out[i] = matrix.Pow(x, y)
			case "min":
				out[i] = min(x, y)
			case "max":
				out[i] = max(x, y)
			case "clamp":
				out[i] = min(max(x, y), z)
			case "saturate":
				out[i] = unit(x, 0)
			case "one_minus":
				out[i] = 1 - x
			case "abs":
				out[i] = matrix.Abs(x)
			case "floor":
				out[i] = matrix.Floor(x)
			case "fract":
				out[i] = x - matrix.Floor(x)
			case "sin":
				out[i] = matrix.Sin(x)
			case "cos":
				out[i] = matrix.Cos(x)
			case "sqrt":
				out[i] = matrix.Sqrt(x)
			case "exp":
				out[i] = matrix.Float(math.Exp(float64(x)))
			case "log":
				out[i] = matrix.Float(math.Log(float64(x)))
			case "mix":
				out[i] = matrix.Lerp(x, y, z)
			case "step":
				if y >= x {
					out[i] = 1
				}
			case "smoothstep":
				u := unit((z-x)/(y-x), 0)
				out[i] = u * u * (3 - 2*u)
			}
		}
		if o.width == 1 {
			return splat(out[0])
		}
	}
	return out
}
