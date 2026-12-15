// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"fmt"
	"image"
	"reflect"
	"slices"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// PaintMask stores UVs in mesh space. The grid is a rectangular region of
// equally sized tiles. Omitted dimensions keep old single-tile materials exact.
type PaintMask struct {
	Layer      string   `json:"layer"`
	Resolution int      `json:"resolution,omitempty"`
	Origin     [2]int   `json:"origin,omitzero"`
	Tiles      [2]int   `json:"tiles,omitzero"`
	Strokes    []Stroke `json:"strokes"`
}
type Stroke struct {
	Chart    string         `json:"chart,omitempty"`
	Points   []matrix.Vec2  `json:"points"`
	Pressure []matrix.Float `json:"pressure,omitempty"`
	Radius   matrix.Float   `json:"radius"`
	Hardness matrix.Float   `json:"hardness"`
	Strength matrix.Float   `json:"strength"`
	Spacing  matrix.Float   `json:"spacing"`
	Erase    bool           `json:"erase,omitempty"`
	WrapU    bool           `json:"wrapU,omitempty"`
	WrapV    bool           `json:"wrapV,omitempty"`
}

const DefaultMaskResolution = 256

// MaxMaskDimension is the per-texture and per-tile limit. A mask can span
// multiple pages while keeping each image usable by the runtime texture path.
const MaxMaskDimension = 4096
const MaxMaskPages = 4

type maskGrid struct {
	origin              [2]int
	size, width, height int
}

func (m PaintMask) grid() (maskGrid, error) {
	r := m.Resolution
	if r == 0 {
		r = DefaultMaskResolution
	}
	tiles := m.Tiles
	if tiles == [2]int{} {
		tiles = [2]int{1, 1}
	}
	if r < 128 || r > MaxMaskDimension || r&(r-1) != 0 {
		return maskGrid{}, fmt.Errorf("use a power of two from 128 to 4096 texels per tile")
	}
	for i, n := range tiles {
		if n < 1 || n > MaxMaskPages*MaxMaskDimension/r || m.Origin[i] < -4096 || m.Origin[i] > 4096 {
			return maskGrid{}, fmt.Errorf("use positive tile counts fitting %d texture pages, UV origin between -4096 and 4096", MaxMaskPages)
		}
	}
	g := maskGrid{m.Origin, r, tiles[0] * r, tiles[1] * r}
	if g.columns()*pageCount(g.height) > MaxMaskPages {
		return maskGrid{}, fmt.Errorf("paint grid exceeds %d texture pages of %d × %d texels", MaxMaskPages, MaxMaskDimension, MaxMaskDimension)
	}
	return g, nil
}

func (m PaintMask) Dimensions() (width, height int, err error) {
	g, err := m.grid()
	return g.width, g.height, err
}

func (g maskGrid) contains(p matrix.Vec2) bool {
	return p[0] >= matrix.Float(g.origin[0]) && p[0] <= matrix.Float(g.origin[0]+g.width/g.size) &&
		p[1] >= matrix.Float(g.origin[1]) && p[1] <= matrix.Float(g.origin[1]+g.height/g.size)
}

// Choose the same path for visibility checks and replay. The period spans
// the whole atlas, so an internal tile boundary never creates a second dab.
func wrappedDelta(d, period matrix.Float, wrap bool) matrix.Float {
	if wrap {
		if d > period*.5 {
			return d - period
		}
		if d < -period*.5 {
			return d + period
		}
	}
	return d
}

// A radius is at most one tile. Only the adjacent copies can overlap this
// atlas, including when interpolation takes a center just beyond an edge.
func stampCenters(center, radius, extent matrix.Float, wrap bool) ([3]matrix.Float, int) {
	c := [3]matrix.Float{center}
	n := 1
	if wrap {
		if center < radius {
			c[n] = center + extent
			n++
		}
		if center > extent-radius {
			c[n] = center - extent
			n++
		}
	}
	return c, n
}

func (m PaintMask) clone() PaintMask {
	m.Strokes = slices.Clone(m.Strokes)
	for i := range m.Strokes {
		m.Strokes[i].Points = slices.Clone(m.Strokes[i].Points)
		m.Strokes[i].Pressure = slices.Clone(m.Strokes[i].Pressure)
	}
	return m
}

