// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// previewScopes identifies concrete invocations by the same paths as the IR.
// Bound enumeration for menus. A complete path can still be requested directly.
func previewScopes(doc m.Document, scope string) []string {
	if scope == "" || strings.HasPrefix(scope, "nodes/") {
		return []string{scope}
	}
	fn := map[string][]m.Node{}
	for _, f := range doc.Functions {
		fn[f.ID] = f.Nodes
	}
	var paths []string
	active := map[string]bool{}
	remaining := 100000
	var visit func([]m.Node, string)
	visit = func(nodes []m.Node, prefix string) {
		for _, n := range nodes {
			if remaining <= 0 || len(paths) >= 64 {
				return
			}
			remaining--
			if n.Op != "call" || active[n.Ref] {
				continue
			}
			path := prefix + "/" + n.ID + "/" + n.Ref
			if n.Ref == scope {
				paths = append(paths, path)
				continue
			}
			active[n.Ref] = true
			visit(fn[n.Ref], path)
			delete(active, n.Ref)
		}
	}
	visit(doc.Nodes, "nodes")
	return paths
}

// previewNode constructs a disposable shader for a selected wire. Bind function
// inputs against an explicit invocation path. Leave ordinary calls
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
	paths := previewScopes(doc, scope)
	if len(paths) == 0 {
		return out, fmt.Errorf("add a call to %s before previewing its inputs", scope)
	}
	if len(paths) > 1 {
		return out, fmt.Errorf("choose an invocation of %s, for example %s", scope, paths[0])
	}
	local, err := ms.OpenGraph(&doc, "")
	if err != nil {
		return out, err
	}
	root := &frame{graph: local, copied: map[string]string{}}
	tokens := strings.Split(paths[0], "/")
	if len(tokens)%2 != 1 || len(tokens) > 2*len(doc.Functions)+1 {
		return out, fmt.Errorf("invalid call path %q", scope)
	}
	for i := 1; i < len(tokens); i += 2 {
		key, name := tokens[i], tokens[i+1]
		n := root.graph.Nodes[key]
		if n == nil || n.Op != "call" || n.Ref != name {
			return out, fmt.Errorf("unknown invocation %q", scope)
		}
		inputs := map[string]string{}
		for j, pin := range root.graph.Pins[key] {
			if j < len(n.Args) {
				inputs[pin] = n.Args[j]
			}
		}
		local, err := ms.OpenGraph(&doc, name)
		if err != nil {
			return out, err
		}
		root = &frame{root, local, inputs, map[string]string{}}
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
	val := func(x matrix.Float) string { return add(m.Constant("", m.Float, x)) }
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
	case m.WorldNormal, m.ObjectNormal, m.TangentNormal, m.WorldDirection, m.WorldPosition, m.ObjectPosition:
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
