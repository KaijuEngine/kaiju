// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Clone takes an editable snapshot, including graph layout and parameter ranges.
func (s State) Clone() State { return s.clone() }

// Revision includes artist layout and settings, even when shader output is unchanged.
func Revision(s State) string {
	data, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type Edit struct {
	TerrainChannels []string `json:"-"` // supplied by the current terrain draft

	Op        string           `json:"op"`
	Scope     string           `json:"scope,omitempty"`
	ID        string           `json:"id,omitempty"`
	Asset     string           `json:"asset,omitempty"`
	Effect    string           `json:"effect,omitempty"`
	Value     []matrix.Float   `json:"value,omitempty"`
	Source    string           `json:"source,omitempty"`
	Target    string           `json:"target,omitempty"`
	Pin       string           `json:"pin,omitempty"`
	Index     int              `json:"index,omitempty"`
	Label     string           `json:"label,omitempty"`
	Nodes     []string         `json:"nodes,omitempty"`
	Position  *[2]matrix.Float `json:"position,omitempty"`
	Node      *m.Node          `json:"node,omitempty"`
	Parameter *m.Parameter     `json:"parameter,omitempty"`
	Function  *m.Function      `json:"function,omitempty"`
	Settings  *SettingsEdit    `json:"settings,omitempty"`
	Layer     *LayerEdit       `json:"layer,omitempty"`
	Lighting  *LightingCurve   `json:"lighting,omitempty"`
	Mask      *PaintMask       `json:"mask,omitempty"`
	Response  *Response        `json:"response,omitempty"`
}

// Use pointers for optional properties so zero, false and the empty mask
// are distinguishable from properties that must retain their current value.
type SettingsEdit struct {
	Name     *string       `json:"name,omitempty"`
	Domain   *m.Domain     `json:"domain,omitempty"`
	Blend    *string       `json:"blend,omitempty"`
	TwoSided *bool         `json:"twoSided,omitempty"`
	PBR      *bool         `json:"pbr,omitempty"`
	Shadows  *bool         `json:"shadows,omitempty"`
	Skinned  *bool         `json:"skinned,omitempty"`
	Cutoff   *matrix.Float `json:"cutoff,omitempty"`
}

type LayerEdit struct {
	Name    *string       `json:"name,omitempty"`
	Enabled *bool         `json:"enabled,omitempty"`
	Solo    *bool         `json:"solo,omitempty"`
	Blend   *string       `json:"blend,omitempty"`
	Amount  *matrix.Float `json:"amount,omitempty"`
	Mask    *string       `json:"mask,omitempty"`
}

func assign[T any](dst, value *T) {
	if value != nil {
		*dst = *value
	}
}

// Patch runs on a private copy. A single batch may build an incomplete
// subgraph and wire it up later, but may only publish a complete graph.
func Patch(s State, edits []Edit, locks []Lock, resolve func(string) (State, error)) (State, error) {
	next := s.clone()
	for i, e := range edits {
		if err := e.apply(&next, resolve); err != nil {
			return State{}, fmt.Errorf("edit %d (%s): %w", i+1, e.Op, err)
		}
	}
	return checkedEdit(s, next, locks)
}

func checkedEdit(base, next State, locks []Lock) (State, error) {
	if err := CheckLocks(base, next, locks); err != nil {
		return State{}, err
	}
	if err := ValidateSource(next); err != nil {
		return State{}, err
	}
	return next, nil
}

// ValidateSource checks the Studio settings and layout as well as the graph.
// Renderer-specific resources are checked against the project separately.
func ValidateSource(next State) error {
	p, err := m.Compile(next.Doc)
	if err != nil {
		return err
	}
	// Surface outputs can be legal for a camera-facing pass but impossible
	// to evaluate while producing a projected page. Reject the edit before
	// saving a graph that the artist cannot preview or cook.
	if p.Domain == m.DomainSurface {
		rvt := p.Modules[1].SamplesRVT()
		for _, pin := range m.RVTOutputs() {
			rvt = rvt || next.Doc.Outputs[pin.ID] != ""
		}
		if rvt {
			layout, err := p.RendererLayout()
			if err != nil {
				return err
			}
			if _, err := p.RVTWriter(layout); err != nil {
				return err
			}
		}
	}
	return ValidateMetadata(next)
}

// ValidateMetadata checks editor-only fields after the graph has compiled.
func ValidateMetadata(next State) error {
	if next.Doc.Domain == m.DomainCamera && (next.Blend != "opaque" || next.TwoSided || next.PBR || next.Skinned || next.Shadows || len(next.Responses)+len(next.Masks)+len(next.Lighting) > 0 || next.Quality != nil) {
		return errors.New("camera effects require an opaque display output without mesh settings, paint, responses or quality variants")
	}
	if err := validateExploration(next); err != nil {
		return err
	}
	if err := ValidateName(next.Doc.Name); err != nil {
		return err
	}
	if next.Blend != "opaque" && next.Blend != "masked" && !m.IsBlended(next.Blend) {
		return fmt.Errorf("invalid blend %q", next.Blend)
	}
	if next.Cutoff < 0 || next.Cutoff > 1 {
		return errors.New("cutoff must be between 0 and 1")
	}
	if len(next.Frames)+len(next.Routes) > 0 {
		if err := validateLayout(next); err != nil {
			return err
		}
	}
	_, err := json.Marshal(next)
	return err
}

func (e Edit) apply(s *State, resolve func(string) (State, error)) error {
	d := &s.Doc
	switch e.Op {
	case "bake.output":
		if e.Scope != "" {
			return errors.New("bake.output needs the main graph")
		}
		return ConnectBakeOutput(d)
	case "rvt.sample":
		if e.Scope != "" || e.ID == "" {
			return errors.New("rvt.sample needs an explicit id in the main graph")
		}
		_, err := AddRVTSample(d, e.ID, e.Position)
		return err
	case "rvt.output":
		if e.Scope != "" {
			return errors.New("rvt.output needs the main graph")
		}
		return ConnectRVTOutput(d)
	case "terrain.sample":
		if e.Scope != "" || e.ID == "" {
			return errors.New("terrain.sample needs an explicit id in the main graph")
		}
		_, err := AddTerrainSample(d, e.TerrainChannels, e.Source, e.ID, e.Position)
		return err
	case "lighting.set":
		if e.Lighting == nil {
			return errors.New("missing lighting")
		}
		return SetLighting(s, *e.Lighting)
	case "mask.set":
		if e.Mask == nil {
			return errors.New("missing mask")
		}
		return SetMask(s, *e.Mask)
	case "response.set":
		if e.Response == nil {
			return errors.New("missing response")
		}
		return SetResponse(s, *e.Response)
	case "settings":
		p := e.Settings
		if p == nil {
			return errors.New("missing settings")
		}
		assign(&d.Name, p.Name)
		assign(&d.Domain, p.Domain)
		assign(&s.Blend, p.Blend)
		assign(&s.TwoSided, p.TwoSided)
		assign(&s.PBR, p.PBR)
		assign(&s.Shadows, p.Shadows)
		assign(&s.Skinned, p.Skinned)
		assign(&s.Cutoff, p.Cutoff)
	case "set":
		p := Parameter(d, e.ID)
		if p == nil {
			return fmt.Errorf("unknown parameter %q", e.ID)
		}
		if p.Type == m.Texture2D || p.Type == m.ColorTexture {
			if e.Value != nil {
				return errors.New("texture parameters take an asset")
			}
			p.Asset = e.Asset
		} else {
			if len(e.Value) == 0 || e.Asset != "" {
				return errors.New("expected a numeric value")
			}
			p.Default = slices.Clone(e.Value)
		}
	case "parameter.add", "parameter.replace":
		if e.Parameter == nil {
			return errors.New("missing parameter")
		}
		p := *e.Parameter
		p.Default = slices.Clone(p.Default)
		if p.Range != nil {
			p.Range = new(*p.Range)
		}
		old := Parameter(d, p.ID)
		if e.Op == "parameter.add" {
			if old != nil {
				return fmt.Errorf("parameter %q already exists", p.ID)
			}
			d.Parameters = append(d.Parameters, p)
		} else {
			if old == nil {
				return fmt.Errorf("unknown parameter %q", p.ID)
			}
			*old = p
		}
	case "parameter.remove", "parameter.move":
		i := slices.IndexFunc(d.Parameters, func(p m.Parameter) bool { return p.ID == e.ID })
		if i < 0 {
			return fmt.Errorf("unknown parameter %q", e.ID)
		}
		p := d.Parameters[i]
		d.Parameters = slices.Delete(d.Parameters, i, i+1)
		if e.Op == "parameter.move" {
			if e.Index < 1 || e.Index > len(d.Parameters)+1 {
				return errors.New("parameter index out of range")
			}
			d.Parameters = slices.Insert(d.Parameters, e.Index-1, p)
		}
	case "function.add", "function.replace":
		if e.Function == nil {
			return errors.New("missing function")
		}
		f := State{Doc: m.Document{Functions: []m.Function{*e.Function}}}.clone().Doc.Functions[0]
		old := (&Graph{doc: d}).function(f.ID)
		if e.Op == "function.add" {
			if old != nil {
				return fmt.Errorf("function %q already exists", f.ID)
			}
			d.Functions = append(d.Functions, f)
		} else {
			if old == nil {
				return fmt.Errorf("unknown function %q", f.ID)
			}
			// A definition replacement may contain only shader data. Preserve
			// the layout of surviving cards just as node.replace does.
			positions := make(map[string][2]matrix.Float, len(old.Nodes))
			for _, n := range old.Nodes {
				positions[n.ID] = n.Position
			}
			for i, n := range f.Nodes {
				if pos, ok := positions[n.ID]; ok {
					f.Nodes[i].Position = pos
				}
			}
			*old = f
			cleanLayout(s)
		}
	case "function.remove":
		i := slices.IndexFunc(d.Functions, func(f m.Function) bool { return f.ID == e.ID })
		if i < 0 {
			return fmt.Errorf("unknown function %q", e.ID)
		}
		d.Functions = slices.Delete(d.Functions, i, i+1)
		cleanLayout(s)
	case "stack.import", "function.import":
		if resolve == nil || e.Asset == "" {
			return errors.New("a project material asset is required")
		}
		src, err := resolve(e.Asset)
		if err != nil {
			return err
		}
		if e.Op == "stack.import" {
			return AppendStack(d, src.Doc)
		}
		return ImportFunction(d, src.Doc, e.ID)
	case "layer.add":
		return AddLayer(d, e.Effect)
	case "layer.move":
		return MoveLayer(d, e.ID, e.Index-1)
	case "layer.local":
		return MakeLocal(d, e.ID)
	case "layer.remove":
		if err := RemoveStudioLayer(s, e.ID); err != nil {
			return err
		}
		cleanLayout(s)
	case "layer.set":
		p := e.Layer
		if p == nil {
			return errors.New("missing layer properties")
		}
		stack := readStack(d)
		i, err := stack.find(e.ID)
		if err != nil {
			return err
		}
		l := stack.layers[i]
		assign(&l.Name, p.Name)
		assign(&l.Enabled, p.Enabled)
		assign(&l.Solo, p.Solo)
		assign(&l.Blend, p.Blend)
		assign(&l.Amount, p.Amount)
		assign(&l.Mask, p.Mask)
		if err := SetLayer(d, l); err != nil {
			return err
		}
		cleanLayout(s)
	case "ramp.add":
		if e.Effect != "curve" && e.Effect != "gradient" {
			return errors.New("expected curve or gradient")
		}
		_, err := AddRamp(d, e.Effect == "gradient")
		return err
	default:
		return e.graph(s)
	}
	return nil
}

func (e Edit) graph(s *State) error {
	g, err := OpenGraph(&s.Doc, e.Scope)
	if err != nil {
		return err
	}
	switch e.Op {
	case "expose":
		return Expose(&s.Doc, e.Scope, e.ID)
	case "node.add", "node.replace":
		if e.Node == nil || e.Node.ID == "" || e.Node.ID == GraphOutput {
			return errors.New("expected node with an explicit id")
		}
		n := *e.Node
		n.Args, n.Value = slices.Clone(n.Args), slices.Clone(n.Value)
		old := g.Nodes[n.ID]
		if e.Op == "node.add" {
			if old != nil {
				return fmt.Errorf("node %q already exists", n.ID)
			}
			_, err := g.Add(n, "")
			return err
		}
		if old == nil {
			return fmt.Errorf("unknown node %q", n.ID)
		}
		n.Position = old.Position
		*old = n
		cleanLayout(s)
	case "node.move":
		if e.Position == nil || g.Nodes[e.ID] == nil || e.ID == GraphOutput {
			return errors.New("expected an existing node id and position")
		}
		g.Nodes[e.ID].Position = *e.Position
	case "node.remove":
		if g.Nodes[e.ID] == nil || e.ID == GraphOutput {
			return fmt.Errorf("invalid node %q", e.ID)
		}
		g.Delete(map[string]bool{e.ID: true})
		cleanLayout(s)
	case "connect", "disconnect", "route", "unroute":
		pin := slices.Index(g.Pins[e.Target], e.Pin)
		if pin < 0 {
			return fmt.Errorf("unknown pin %s.%s", e.Target, e.Pin)
		}
		if e.Op == "connect" {
			if e.Source == "" {
				return errors.New("expected a source node")
			}
			return g.Connect(e.Source, e.Target, pin)
		}
		s.Routes = slices.DeleteFunc(s.Routes, func(r GraphRoute) bool { return r.Scope == e.Scope && r.Target == e.Target && r.Pin == pin })
		if e.Op == "disconnect" {
			return g.Connect("", e.Target, pin)
		}
		if e.Op == "route" {
			if e.Position == nil || pin >= len(g.Nodes[e.Target].Args) || g.Nodes[e.Target].Args[pin] == "" {
				return errors.New("a wire and bend position are required")
			}
			s.Routes = append(s.Routes, GraphRoute{Scope: e.Scope, Target: e.Target, Pin: pin, Position: *e.Position})
		}
	case "function.collapse", "group.add", "arrange":
		if e.Op == "arrange" && e.Nodes == nil {
			g.Arrange()
			s.Routes = slices.DeleteFunc(s.Routes, func(r GraphRoute) bool { return r.Scope == e.Scope })
			return nil
		}
		if len(e.Nodes) == 0 {
			return errors.New("select at least one node")
		}
		selected := make(map[string]bool)
		for _, id := range e.Nodes {
			if g.Nodes[id] == nil || selected[id] {
				return fmt.Errorf("unknown or duplicate node %q", id)
			}
			selected[id] = true
		}
		if e.Op == "arrange" {
			if selected[GraphOutput] {
				return errors.New("the output card cannot be moved")
			}
			// Lay only the requested cards out to the right of the artist's
			// existing graph, keeping all unrelated bends and frames.
			var cards []m.Node
			var start matrix.Float
			for _, n := range *g.list {
				if selected[n.ID] {
					cards = append(cards, n)
				} else {
					start = max(start, n.Position[0]+236)
				}
			}
			arrangeNodes(cards)
			for _, n := range cards {
				n.Position[0] += start
				g.Nodes[n.ID].Position = n.Position
			}
			s.Routes = slices.DeleteFunc(s.Routes, func(r GraphRoute) bool { return r.Scope == e.Scope && selected[r.Target] })
			return nil
		}
		if e.Op == "function.collapse" {
			if _, err := g.Collapse(selected); err != nil {
				return err
			}
			cleanLayout(s)
			return nil
		}
		if strings.TrimSpace(e.Label) == "" || slices.ContainsFunc(s.Frames, func(f GraphFrame) bool { return f.Scope == e.Scope && f.Label == e.Label }) {
			return errors.New("group needs a unique, nonempty label")
		}
		s.Frames = append(s.Frames, GraphFrame{Scope: e.Scope, Label: e.Label, Nodes: slices.Clone(e.Nodes)})
	case "group.remove":
		old := len(s.Frames)
		s.Frames = slices.DeleteFunc(s.Frames, func(f GraphFrame) bool { return f.Scope == e.Scope && f.Label == e.Label })
		if old-len(s.Frames) != 1 {
			return fmt.Errorf("unknown or ambiguous group %q", e.Label)
		}
	default:
		return fmt.Errorf("unknown material edit %q", e.Op)
	}
	return nil
}

func cleanLayout(s *State) {
	if len(s.Frames)+len(s.Routes) == 0 {
		return
	}
	scopes := map[string]*Graph{}
	graph := func(scope string) *Graph {
		if _, ok := scopes[scope]; !ok {
			scopes[scope], _ = OpenGraph(&s.Doc, scope)
		}
		return scopes[scope]
	}
	for i := range s.Frames {
		f := &s.Frames[i]
		g := graph(f.Scope)
		f.Nodes = slices.DeleteFunc(f.Nodes, func(id string) bool { return g == nil || g.Nodes[id] == nil })
	}
	s.Frames = slices.DeleteFunc(s.Frames, func(f GraphFrame) bool { return len(f.Nodes) == 0 })
	s.Routes = slices.DeleteFunc(s.Routes, func(r GraphRoute) bool {
		g := graph(r.Scope)
		if g == nil || r.Pin < 0 || r.Pin >= len(g.Pins[r.Target]) {
			return true
		}
		args := g.Nodes[r.Target].Args
		return r.Pin >= len(args) || args[r.Pin] == ""
	})
}