func (m PaintMask) validate() error {
	grid, err := m.grid()
	if err != nil {
		return err
	}
	if len(m.Strokes) == 0 || len(m.Strokes) > 1024 {
		return fmt.Errorf("a mask requires 1..1024 strokes")
	}
	var total, clipBytes, expanded int
	for i, s := range m.Strokes {
		clipBytes += len(s.Chart)
		if clipBytes > 32<<20 {
			return fmt.Errorf("UV chart footprints exceed 32 MiB")
		}
		if s.Chart != "" && (i == 0 || m.Strokes[i-1].Chart != s.Chart) {
			clip, err := decodeChart(s.Chart, false)
			if err != nil {
				return fmt.Errorf("stroke %d: %w", i+1, err)
			}
			// Consecutive strokes on a chart share the same lookup. Bound
			// the cost of alternating between highly compressed footprints.
			if clip.end == 0 {
				expanded += clip.grid.width * clip.grid.height / 8
			}
			if expanded > 256<<20 {
				return fmt.Errorf("UV chart replay budget exceeded")
			}
		}
		total += len(s.Points)
		if len(s.Points) == 0 || total > 65536 || !(s.Radius >= 1.0/MaxMaskDimension && s.Radius <= 1 && s.Hardness >= 0 && s.Hardness <= 1 && s.Strength >= 0 && s.Strength <= 1 && s.Spacing >= .05 && s.Spacing <= 2) {
			return fmt.Errorf("stroke %d needs UV points, radius in [1/4096,1], hardness and strength in [0,1], spacing in [0.05,2] radii and at most 65536 points per mask", i+1)
		}
		if len(s.Pressure) != 0 && len(s.Pressure) != len(s.Points) {
			return fmt.Errorf("stroke %d needs one pressure value per point", i+1)
		}
		for _, v := range s.Pressure {
			if !(v >= 0 && v <= 1) {
				return fmt.Errorf("stroke %d pressure outside [0,1]", i+1)
			}
		}
		for _, p := range s.Points {
			if !grid.contains(p) {
				return fmt.Errorf("stroke %d leaves the selected UV tiles", i+1)
			}
		}
	}
	return nil
}

// A stamp touches only a few of these blocks even on a 4K mask. Accumulate
// peak pressure once per stroke, then composite and reuse the touched blocks.
const blockSide = 32

type coverageBlock [blockSide * blockSide]matrix.Float
type brushCanvas struct {
	grid   maskGrid
	image  *image.Gray
	blocks []*coverageBlock
	dirty  []int
	free   []*coverageBlock
	budget int64
	pages  []maskPage
}

func (b *brushCanvas) flush(erase bool) {
	target := matrix.Float(255)
	if erase {
		target = 0
	}
	stride := b.grid.width / blockSide
	for _, idx := range b.dirty {
		block := b.blocks[idx]
		bx, by := idx%stride*blockSide, idx/stride*blockSide
		changed := false
		for row := range blockSide {
			off := (by+row)*b.grid.width + bx
			for x, a := range block[row*blockSide : (row+1)*blockSide] {
				if a != 0 {
					v := matrix.Float(b.image.Pix[off+x])
					out := uint8(v + (target-v)*a + .5)
					changed = changed || out != b.image.Pix[off+x]
					b.image.Pix[off+x] = out
				}
			}
		}
		if changed && b.pages != nil {
			page := &b.pages[by/MaxMaskDimension*b.grid.columns()+bx/MaxMaskDimension]
			page.invalidate(bx%MaxMaskDimension, by%MaxMaskDimension)
		}
		clear(block[:])
		b.free = append(b.free, block)
		b.blocks[idx] = nil
	}
	b.dirty = b.dirty[:0]
}

