// Copyright (c) 2015-present Brent Farris. MIT License.
package terrainvt

import (
	"sync"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// BakePoint supplies the interpolated triangle attributes at an offline hit.
// Unlike a terrain page it has no projection camera or height channel.
type BakePoint struct {
	UV                                             matrix.Vec2
	Position, Normal, ObjectPosition, ObjectNormal matrix.Vec3
	Color                                          matrix.Vec4
}

type BakeSurface struct {
	Color, Emission, Normal matrix.Vec3
	ObjectPosition          matrix.Vec3
	Metallic, Opacity       matrix.Float
}

// CompileBakeWriter shares the typed operations and parameter representation
// with page writers. Scratch registers are local to one concurrent hit.
func CompileBakeWriter(p *m.BakeProgram, parameter func(string) (any, bool), textures []TextureSample) (func(BakePoint) BakeSurface, error) {
	if err := p.Validate(len(textures)); err != nil {
		return nil, err
	}
	initial, ops, err := prepareWriter((*m.RVTProgram)(p), parameter, textures)
	if err != nil {
		return nil, err
	}
	pool := sync.Pool{New: func() any { x := append([]matrix.Vec4(nil), initial...); return &x }}
	color, hasColor := p.Outputs["bake_albedo"]
	emission, hasEmission := p.Outputs["bake_emission"]
	normal, hasNormal := p.Outputs["bake_normal"]
	metallic, hasMetallic := p.Outputs["bake_metallic"]
	opacity, hasOpacity := p.Outputs["bake_opacity"]
	position, hasPosition := p.Outputs["bake_position"]
	return func(hit BakePoint) BakeSurface {
		buf := pool.Get().(*[]matrix.Vec4)
		v := *buf
		input := Sample{Position: hit.Position, Normal: hit.Normal, UV: hit.UV, Color: matrix.ColorFromVec4(hit.Color)}
		for i := range ops {
			op := &ops[i]
			switch op.op {
			case "position":
				copy(v[op.dst][:], hit.ObjectPosition[:])
			case "object_normal":
				copy(v[op.dst][:], hit.ObjectNormal[:])
			default:
				v[op.dst] = op.eval(v, input)
			}
		}
		s := BakeSurface{Color: matrix.Vec3One(), Normal: hit.Normal, Opacity: 1}
		if hasPosition {
			s.ObjectPosition = matrix.Vec3(v[position][:3])
		}
		if hasColor {
			for i := range 3 {
				s.Color[i] = unit(v[color][i], 0)
			}
		}
		if hasEmission {
			for i := range 3 {
				x := v[emission][i]
				if x > 0 && !matrix.IsInf(x, 0) {
					s.Emission[i] = x
				}
			}
		}
		if hasNormal {
			n := matrix.Vec3(v[normal][:3])
			if length := n.Length(); length > 0 && !matrix.IsInf(length, 0) {
				s.Normal = n.Scale(1 / length)
			}
		}
		if hasMetallic {
			s.Metallic = unit(v[metallic][0], 0)
		}
		if hasOpacity {
			s.Opacity = unit(v[opacity][0], 1)
		}
		pool.Put(buf)
		return s
	}, nil
}
