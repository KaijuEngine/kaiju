// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"slices"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type PaintMask struct {
	Layer   string   `json:"layer"`
	Strokes []Stroke `json:"strokes"`
}
type Stroke struct {
	Chart    string        `json:"chart,omitempty"`
	Points   []matrix.Vec2 `json:"points"`
	Radius   matrix.Float  `json:"radius"`
	Hardness matrix.Float  `json:"hardness"`
	Strength matrix.Float  `json:"strength"`
	Spacing  matrix.Float  `json:"spacing"`
	Erase    bool          `json:"erase,omitempty"`
}

const maskSize = 256

func (m PaintMask) clone() PaintMask {
	m.Strokes = slices.Clone(m.Strokes)
	for i := range m.Strokes {
		m.Strokes[i].Points = slices.Clone(m.Strokes[i].Points)
	}
	return m
}

func (m PaintMask) validate() error {
	if len(m.Strokes) == 0 || len(m.Strokes) > 1024 {
		return fmt.Errorf("a mask requires 1..1024 strokes")
	}
	var total int
	for i, s := range m.Strokes {
		if _, err := decodeChart(s.Chart); err != nil {
			return fmt.Errorf("stroke %d: %w", i+1, err)
		}
		total += len(s.Points)
		if len(s.Points) == 0 || total > 65536 || !(s.Radius >= 1.0/maskSize && s.Radius <= 1 && s.Hardness >= 0 && s.Hardness <= 1 && s.Strength >= 0 && s.Strength <= 1 && s.Spacing >= .05 && s.Spacing <= 2) {
			return fmt.Errorf("stroke %d needs UV points, radius in [1/256,1], hardness and strength in [0,1], spacing in [0.05,2] radii and at most 65536 points per mask", i+1)
		}
		for _, p := range s.Points {
			if !(p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1) {
				return fmt.Errorf("stroke %d leaves the [0,1] UV tile", i+1)
			}
		}
	}
	return nil
}

// Rasterize stamps at fixed arc-length intervals. A gesture has one opacity
// even under slow motion or repeated input samples. UV seams start a new run.
func (m PaintMask) Rasterize() (*image.Gray, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	out := image.NewGray(image.Rect(0, 0, maskSize, maskSize))
	coverage := make([]matrix.Float, len(out.Pix))
	budget := int64(128 << 20)
	for _, s := range m.Strokes {
		clip, err := decodeChart(s.Chart)
		if err != nil {
			return nil, err
		}
		clear(coverage)
		radius := s.Radius * maskSize
		stamp := func(uv matrix.Vec2) bool {
			x, y := uv[0]*maskSize, uv[1]*maskSize
			x0, x1 := max(0, int(x-radius)), min(maskSize, int(x+radius)+1)
			y0, y1 := max(0, int(y-radius)), min(maskSize, int(y+radius)+1)
			budget -= int64((x1 - x0) * (y1 - y0))
			if budget < 0 {
				return false
			}
			for j := y0; j < y1; j++ {
				dy := matrix.Float(j) + .5 - y
				for i := x0; i < x1; i++ {
					k := j*maskSize + i
					if clip != nil && clip[k/8]&(1<<(k%8)) == 0 {
						continue
					}
					dx := matrix.Float(i) + .5 - x
					dist := matrix.Sqrt(dx*dx+dy*dy) / radius
					if dist >= 1 {
						continue
					}
					alpha := s.Strength
					if dist > s.Hardness {
						alpha *= (1 - dist) / (1 - s.Hardness)
					}
					coverage[k] = max(coverage[k], alpha)
				}
			}
			return true
		}
		spacing := s.Spacing * s.Radius
		offset := spacing
		prev := s.Points[0]
		if !stamp(prev) {
			return nil, fmt.Errorf("mask replay budget exceeded")
		}
		for _, point := range s.Points[1:] {
			dx, dy := point[0]-prev[0], point[1]-prev[1]
			if matrix.Abs(dx) > .5 || matrix.Abs(dy) > .5 {
				if !stamp(prev) || !stamp(point) {
					return nil, fmt.Errorf("mask replay budget exceeded")
				}
				offset = spacing
			} else {
				dist := matrix.Sqrt(dx*dx + dy*dy)
				for offset <= dist && dist > 0 {
					u := offset / dist
					if !stamp(matrix.Vec2{prev[0] + dx*u, prev[1] + dy*u}) {
						return nil, fmt.Errorf("mask replay budget exceeded")
					}
					offset += spacing
				}
				offset -= dist
			}
			prev = point
		}
		if len(s.Points) > 1 && !stamp(prev) {
			return nil, fmt.Errorf("mask replay budget exceeded")
		}
		target := matrix.Float(255)
		if s.Erase {
			target = 0
		}
		for i, a := range coverage {
			v := matrix.Float(out.Pix[i])
			out.Pix[i] = uint8(v + (target-v)*a + .5)
		}
	}
	return out, nil
}

