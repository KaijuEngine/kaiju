// Graph commands deliberately accept incomplete drafts. The material compiler
// validates whole programs, whereas a pin drag must work with open inputs.
package materialstudio

import (
	"fmt"
	"slices"
	"strconv"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type GraphFrame struct {
	Scope string   `json:"scope,omitempty"`
	Label string   `json:"label"`
	Nodes []string `json:"nodes"`
}

// GraphRoute is a visual bend in one wire. Pins retain their original
// source node IDs so routing never introduces a shader operation.
type GraphRoute struct {
	Scope    string      `json:"scope,omitempty"`
	Target   string      `json:"target"`
	Pin      int         `json:"pin"`
	Position matrix.Vec2 `json:"position"`
}

const GraphOutput = "@output" // not a legal material ID

// Graph is a short-lived index over one editable scope. Rebuild it after
// structural edits. The output card is synthetic and never stored as a node.
type Graph struct {
	doc     *m.Document
	fn      *m.Function
	list    *[]m.Node
	Nodes   map[string]*m.Node
	Order   []string
	Pins    map[string][]string
	Types   map[string]m.Type
	outputs []m.Port
}

var graphOps = func() map[string]m.Operation {
	ops := map[string]m.Operation{}
	for _, op := range m.Operations() {
		ops[op.Name] = op
	}
	return ops
}()

func OpenGraph(d *m.Document, scope string) (*Graph, error) {
	g := &Graph{doc: d, list: &d.Nodes, Nodes: map[string]*m.Node{}, Pins: map[string][]string{}, Types: map[string]m.Type{}}
	if scope != "" {
		g.fn = g.function(scope)
		if g.fn == nil {
			return nil, fmt.Errorf("unknown function %q", scope)
		}
		g.list = &g.fn.Nodes
		g.outputs = []m.Port{{ID: "result", Type: g.fn.Output}}
	} else if d.Domain == m.DomainCamera {
		g.outputs = []m.Port{{ID: "color", Type: m.Color}}
	} else if d.Domain == m.DomainCompute {
		g.outputs = []m.Port{{ID: "value", Type: m.Vec4}}
	} else {
		g.outputs = []m.Port{{ID: "color", Type: m.Color}, {ID: "opacity", Type: m.Float}, {ID: "surface", Type: m.Surface}}
		if d.Domain != m.DomainUI && d.Domain != m.DomainPost {
			g.outputs = append(g.outputs, m.Port{ID: "position", Type: m.ObjectPosition})
		}
		if d.Domain == m.DomainSurface {
			g.outputs = append(g.outputs, []m.Port{{ID: "normal", Type: m.WorldNormal}, {ID: "roughness", Type: m.Float}, {ID: "metallic", Type: m.Float}, {ID: "occlusion", Type: m.Float}, {ID: "emission", Type: m.Color}, {ID: "transmission", Type: m.Float}, {ID: "normal_map", Type: m.Vec4}}...)
			g.outputs = append(g.outputs, m.RVTOutputs()...)
		}
		if m.SupportsBakeOutput(d.Domain) {
			g.outputs = append(g.outputs, m.BakeOutputs()...)
		}
	}
	for i := range *g.list {
		n := &(*g.list)[i]
		g.Nodes[n.ID] = n
		g.Order = append(g.Order, n.ID)
		g.Pins[n.ID] = g.pinNames(*n)
	}
	sink := &m.Node{ID: GraphOutput, Op: "output", Label: "Material output"}
	if g.fn != nil {
		sink.Label = "Function result"
	} else if d.Domain == m.DomainCamera {
		sink.Label = "Display RGB"
	}
	for _, p := range g.outputs {
		g.Pins[GraphOutput] = append(g.Pins[GraphOutput], p.ID)
		arg := d.Outputs[p.ID]
		if g.fn != nil {
			arg = g.fn.Result
		}
		sink.Args = append(sink.Args, arg)
	}
	g.Nodes[GraphOutput] = sink
	g.Order = append(g.Order, GraphOutput)
	for _, id := range g.Order {
		g.infer(id)
	}
	return g, nil
}

func (g *Graph) function(id string) *m.Function {
	for i := range g.doc.Functions {
		if g.doc.Functions[i].ID == id {
			return &g.doc.Functions[i]
		}
	}
	return nil
}

func (g *Graph) pinNames(n m.Node) []string {
	var names []string
	switch n.Op {
	case "interpolate":
		names = []string{"value"}
	case "call":
		if f := g.function(n.Ref); f != nil {
			for _, p := range f.Inputs {
				names = append(names, p.ID)
			}
		}
	default:
		for _, p := range graphOps[n.Op].Inputs {
			names = append(names, p.Name)
		}
	}
	return names
}

func (g *Graph) infer(id string) m.Type {
	if t, seen := g.Types[id]; seen {
		return t
	}
	n := g.Nodes[id]
	if n == nil {
		return ""
	}
	g.Types[id] = ""
	var t m.Type
	switch n.Op {
	case "const":
		t = n.Type
	case "param":
		for _, p := range g.doc.Parameters {
			if p.ID == n.Ref {
				t = p.Type
				break
			}
		}
	case "input":
		if g.fn != nil {
			for _, p := range g.fn.Inputs {
				if p.ID == n.Ref {
					t = p.Type
					break
				}
			}
		}
	case "call":
		if f := g.function(n.Ref); f != nil {
			t = f.Output
		}
	case "interpolate":
		if len(n.Args) == 1 {
			t = g.infer(n.Args[0])
		}
	default:
		// Several overloads may describe a partial expression. Show a concrete
		// output only when all matching signatures agree.
		for _, arg := range n.Args {
			g.infer(arg)
		}
		for _, sig := range graphOps[n.Op].Signatures {
			if g.matches(n, sig, -1, "") {
				if t != "" && t != sig.Output {
					return ""
				}
				t = sig.Output
			}
		}
	}
	g.Types[id] = t
	return t
}

func (g *Graph) matches(n *m.Node, sig m.Signature, pin int, t m.Type) bool {
	for i, expected := range sig.Inputs {
		actual := t
		if i != pin {
			if i >= len(n.Args) {
				continue
			}
			actual = g.Types[n.Args[i]]
		}
		if actual != "" && actual != expected {
			return false
		}
	}
	return true
}

// InputTypes lists the remaining overloads for a hovered input without
// requiring that the rest of the graph already compile.
func (g *Graph) InputTypes(id string, pin int) []m.Type {
	n := g.Nodes[id]
	if n == nil || pin < 0 || pin >= len(g.Pins[id]) {
		return nil
	}
	switch n.Op {
	case "call":
		return []m.Type{g.function(n.Ref).Inputs[pin].Type}
	case "output":
		return []m.Type{g.outputs[pin].Type}
	case "interpolate":
		return []m.Type{m.Float, m.Vec2, m.Vec3, m.Vec4, m.Color, m.Bool, m.Int, m.UV, m.WorldNormal, m.ObjectNormal, m.TangentNormal, m.WorldPosition, m.ObjectPosition, m.WorldDirection}
	}
	var types []m.Type
	for _, sig := range graphOps[n.Op].Signatures {
		if g.matches(n, sig, pin, "") && !slices.Contains(types, sig.Inputs[pin]) {
			types = append(types, sig.Inputs[pin])
		}
	}
	return types
}

// Accepts checks the same overloads as the compiler, ignoring unbound pins.
func (g *Graph) Accepts(id string, pin int, t m.Type) bool {
	n := g.Nodes[id]
	if n == nil || pin < 0 || pin >= len(g.Pins[id]) {
		return false
	}
	if t == "" {
		return true
	}
	switch n.Op {
	case "output":
		return t == g.outputs[pin].Type
	case "call":
		f := g.function(n.Ref)
		return f != nil && f.Inputs[pin].Type == t
	case "interpolate":
		switch t {
		case m.Mat3, m.Mat4, m.Texture2D, m.ColorTexture, m.Sampler, m.Light, m.Surface:
			return false
		}
		return true
	}
	for _, sig := range graphOps[n.Op].Signatures {
		if g.matches(n, sig, pin, t) {
			return true
		}
	}
	return false
}

func (g *Graph) depends(id, target string, visited map[string]bool) bool {
	if id == target {
		return true
	}
	n := g.Nodes[id]
	if n == nil || visited[id] {
		return false
	}
	visited[id] = true
	for _, arg := range n.Args {
		if g.depends(arg, target, visited) {
			return true
		}
	}
	return false
}

// Connect accepts "" as an explicit disconnect. The two alternative output
// representations (surface vs separate channels) are mutually exclusive.
func (g *Graph) Connect(src, dst string, pin int) error {
	n := g.Nodes[dst]
	if n == nil || pin < 0 || pin >= len(g.Pins[dst]) {
		return fmt.Errorf("invalid input %s[%d]", dst, pin)
	}
	if src != "" {
		if src == GraphOutput || g.Nodes[src] == nil {
			return fmt.Errorf("unknown source %q", src)
		}
		if g.depends(src, dst, map[string]bool{}) {
			return fmt.Errorf("connecting %s to %s would create a cycle", src, dst)
		}
		t := g.Types[src]
		if !g.Accepts(dst, pin, t) {
			for _, op := range []string{"rgb", "xyz", "luminance", "x", "decode_normal"} {
				for _, sig := range graphOps[op].Signatures {
					if sig.Inputs[0] == t && g.Accepts(dst, pin, sig.Output) {
						return fmt.Errorf("%s needs a conversion here. Try %s", t, op)
					}
				}
			}
			return fmt.Errorf("%s is incompatible with %s.%s", t, dst, g.Pins[dst][pin])
		}
	}
	for len(n.Args) <= pin {
		n.Args = append(n.Args, "")
	}
	n.Args[pin] = src
	if dst == GraphOutput {
		if g.fn != nil {
			g.fn.Result = src
			return nil
		}
		key := g.outputs[pin].ID
		if g.doc.Outputs == nil {
			g.doc.Outputs = map[string]string{}
		}
		if src == "" {
			delete(g.doc.Outputs, key)
			return nil
		}
		if key != "position" && !m.IsBakeOutput(key) {
			for i, p := range g.outputs {
				if p.ID != "position" && !m.IsBakeOutput(p.ID) && (p.ID == "surface") != (key == "surface") {
					delete(g.doc.Outputs, p.ID)
					n.Args[i] = ""
				}
			}
		}
		g.doc.Outputs[key] = src
	}
	return nil
}

func nextGraphID(base string, taken func(string) bool) string {
	if !taken(base) {
		return base
	}
	for i := 2; ; i++ {
		id := base + strconv.Itoa(i)
		if !taken(id) {
			return id
		}
	}
}

func (g *Graph) Add(n m.Node, source string) (string, error) {
	if n.Op == "call" {
		if g.function(n.Ref) == nil {
			return "", fmt.Errorf("unknown function %q", n.Ref)
		}
		if g.fn != nil && g.calls(n.Ref, g.fn.ID, map[string]bool{}) {
			return "", fmt.Errorf("recursive function %s", g.fn.ID)
		}
	}
	if n.ID == "" {
		n.ID = n.Op
	}
	n.ID = nextGraphID(n.ID, func(id string) bool { return g.Nodes[id] != nil })
	pins := g.pinNames(n)
	for len(n.Args) < len(pins) {
		n.Args = append(n.Args, "")
	}
	g.Nodes[n.ID] = &n
	g.Pins[n.ID] = pins
	if source != "" && g.Nodes[source] != nil && source != GraphOutput {
		for i := range pins {
			if n.Args[i] == "" && g.Accepts(n.ID, i, g.Types[source]) {
				n.Args[i] = source
				break
			}
		}
	}
	*g.list = append(*g.list, n)
	return n.ID, nil
}

func (g *Graph) calls(id, target string, seen map[string]bool) bool {
	if id == target {
		return true
	}
	if seen[id] {
		return false
	}
	seen[id] = true
	if f := g.function(id); f != nil {
		for _, n := range f.Nodes {
			if n.Op == "call" && g.calls(n.Ref, target, seen) {
				return true
			}
		}
	}
	return false
}

func (g *Graph) Copy(selected map[string]bool) []m.Node {
	var clip []m.Node
	for _, n := range *g.list {
		if selected[n.ID] {
			n.Args = slices.Clone(n.Args)
			n.Value = slices.Clone(n.Value)
			clip = append(clip, n)
		}
	}
	return clip
}

// Paste rewires internal edges and preserves valid incoming wires.
func (g *Graph) Paste(clip []m.Node, offset matrix.Vec2) ([]string, error) {
	ids := map[string]string{}
	var newIDs []string
	start := len(*g.list)
	for _, n := range clip {
		n.Args = slices.Clone(n.Args)
		n.Value = slices.Clone(n.Value)
		n.Position = matrix.Vec2(n.Position).Add(offset)
		id, err := g.Add(n, "")
		if err != nil {
			*g.list = (*g.list)[:start]
			return nil, err
		}
		ids[n.ID] = id
		newIDs = append(newIDs, id)
	}
	for _, n := range (*g.list)[start:] {
		for i, src := range n.Args {
			if id := ids[src]; id != "" {
				n.Args[i] = id
			} else if g.Nodes[src] == nil {
				n.Args[i] = ""
			}
		}
	}
	return newIDs, nil
}

func (g *Graph) Delete(selected map[string]bool) {
	for _, id := range g.Order {
		if selected[id] {
			continue
		}
		for pin, arg := range g.Nodes[id].Args {
			if !selected[arg] {
				continue
			}
			// Bypass a removed chain of unary operations where types permit.
			for steps := 0; selected[arg] && steps < len(selected); steps++ {
				n := g.Nodes[arg]
				if n == nil || len(n.Args) != 1 {
					break
				}
				arg = n.Args[0]
			}
			if selected[arg] || g.Connect(arg, id, pin) != nil {
				_ = g.Connect("", id, pin)
			}
		}
	}
	*g.list = slices.DeleteFunc(*g.list, func(n m.Node) bool { return selected[n.ID] })
}

// Collapse lifts free variables into typed input ports in stable document
// order. Preserve the result ID so consumers and output channels stay wired.
func (g *Graph) Collapse(selected map[string]bool) (string, error) {
	var f m.Function
	f.ID = nextGraphID("function", func(id string) bool { return g.function(id) != nil })
	f.Label = f.ID
	inputs := map[string]string{}
	result := ""
	for _, id := range g.Order {
		n := g.Nodes[id]
		if selected[id] {
			if n.Op == "input" || n.Op == "output" || g.Types[id] == "" {
				return "", fmt.Errorf("select resolved nodes without function inputs")
			}
			continue
		}
		for _, arg := range n.Args {
			if selected[arg] {
				if result != "" && result != arg {
					return "", fmt.Errorf("selection must have just one outgoing result")
				}
				result = arg
			}
		}
	}
	if result == "" {
		// Detached selections also work if they have a unique terminal node.
		used := map[string]bool{}
		for _, n := range *g.list {
			if selected[n.ID] {
				for _, arg := range n.Args {
					used[arg] = true
				}
			}
		}
		for _, n := range *g.list {
			if selected[n.ID] && !used[n.ID] {
				if result != "" {
					return "", fmt.Errorf("selection has multiple results")
				}
				result = n.ID
			}
		}
	}
	if result == "" {
		return "", fmt.Errorf("select a subgraph to extract")
	}
	// Disconnected, selected islands can feed an internal argument back
	// through a caller. Require a closed path to the single returned value.
	closure := map[string]bool{}
	var visit func(string)
	visit = func(id string) {
		if closure[id] || !selected[id] || g.Nodes[id] == nil {
			return
		}
		closure[id] = true
		for _, arg := range g.Nodes[id].Args {
			visit(arg)
		}
	}
	visit(result)
	for id, chosen := range selected {
		if chosen && !closure[id] {
			return "", fmt.Errorf("selection must form one connected result")
		}
	}
	f.Result = result
	f.Output = g.Types[result]
	call := m.Node{ID: result, Op: "call", Ref: f.ID, Position: g.Nodes[result].Position}
	for _, n := range *g.list {
		if !selected[n.ID] {
			continue
		}
		n.Args = slices.Clone(n.Args)
		for i, arg := range n.Args {
			if selected[arg] {
				continue
			}
			t := g.Types[arg]
			if t == "" {
				return "", fmt.Errorf("connect all inputs first")
			}
			if inputs[arg] == "" {
				input := nextGraphID("in_"+arg, func(id string) bool {
					return selected[id] || slices.ContainsFunc(f.Inputs, func(p m.Port) bool { return p.ID == id })
				})
				inputs[arg] = input
				f.Inputs = append(f.Inputs, m.Port{ID: input, Type: t})
				call.Args = append(call.Args, arg)
				f.Nodes = append(f.Nodes, m.Node{ID: input, Op: "input", Ref: input})
			}
			n.Args[i] = inputs[arg]
		}
		f.Nodes = append(f.Nodes, n)
	}
	arrangeNodes(f.Nodes)
	list := slices.DeleteFunc(*g.list, func(n m.Node) bool { return selected[n.ID] })
	*g.list = append(list, call)
	g.doc.Functions = append(g.doc.Functions, f)
	return result, nil
}

// Arrange gives every scope an independent deterministic layered layout.
func Arrange(d *m.Document) {
	arrangeNodes(d.Nodes)
	for i := range d.Functions {
		arrangeNodes(d.Functions[i].Nodes)
	}
}

func (g *Graph) Arrange() { arrangeNodes(*g.list) }

func arrangeNodes(nodes []m.Node) {
	// Assign short branches as late as possible. In particular each layer's
	// scalar weights now sit immediately beside the layer, not in one tall
	// column of constants at the left edge of the entire graph.
	type consumer struct {
		id  string
		pin int
	}
	consumers := map[string][]consumer{}
	for _, n := range nodes {
		for i, arg := range n.Args {
			if arg != "" {
				consumers[arg] = append(consumers[arg], consumer{n.ID, i})
			}
		}
	}
	level := map[string]int{}
	var rank func(string) int
	rank = func(id string) int {
		if n, ok := level[id]; ok {
			return n
		}
		level[id] = 0
		for _, use := range consumers[id] {
			level[id] = max(level[id], rank(use.id)+1)
		}
		return level[id]
	}
	columns := map[int][]*m.Node{}
	end := 0
	for i := range nodes {
		n := &nodes[i]
		col := rank(n.ID)
		end = max(end, col)
		columns[col] = append(columns[col], n)
	}
	// A backwards sweep orders input cards by their consumers' pin heights.
	// Stable ties preserve the author's ordering, including invalid drafts.
	placed := map[string]matrix.Float{}
	for i := 0; i <= end; i++ {
		column := columns[i]
		var height matrix.Float
		for _, n := range column {
			var y matrix.Float
			for _, use := range consumers[n.ID] {
				y += placed[use.id] + matrix.Float(use.pin*23)
			}
			n.Position[1] = y / matrix.Float(max(1, len(consumers[n.ID])))
			height += matrix.Float(max(1, len(n.Args))*23 + 88)
		}
		slices.SortStableFunc(column, func(a, b *m.Node) int {
			if a.Position[1] < b.Position[1] {
				return -1
			}
			if a.Position[1] > b.Position[1] {
				return 1
			}
			return 0
		})
		y := 16 - height/2
		for _, n := range column {
			n.Position = matrix.Vec2{matrix.Float(end-i) * 236, y}
			placed[n.ID] = y
			y += matrix.Float(max(1, len(n.Args))*23 + 88)
		}
	}
}
