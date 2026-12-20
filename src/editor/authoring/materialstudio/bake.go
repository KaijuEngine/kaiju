// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"errors"
	"fmt"
	"slices"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// AtlasSize returns the stored dimensions of a normalized recipe. Width
// and Height refer to a single frame throughout authoring and rebaking.
func (r BakeRecipe) AtlasSize() (int, int) {
	c := max(1, r.Columns)
	return c * r.Width, (max(1, r.Frames) + c - 1) / c * r.Height
}

// UVRegion is expressed in primary mesh UVs. All frames share this region.
func (r BakeRecipe) UVRegion() (origin, tiles [2]int) {
	origin, tiles = r.Origin, r.Tiles
	if tiles == [2]int{} {
		tiles = [2]int{1, 1}
	}
	return
}

func (r BakeRecipe) bounded() bool {
	return r.Mesh != "" || r.Frames > 1 || r.Tiles != [2]int{} || r.Origin != [2]int{}
}

// MeshPadding preserves the two-texel gutter of older recipes while allowing
// an explicit zero for data maps whose uncovered pixels must stay empty.
func (r BakeRecipe) MeshPadding() int {
	if r.Padding == nil {
		return 2
	}
	return *r.Padding
}

// FrameTime is the original source time of a stored frame. Playback time
// starts at zero even when the artist captured partway through a clip.
func (r BakeRecipe) FrameTime(frame int) float64 {
	start := 0.0
	if r.Time != nil {
		start = float64(*r.Time)
	}
	if r.Frames > 1 && r.FPS > 0 {
		start += float64(min(max(frame, 0), r.Frames-1)) / float64(r.FPS)
	}
	return start
}

func (r BakeRecipe) PlaybackFrame(clock matrix.Float) int {
	if r.Frames < 2 {
		return 0
	}
	frame := matrix.Floor(clock * r.FPS)
	return int(frame - matrix.Floor(frame/matrix.Float(r.Frames))*matrix.Float(r.Frames))
}

