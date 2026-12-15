package material_workspace

import (
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Inline UV swatches show only operations we can evaluate without a mesh,
// textures, lights or time. Unsupported branches stay blank. Preview node
// uses the actual generated shader, including resources and lighting.
const thumbSide = 16

type graphThumb [thumbSide * thumbSide]matrix.Vec3

func (v *graphView) thumbnail(id string) *graphThumb {
	if data, ok := v.thumbs[id]; ok {
		return data
	}
	// Bound CPU and memory even when a screen-visible node has a large tree.
	if len(v.thumbs) >= 256 {
		return nil
	}
	v.thumbs[id] = nil
	n := v.model.Nodes[id]
	if n == nil {
		return nil
	}
	typ := v.model.Types[id]
	if typ != m.Color && typ != m.Float && typ != m.UV {
		return nil
	}
	var a, b, c *graphThumb
	switch n.Op {
	case "const", "param":
		value := n.Value
		if n.Op == "param" {
			for _, p := range v.w.state.Doc.Parameters {
				if p.ID == n.Ref {
					value = p.Default
					break
				}
			}
		}
		if len(value) < 1 || len(value) > 3 {
			return nil
		}
		var pixel matrix.Vec3
		for i := range pixel {
			pixel[i] = value[i%len(value)]
		}
		if typ == m.UV {
			pixel[2] = 0
		}
		out := new(graphThumb)
		for i := range out {
			out[i] = pixel
		}
		v.thumbs[id] = out
		return out
	case "uv":
	case "one_minus", "saturate", "gradient", "checker", "noise", "fract", "floor", "x", "y", "z", "luminance":
		if len(n.Args) != 1 {
			return nil
		}
		a = v.thumbnail(n.Args[0])
		if a == nil {
			return nil
		}
	case "mul", "add", "sub", "div", "step", "make_uv":
		if len(n.Args) != 2 {
			return nil
		}
		a, b = v.thumbnail(n.Args[0]), v.thumbnail(n.Args[1])
		if a == nil || b == nil {
			return nil
		}
	case "mix", "color", "smoothstep":
		if len(n.Args) != 3 {
			return nil
		}
		a, b, c = v.thumbnail(n.Args[0]), v.thumbnail(n.Args[1]), v.thumbnail(n.Args[2])
		if a == nil || b == nil || c == nil {
			return nil
		}
	default:
		return nil
	}
	out := new(graphThumb)
	for i := range out {
		var p matrix.Vec3
		switch n.Op {
		case "uv":
			p[0] = (matrix.Float(i%thumbSide) + .5) / thumbSide
			p[1] = (matrix.Float(i/thumbSide) + .5) / thumbSide
		case "make_uv":
			p = matrix.Vec3{a[i][0], b[i][0], 0}
		case "color":
			p = matrix.Vec3{a[i][0], b[i][0], c[i][0]}
		case "x", "y", "z":
			p = matrix.Vec3One().Scale(a[i][n.Op[0]-'x'])
		case "luminance":
			p = matrix.Vec3One().Scale(a[i].Dot(matrix.Vec3{.2126, .7152, .0722}))
		case "gradient":
			p = matrix.Vec3One().Scale(min(1, max(0, a[i][0])))
		case "noise":
			p = matrix.Vec3One().Scale(graphNoise(a[i][0], a[i][1]))
		case "checker":
			cell := matrix.Floor(a[i][0]) + matrix.Floor(a[i][1])
			p = matrix.Vec3One().Scale(cell - 2*matrix.Floor(cell*.5))
		default:
			for j := range p {
				x := a[i][j]
				switch n.Op {
				case "saturate":
					p[j] = min(1, max(0, x))
				case "one_minus":
					p[j] = 1 - x
				case "fract":
					p[j] = x - matrix.Floor(x)
				case "floor":
					p[j] = matrix.Floor(x)
				case "mul":
					p[j] = x * b[i][j]
				case "add":
					p[j] = x + b[i][j]
				case "sub":
					p[j] = x - b[i][j]
				case "div":
					if b[i][j] == 0 && !(typ == m.UV && j == 2) {
						return nil
					}
					if b[i][j] != 0 {
						p[j] = x / b[i][j]
					}
				case "step":
					if x <= b[i][j] {
						p[j] = 1
					}
				case "smoothstep":
					if b[i][j] <= x {
						return nil
					}
					t := min(1, max(0, (c[i][j]-x)/(b[i][j]-x)))
					p[j] = t * t * (3 - 2*t)
				case "mix":
					p[j] = matrix.Lerp(x, b[i][j], c[i][0])
				}
			}
		}
		if typ == m.UV {
			p[2] = 0
		}
		out[i] = p
	}
	v.thumbs[id] = out
	return out
}

// Same integer lattice hash and smoothstep weights as materials.noiseHelpers.
func graphNoise(x, y matrix.Float) matrix.Float {
	hash := func(x, y int32) matrix.Float {
		h := uint32(x)*1597334677 + uint32(y)*3812015801
		h = (h ^ (h >> 16)) * 2246822519
		return matrix.Float((h^(h>>13))>>8) / 16777216
	}
	i, j := int32(matrix.Floor(x)), int32(matrix.Floor(y))
	u, v := x-matrix.Float(i), y-matrix.Float(j)
	u, v = u*u*(3-2*u), v*v*(3-2*v)
	return matrix.Lerp(matrix.Lerp(hash(i, j), hash(i+1, j), u), matrix.Lerp(hash(i, j+1), hash(i+1, j+1), u), v)
}

func (v *graphView) swatch(data *graphThumb, x, y, size int) {
	if data == nil || size < 8 {
		return
	}
	for j := 0; j < size; j++ {
		for i := 0; i < size; i++ {
			p := data[(j*thumbSide/size)*thumbSide+i*thumbSide/size]
			ch := func(linear matrix.Float) uint32 { return uint32(255 * matrix.Sqrt(min(1, max(0, linear)))) }
			v.img.SetRGBA(x+i, y+j, graphColor(ch(p[0])<<16|ch(p[1])<<8|ch(p[2])))
		}
	}
}