func (m PaintMask) texture() (string, error) {
	img, err := m.Rasterize()
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return EmbeddedTexture(buf.Bytes()), nil
}

func brushNodes(key string) []m.Node {
	id := key + "texture"
	return []m.Node{{ID: id, Op: "param", Ref: id}, {ID: key + "sampler", Op: "param", Ref: key + "sampler"},
		m.Apply(key+"uv", "uv"), m.Apply(key+"sample", "sample", id, key+"sampler", key+"uv"), m.Apply(key+"value", "x", key+"sample")}
}

// SetMask multiplies the painted coverage by any existing graph mask. Removing
// the last stroke restores the exact original connection.
func SetMask(s *State, mask PaintMask) error {
	next := s.clone()
	d := &next.Doc
	stack := readStack(d)
	i, err := stack.find(mask.Layer)
	if err != nil {
		return err
	}
	l := stack.layers[i]
	key := mask.Layer + ".paint."
	id := key + "texture"
	j := slices.IndexFunc(next.Masks, func(x PaintMask) bool { return x.Layer == mask.Layer })
	if j >= 0 {
		for _, want := range brushNodes(key) {
			n := stack.nodes[want.ID]
			if n == nil || n.Op != want.Op || n.Ref != want.Ref || !slices.Equal(n.Args, want.Args) {
				return fmt.Errorf("paint node %s was customized, preserve it and paint a separate layer", want.ID)
			}
		}
		p := Parameter(d, id)
		if p == nil || (l.Mask != key+"value" && l.Mask != key+"mix") {
			return fmt.Errorf("the painted connection on %s has been customized", l.Name)
		}
		old, err := next.Masks[j].texture()
		if err != nil {
			return err
		}
		if old != p.Asset {
			return fmt.Errorf("the painted texture on %s was replaced manually", l.Name)
		}
		if len(mask.Strokes) == 0 {
			restore := ""
			if l.Mask == key+"mix" {
				n := stack.nodes[l.Mask]
				if n == nil || n.Op != "mul" || len(n.Args) != 2 || n.Args[1] != key+"value" {
					return fmt.Errorf("customized paint blend on %s", l.Name)
				}
				restore = n.Args[0]
			}
			l.Mask = restore
			if err := SetLayer(d, l); err != nil {
				return err
			}
			owned := map[string]bool{key + "mix": restore != ""}
			for _, n := range brushNodes(key) {
				owned[n.ID] = true
			}
			d.Nodes = slices.DeleteFunc(d.Nodes, func(n m.Node) bool { return owned[n.ID] })
			d.Parameters = slices.DeleteFunc(d.Parameters, func(p m.Parameter) bool { return p.ID == id || p.ID == key+"sampler" })
			next.Masks = slices.Delete(next.Masks, j, j+1)
			cleanLayout(&next)
		} else {
			p.Asset, err = mask.texture()
			if err != nil {
				return err
			}
			next.Masks[j] = mask.clone()
		}
	} else {
		if stack.namespaceTaken(mask.Layer + ".paint") {
			return fmt.Errorf("paint node namespace already occupied for %s", mask.Layer)
		}
		asset, err := mask.texture()
		if err != nil {
			return err
		}
		start := len(d.Nodes)
		d.Parameters = append(d.Parameters,
			m.Parameter{ID: id, Label: l.Name + " mask", Type: m.Texture2D, Asset: asset},
			m.Parameter{ID: key + "sampler", Label: l.Name + " mask sampler", Type: m.Sampler})
		d.Nodes = append(d.Nodes, brushNodes(key)...)
		if l.Mask != "" {
			d.Nodes = append(d.Nodes, m.Apply(key+"mix", "mul", l.Mask, key+"value"))
			l.Mask = key + "mix"
		} else {
			l.Mask = key + "value"
		}
		stack.placeLayerNodes(start, false)
		if err := SetLayer(d, l); err != nil {
			return err
		}
		next.Masks = append(next.Masks, mask.clone())
	}
	if _, err := m.Compile(*d); err != nil {
		return err
	}
	*s = next
	return nil
}
