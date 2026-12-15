// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func (r *BakeRecipe) Normalize() error {
	if r.Filter == "" {
		r.Filter = "linear"
	}
	if r.Filter != "nearest" && r.Filter != "linear" {
		return errors.New("use linear or nearest sampling")
	}
	if r.Kind == "optional" {
		if len(r.Layers) == 0 {
			return errors.New("select at least one optional layer")
		}
		return nil
	}
	if r.Width == 0 {
		r.Width = 256
	}
	if r.Kind == "lut" {
		r.Height = 1
	} else if r.Height == 0 {
		r.Height = r.Width
	}
	if r.Width < 2 || r.Width > 2048 || r.Height < 1 || r.Height > 2048 || r.Width*r.Height > 65535*64 {
		return errors.New("choose a resolution with width 2..2048, height 1..2048 and at most 4194240 texels")
	}
	switch r.Kind {
	case "uv", "lut":
		if r.Node == "" || (r.Kind == "lut") != (r.Axis != "") {
			return errors.New("choose a graph node and a scalar axis only for LUTs")
		}
	case "pack":
		if len(r.Channels) < 2 || len(r.Channels) > 4 {
			return errors.New("choose 2..4 scalar channel nodes")
		}
	case "resize":
		if strings.HasSuffix(r.Node, ".paint.texture") {
			return errors.New("editable paint masks retain their original stroke resolution")
		}
		if r.Node == "" {
			return errors.New("specify a texture parameter to downsize")
		}
	default:
		return errors.New("choose uv, lut, pack, resize or optional")
	}
	return nil
}

// BakeCompute extracts the chosen wire and fully binds function inputs at
// this call site. Nothing except the texel index can vary during dispatch.
func BakeCompute(s State, r BakeRecipe) (m.Program, m.Type, error) {
	var empty m.Program
	for _, response := range s.Responses {
		for _, track := range response.Tracks {
			if _, ok := r.Frozen[track.Parameter]; ok {
				return empty, "", fmt.Errorf("cannot freeze gameplay parameter %s", track.Parameter)
			}
		}
	}
	if err := r.Normalize(); err != nil {
		return empty, "", err
	}
	if _, err := m.Compile(s.Doc); err != nil {
		return empty, "", err
	}
	root, err := OpenGraph(&s.Doc, "")
	if err != nil {
		return empty, "", err
	}
	typ := root.Types[r.Node]
	if typ != m.Float && typ != m.Color && typ != m.Vec4 && typ != m.Vec3 {
		return empty, "", errors.New("bake a scalar, color, Vec3 or Vec4 wire")
	}
	lut := r.Kind == "lut"
	if lut && (root.Types[r.Axis] != m.Float || r.Node == r.Axis) {
		return empty, "", errors.New("choose an upstream scalar for the lookup axis")
	}
	d := m.New("Material bake", m.DomainCompute)
	add := func(n m.Node) string {
		n.ID = fmt.Sprintf("b%d", len(d.Nodes))
		d.Nodes = append(d.Nodes, n)
		return n.ID
	}
	op := func(name string, args ...string) string { return add(m.Apply("", name, args...)) }
	val := func(x matrix.Float) string { return add(m.Constant("", m.Float, x)) }
	idx, w, h, half, one := op("index"), val(matrix.Float(r.Width)), val(matrix.Float(r.Height)), val(.5), val(1)
	row := op("floor", op("div", idx, w))
	col := op("sub", idx, op("mul", row, w))
	u := op("div", op("add", col, half), w)
	v := op("div", op("add", row, half), h)
	uv := op("make_uv", u, v)
	axis := op("div", idx, val(matrix.Float(r.Width-1)))
	funcs := map[string]m.Function{}
	for _, fn := range s.Doc.Functions {
		funcs[fn.ID] = fn
	}
	axisSeen := false
	used := map[string]bool{}
	type frame struct {
		nodes        map[string]*m.Node
		memo, inputs map[string]string
	}
	var visit func(frame, string) (string, error)
	visit = func(f frame, id string) (string, error) {
		if len(d.Nodes) > 100000 {
			return "", errors.New("bake expansion limit exceeded")
		}
		if prev, ok := f.memo[id]; ok {
			return prev, nil
		}
		if lut && f.inputs == nil && id == r.Axis {
			axisSeen = true
			return axis, nil
		}
		n := f.nodes[id]
		if n == nil {
			return "", fmt.Errorf("unknown bake node %s", id)
		}
		out := ""
		switch n.Op {
		case "uv":
			if lut {
				return "", fmt.Errorf("%s: UV varies outside the lookup axis", id)
			}
			out = uv
		case "input":
			out = f.inputs[n.Ref]
		case "param":
			p := Parameter(&s.Doc, n.Ref)
			vals, ok := r.Frozen[n.Ref]
			if !ok || p == nil || len(vals) == 0 {
				return "", fmt.Errorf("explicitly freeze static parameter %s or move the bake boundary", n.Ref)
			}
			used[n.Ref] = true
			out = add(m.Constant("", p.Type, vals...))
		case "const":
			out = add(*n)
		default:
			if n.Op != "call" {
				info, ok := m.Lookup(n.Op)
				if !ok || !slices.Contains(info.Stages, m.Compute) || len(n.Args) == 0 || n.Op == "sample_level" {
					return "", fmt.Errorf("%s: %s requires dynamic or unsupported inputs", id, n.Op)
				}
			}
			args := make([]string, len(n.Args))
			for i, k := range n.Args {
				x, e := visit(f, k)
				if e != nil {
					return "", e
				}
				args[i] = x
			}
			if n.Op == "call" {
				fn := funcs[n.Ref]
				child := frame{map[string]*m.Node{}, map[string]string{}, map[string]string{}}
				for i, p := range fn.Inputs {
					child.inputs[p.ID] = args[i]
				}
				for i, n := range fn.Nodes {
					child.nodes[n.ID] = &fn.Nodes[i]
				}
				x, e := visit(child, fn.Result)
				if e != nil {
					return "", e
				}
				out = x
			} else {
				out = op(n.Op, args...)
			}
		}
		f.memo[id] = out
		return out, nil
	}
	value, err := visit(frame{root.Nodes, map[string]string{}, nil}, r.Node)
	if err != nil {
		return empty, "", err
	}
	if lut && !axisSeen {
		return empty, "", errors.New("lookup axis must feed the selected node")
	}
	for key := range r.Frozen {
		if !used[key] {
			return empty, "", fmt.Errorf("unused frozen input %s", key)
		}
	}
	switch typ {
	case m.Float:
		value = op("vec4", value, value, value, one)
	case m.Color, m.Vec3:
		value = op("vec4", op("x", value), op("y", value), op("z", value), one)
	}
	d.Outputs["value"] = value
	p, err := m.Compile(d)
	return p, typ, err
}

