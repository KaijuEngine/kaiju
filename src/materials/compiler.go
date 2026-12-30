package materials

import (
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// Compile validates the entire document and lowers only reachable expressions.
// Neither the document nor global state is modified.
func Compile(d Document) (Program, error) {
	return compileGraph(d, nil)
}

// An explicit selection lets the offline compiler lower just the bake roots
// without adding extra samplers, varyings or instance fields to the live shader.
func compileGraph(d Document, selection map[string]string) (Program, error) {
	checked, err := check(d)
	if err != nil {
		return Program{}, err
	}
	b := builder{checked: checked, stages: map[Stage]*stageBuilder{}, varyings: map[int]string{}}
	stages := []Stage{Vertex, Fragment}
	if d.Domain == DomainCompute || d.Domain == DomainCamera {
		stages = []Stage{Compute}
	}
	for _, stage := range stages {
		b.stages[stage] = &stageBuilder{Module: Module{Stage: stage, Outputs: map[string]int{}}, seen: map[string]int{}}
	}
	root := instance{graph: checked.root, path: "nodes", memo: make(map[use]int)}
	roots := selection
	if roots == nil {
		roots = d.Outputs
	}
	for _, name := range slices.Sorted(maps.Keys(roots)) {
		if selection == nil && IsBakeOutput(name) {
			continue
		}
		stage := Fragment
		if d.Domain == DomainCamera {
			stage = Compute
		}
		switch name {
		case "position":
			stage = Vertex
		case "value":
			stage = Compute
		}
		id, err := b.lower(&root, roots[name], stage)
		if err != nil {
			return Program{}, err
		}
		b.stages[stage].Outputs[name] = id
	}
	if selection == nil && b.stages[Vertex] != nil && !hasRVTOutput(d) {
		planUV(b.stages[Vertex], b.stages[Fragment])
	}
	p := Program{Domain: d.Domain}
	for _, s := range stages {
		b.stages[s].prune()
		p.Modules = append(p.Modules, b.stages[s].Module)
	}
	p.Reflection = b.reflect()
	return p, nil
}

// Emit can be called repeatedly with different targets on the same program.
func (p Program) Emit(target Backend) ([]Source, error) {
	for _, cap := range p.Reflection.Requirements {
		if target.Supports(cap) {
			continue
		}
		for _, m := range p.Modules {
			for _, ins := range m.Instructions {
				if len(ins.Origins) > 0 && slices.Contains(operationTable[ins.Op].Requires, cap) {
					return nil, &Diagnostic{Path: ins.Origins[0], Stage: m.Stage, Message: fmt.Sprintf("%s does not support %s", target.Name(), cap)}
				}
			}
		}
		return nil, problem("outputs", "%s does not support %s", target.Name(), cap)
	}
	return target.Emit(p)
}

type use struct {
	id    string
	stage Stage
}

// Bind inputs lazily. A function can use one input in the vertex stage,
// another in the fragment stage, and leave the rest unreferenced.
type instance struct {
	*graph
	path     string
	parent   *instance
	bindings map[string]string
	memo     map[use]int
}

type builder struct {
	*checked
	stages   map[Stage]*stageBuilder
	varyings map[int]string // vertex SSA value -> varying
	work     int
}

type stageBuilder struct {
	Module
	seen map[string]int
}

func (b *builder) lower(scope *instance, id string, stage Stage) (int, error) {
	key := use{id, stage}
	if v, ok := scope.memo[key]; ok {
		return v, nil
	}
	path := scope.path + "/" + id
	b.work++
	// Small acyclic functions can still expand exponentially when nested.
	if b.work > 100000 {
		return 0, problem(path, "material exceeds expansion budget")
	}
	n := scope.nodes[id]
	m := b.stages[stage]
	alias := func(index int, err error) (int, error) {
		if err != nil {
			return 0, err
		}
		m.Instructions[index].Origins = append(m.Instructions[index].Origins, path)
		scope.memo[key] = index
		return index, nil
	}
	ins := Instruction{Op: n.Op, Type: scope.types[id], Origins: []string{path}}
	switch n.Op {
	case "input":
		return alias(b.lower(scope.parent, scope.bindings[n.Ref], stage))
	case "call":
		fn := b.functions[n.Ref]
		child := instance{graph: fn, parent: scope, path: path + "/" + n.Ref, bindings: map[string]string{}, memo: map[use]int{}}
		for i, p := range fn.fn.Inputs {
			child.bindings[p.ID] = n.Args[i]
		}
		return alias(b.lower(&child, fn.fn.Result, stage))
	case "param":
		ins.Name = n.Ref
	case "const":
		ins.Value = slices.Clone(n.Value)
		if n.Type != Int {
			for i, x := range ins.Value {
				ins.Value[i] = matrix.Float(float32(x))
			}
		}
	case "interpolate":
		if stage != Fragment {
			return 0, &Diagnostic{path, stage, "interpolate is only valid in fragment evaluation"}
		}
		vertexID, err := b.lower(scope, n.Args[0], Vertex)
		if err != nil {
			return 0, err
		}
		vertex := b.stages[Vertex]
		// Uniform and literal values are already available in both stages.
		// Likewise, the primary UV is carried by the fixed vertex interface.
		switch vertex.Instructions[vertexID].Op {
		case "const", "param", "uv", "time":
			return alias(b.lower(scope, n.Args[0], Fragment))
		}
		name, ok := b.varyings[vertexID]
		if !ok {
			name = fmt.Sprintf("varying%d", len(b.varyings))
			b.varyings[vertexID] = name
			vertex.Outputs[name] = vertexID
		}
		ins.Op = "varying"
		ins.Name = name
	default:
		if !slices.Contains(operationTable[n.Op].Stages, stage) {
			return 0, &Diagnostic{path, stage, fmt.Sprintf("%s unavailable in this stage", n.Op)}
		}
		for i, arg := range n.Args {
			if i == 1 && n.Op == "select" {
				cond := m.Instructions[ins.Args[0]]
				if cond.Op == "const" {
					chosen := n.Args[2]
					if cond.Value[0] != 0 {
						chosen = n.Args[1]
					}
					return alias(b.lower(scope, chosen, stage))
				}
			}
			v, err := b.lower(scope, arg, stage)
			if err != nil {
				return 0, err
			}
			ins.Args = append(ins.Args, v)
		}
		if value := fold(ins, m.Instructions); value != nil {
			ins.Op, ins.Value, ins.Args = "const", value, nil
		}
	}
	result := m.intern(ins)
	scope.memo[key] = result
	return result, nil
}

// Only pure expressions reach this table. A stage has its own value numbers.
func (m *stageBuilder) intern(ins Instruction) int {
	key := fmt.Sprint(ins.Op, ":", ins.Type, ":", ins.Name, ":", ins.Value, ":", ins.Args)
	if id, ok := m.seen[key]; ok {
		m.Instructions[id].Origins = append(m.Instructions[id].Origins, ins.Origins...)
		return id
	}
	id := len(m.Instructions)
	m.Instructions = append(m.Instructions, ins)
	m.seen[key] = id
	return id
}

func (b *builder) reflect() Reflection {
	var r Reflection
	used := map[string]bool{}
	for _, p := range b.doc.Parameters {
		if p.KeepBinding && !resourceType(p.Type) {
			used[p.ID] = true
		}
	}
	required := map[Capability]bool{}
	next := 1
	if b.doc.Domain == DomainCompute {
		required[Storage] = true
		r.UniformBinding = 1
		next++
	}
	for output := range b.doc.Outputs {
		if _, ok := lightingOutputs[output]; ok {
			required[SurfaceLighting] = true
		}
	}
	for _, s := range b.stages {
		for _, ins := range s.Instructions {
			if ins.Op == "param" {
				used[ins.Name] = true
			}
			for _, cap := range operationTable[ins.Op].Requires {
				required[cap] = true
			}
		}
	}
	r.Requirements = slices.Sorted(maps.Keys(required))
	for _, name := range slices.Sorted(maps.Keys(used)) {
		p := b.params[name]
		if resourceType(p.Type) {
			r.Resources = append(r.Resources, Resource{Name: name, Type: p.Type, Binding: next, Asset: p.Asset})
			next++
			continue
		}
		size := uniformSize(p.Type)
		r.Fields = append(r.Fields, Field{Name: name, Type: p.Type, Offset: r.UniformSize, Size: size, Default: slices.Clone(p.Default)})
		r.UniformSize += size
	}
	if v := b.stages[Vertex]; v != nil {
		r.Varyings = make([]Varying, len(b.varyings))
		for i := range r.Varyings {
			name := fmt.Sprintf("varying%d", i)
			r.Varyings[i] = Varying{Name: name, Type: v.Instructions[v.Outputs[name]].Type, Location: 3 + i}
		}
	}
	return r
}