func (b *brushCanvas) stamp(x, y, radius, hardness, strength matrix.Float, clip chartClip) bool {
	g := b.grid
	x0, x1 := max(0, int(x-radius)), min(g.width, int(x+radius)+1)
	y0, y1 := max(0, int(y-radius)), min(g.height, int(y+radius)+1)
	if x0 >= x1 || y0 >= y1 {
		return true
	}
	b.budget -= int64((x1 - x0) * (y1 - y0))
	if b.budget < 0 {
		return false
	}
	for by := y0 / blockSide; by <= (y1-1)/blockSide; by++ {
		for bx := x0 / blockSide; bx <= (x1-1)/blockSide; bx++ {
			idx := by*(g.width/blockSide) + bx
			block := b.blocks[idx]
			if block == nil {
				if n := len(b.free); n > 0 {
					block = b.free[n-1]
					b.free = b.free[:n-1]
				} else {
					block = new(coverageBlock)
				}
				b.blocks[idx] = block
				b.dirty = append(b.dirty, idx)
			}
			for j := max(y0, by*blockSide); j < min(y1, (by+1)*blockSide); j++ {
				dy := matrix.Float(j) + .5 - y
				for i := max(x0, bx*blockSide); i < min(x1, (bx+1)*blockSide); i++ {
					dx := matrix.Float(i) + .5 - x
					dist := matrix.Sqrt(dx*dx+dy*dy) / radius
					if dist >= 1 || !clip.contains(g, i, j) {
						continue
					}
					alpha := strength
					if dist > hardness {
						alpha *= (1 - dist) / (1 - hardness)
					}
					k := j%blockSide*blockSide + i%blockSide
					block[k] = max(block[k], alpha)
				}
			}
		}
	}
	return true
}

func (b *brushCanvas) stroke(s Stroke, clip chartClip) bool {
	g := b.grid
	size := matrix.Float(g.size)
	width, height := matrix.Float(g.width), matrix.Float(g.height)
	radius := s.Radius * size
	pressure := func(i int) matrix.Float {
		if len(s.Pressure) > 0 {
			return s.Pressure[i]
		}
		return 1
	}
	stamp := func(p matrix.Vec2, a matrix.Float) bool {
		x := (p[0] - matrix.Float(g.origin[0])) * size
		y := (p[1] - matrix.Float(g.origin[1])) * size
		xs, nx := stampCenters(x, radius, width, s.WrapU)
		ys, ny := stampCenters(y, radius, height, s.WrapV)
		// All copies composite through the same peak-coverage blocks, so a
		// soft brush or eraser crossing a corner applies strength only once.
		for _, cy := range ys[:ny] {
			for _, cx := range xs[:nx] {
				if !b.stamp(cx, cy, radius, s.Hardness, s.Strength*a, clip) {
					return false
				}
			}
		}
		return true
	}
	prev := s.Points[0]
	if !stamp(prev, pressure(0)) {
		return false
	}
	spacing := s.Spacing * s.Radius
	offset := spacing
	for i, point := range s.Points[1:] {
		dx := wrappedDelta(point[0]-prev[0], width/size, s.WrapU)
		dy := wrappedDelta(point[1]-prev[1], height/size, s.WrapV)
		if matrix.Abs(dx) > .5 || matrix.Abs(dy) > .5 {
			if !stamp(prev, pressure(i)) || !stamp(point, pressure(i+1)) {
				return false
			}
			offset = spacing
		} else {
			dist := matrix.Sqrt(dx*dx + dy*dy)
			for offset <= dist && dist > 0 {
				u := offset / dist
				if !stamp(matrix.Vec2{prev[0] + dx*u, prev[1] + dy*u}, pressure(i)+(pressure(i+1)-pressure(i))*u) {
					return false
				}
				offset += spacing
			}
			offset -= dist
		}
		prev = point
	}
	if len(s.Points) > 1 && !stamp(prev, pressure(len(s.Points)-1)) {
		return false
	}
	b.flush(s.Erase)
	return true
}

const replayBudget = 256 << 20

func (m PaintMask) Rasterize() (*image.Gray, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	g, _ := m.grid()
	canvas := newBrushCanvas(g)
	if err := canvas.replay(m.Strokes); err != nil {
		return nil, err
	}
	return canvas.image, nil
}
func newBrushCanvas(g maskGrid) brushCanvas {
	return brushCanvas{grid: g, image: image.NewGray(image.Rect(0, 0, g.width, g.height)), blocks: make([]*coverageBlock, g.width*g.height/(blockSide*blockSide)), budget: replayBudget}
}

