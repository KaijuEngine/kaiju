// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"fmt"
	"math"
	"slices"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type LightingCurve struct {
	Layer string      `json:"layer"`
	Axis  string      `json:"axis"`
	Stops []LightStop `json:"stops"`
}

type LightStop struct {
	Position matrix.Float `json:"position"`
	Width    matrix.Float `json:"width"`
	Color    matrix.Vec3  `json:"color"`
	Mode     string       `json:"mode"`
}

func DefaultLighting(layer, axis string) LightingCurve {
	c := LightingCurve{Layer: layer, Axis: axis}
	switch axis {
	case "highlight":
		c.Stops = []LightStop{{0, 0, matrix.Vec3{}, "step"}, {.9, .035, matrix.Vec3{1, .98, .85}, "smooth"}}
	case "rim":
		c.Stops = []LightStop{{0, 0, matrix.Vec3{}, "step"}, {.96, .65, matrix.Vec3{.55, .94, 1}, "smooth"}}
	default:
		c.Stops = []LightStop{{0, 0, matrix.Vec3{.18, .22, .32}, "step"}, {.33, .03, matrix.Vec3{.58, .62, .7}, "step"}, {.7, .05, matrix.Vec3One(), "step"}}
	}
	return c
}

func (c LightingCurve) validate() error {
	if c.Axis != "diffuse" && c.Axis != "highlight" && c.Axis != "rim" {
		return fmt.Errorf("unknown lighting axis %q", c.Axis)
	}
	if len(c.Stops) < 2 || len(c.Stops) > 128 {
		return fmt.Errorf("use 2 to 128 lighting stops")
	}
	last := matrix.Float(-1)
	for i, s := range c.Stops {
		if !(s.Position > last && s.Position >= 0 && s.Position <= 1 && s.Width >= 0 && s.Width <= 1) ||
			!(s.Mode == "step" || s.Mode == "linear" || s.Mode == "smooth") {
			return fmt.Errorf("lighting stop %d needs a rising position, width in [0,1] and a supported mode", i+1)
		}
		for _, v := range s.Color {
			if !(v >= 0 && v <= math.MaxFloat32) {
				return fmt.Errorf("invalid lighting color at stop %d", i+1)
			}
		}
		last = s.Position
	}
	return nil
}

// A local function keeps the previous result and its complete graph available.
// Replace a stock lighting response, or layer over the artist's own result.
func (c LightingCurve) nodes(source string) []m.Node {
	var nodes []m.Node
	op := func(name, kind string, args ...string) string {
		id := "visual." + name
		nodes = append(nodes, m.Apply(id, kind, args...))
		return id
	}
	value := func(name string, typ m.Type, v ...matrix.Float) string {
		id := "visual." + name
		nodes = append(nodes, m.Constant(id, typ, v...))
		return id
	}
	normal := op("normal", "normal")
	var axis string
	if c.Axis == "rim" {
		axis = op("angle", "one_minus", op("facing", "saturate", op("cos", "dot", normal, op("view", "view"))))
	} else {
		light := op("direction", "light_direction", op("sun", "light"))
		if c.Axis == "diffuse" {
			axis = op("angle", "saturate", op("cos", "dot", normal, light))
		} else {
			incident := op("incident", "mul", light, value("negative", m.Float, -1))
			axis = op("angle", "saturate", op("cos", "dot", op("view", "view"), op("reflected", "reflect", incident, normal)))
		}
	}
	result := value("color0", m.Color, c.Stops[0].Color[:]...)
	for i := 1; i < len(c.Stops); i++ {
		n := fmt.Sprint(i)
		s := c.Stops[i]
		edge := value("edge"+n, m.Float, s.Position)
		lo := max(c.Stops[i-1].Position, s.Position-s.Width)
		var w string
		switch {
		case s.Mode == "step" || lo >= s.Position:
			w = op("weight"+n, "step", edge, axis)
		case s.Mode == "smooth":
			w = op("weight"+n, "smoothstep", value("start"+n, m.Float, lo), edge, axis)
		default:
			offset := op("offset"+n, "sub", axis, value("start"+n, m.Float, lo))
			w = op("weight"+n, "saturate", op("linear"+n, "div", offset, value("width"+n, m.Float, s.Position-lo)))
		}
		result = op("mix"+n, "mix", result, value("color"+n, m.Color, s.Color[:]...), w)
	}
	kind := "add"
	if c.Axis == "diffuse" {
		kind = "mul"
	}
	op("result", kind, source, result)
	return nodes
}

// A generated branch is editable like any other graph. Stop direct manipulation
// if its math was customized, rather than replacing a hand-edited subgraph.
func (c LightingCurve) managed(fn *m.Function) bool {
	if fn.Result != "visual.result" {
		return false
	}
	node := func(id string) *m.Node {
		for i := range fn.Nodes {
			if fn.Nodes[i].ID == id {
				return &fn.Nodes[i]
			}
		}
		return nil
	}
	out := node(fn.Result)
	if out == nil || len(out.Args) != 2 {
		return false
	}
	for _, n := range c.nodes(out.Args[0]) {
		old := node(n.ID)
		if old == nil || old.Op != n.Op || old.Type != n.Type || !slices.Equal(old.Args, n.Args) || !slices.Equal(old.Value, n.Value) {
			return false
		}
	}
	return true
}

