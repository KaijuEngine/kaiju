package material_workspace

import (
	"errors"
	"image"
	"slices"
	"strings"
	"time"

	studio "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/localization"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

const (
	cardWidth = 174
	rowHeight = 23
	pinStart  = 40
	outputID  = studio.GraphOutput
)

// All geometry is in graph space, except the pan, canvas and pointer values
// which are in pixels. Only a committed gesture mutates the authored document.
type graphView struct {
	w           *Workspace
	model       *studio.Graph
	protections map[studio.Lock]studio.Lock
	path        []string
	selected    map[string]bool
	clipboard   []m.Node
	clipScope   string
	dirty, fit  bool
	overview    bool
	pan, size   matrix.Vec2
	zoom        matrix.Float
	start, last matrix.Vec2
	drag        string
	grab        graphHit
	hover       graphHit
	routes      map[graphHit]matrix.Vec2
	lastClick   string
	clickAt     time.Time
	img         *image.RGBA
	thumbs      map[string]*graphThumb
	fonts       graphFonts
	issue       string
}
type graphHit struct {
	id  string
	pin int // -1 output, -2 card, >=0 input
}

func (v *graphView) Bind(w *Workspace) { v.w = w; v.Reset() }
func (v *graphView) Close()            { v.fonts.close(); *v = graphView{} }
func (v *graphView) Reset() {
	v.path = nil
	v.drag = ""
	v.selected = map[string]bool{}
	v.clipboard = nil
	v.fit = true
	v.overview = false
	v.zoom = 1
	if v.w != nil {
		v.w.selected = ""
	}
	v.Refresh()
}
func (v *graphView) Scope() string {
	if len(v.path) == 0 {
		return ""
	}
	return v.path[len(v.path)-1]
}
func (v *graphView) Refresh() {
	if v.w == nil {
		return
	}
	model, err := studio.OpenGraph(&v.w.state.Doc, v.Scope())
	if err != nil {
		v.path = nil
		model, _ = studio.OpenGraph(&v.w.state.Doc, "")
		v.fit = true
	}
	v.model = model
	v.protections = v.w.state.ProtectionOwners()
	if model.Nodes[v.grab.id] == nil && (v.drag == "wire" || v.drag == "route" || v.drag == "scrub") {
		v.drag = ""
	}
	v.thumbs = map[string]*graphThumb{}
	for id := range v.selected {
		if model.Nodes[id] == nil {
			delete(v.selected, id)
		}
	}
	if model.Nodes[v.w.selected] == nil {
		v.w.selected = ""
	}
	v.routes = map[graphHit]matrix.Vec2{}
	for _, r := range v.w.state.Routes {
		if r.Scope == v.Scope() {
			v.routes[graphHit{r.Target, r.Pin}] = r.Position
		}
	}
	// Place the synthetic output immediately after the rightmost operation.
	// Never modify persisted node positions as a side effect of opening a tab.
	right := matrix.Float(0)
	for _, id := range model.Order {
		if id != outputID {
			right = max(right, model.Nodes[id].Position[0]+cardWidth+64)
		}
	}
	model.Nodes[outputID].Position = matrix.Vec2{right, -v.height(outputID) / 2}
	v.issue = ""
	program, err := m.Compile(v.w.state.Doc)
	q := &v.w.quality
	if q.overlay {
		q.nodes, q.layers = costOverlay(program, v.Scope(), v.w.state.Doc)
	}
	if err != nil {
		var diag *m.Diagnostic
		if errors.As(err, &diag) {
			head := "nodes/"
			if v.Scope() != "" {
				head = "functions/" + v.Scope() + "/"
			}
			if id, ok := strings.CutPrefix(diag.Path, head); ok {
				v.issue = id
			} else if v.Scope() != "" && diag.Path == "functions/"+v.Scope() || v.Scope() == "" && strings.HasPrefix(diag.Path, "outputs") {
				v.issue = outputID
			} else if strings.HasPrefix(diag.Path, "functions/") {
				// Surface a nested error at each calling scope as well.
				failed, _, _ := strings.Cut(strings.TrimPrefix(diag.Path, "functions/"), "/")
				for _, id := range model.Order {
					if n := model.Nodes[id]; n.Op == "call" && n.Ref == failed {
						v.issue = id
						break
					}
				}
			}
		}
	}
	v.dirty = true
}

func (v *graphView) navigate(path []string) {
	v.path = path
	v.selected = map[string]bool{}
	v.w.selected = ""
	v.drag = ""
	v.fit = true
	v.overview = false
	v.Refresh()
	v.w.refresh()
}
func (v *graphView) Enter(id string) {
	if _, err := studio.OpenGraph(&v.w.state.Doc, id); err != nil {
		v.w.status(v.w.diagnostic(err.Error()))
		return
	}
	if id == "" {
		v.navigate(nil)
		return
	}
	if i := slices.Index(v.path, id); i >= 0 {
		v.navigate(v.path[:i+1])
		return
	}
	v.navigate(append(v.path, id))
}
func (v *graphView) Up() {
	if len(v.path) > 0 {
		v.navigate(v.path[:len(v.path)-1])
	}
}

func (v *graphView) selectIDs(ids []string) {
	v.selected = map[string]bool{}
	v.w.selected = ""
	for _, id := range ids {
		if id != "" && id != outputID {
			v.selected[id] = true
			v.w.selected = id
		}
	}
	v.dirty = true
}
func (v *graphView) Select(id string) {
	v.selectIDs([]string{id})
	if v.model != nil && v.model.Nodes[id] != nil {
		v.zoom = max(.9, v.zoom)
		v.pan = v.size.Scale(.5).Subtract(v.position(id).Add(matrix.Vec2{cardWidth / 2, v.height(id) / 2}).Scale(v.zoom))
		v.fit = false
	}
	v.w.refresh()
}

func (v *graphView) edit(fn func(*studio.Graph, *studio.State) error) bool {
	// Paste, delete and collapse replace the selection optimistically.
	// Keep the original cards selected if a protection rejects the edit.
	selected, primary := v.selected, v.w.selected
	changed := v.w.edit(func(s *studio.State) error {
		g, err := studio.OpenGraph(&s.Doc, v.Scope())
		if err != nil {
			return err
		}
		return fn(g, s)
	})
	if !changed {
		v.selected, v.w.selected = selected, primary
	}
	return changed
}

func (v *graphView) Add(n m.Node) {
	pos := v.world(v.size.Scale(.5)).Subtract(matrix.Vec2{cardWidth / 2, 40})
	if v.edit(func(g *studio.Graph, s *studio.State) error {
		// Cascade new cards instead of completely obscuring the previous one.
		for i := 0; i <= len(g.Nodes); i++ {
			occupied := false
			for _, q := range g.Nodes {
				if matrix.Vec2(q.Position).Distance(pos) < 24 {
					occupied = true
					break
				}
			}
			if !occupied {
				break
			}
			pos = pos.Add(matrix.Vec2{26, 30})
		}
		n.Position = pos
		id, err := g.Add(n, v.w.selected)
		if err == nil {
			v.selectIDs([]string{id})
		}
		return err
	}) {
		if v.size[0] > 0 {
			v.Select(v.w.selected)
		}
	}
}

func (v *graphView) Arrange() {
	if v.edit(func(g *studio.Graph, s *studio.State) error {
		g.Arrange()
		s.Routes = slices.DeleteFunc(s.Routes, func(r studio.GraphRoute) bool { return r.Scope == v.Scope() })
		return nil
	}) {
		v.Frame()
	}
}

func (v *graphView) Align() {
	v.edit(func(g *studio.Graph, s *studio.State) error {
		if len(v.selected) < 2 {
			return errors.New("Select two or more cards to align")
		}
		var sorted []string
		for _, id := range g.Order {
			if v.selected[id] {
				sorted = append(sorted, id)
			}
		}
		slices.SortStableFunc(sorted, func(a, b string) int {
			if g.Nodes[a].Position[1] < g.Nodes[b].Position[1] {
				return -1
			}
			if g.Nodes[a].Position[1] > g.Nodes[b].Position[1] {
				return 1
			}
			return 0
		})
		pos := g.Nodes[sorted[0]].Position
		for _, id := range sorted {
			g.Nodes[id].Position = pos
			pos[1] += v.height(id) + 18
		}
		return nil
	})
}

func (v *graphView) Copy() {
	v.clipboard = v.model.Copy(v.selected)
	v.clipScope = v.Scope()
	v.w.status(v.w.messages().FormatLabel("editor.material.more.copied", "Copied {count} nodes", localization.Args{"count": len(v.clipboard)}))
}
func (v *graphView) Paste() {
	if len(v.clipboard) == 0 {
		return
	}
	if v.clipScope != v.Scope() {
		v.w.status(v.w.messages().Label("editor.material.controls.pasteIntoTheOriginalScopeOrExtract", "Paste into the original scope, or extract a reusable function"))
		return
	}
	offset := v.world(v.size.Scale(.5)).Subtract(v.boundsOfClipboard())
	if offset.Length() < 30 {
		offset = matrix.Vec2{32, 32}
	}
	v.paste(offset)
}
func (v *graphView) boundsOfClipboard() matrix.Vec2 {
	lo, hi := matrix.Vec2(v.clipboard[0].Position), matrix.Vec2(v.clipboard[0].Position)
	for _, n := range v.clipboard {
		lo = matrix.Vec2Min(lo, n.Position)
		hi = matrix.Vec2Max(hi, n.Position)
	}
	return lo.Add(hi).Add(matrix.Vec2{cardWidth, 75}).Scale(.5)
}
func (v *graphView) paste(offset matrix.Vec2) {
	v.edit(func(g *studio.Graph, s *studio.State) error {
		ids, err := g.Paste(v.clipboard, offset)
		if err == nil {
			v.selectIDs(ids)
		}
		return err
	})
}
func (v *graphView) Duplicate() {
	if len(v.selected) == 0 {
		return
	}
	previous := v.clipboard
	v.clipboard = v.model.Copy(v.selected)
	v.paste(matrix.Vec2{32, 32})
	v.clipboard = previous
}

func (v *graphView) Group(label string) {
	if strings.TrimSpace(label) == "" {
		label = "Group"
	}
	v.edit(func(g *studio.Graph, s *studio.State) error {
		if len(v.selected) == 0 {
			return errors.New("Select cards to group")
		}
		f := studio.GraphFrame{Scope: v.Scope(), Label: label}
		for _, id := range g.Order {
			if v.selected[id] {
				f.Nodes = append(f.Nodes, id)
			}
		}
		v.removeFrames(s)
		s.Frames = append(s.Frames, f)
		return nil
	})
}
func (v *graphView) removeFrames(s *studio.State) {
	s.Frames = slices.DeleteFunc(s.Frames, func(f studio.GraphFrame) bool {
		return f.Scope == v.Scope() && slices.ContainsFunc(f.Nodes, func(id string) bool { return v.selected[id] })
	})
}
func (v *graphView) Ungroup() {
	v.edit(func(_ *studio.Graph, s *studio.State) error { v.removeFrames(s); return nil })
}
func (v *graphView) cleanup(s *studio.State) {
	s.Routes = slices.DeleteFunc(s.Routes, func(r studio.GraphRoute) bool { return r.Scope == v.Scope() && v.selected[r.Target] })
	for i := range s.Frames {
		f := &s.Frames[i]
		if f.Scope == v.Scope() {
			f.Nodes = slices.DeleteFunc(f.Nodes, func(id string) bool { return v.selected[id] })
		}
	}
	s.Frames = slices.DeleteFunc(s.Frames, func(f studio.GraphFrame) bool { return len(f.Nodes) == 0 })
}
func (v *graphView) Delete() {
	if len(v.selected) == 0 {
		return
	}
	v.edit(func(g *studio.Graph, s *studio.State) error {
		g.Delete(v.selected)
		v.cleanup(s)
		v.selectIDs(nil)
		return nil
	})
}
func (v *graphView) Collapse() {
	v.edit(func(g *studio.Graph, s *studio.State) error {
		id, err := g.Collapse(v.selected)
		if err != nil {
			return err
		}
		v.cleanup(s)
		v.selectIDs([]string{id})
		return nil
	})
}

func (v *graphView) height(id string) matrix.Float {
	return matrix.Float(56 + max(1, len(v.model.Pins[id]))*rowHeight)
}
func (v *graphView) position(id string) matrix.Vec2 {
	p := matrix.Vec2(v.model.Nodes[id].Position)
	if v.drag == "move" && v.selected[id] {
		return p.Add(v.last.Subtract(v.start).Scale(1 / v.zoom))
	}
	return p
}
func (v *graphView) point(hit graphHit) matrix.Vec2 {
	p := v.position(hit.id)
	if hit.pin < 0 {
		return p.Add(matrix.Vec2{cardWidth, pinStart})
	}
	return p.Add(matrix.Vec2{0, pinStart + matrix.Float(hit.pin*rowHeight)})
}
func (v *graphView) bounds(ids []string) (lo, hi matrix.Vec2) {
	lo = matrix.Vec2Largest()
	hi = lo.Scale(-1)
	for _, id := range ids {
		if v.model.Nodes[id] == nil {
			continue
		}
		p := v.position(id)
		lo = matrix.Vec2Min(lo, p)
		hi = matrix.Vec2Max(hi, p.Add(matrix.Vec2{cardWidth, v.height(id)}))
	}
	return
}
func (v *graphView) Frame() { v.fit = true; v.overview = true; v.dirty = true }
func (v *graphView) fitAll() {
	lo, hi := v.bounds(v.model.Order)
	extent := hi.Subtract(lo)
	v.zoom = max(.015, min(1, (v.size[0]-48)/extent[0], (v.size[1]-56)/extent[1]))
	v.pan = v.size.Scale(.5).Subtract(lo.Add(hi).Scale(v.zoom / 2))
	if !v.overview && v.zoom < .9 {
		// Start in a readable context around the result rather than shrinking
		// every title into a few pixels. Frame is the explicit overview.
		v.zoom = .9
		v.pan = matrix.Vec2{v.size[0] - 24 - hi[0]*v.zoom, v.size[1] * .5}
	}
	v.fit = false
}
func (v *graphView) screen(p matrix.Vec2) matrix.Vec2 { return v.pan.Add(p.Scale(v.zoom)) }
func (v *graphView) world(p matrix.Vec2) matrix.Vec2  { return p.Subtract(v.pan).Scale(1 / v.zoom) }
func (v *graphView) zoomAt(p matrix.Vec2, factor matrix.Float) {
	v.overview = false
	center := v.world(p)
	v.zoom = max(.015, min(2, v.zoom*factor))
	v.pan = p.Subtract(center.Scale(v.zoom))
	v.dirty = true
}