func (b *brushCanvas) replay(strokes []Stroke) error {
	var clip chartClip
	var prev string
	for _, s := range strokes {
		if s.Chart != prev {
			var err error
			clip, err = decodeChart(s.Chart, true)
			if err != nil {
				return err
			}
			// A full chart remains unrestricted only within its saved UV
			// bounds. Expanding the grid must still clip its old strokes.
			if g := clip.grid; g.size != 0 && clip.lo == 0 && clip.end == g.width*g.height &&
				g.origin == b.grid.origin && g.width/g.size == b.grid.width/b.grid.size && g.height/g.size == b.grid.height/b.grid.size {
				clip = chartClip{}
			}
			prev = s.Chart
		}
		if !b.stroke(s, clip) {
			return fmt.Errorf("mask replay budget exceeded")
		}
	}
	return nil
}

// MaskPainter caches at most one layer's pixels outside the undo history.
// Append-only gestures composite onto the previous result. Edits, erasures
// of history and changes of scale or grid fall back to deterministic replay.
// The same budget applies with or without a cache. Use one painter per worker.
type MaskPainter struct {
	prior     PaintMask
	pixels    *image.Gray
	pages     []maskPage
	updates   []MaskUpdate
	encoder   stripEncoder
	remaining int64
}

func (p *MaskPainter) texture(m PaintMask) (string, error) {
	p.updates = nil
	if err := m.validate(); err != nil {
		return "", err
	}
	grid, _ := m.grid()
	prior, _ := p.prior.grid()
	var b brushCanvas
	strokes := m.Strokes
	n := len(p.prior.Strokes)
	if p.pixels != nil && m.Layer == p.prior.Layer && grid == prior && n <= len(strokes) && reflect.DeepEqual(strokes[:n], p.prior.Strokes) {
		if n == len(strokes) {
			return p.pages[0].asset, nil
		}
		b = brushCanvas{grid: grid, image: p.pixels, pages: p.pages, budget: p.remaining, blocks: make([]*coverageBlock, grid.width*grid.height/(blockSide*blockSide))}
		strokes = strokes[n:]
	} else {
		b = newBrushCanvas(grid)
		b.pages = grid.pages(b.image)
	}
	// Invalidate before mutation, including a partial replay on failure.
	*p = MaskPainter{encoder: p.encoder}
	if err := b.replay(strokes); err != nil {
		return "", err
	}
	ids := m.TextureIDs()
	var updates []MaskUpdate
	for i := range b.pages {
		page := &b.pages[i]
		if page.dirty.Empty() {
			continue
		}
		asset, err := page.encode(&p.encoder)
		if err != nil {
			return "", err
		}
		if asset != page.asset {
			updates = append(updates, MaskUpdate{ID: ids[i], Previous: page.asset, Asset: asset, Pixels: page.pixels, Dirty: page.dirty})
			page.asset = asset
		}
		page.dirty = image.Rectangle{}
	}
	*p = MaskPainter{prior: m.clone(), pixels: b.image, pages: b.pages, updates: updates, encoder: p.encoder, remaining: b.budget}
	return p.pages[0].asset, nil
}

// A compact atlas uses one sampler at runtime. Reject UVs outside its bounds
// before they can repeat onto other tiles. Preserve legacy single-tile graphs.
func (mask PaintMask) brushNodes(key string) []m.Node {
	g, _ := mask.grid()
	count := g.columns() * pageCount(g.height)
	var nodes []m.Node
	sum := ""
	for i := range count {
		k := pageKey(key, i)
		id := k + "texture"
		nodes = append(nodes, m.Node{ID: id, Op: "param", Ref: id})
		if i == 0 {
			nodes = append(nodes, m.Node{ID: key + "sampler", Op: "param", Ref: key + "sampler"}, m.Apply(key+"uv", "uv"))
		}
		if g.origin == [2]int{} && g.width == g.size && g.height == g.size {
			return append(nodes, m.Apply(key+"sample", "sample", id, key+"sampler", key+"uv"), m.Apply(key+"value", "x", key+"sample"))
		}
		out := k + "weighted"
		if count == 1 {
			out = key + "value"
		}
		nodes = append(nodes, g.pageNodes(key, k, out, g.pageBounds(i))...)
		if sum == "" {
			sum = out
		} else {
			next := k + "sum"
			if i == count-1 {
				next = key + "value"
			}
			nodes = append(nodes, m.Apply(next, "add", sum, out))
			sum = next
		}
	}
	return nodes
}