func stockLightingBase(f *m.Function, axis string) string {
	for _, id := range map[string][]string{"diffuse": {"cel", "toon"}, "rim": {"rim"}, "highlight": {"highlight", "coat"}}[axis] {
		_, _, stock, _ := effectGraph(id)
		if len(f.Nodes) != len(stock.Nodes) || f.Result != stock.Result {
			continue
		}
		match := true
		for i, n := range stock.Nodes {
			x := f.Nodes[i]
			if x.ID != n.ID || x.Op != n.Op || x.Type != n.Type || x.Ref != n.Ref || !slices.Equal(x.Args, n.Args) || !slices.Equal(x.Value, n.Value) {
				match = false
				break
			}
		}
		if match {
			return "base"
		}
	}
	return f.Result
}

func SetLighting(s *State, c LightingCurve) error {
	if err := c.validate(); err != nil {
		return err
	}
	next := s.clone()
	if err := MakeLocal(&next.Doc, c.Layer); err != nil {
		return err
	}
	f := (&Graph{doc: &next.Doc}).function(c.Layer + ".local")
	if f == nil {
		return fmt.Errorf("missing lighting function for %s", c.Layer)
	}
	i := slices.IndexFunc(next.Lighting, func(x LightingCurve) bool { return x.Layer == c.Layer })
	positions := map[string][2]matrix.Float{}
	source := stockLightingBase(f, c.Axis)
	if i >= 0 {
		if !next.Lighting[i].managed(f) {
			return fmt.Errorf("customized lighting in %s, add a separate layer to sculpt", c.Layer)
		}
		for _, n := range f.Nodes {
			if n.ID == f.Result {
				source = n.Args[0]
			}
			positions[n.ID] = n.Position
		}
		previous := next.Lighting[i].nodes(source)
		ids := make(map[string]bool, len(previous))
		for _, n := range previous {
			ids[n.ID] = true
		}
		f.Nodes = slices.DeleteFunc(f.Nodes, func(n m.Node) bool { return ids[n.ID] })
	} else {
		i = len(next.Lighting)
		next.Lighting = append(next.Lighting, LightingCurve{})
	}
	c.Stops = slices.Clone(c.Stops)
	next.Lighting[i] = c
	nodes := c.nodes(source)
	arrangeNodes(nodes)
	var right matrix.Float
	for _, n := range f.Nodes {
		right = max(right, n.Position[0]+236)
	}
	for j, n := range nodes {
		nodes[j].Position[0] += right
		if pos, ok := positions[n.ID]; ok {
			nodes[j].Position = pos
		}
	}
	f.Nodes = append(f.Nodes, nodes...)
	f.Result = "visual.result"
	cleanLayout(&next)
	if _, err := m.Compile(next.Doc); err != nil {
		return err
	}
	if err := validateResponses(next); err != nil {
		return err
	}
	*s = next
	return nil
}

func validateExploration(s State) error {
	if len(s.Protections) > 0 {
		targets, err := NormalizeLocks(s, s.Protections)
		if err != nil {
			return fmt.Errorf("invalid artist protection: %w", err)
		}
		if len(targets) != len(s.Protections) {
			return fmt.Errorf("duplicate artist protection")
		}
	}
	if err := validateResponses(s); err != nil {
		return err
	}
	if len(s.Lighting)+len(s.Masks) == 0 {
		return nil
	}
	layers := readStack(&s.Doc)
	seen := map[string]bool{}
	for _, c := range s.Lighting {
		_, err := layers.find(c.Layer)
		if err != nil || seen[c.Layer] {
			return fmt.Errorf("duplicate or missing lighting layer %q", c.Layer)
		}
		if err := c.validate(); err != nil {
			return err
		}
		seen[c.Layer] = true
	}
	clear(seen)
	for _, m := range s.Masks {
		_, err := layers.find(m.Layer)
		if err != nil || seen[m.Layer] {
			return fmt.Errorf("duplicate or missing painted layer %q", m.Layer)
		}
		if err := m.validate(); err != nil {
			return err
		}
		for _, id := range m.TextureIDs() {
			if Parameter(&s.Doc, id) == nil {
				return fmt.Errorf("missing painted texture %q", id)
			}
		}
		seen[m.Layer] = true
	}
	return nil
}

// RemoveStudioLayer keeps authored metadata and generated resources in sync.
func RemoveStudioLayer(s *State, id string) error {
	next := s.clone()
	if slices.ContainsFunc(next.Masks, func(v PaintMask) bool { return v.Layer == id }) {
		if err := SetMask(&next, PaintMask{Layer: id}); err != nil {
			return err
		}
	}
	if err := RemoveLayer(&next.Doc, id); err != nil {
		return err
	}
	next.Lighting = slices.DeleteFunc(next.Lighting, func(c LightingCurve) bool { return c.Layer == id })
	if err := validateResponses(next); err != nil {
		return err
	}
	cleanLayout(&next)
	*s = next
	return nil
}
