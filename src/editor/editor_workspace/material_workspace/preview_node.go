// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"fmt"
	"slices"
	"strconv"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
)

// previewNode constructs a disposable shader for a selected wire. Bind function
// inputs against the first call path in document order. Leave ordinary calls
// as calls, so the shader compiler retains its normal recursion and work limits.
// Unconnected operations elsewhere in the draft need not be complete.
func previewNode(doc m.Document, scope, id string) (m.Document, error) {
	out := m.New("Node preview", m.DomainLighting)
	type frame struct {
		caller   *frame
		graph    *ms.Graph
		bindings map[string]string
		copied   map[string]string
	}
	visited := map[string]bool{}
	var find func(*frame, string, map[string]string) *frame
	find = func(caller *frame, name string, bindings map[string]string) *frame {
		if visited[name] {
			return nil
		}
		visited[name] = true
		local, err := ms.OpenGraph(&doc, name)
		if err != nil {
			return nil
		}
		f := &frame{caller, local, bindings, map[string]string{}}
		if name == scope {
			return f
		}
		for _, key := range local.Order {
			n := local.Nodes[key]
			if n.Op != "call" {
				continue
			}
			inputs := map[string]string{}
			for i, pin := range local.Pins[key] {
				if i < len(n.Args) {
					inputs[pin] = n.Args[i]
				}
			}
			if child := find(f, n.Ref, inputs); child != nil {
				return child
			}
		}
		return nil
	}
	root := find(nil, "", nil)
	if root == nil {
		return out, fmt.Errorf("add a call to %s before previewing its inputs", scope)
	}
	if id == ms.GraphOutput || root.graph.Nodes[id] == nil {
		return out, fmt.Errorf("select a node to preview")
	}
	add := func(n m.Node) string {
		n.ID = "p" + strconv.Itoa(len(out.Nodes))
		out.Nodes = append(out.Nodes, n)
		return n.ID
	}
	declared := map[string]bool{}
	var include func(m.Node)
	include = func(n m.Node) {
		if n.Op != "call" || declared[n.Ref] {
			return
		}
		declared[n.Ref] = true
		for _, fn := range doc.Functions {
			if fn.ID == n.Ref {
				out.Functions = append(out.Functions, fn)
				for _, child := range fn.Nodes {
					include(child)
				}
			}
		}
	}
	var visit func(*frame, string) (string, error)
	visit = func(f *frame, key string) (string, error) {
		if v, ok := f.copied[key]; ok {
			if v == "" {
				return "", fmt.Errorf("dependency cycle at %q", key)
			}
			return v, nil
		}
		n := f.graph.Nodes[key]
		if n == nil || key == ms.GraphOutput {
			return "", fmt.Errorf("connect all inputs of the previewed node")
		}
		f.copied[key] = ""
		if n.Op == "input" && f.caller != nil {
			v, err := visit(f.caller, f.bindings[n.Ref])
			f.copied[key] = v
			return v, err
		}
		copyNode := *n
		copyNode.Args = make([]string, len(n.Args))
		for i, a := range n.Args {
			v, err := visit(f, a)
			if err != nil {
				return "", err
			}
			copyNode.Args[i] = v
		}
		include(copyNode)
		f.copied[key] = add(copyNode)
		return f.copied[key], nil
	}
	src, err := visit(root, id)
	if err != nil {
		return out, err
	}
	out.Parameters = slices.Clone(doc.Parameters)
	op := func(name string, args ...string) string { return add(m.Apply("", name, args...)) }
	val := func(x float32) string { return add(m.Constant("", m.Float, x)) }
	switch typ := root.graph.Types[id]; typ {
	case m.Surface:
		out.Outputs["surface"] = src
		return out, nil
	case m.Color:
	case m.Float:
		src = op("color", src, src, src)
	case m.Bool, m.Int:
		if typ == m.Int {
			src = op("greater", src, add(m.Constant("", m.Int, 0)))
		}
		v := op("select", src, val(1), val(0))
		src = op("color", v, v, v)
	case m.Light:
		src = op("light_intensity", src)
	case m.UV, m.Vec2:
		src = op("color", op("x", src), op("y", src), val(0))
	case m.Vec3, m.Vec4:
		src = op("rgb", src)
	case m.WorldNormal, m.TangentNormal, m.WorldDirection, m.WorldPosition, m.ObjectPosition:
		src = op("xyz", src)
		half := add(m.Constant("", m.Vec3, .5, .5, .5))
		src = op("rgb", op("add", op("mul", src, half), half))
	case m.Texture2D, m.ColorTexture:
		ref := "previewSampler"
		for ms.Parameter(&out, ref) != nil {
			ref += "_"
		}
		out.Parameters = append(out.Parameters, m.Parameter{ID: ref, Type: m.Sampler, Asset: "Linear"})
		sampler := add(m.Node{Op: "param", Ref: ref})
		src = op("sample", src, sampler, op("uv"))
		if typ == m.Texture2D {
			src = op("rgb", src)
		}
	case "":
		return out, fmt.Errorf("finish connecting %q to preview it", id)
	default:
		return out, fmt.Errorf("preview the numeric result of a %s operation", typ)
	}
	out.Outputs["color"] = src
	return out, nil
}