// Clamp each page to texel centers. Across internal page edges, cross-fade
// for precisely one texel to match bilinear filtering of a contiguous mask.
func (g maskGrid) pageNodes(root, key, out string, page image.Rectangle) []m.Node {
	nodes := []m.Node{m.Constant(key+"zero", m.Float, 0), m.Constant(key+"one", m.Float, 1)}
	for axis, name := range []string{"x", "y"} {
		k := key + name
		start := [2]int{page.Min.X, page.Min.Y}[axis]
		extent := [2]int{page.Dx(), page.Dy()}[axis]
		end := [2]int{g.width, g.height}[axis]
		nodes = append(nodes, m.Apply(k, name, root+"uv"), m.Constant(k+"Origin", m.Float, matrix.Float(g.origin[axis]+start/g.size)),
			m.Constant(k+"Scale", m.Float, matrix.Float(g.size)/matrix.Float(extent)),
			m.Apply(k+"Offset", "sub", k, k+"Origin"), m.Apply(k+"Unit", "mul", k+"Offset", k+"Scale"))
		if start > 0 || start+extent < end {
			nodes = append(nodes, m.Constant(k+"Size", m.Float, matrix.Float(extent)), m.Constant(k+"Half", m.Float, .5))
		}
		if start == 0 {
			nodes = append(nodes, m.Apply(k+"Lower", "step", key+"zero", k+"Unit"))
		} else {
			nodes = append(nodes, m.Apply(k+"Left", "mul", k+"Unit", k+"Size"), m.Apply(k+"LeftWeight", "add", k+"Left", k+"Half"),
				m.Apply(k+"Lower", "clamp", k+"LeftWeight", key+"zero", key+"one"))
		}
		if start+extent == end {
			nodes = append(nodes, m.Apply(k+"Upper", "step", k+"Unit", key+"one"))
		} else {
			nodes = append(nodes, m.Apply(k+"Remaining", "one_minus", k+"Unit"), m.Apply(k+"Right", "mul", k+"Remaining", k+"Size"),
				m.Apply(k+"RightWeight", "add", k+"Right", k+"Half"), m.Apply(k+"Upper", "clamp", k+"RightWeight", key+"zero", key+"one"))
		}
		nodes = append(nodes, m.Apply(k+"Valid", "mul", k+"Lower", k+"Upper"), m.Constant(k+"Min", m.Float, .5/matrix.Float(extent)),
			m.Apply(k+"Max", "one_minus", k+"Min"), m.Apply(k+"Coord", "clamp", k+"Unit", k+"Min", k+"Max"))
	}
	return append(nodes, m.Apply(key+"atlas", "make_uv", key+"xCoord", key+"yCoord"), m.Apply(key+"sample", "sample", key+"texture", root+"sampler", key+"atlas"),
		m.Apply(key+"coverage", "x", key+"sample"), m.Apply(key+"valid", "mul", key+"xValid", key+"yValid"), m.Apply(out, "mul", key+"coverage", key+"valid"))
}

// Resize an existing graph without moving the artist's arranged nodes.
func (s *layerStack) updateBrush(key string, prior, next PaintMask) error {
	old := map[string]bool{}
	for _, n := range prior.brushNodes(key) {
		old[n.ID] = true
	}
	start := len(s.doc.Nodes)
	for _, n := range next.brushNodes(key) {
		if cur := s.nodes[n.ID]; cur != nil {
			if !old[n.ID] {
				return fmt.Errorf("paint node %s already exists", n.ID)
			}
			cur.Op, cur.Args, cur.Value, cur.Type = n.Op, n.Args, n.Value, n.Type
			delete(old, n.ID)
		}
	}
	for _, n := range next.brushNodes(key) {
		if s.nodes[n.ID] == nil {
			s.doc.Nodes = append(s.doc.Nodes, n)
		}
	}
	if len(s.doc.Nodes) > start {
		s.placeLayerNodes(start, false)
	}
	s.doc.Nodes = slices.DeleteFunc(s.doc.Nodes, func(n m.Node) bool { return old[n.ID] })
	return nil
}

