package materials

import (
	"maps"
	"slices"
)

type graph struct {
	nodes  map[string]Node
	types  map[string]Type
	inputs map[string]Type
	fn     *Function
}

type checked struct {
	doc         Document
	params      map[string]Parameter
	definitions map[string]*Function
	functions   map[string]*graph
	root        *graph
}

func check(d Document) (*checked, error) {
	if d.Version != Version {
		return nil, problem("material", "unsupported version %d", d.Version)
	}
	switch d.Domain {
	case DomainSurface, DomainUnlit, DomainLighting, DomainParticle, DomainUI, DomainPost, DomainDecal, DomainCompute, DomainCamera:
	default:
		return nil, problem("material", "unknown domain %q", d.Domain)
	}
	c := &checked{doc: d, params: map[string]Parameter{}, definitions: map[string]*Function{}, functions: map[string]*graph{}}
	for _, p := range d.Parameters {
		path := "parameters/" + p.ID
		if _, ok := c.params[p.ID]; ok || !idPattern.MatchString(p.ID) {
			return nil, problem(path, "invalid or duplicate parameter ID")
		}
		if d.Domain == DomainCamera && resourceType(p.Type) {
			return nil, problem(path, "camera effects use numeric controls and camera inputs")
		}
		if resourceType(p.Type) {
			if len(p.Default) != 0 {
				return nil, problem(path, "resource requires an asset, not numeric values")
			}
		} else {
			if numericWidth(p.Type) == 0 || p.Asset != "" {
				return nil, problem(path, "invalid uniform %q", p.Type)
			}
			if len(p.Default) > 0 {
				if err := checkValue(path, p.Type, p.Default); err != nil {
					return nil, err
				}
			}
		}
		if p.Range != nil {
			if (p.Type != Float && p.Type != Int) || p.Range[0] > p.Range[1] {
				return nil, problem(path, "invalid parameter range")
			}
			for i := range p.Range {
				if err := checkValue(path, p.Type, p.Range[i:i+1]); err != nil {
					return nil, err
				}
			}
		}
		c.params[p.ID] = p
	}
	for i := range d.Functions {
		f := &d.Functions[i]
		if _, ok := c.definitions[f.ID]; ok || !idPattern.MatchString(f.ID) {
			return nil, problem("functions/"+f.ID, "invalid or duplicate function ID")
		}
		c.definitions[f.ID] = f
	}
	for _, f := range d.Functions {
		if _, err := c.function(f.ID, "functions/"+f.ID); err != nil {
			return nil, err
		}
	}
	g, err := c.scope("nodes", d.Nodes, nil)
	if err != nil {
		return nil, err
	}
	c.root = g
	if err := c.checkOutputs(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *checked) function(id, path string) (*graph, error) {
	f, ok := c.definitions[id]
	if !ok {
		return nil, problem(path, "unknown function %q", id)
	}
	if g, visited := c.functions[id]; visited {
		if g == nil {
			return nil, problem(path, "recursive function %q", id)
		}
		return g, nil
	}
	c.functions[id] = nil // in progress
	g, err := c.scope("functions/"+id, f.Nodes, f)
	if err != nil {
		return nil, err
	}
	if t, ok := g.types[f.Result]; !ok || t != f.Output {
		return nil, problem("functions/"+id, "result %q has type %q, expected %q", f.Result, t, f.Output)
	}
	c.functions[id] = g
	return g, nil
}

func (c *checked) scope(path string, nodes []Node, fn *Function) (*graph, error) {
	g := &graph{nodes: map[string]Node{}, types: map[string]Type{}, inputs: map[string]Type{}, fn: fn}
	if fn != nil {
		for _, p := range fn.Inputs {
			if _, ok := g.inputs[p.ID]; ok || !idPattern.MatchString(p.ID) || !validType(p.Type) {
				return nil, problem(path+"/"+p.ID, "invalid or duplicate input")
			}
			g.inputs[p.ID] = p.Type
		}
	}
	for _, n := range nodes {
		if _, ok := g.nodes[n.ID]; ok || !idPattern.MatchString(n.ID) {
			return nil, problem(path+"/"+n.ID, "invalid or duplicate node ID")
		}
		g.nodes[n.ID] = n
	}
	// Check disconnected nodes too. An empty type marks the active DFS stack.
	var visit func(Node) error
	visit = func(n Node) error {
		at := path + "/" + n.ID
		if t, ok := g.types[n.ID]; ok {
			if t == "" {
				return problem(at, "dependency cycle")
			}
			return nil
		}
		g.types[n.ID] = ""
		args := make([]Type, len(n.Args))
		for i, id := range n.Args {
			child, ok := g.nodes[id]
			if !ok {
				return problem(at, "input %d references missing node %q", i, id)
			}
			if err := visit(child); err != nil {
				return err
			}
			args[i] = g.types[id]
		}
		t, err := c.infer(g, at, n, args)
		if err != nil {
			return err
		}
		g.types[n.ID] = t
		return nil
	}
	for _, n := range nodes {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return g, nil
}

func (c *checked) infer(g *graph, path string, n Node, args []Type) (Type, error) {
	if n.Op != "const" && (n.Type != "" || len(n.Value) > 0) {
		return "", problem(path, "only const accepts a literal")
	}
	if n.Op != "param" && n.Op != "input" && n.Op != "call" && n.Ref != "" {
		return "", problem(path, "unexpected reference")
	}
	if (n.Op == "param" || n.Op == "input" || n.Op == "const") && len(args) > 0 {
		return "", problem(path, "%s takes no inputs", n.Op)
	}
	switch n.Op {
	case "const":
		return n.Type, checkValue(path, n.Type, n.Value)
	case "param":
		p, ok := c.params[n.Ref]
		if !ok {
			return "", problem(path, "unknown parameter %q", n.Ref)
		}
		return p.Type, nil
	case "input":
		t, ok := g.inputs[n.Ref]
		if !ok {
			return "", problem(path, "unknown input %q", n.Ref)
		}
		return t, nil
	case "call":
		sub, err := c.function(n.Ref, path)
		if err != nil {
			return "", err
		}
		if len(args) != len(sub.fn.Inputs) {
			return "", problem(path, "%s expects %d arguments", n.Ref, len(sub.fn.Inputs))
		}
		for i, p := range sub.fn.Inputs {
			if args[i] != p.Type {
				return "", problem(path, "input %s expects %s, got %s", p.ID, p.Type, args[i])
			}
		}
		return sub.fn.Output, nil
	case "interpolate":
		if c.doc.Domain == DomainCamera {
			return "", problem(path, "interpolate requires a vertex stage")
		}
		if len(args) != 1 || numericWidth(args[0]) == 0 || numericWidth(args[0]) > 4 {
			return "", problem(path, "interpolate requires one scalar or vector")
		}
		return args[0], nil
	}
	if !AllowedInDomain(c.doc.Domain, n.Op) {
		return "", problem(path, "%s unavailable in %s graphs", n.Op, c.doc.Domain)
	}
	op, ok := operationTable[n.Op]
	if !ok {
		return "", problem(path, "unknown operation %q", n.Op)
	}
	t, err := Infer(n.Op, op.Stages[0], args)
	if err != nil {
		return "", problem(path, "%v", err)
	}
	return t, nil
}

// These outputs extend color (linear albedo) with a renderer-supplied
// lighting model. A pre-shaded surface already contains its final radiance.
var lightingOutputs = map[string]Type{
	"normal": WorldNormal, "roughness": Float, "metallic": Float,
	"occlusion": Float, "emission": Color, "transmission": Float, "normal_map": Vec4,
}

func (c *checked) checkOutputs() error {
	outputs := c.doc.Outputs
	allowed := map[string]Type{"position": ObjectPosition, "surface": Surface, "color": Color, "opacity": Float}
	if c.doc.Domain == DomainCamera {
		allowed = map[string]Type{"color": Color}
		if outputs["color"] == "" {
			return problem("outputs", "camera effect requires display color")
		}
	} else if c.doc.Domain == DomainCompute {
		allowed = map[string]Type{"value": Vec4}
		if outputs["value"] == "" {
			return problem("outputs", "compute requires value")
		}
	} else {
		if c.doc.Domain == DomainPost || c.doc.Domain == DomainUI {
			delete(allowed, "position")
		}
		if outputs["surface"] != "" {
			delete(allowed, "color")
			delete(allowed, "opacity")
		} else if outputs["color"] == "" {
			return problem("outputs", "expected surface or color")
		} else if c.doc.Domain == DomainSurface {
			maps.Copy(allowed, lightingOutputs)
			for _, port := range RVTOutputs() {
				allowed[port.ID] = port.Type
			}
		}
	}
	if SupportsBakeOutput(c.doc.Domain) {
		for _, port := range BakeOutputs() {
			allowed[port.ID] = port.Type
		}
	}
	for _, name := range slices.Sorted(maps.Keys(outputs)) {
		id := outputs[name]
		t, ok := allowed[name]
		if !ok {
			return problem("outputs/"+name, "unexpected output")
		}
		if actual := c.root.types[id]; actual != t {
			return problem("outputs/"+name, "node %q has type %q, expected %s", id, actual, t)
		}
		if name == "bake_time" {
			n := c.root.nodes[id]
			if n.Op != "const" || len(n.Value) != 1 || n.Value[0] < 0 || n.Value[0] > 86400 {
				return problem("outputs/"+name, "connect a constant snapshot time in [0,86400] seconds")
			}
		}
	}
	return nil
}