func (r *BakeRecipe) Normalize() error {
	if r.Padding != nil && (r.Mesh == "" || *r.Padding < 0 || *r.Padding > 32) {
		return errors.New("padding requires a mesh and 0..32 texels")
	}
	if len(r.Clip) > 512 {
		return errors.New("clip name exceeds 512 bytes")
	}
	if r.Clip != "" && r.Mesh == "" {
		return errors.New("choose a project mesh for the animation clip")
	}
	if r.Clip == "" && (r.RootMotion || r.LoopClip) {
		return errors.New("root motion and clip looping require an animation clip")
	}
	if r.Filter == "" {
		r.Filter = "linear"
	}
	if r.Filter != "nearest" && r.Filter != "linear" {
		return errors.New("use linear or nearest sampling")
	}
	if r.Kind != "uv" && (r.Frames != 0 || r.FPS != 0 || r.Columns != 0 || r.bounded()) {
		return errors.New("UV tiles, mesh inputs and flipbooks require a UV bake")
	}
	if r.Time != nil && (!(*r.Time >= 0 && *r.Time <= 86400) || r.Kind != "uv" && r.Kind != "lut") {
		return errors.New("set time in [0,86400] seconds for a UV or LUT bake")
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
	if r.Width < 2 || r.Width > 2048 || r.Height < 1 || r.Height > 2048 {
		return errors.New("choose a frame width of 2..2048 and height of 1..2048")
	}
	origin, tiles := r.UVRegion()
	for i, n := range tiles {
		if n < 1 || n > 32 || origin[i] < -4096 || origin[i] > 4096 {
			return errors.New("use 1..32 UV tiles per axis and an origin in [-4096,4096]")
		}
	}
	if r.Width%tiles[0] != 0 || r.Height%tiles[1] != 0 {
		return errors.New("each frame must divide evenly into its UV tiles")
	}
	if r.Format == "" {
		r.Format = "rgba8"
	}
	if textures.BakedPixelBytes(r.Format) == 0 {
		return errors.New("choose r8, rg8, rgba8, r16f, rg16f, rgba16f or rgba32f")
	}
	if r.Frames < 0 || r.Frames > 256 || r.Columns < 0 || r.Columns > r.Frames {
		return errors.New("use 1..256 frames and at most one column per frame")
	}
	if r.Frames > 1 {
		if r.FPS == 0 {
			r.FPS = 24
		}
		if !(r.FPS >= 0.01 && r.FPS <= 240) {
			return errors.New("flipbook FPS must be in [0.01,240]")
		}
		if r.Columns == 0 {
			r.Columns = int(matrix.Ceil(matrix.Sqrt(matrix.Float(r.Frames))))
			// Keep the familiar square layout when it fits. Wide or tall
			// frames can require a different grid to fit the same budget.
			if !r.atlasFits() {
				best := 0
				candidate := *r
				for c := 1; c <= r.Frames; c++ {
					candidate.Columns = c
					w, h := candidate.AtlasSize()
					if candidate.atlasFits() && (best == 0 || max(w, h) < best) {
						best = max(w, h)
						r.Columns = c
					}
				}
			}
		}
	} else if r.FPS != 0 || r.Columns > 1 {
		return errors.New("use at least two frames for playback")
	}
	if !r.atlasFits() {
		return errors.New("flipbook including unused cells exceeds 4096 per side or 4194304 total texels")
	}
	if r.Clip != "" && r.FrameTime(r.Frames-1) > 86400 {
		return errors.New("last clip frame exceeds the 86400 second preview limit")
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
		if len(r.Channels) > textures.BakedChannels(r.Format) {
			return errors.New("format has too few channels for this pack")
		}
	case "resize":
		if IsPaintTexture(r.Node) {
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

func (r BakeRecipe) atlasFits() bool {
	w, h := r.AtlasSize()
	return w <= 4096 && h <= 4096 && w*h <= 2048*2048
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
	components := map[m.Type]int{m.Float: 1, m.Vec2: 2, m.UV: 2, m.Vec3: 3, m.Color: 3, m.ObjectPosition: 3, m.WorldNormal: 3, m.ObjectNormal: 3, m.Vec4: 4}[typ]
	if components == 0 {
		return empty, "", errors.New("bake a scalar, UV, color, vector, position or normal wire")
	}
	if components > textures.BakedChannels(r.Format) {
		return empty, "", fmt.Errorf("%s needs %d channels, choose a wider format than %s", typ, components, r.Format)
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
	idx, w, h, half, one, zero := op("index"), val(matrix.Float(r.Width)), val(matrix.Float(r.Height)), val(.5), val(1), val(0)
	aw, _ := r.AtlasSize()
	stride := val(matrix.Float(aw))
	// Bias towards the interior of a texel so a rounded-down reciprocal of
	// a non-power-of-two width cannot move the first column into the prior row.
	row := op("floor", op("div", op("add", idx, val(.25)), stride))
	col := op("sub", idx, op("mul", row, stride))
	clock := zero
	if r.Time != nil {
		clock = val(*r.Time)
	}
	if r.Frames > 1 {
		fx := op("floor", op("div", op("add", col, half), w))
		fy := op("floor", op("div", op("add", row, half), h))
		col = op("sub", col, op("mul", fx, w))
		row = op("sub", row, op("mul", fy, h))
		frame := op("add", op("mul", fy, val(matrix.Float(r.Columns))), fx)
		// Repeat the final frame into otherwise unused atlas cells.
		frame = op("min", frame, val(matrix.Float(r.Frames-1)))
		clock = op("add", clock, op("div", frame, val(r.FPS)))
	}
	u := op("div", op("add", col, half), w)
	v := op("div", op("add", row, half), h)
	origin, tiles := r.UVRegion()
	if r.bounded() {
		remap := func(x string, i int) string {
			if tiles[i] != 1 {
				x = op("mul", x, val(matrix.Float(tiles[i])))
			}
			if origin[i] != 0 {
				x = op("add", x, val(matrix.Float(origin[i])))
			}
			return x
		}
		u, v = remap(u, 0), remap(v, 1)
	}
	uv := op("make_uv", u, v)
	axis := op("div", idx, val(matrix.Float(r.Width-1)))
	funcs := map[string]m.Function{}
	for _, fn := range s.Doc.Functions {
		funcs[fn.ID] = fn
	}
	axisSeen := false
	timeSeen, meshSeen := false, false
	used := map[string]bool{}
	bound := map[string]string{}
	bind := func(p m.Parameter) string {
		if id, ok := bound[p.ID]; ok {
			return id
		}
		d.Parameters = append(d.Parameters, p)
		id := add(m.Node{Op: "param", Ref: p.ID})
		bound[p.ID] = id
		return id
	}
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
		case "time":
			if r.Time == nil && r.Frames < 2 {
				return "", fmt.Errorf("%s: supply an explicit snapshot time or multiple frames", id)
			}
			timeSeen = true
			out = clock
		case "position", "normal", "object_normal", "vertex_color":
			if r.Mesh == "" {
				return "", fmt.Errorf("%s: select a mesh to bake %s", id, n.Op)
			}
			meshSeen = true
			t := map[string]m.Type{"position": m.ObjectPosition, "normal": m.WorldNormal, "object_normal": m.ObjectNormal, "vertex_color": m.Vec4}[n.Op]
			out = bind(m.Parameter{ID: "mesh." + n.Op, Type: t})
		case "uv":
			if lut {
				return "", fmt.Errorf("%s: UV varies outside the lookup axis", id)
			}
			out = uv
		case "input":
			out = f.inputs[n.Ref]
		case "param":
			p := Parameter(&s.Doc, n.Ref)
			if p != nil && (p.Type == m.Texture2D || p.Type == m.ColorTexture || p.Type == m.Sampler) {
				out = bind(m.Parameter{ID: "resource." + p.ID, Type: p.Type, Asset: p.Asset})
				break
			}
			vals, ok := r.Frozen[n.Ref]
			if !ok || p == nil || len(vals) == 0 {
				return "", fmt.Errorf("explicitly freeze static parameter %s or move the bake boundary", n.Ref)
			}
			used[n.Ref] = true
			out = add(m.Constant("", p.Type, vals...))
		case "const":
			out = add(*n)
		default:
			if n.Op != "call" && n.Op != "sample" {
				info, ok := m.Lookup(n.Op)
				if !ok || !slices.Contains(info.Stages, m.Compute) || len(n.Args) == 0 {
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
			} else if n.Op == "sample" {
				// No screen-space derivatives in a UV bake.
				out = op("sample_level", args[0], args[1], args[2], zero)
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
	if !timeSeen && r.Frames > 1 && r.Clip == "" {
		return empty, "", errors.New("flipbook output must depend on time")
	}
	if !meshSeen && r.Mesh != "" {
		return empty, "", errors.New("mesh bake needs position, normal or vertex color upstream")
	}
	for key := range r.Frozen {
		if !used[key] {
			return empty, "", fmt.Errorf("unused frozen input %s", key)
		}
	}
	switch typ {
	case m.Float:
		value = op("vec4", value, value, value, one)
	case m.Vec2, m.UV:
		value = op("vec4", op("x", value), op("y", value), zero, one)
	case m.Color, m.Vec3, m.ObjectPosition:
		value = op("vec4", op("x", value), op("y", value), op("z", value), one)
	case m.WorldNormal, m.ObjectNormal:
		pack := func(axis string) string { return op("mul", op("add", op(axis, value), one), half) }
		value = op("vec4", pack("x"), pack("y"), pack("z"), one)
	}
	d.Outputs["value"] = value
	p, err := m.Compile(d)
	if err == nil && r.Clip != "" && !slices.ContainsFunc(p.Reflection.Fields, func(f m.Field) bool {
		return f.Type == m.ObjectPosition || f.Type == m.WorldNormal
	}) {
		return empty, "", errors.New("a clip bake requires a position or world normal input")
	}
	return p, typ, err
}

// Atlas sampling is an ordinary editable material function. Keep the parent
// graph compact and expose the playback clock as a wire for artists to retime.
func (r BakeRecipe) atlasFunction(typ m.Type) m.Function {
	fn := m.Function{ID: "bake.region", Label: "Sample baked UV region", Output: m.Vec4}
	input := func(name string, t m.Type) string {
		fn.Inputs = append(fn.Inputs, m.Port{ID: name, Type: t})
		fn.Nodes = append(fn.Nodes, m.Node{ID: name, Op: "input", Ref: name})
		return name
	}
	add := func(n m.Node) string {
		n.ID = fmt.Sprintf("%s%d", n.Op, len(fn.Nodes))
		fn.Nodes = append(fn.Nodes, n)
		return n.ID
	}
	op := func(name string, args ...string) string { return add(m.Apply("", name, args...)) }
	val := func(x matrix.Float) string { return add(m.Constant("", m.Float, x)) }
	tex, sampler, uv := input("texture", m.Texture2D), input("sampler", m.Sampler), input("uv", m.UV)
	// Playback starts at frame zero. Time in the recipe offsets the sampled
	// source clock, not the runtime clock. Use LOD 0 and clamp each cell to
	// texel centers so adjacent frames cannot bleed into bilinear samples.
	zero, one := val(0), val(1)
	x, y := zero, zero
	if r.Frames > 1 {
		fn.ID = "bake.flipbook"
		fn.Label = fmt.Sprintf("Play %d frames at %g fps", r.Frames, r.FPS)
		frames, cols := val(matrix.Float(r.Frames)), val(matrix.Float(r.Columns))
		frame := op("floor", op("mul", input("time", m.Float), val(r.FPS)))
		quotient := func(x, y string) string { return op("floor", op("div", op("add", x, val(.25)), y)) }
		frame = op("sub", frame, op("mul", quotient(frame, frames), frames))
		y = quotient(frame, cols)
		x = op("sub", frame, op("mul", y, cols))
	}

	origin, tiles := r.UVRegion()
	coord := func(axis int, cell string, size, total int) (string, string) {
		unit := op(string("xy"[axis]), uv)
		if origin[axis] != 0 {
			unit = op("sub", unit, val(matrix.Float(origin[axis])))
		}
		if tiles[axis] != 1 {
			unit = op("div", unit, val(matrix.Float(tiles[axis])))
		}
		outside := op("or", op("less", unit, zero), op("greater", unit, one))
		local := op("mul", unit, val(matrix.Float(size)))
		local = op("clamp", local, val(.5), val(matrix.Float(size)-.5))
		if cell != zero {
			local = op("add", op("mul", cell, val(matrix.Float(size))), local)
		}
		return op("div", local, val(matrix.Float(total))), outside
	}
	w, h := r.AtlasSize()
	u, outX := coord(0, x, r.Width, w)
	v, outY := coord(1, y, r.Height, h)
	lookup := op("make_uv", u, v)
	sampled := op("sample_level", tex, sampler, lookup, zero)
	fallback := m.Constant("", m.Vec4, 0, 0, 0, 0)
	if typ == m.WorldNormal || typ == m.ObjectNormal {
		fallback = m.Constant("", m.Vec4, .5, .5, 1, 0)
	}
	fn.Result = op("select", op("or", outX, outY), add(fallback), sampled)
	arrangeNodes(fn.Nodes)
	return fn
}

// The original graph lives in Quality.Source. Keep the selected node ID and
// layout so every consumer (including masks and graph routes) stays connected.
func InsertBake(s *State, r BakeRecipe, asset string, typ m.Type) error {
	if err := r.Normalize(); err != nil {
		return err
	}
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
	// A baked height or offset can feed both deformation and shading.
	// Preserve implicit mip selection for purely fragment-side wires.
	vertex := false
	if r.Kind == "uv" && !r.bounded() {
		original, err := m.Compile(*d)
		if err != nil {
			return err
		}
		for _, mod := range original.Modules {
			if mod.Stage == m.Vertex {
				vertex = slices.ContainsFunc(mod.Instructions, func(i m.Instruction) bool {
					return slices.Contains(i.Origins, "nodes/"+r.Node)
				})
			}
		}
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
	} else if r.bounded() {
		fn := r.atlasFunction(typ)
		fn.ID = nextGraphID(fn.ID, func(id string) bool {
			return slices.ContainsFunc(d.Functions, func(f m.Function) bool { return f.ID == id })
		})
		d.Functions = append(d.Functions, fn)
		args := []string{tex, sampler, op("uv")}
		if r.Frames > 1 {
			args = append(args, op("time"))
		}
		sampled = add(m.Node{Op: "call", Ref: fn.ID, Args: args, Label: fn.Label})
	} else if vertex {
		sampled = op("sample_level", tex, sampler, op("uv"), val(0))
	} else {
		sampled = op("sample", tex, sampler, op("uv"))
	}
	// Add any conversion inputs before taking a pointer into d.Nodes.
	var conversion []string
	switch typ {
	case m.Vec2, m.UV:
		conversion = []string{op("x", sampled), op("y", sampled)}
	case m.ObjectPosition:
		conversion = []string{add(m.Constant("", m.ObjectPosition, 0, 0, 0)), op("xyz", sampled)}
	case m.WorldNormal:
		conversion = []string{add(m.Constant("", m.Mat3, 1, 0, 0, 0, 1, 0, 0, 0, 1)), op("decode_normal", sampled)}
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
	case m.Vec2:
		n.Op, n.Args = "vec2", conversion
	case m.UV:
		n.Op, n.Args = "make_uv", conversion
	case m.ObjectPosition:
		n.Op, n.Args = "add", conversion
	case m.WorldNormal:
		n.Op, n.Args = "transform_normal", conversion
	case m.ObjectNormal:
		n.Op = "decode_object_normal"
	case m.Vec4:
		last := d.Nodes[len(d.Nodes)-1]
		n.Op, n.Ref = last.Op, last.Ref
		n.Args = last.Args
		d.Nodes = d.Nodes[:len(d.Nodes)-1]
	}
	return nil
}