// The original graph lives in Quality.Source. Keep the selected node ID and
// layout so every consumer (including masks and graph routes) stays connected.
func InsertBake(s *State, r BakeRecipe, asset string, typ m.Type) error {
	d := &s.Doc
	if r.Kind == "resize" {
		p := Parameter(d, r.Node)
		if p == nil || p.Type != m.Texture2D {
			return errors.New("expected raw texture parameter")
		}
		p.Asset = asset
		return nil
	}
	first := r.Node
	if r.Kind == "pack" {
		first = r.Channels[0]
	}
	anchor := FindNode(d, "", first)
	if anchor == nil {
		return errors.New("unknown target")
	}
	pos := anchor.Position
	ids := map[string]bool{}
	for _, n := range d.Nodes {
		ids[n.ID] = true
	}
	start := len(d.Nodes)
	add := func(n m.Node) string {
		n.ID = nextGraphID("bake."+n.Op, func(k string) bool { return ids[k] })
		ids[n.ID] = true
		i := len(d.Nodes) - start
		n.Position = [2]matrix.Float{pos[0] - 450 - matrix.Float(i/4)*240, pos[1] + matrix.Float(i%4)*160}
		d.Nodes = append(d.Nodes, n)
		return n.ID
	}
	op := func(name string, args ...string) string { return add(m.Apply("", name, args...)) }
	val := func(x matrix.Float) string { return add(m.Constant("", m.Float, x)) }
	param := func(key string, t m.Type, value string) string {
		id := UniqueParameter(d, "bake."+key)
		d.Parameters = append(d.Parameters, m.Parameter{ID: id, Label: "Baked " + key, Type: t, Asset: value})
		return add(m.Node{Op: "param", Ref: id})
	}
	tex, sampler := param("texture", m.Texture2D, asset), param("sampler", m.Sampler, r.Filter)
	var sampled string
	if r.Kind == "pack" {
		ch := FindNode(d, "", first)
		sample := FindNode(d, "", ch.Args[0])
		sampled = op("sample", tex, sampler, sample.Args[2])
		for i, id := range r.Channels {
			n := FindNode(d, "", id)
			n.Op = string("xyzw"[i])
			n.Args = []string{sampled}
		}
		return nil
	}
	if r.Kind == "lut" {
		// Map [0,1] to texel centers so repeat addressing cannot wrap at 1.
		w := matrix.Float(r.Width)
		u := op("add", op("mul", op("saturate", r.Axis), val((w-1)/w)), val(.5/w))
		sampled = op("sample_level", tex, sampler, op("make_uv", u, val(.5)), val(0))
	} else {
		sampled = op("sample", tex, sampler, op("uv"))
	}
	n := FindNode(d, "", r.Node)
	n.Type = ""
	n.Ref = ""
	n.Value = nil
	n.Args = []string{sampled}
	switch typ {
	case m.Float:
		n.Op = "x"
	case m.Color:
		n.Op = "rgb"
	case m.Vec3:
		n.Op = "xyz"
	case m.Vec4:
		last := d.Nodes[len(d.Nodes)-1]
		n.Op = last.Op
		n.Args = last.Args
		d.Nodes = d.Nodes[:len(d.Nodes)-1]
	}
	return nil
}
