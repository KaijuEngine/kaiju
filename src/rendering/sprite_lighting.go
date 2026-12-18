package rendering

import (
	"cmp"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// Light2D is a world-space snapshot. Occluders have Kind "occluder" and
// supply an open or closed outline. Polygons supply a closed light region.
type Light2D struct {
	Kind                                       string
	Position, Direction                        matrix.Vec2
	Color                                      matrix.Vec3
	Radius, Height, ConeCos, Softness, Opacity matrix.Float
	Layers                                     []int32
	Points                                     []matrix.Vec2
	Closed, Shadows                            bool
}

type source2D struct {
	id     string
	caster bool
	read   func() (Light2D, bool)
}

// Lights2D maintains stable order independently of binding/activation order.
type Lights2D struct{ sources []*source2D }

// Attach registers a source until its returned release function is called.
func (s *Lights2D) Attach(id string, caster bool, read func() (Light2D, bool)) func() {
	entry := &source2D{id, caster, read}
	i, _ := slices.BinarySearchFunc(s.sources, id, func(a *source2D, id string) int {
		if a.caster != caster {
			if caster {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.id, id)
	})
	s.sources = slices.Insert(s.sources, i, entry)
	return func() {
		if i := slices.Index(s.sources, entry); i >= 0 {
			s.sources = slices.Delete(s.sources, i, i+1)
		}
	}
}

func word2D(v matrix.Float) uint32 { return math.Float32bits(float32(v)) }

// Capture packs lights followed by casters. Each record is a 16-word
// header, signed layer IDs and interleaved XY vertices. The first word is
// the next record offset, so a filtered light skips its entire outline.
// Keep this layout synchronized with sprite_lighting.glsl.
func (s *Lights2D) Capture(dst []uint32) []uint32 {
	dst = dst[:0]
	if len(s.sources) == 0 || s.sources[0].caster {
		return dst
	}
	dst = append(dst, 0, 0, 0, 0)
	for _, src := range s.sources {
		if src.caster && dst[0] == 0 {
			break
		}
		l, ok := src.read()
		if !ok {
			continue
		}
		var kind uint32
		switch l.Kind {
		case "global":
			kind = 1
		case "point":
			kind = 2
		case "cone":
			kind = 3
		case "polygon":
			kind = 4
		case "occluder":
			kind = 5
		default:
			continue
		}
		if src.caster {
			if dst[1] == 0 {
				dst[2] = uint32(len(dst))
			}
			dst[1]++
		} else {
			dst[0]++
		}
		soft := l.Softness
		if !l.Shadows {
			soft = -1
		}
		points := len(l.Points)
		if !l.Closed {
			points = -points
		}
		next := len(dst) + 16 + len(l.Layers) + 2*len(l.Points)
		dst = append(dst, uint32(next), kind, uint32(len(l.Layers)), uint32(points),
			word2D(l.Position[0]), word2D(l.Position[1]), word2D(l.Height), word2D(l.Radius),
			word2D(l.Color[0]), word2D(l.Color[1]), word2D(l.Color[2]), word2D(soft),
			word2D(l.Direction[0]), word2D(l.Direction[1]), word2D(l.ConeCos), word2D(l.Opacity))
		for _, layer := range l.Layers {
			dst = append(dst, uint32(layer))
		}
		for _, p := range l.Points {
			dst = append(dst, word2D(p[0]), word2D(p[1]))
		}
	}
	if dst[0] == 0 {
		return dst[:0]
	}
	return dst
}

type Light2DContribution struct {
	ID       string       `json:"id"`
	Color    matrix.Vec3  `json:"color"`
	Shadow   matrix.Float `json:"shadow"`
	Filtered bool         `json:"filtered"`
}

func (l Light2D) accepts(layer int32) bool {
	return len(l.Layers) == 0 || slices.Contains(l.Layers, layer)
}

func insideLight(points []matrix.Vec2, p matrix.Vec2) bool {
	inside := false
	for i, a := range points {
		b := points[(i+1)%len(points)]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside
}

func (l Light2D) blocks(from, to matrix.Vec2) bool {
	ray := to.Subtract(from)
	cross := func(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }
	for i, a := range l.Points {
		if !l.Closed && i+1 == len(l.Points) {
			break
		}
		edge := l.Points[(i+1)%len(l.Points)].Subtract(a)
		den := cross(ray, edge)
		if matrix.Abs(den) < 1e-7 {
			continue
		}
		d := a.Subtract(from)
		t, u := cross(d, edge)/den, cross(d, ray)/den
		if t > 1e-5 && t < .99999 && u >= 0 && u <= 1 {
			return true
		}
	}
	return false
}

// Light2DProbe holds one immutable snapshot for repeated diagnostic samples.
type Light2DProbe struct {
	ids             []string
	lights, casters []Light2D
}

func (s *Lights2D) Probe() Light2DProbe {
	var p Light2DProbe
	for _, src := range s.sources {
		l, ok := src.read()
		if !ok {
			continue
		}
		l.Points = slices.Clone(l.Points)
		l.Layers = slices.Clone(l.Layers)
		if src.caster {
			p.casters = append(p.casters, l)
		} else {
			p.ids = append(p.ids, src.id)
			p.lights = append(p.lights, l)
		}
	}
	return p
}

func (s Light2DProbe) shadow(l Light2D, p matrix.Vec2, layer int32) matrix.Float {
	if !l.Shadows || l.Kind == "global" {
		return 0
	}
	samples := 1
	if l.Softness > 0 {
		samples = 9
	}
	dir := l.Position.Subtract(p)
	if dir.Length() == 0 {
		return 0
	}
	side := matrix.Vec2{-dir[1], dir[0]}.Normal().Scale(l.Softness)
	var sum matrix.Float
	for i := range samples {
		to := l.Position.Add(side.Scale(matrix.Float(i-4) / 4))
		transmission := matrix.Float(1)
		for _, c := range s.casters {
			if c.accepts(layer) && c.blocks(p, to) {
				transmission *= 1 - c.Opacity
				if transmission <= 0 {
					break
				}
			}
		}
		sum += transmission
	}
	return 1 - sum/matrix.Float(samples)
}

// Contributions mirrors the sprite fragment shader for diagnostics. A
// layer with no matching emitter keeps its unlit color.
func (s *Lights2D) Contributions(point matrix.Vec2, layer int32, normal matrix.Vec3) []Light2DContribution {
	return s.Probe().Contributions(point, layer, normal)
}

func (s Light2DProbe) Contributions(point matrix.Vec2, layer int32, normal matrix.Vec3) []Light2DContribution {
	if normal.Length() == 0 {
		normal = matrix.Vec3{0, 0, 1}
	} else {
		normal = normal.Normal()
	}
	out := make([]Light2DContribution, 0, len(s.lights))
	for idx, l := range s.lights {
		filtered := !l.accepts(layer)
		weight := matrix.Float(1)
		if filtered {
			weight = 0
		} else if l.Kind != "global" {
			dir := l.Position.Subtract(point)
			dist := dir.Length()
			if l.Kind == "polygon" {
				if !insideLight(l.Points, point) {
					weight = 0
				}
			} else {
				weight = max(0, 1-dist/l.Radius)
				weight *= weight
				if l.Kind == "cone" && dist > 0 && -matrix.Vec2Dot(dir, l.Direction)/dist < l.ConeCos {
					weight = 0
				}
			}
			weight *= max(0, normal.Dot(matrix.Vec3{dir[0], dir[1], l.Height}.Normal()))
		}
		var shadow matrix.Float
		if weight > 0 {
			shadow = s.shadow(l, point, layer)
		}
		out = append(out, Light2DContribution{ID: s.ids[idx], Color: l.Color.Scale(weight * (1 - shadow)), Shadow: shadow, Filtered: filtered})
	}
	return out
}