func (painter *MaskPainter) setTextures(d *m.Document, name string, mask PaintMask, previous []string) error {
	if _, err := painter.texture(mask); err != nil {
		return err
	}
	ids := mask.TextureIDs()
	for i, id := range ids {
		if i < len(previous) {
			Parameter(d, id).Asset = painter.pages[i].asset
			continue
		}
		if Parameter(d, id) != nil {
			return fmt.Errorf("paint parameter %s already exists", id)
		}
		label := name + " mask"
		if i > 0 {
			label += fmt.Sprintf(" page %d", i+1)
		}
		d.Parameters = append(d.Parameters, m.Parameter{ID: id, Label: label, Type: m.Texture2D, Asset: painter.pages[i].asset})
	}
	if len(previous) > len(ids) {
		d.Parameters = slices.DeleteFunc(d.Parameters, func(p m.Parameter) bool { return slices.Contains(previous[len(ids):], p.ID) })
	}
	return nil
}

// SetMask multiplies the painted coverage by any existing graph mask. Removing
// the last stroke restores the exact original connection.
func SetMask(s *State, mask PaintMask) error {
	return new(MaskPainter).SetMask(s, mask)
}

func (painter *MaskPainter) SetMask(s *State, mask PaintMask) (err error) {
	painter.updates = nil
	defer func() {
		if err != nil {
			painter.updates = nil
		}
	}()
	next := s.clone()
	d := &next.Doc
	stack := readStack(d)
	i, err := stack.find(mask.Layer)
	if err != nil {
		return err
	}
	l := stack.layers[i]
	key := mask.Layer + ".paint."
	j := slices.IndexFunc(next.Masks, func(x PaintMask) bool { return x.Layer == mask.Layer })
	if j >= 0 {
		for _, want := range next.Masks[j].brushNodes(key) {
			n := stack.nodes[want.ID]
			if n == nil || n.Op != want.Op || n.Ref != want.Ref || n.Type != want.Type || !slices.Equal(n.Value, want.Value) || !slices.Equal(n.Args, want.Args) {
				return fmt.Errorf("paint node %s was customized, preserve it and paint a separate layer", want.ID)
			}
		}
		if l.Mask != key+"value" && l.Mask != key+"mix" {
			return fmt.Errorf("the painted connection on %s has been customized", l.Name)
		}
		_, err := painter.texture(next.Masks[j])
		if err != nil {
			return err
		}
		previous := next.Masks[j].TextureIDs()
		for i, id := range previous {
			p := Parameter(d, id)
			if p == nil || p.Type != m.Texture2D || !painter.pages[i].matches(p.Asset) {
				return fmt.Errorf("the painted texture %s on %s was replaced manually", id, l.Name)
			}
			painter.pages[i].asset = p.Asset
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
			for _, n := range next.Masks[j].brushNodes(key) {
				owned[n.ID] = true
			}
			d.Nodes = slices.DeleteFunc(d.Nodes, func(n m.Node) bool { return owned[n.ID] })
			d.Parameters = slices.DeleteFunc(d.Parameters, func(p m.Parameter) bool { return slices.Contains(previous, p.ID) || p.ID == key+"sampler" })
			next.Masks = slices.Delete(next.Masks, j, j+1)
			*painter = MaskPainter{}
			cleanLayout(&next)
		} else {
			if err := painter.setTextures(d, l.Name, mask, previous); err != nil {
				return err
			}
			before, _ := next.Masks[j].grid()
			after, _ := mask.grid()
			if before != after {
				if err := stack.updateBrush(key, next.Masks[j], mask); err != nil {
					return err
				}
				cleanLayout(&next)
			}
			next.Masks[j] = mask.clone()
		}
	} else {
		if stack.namespaceTaken(mask.Layer + ".paint") {
			return fmt.Errorf("paint node namespace already occupied for %s", mask.Layer)
		}
		if err := painter.setTextures(d, l.Name, mask, nil); err != nil {
			return err
		}
		start := len(d.Nodes)
		d.Parameters = append(d.Parameters, m.Parameter{ID: key + "sampler", Label: l.Name + " mask sampler", Type: m.Sampler})
		d.Nodes = append(d.Nodes, mask.brushNodes(key)...)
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
