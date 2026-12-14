package automation

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"image/png"
	"slices"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// VFXOptions shares time and contact sheet layout between both renderers.
// Span controls vertical orthographic size on CPU or framing diameter in Vulkan.
type VFXOptions struct {
	Time          float64             `json:"time"`
	Times         []float64           `json:"times"`
	Columns       int                 `json:"columns"`
	Width         int                 `json:"width"`
	Height        int                 `json:"height"`
	Span          matrix.Float        `json:"span"`
	LookAt        matrix.Vec3         `json:"lookAt"`
	Layer         string              `json:"layer"`
	Solo          []string            `json:"solo"`
	Moving        *bool               `json:"moving"`
	Trigger       *string             `json:"trigger"`
	Parameters    vfx.ParameterValues `json:"parameters"`
	Yaw           matrix.Float        `json:"yaw"`
	Pitch         matrix.Float        `json:"pitch"`
	Studio        string              `json:"studio"`
	Exposure      matrix.Float        `json:"exposure"`
	Transparent   bool                `json:"transparent"`
	Overdraw      *bool               `json:"overdraw"`
	Quality       *int                `json:"qualityPercent"`
	Resolution    *string             `json:"resolution"`
	ProfileFrames int                 `json:"profileFrames"`
	Settle        int                 `json:"settle"`
	right, up     matrix.Vec3
}

// VFXSamples validates capture options for headless and editor sessions.
// Times are rounded to fixed 60 Hz ticks and keep the caller's order.
func VFXSamples(a Args, sheet bool) (VFXOptions, error) {
	o := VFXOptions{Time: 1, Width: 960, Height: 540, Span: 5.5, LookAt: matrix.Vec3{0, 1, 0}, Pitch: -20, Exposure: 1, Settle: 3}
	opts := Args{}
	for _, k := range []string{"time", "times", "columns", "width", "height", "span", "lookAt", "layer", "solo", "moving", "trigger", "parameters", "yaw", "pitch", "studio", "exposure", "transparent", "overdraw", "qualityPercent", "resolution", "profileFrames", "settle"} {
		if v, ok := a[k]; ok {
			if v == nil {
				return o, fmt.Errorf("vfx: %s cannot be null", k)
			}
			if values, ok := v.([]any); ok {
				for _, item := range values {
					if item == nil {
						return o, fmt.Errorf("vfx: %s cannot contain null", k)
					}
				}
			}
			opts[k] = v
		}
	}
	if name, ok := opts["solo"].(string); ok {
		opts["solo"] = []string{name}
	} else if empty, ok := opts["solo"].(Args); ok && len(empty) == 0 {
		// Empty Lua tables arrive as objects.
		opts["solo"] = []string{}
	}
	raw, err := json.Marshal(opts)
	if err != nil {
		return o, err
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return o, fmt.Errorf("vfx sample options: %w", err)
	}
	if !(o.Yaw >= -360 && o.Yaw <= 360 && o.Pitch >= -89 && o.Pitch <= 89 && o.Exposure >= 0.01 && o.Exposure <= 16) {
		return o, errors.New("vfx: yaw must be in [-360,360], pitch in [-89,89] degrees and exposure in [0.01,16]")
	}
	switch o.Studio {
	case "", "night", "studio", "day", "black":
	default:
		return o, errors.New("vfx: studio must be night, studio, day or black")
	}
	if opts["profileFrames"] != nil && (o.ProfileFrames < 1 || o.ProfileFrames > 120) {
		return o, errors.New("vfx: use 1..120 profileFrames")
	}
	if o.Settle < 0 || o.Settle > 300 {
		return o, errors.New("settle must be between 0 and 300 frames")
	}
	y, p := matrix.Deg2Rad(o.Yaw), matrix.Deg2Rad(o.Pitch)
	o.right = matrix.Vec3{matrix.Cos(y), 0, -matrix.Sin(y)}
	o.up = matrix.Vec3{matrix.Sin(y) * matrix.Sin(p), matrix.Cos(p), matrix.Cos(y) * matrix.Sin(p)}
	if opts["layer"] != nil {
		if o.Layer == "" || opts["solo"] != nil {
			return o, errors.New("vfx: use a single layer name or solo")
		}
		o.Solo = []string{o.Layer}
	}
	if opts["times"] == nil {
		o.Times = []float64{o.Time}
	} else if !sheet || opts["time"] != nil || len(o.Times) < 1 || len(o.Times) > 16 {
		return o, errors.New("vfx: use time or, for a contact sheet, 1..16 times")
	}
	for i, t := range o.Times {
		if !(t >= 0 && t <= 120) {
			return o, errors.New("vfx: sample time must be 0..120 seconds")
		}
		o.Times[i] = matrix.Round(t/vfx.Tick) * vfx.Tick
	}
	if opts["columns"] == nil {
		o.Columns = int(matrix.Ceil(matrix.Sqrt(float64(len(o.Times)))))
	}
	if o.Columns < 1 || o.Columns > len(o.Times) || o.Width < o.Columns ||
		o.Height < o.Rows() || o.Width > 2048 || o.Height > 2048 || !(o.Span >= 0.001 && o.Span <= 1e6) {
		return o, errors.New("vfx: choose 1..frame count columns, up to 2048 pixels per side, at least one pixel per cell, and span 0.001..1000000")
	}
	return o, nil
}

func (o *VFXOptions) Rows() int { return (len(o.Times) + o.Columns - 1) / o.Columns }

// Order lets both renderers replay once in chronological order while
// preserving the requested row-major slots, even for repeated samples.
func (o *VFXOptions) Order() []int {
	order := make([]int, len(o.Times))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int { return cmp.Compare(o.Times[i], o.Times[j]) })
	return order
}

type vfxReplay struct {
	plan     *vfx.Plan
	layers   []vfx.Layer
	player   vfx.Player
	moving   bool
	trigger  string
	tick     int
	visible  []bool
	peak     []int
	peakLive int
	cost     int
}

func (o *VFXOptions) replay(ctx context.Context, data []byte) (*vfxReplay, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	effect, plan, err := vfx.DecodePlan(data)
	if err != nil {
		return nil, err
	}
	visible, err := o.visibleLayers(plan)
	if err != nil {
		return nil, err
	}
	s := &vfxReplay{plan: plan, layers: effect.Layers, tick: -1, visible: visible, peak: make([]int, plan.Layers())}
	s.moving = o.Moving != nil && *o.Moving
	if o.Trigger != nil {
		s.trigger = *o.Trigger
	}
	if s.trigger != "" && !plan.HasTrigger(s.trigger) {
		return nil, fmt.Errorf("vfx: unknown trigger %q", s.trigger)
	}
	if err := o.Parameters.Validate(plan); err != nil {
		return nil, err
	}
	s.player, _ = plan.NewPool(1).Acquire()
	if o.Parameters != nil {
		if err := o.Parameters.Apply(plan, s.player); err != nil {
			s.player.Release()
			return nil, err
		}
	}
	if s.trigger != "" {
		s.player.Trigger(s.trigger)
	}
	return s, nil
}

func (o *VFXOptions) visibleLayers(plan *vfx.Plan) ([]bool, error) {
	visible := make([]bool, plan.Layers())
	for i := range visible {
		visible[i] = len(o.Solo) == 0
	}
	for _, name := range o.Solo {
		found := false
		for i := range visible {
			if plan.LayerName(i) == name {
				visible[i], found = true, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("vfx: unknown layer %q", name)
		}
	}
	return visible, nil
}

// The workspace starts at -1. Frame zero already contains time-zero bursts.
// Hidden layers keep running and count toward budgets exactly as in the editor.
func (s *vfxReplay) advance(ctx context.Context, seconds float64, timings *[]time.Duration) error {
	target := int(matrix.Round(seconds / vfx.Tick))
	for s.tick < target {
		if err := ctx.Err(); err != nil {
			return err
		}
		origin := vfxdoc.PreviewOrigin(matrix.Vec3{}, s.tick+1, s.moving)
		if timings != nil {
			start := time.Now()
			s.player.Step(vfx.Tick, origin)
			*timings = append(*timings, time.Since(start))
		} else {
			s.player.Step(vfx.Tick, origin)
		}
		s.tick++
		live := 0
		for i := range s.peak {
			n := len(s.player.Sprites(i))
			s.peak[i] = max(s.peak[i], n)
			live += n
		}
		s.peakLive = max(s.peakLive, live)
		s.cost += live
		if s.cost > 120_000_000 {
			return errors.New("vfx: simulation exceeds 120 million sprite-ticks, reduce sample time or emission")
		}
	}
	return ctx.Err()
}

func profileVFX(ctx context.Context, data []byte, a Args) (any, error) {
	o, err := VFXSamples(a, false)
	if err != nil {
		return nil, err
	}
	s, err := o.replay(ctx, data)
	if err != nil {
		return nil, err
	}
	defer s.player.Release()
	timings := make([]time.Duration, 0, int(matrix.Round(o.Times[0]/vfx.Tick))+1)
	if err := s.advance(ctx, o.Times[0], &timings); err != nil {
		return nil, err
	}
	live, visible, dropped := 0, 0, uint64(0)
	layers := make([]Args, s.plan.Layers())
	for i := range layers {
		sprites := s.player.Sprites(i)
		n, missed := len(sprites), s.player.Dropped(i)
		live += n
		dropped += missed
		if s.visible[i] {
			visible += n
		}
		layers[i] = Args{"name": s.plan.LayerName(i), "capacity": s.plan.LayerCapacity(i), "visible": s.visible[i], "live": n, "peakLive": s.peak[i], "dropped": missed}
		sprites = s.player.RenderSprites(i)
		layers[i]["renderInstances"] = len(sprites)
		if len(sprites) != 0 {
			// Match the renderer's facing-independent half-diagonal bounds.
			lo, hi := matrix.Vec3Inf(1), matrix.Vec3Inf(-1)
			for j := range sprites {
				if j%4096 == 0 && ctx.Err() != nil {
					return nil, ctx.Err()
				}
				sprite := &sprites[j]
				r := matrix.Sqrt(sprite.Width*sprite.Width+sprite.Height*sprite.Height) * .5
				if s.plan.Light(i) {
					r = sprite.Width
				}
				ext := matrix.Vec3{r, r, r}
				lo = matrix.Vec3Min(lo, sprite.Position.Subtract(ext))
				hi = matrix.Vec3Max(hi, sprite.Position.Add(ext))
			}
			if lo.IsNaN() || hi.IsNaN() || lo.IsInf(0) || hi.IsInf(0) {
				return nil, fmt.Errorf("vfx: non-finite bounds for layer %q", s.plan.LayerName(i))
			}
			layers[i]["bounds"] = Args{"min": lo, "max": hi}
		}
	}
	slices.Sort(timings)
	var total time.Duration
	for _, d := range timings {
		total += d
	}
	return Args{
		"name": s.plan.Name(), "time": o.Times[0], "ticks": len(timings), "moving": s.moving, "trigger": s.trigger,
		"overrides": o.Parameters.Clone(),
		"capacity":  s.plan.Capacity(), "renderCapacity": s.plan.RenderCapacity(), "live": live, "visible": visible, "peakLive": s.peakLive, "dropped": dropped, "layers": layers,
		"measurement": "Single-thread CPU Step from tick zero, excluding setup, bounds and rendering",
		"cpuTotalNs":  total.Nanoseconds(), "cpuMeanNs": total.Nanoseconds() / int64(len(timings)),
		"cpuP95Ns": timings[(95*len(timings)-1)/100].Nanoseconds(),
	}, nil
}

func captureVFX(ctx context.Context, data []byte, a Args) (mcp.Result, error) {
	o, err := VFXSamples(a, true)
	if err != nil {
		return mcp.Result{}, err
	}
	if o.ProfileFrames != 0 || o.Quality != nil || o.Resolution != nil {
		return mcp.Result{}, errors.New("vfx: profileFrames, qualityPercent and resolution require the editor")
	}
	if o.Transparent && (o.Studio != "" || o.Overdraw != nil && *o.Overdraw) {
		return mcp.Result{}, errors.New("vfx: transparent needs the default background without overdraw")
	}
	background := matrix.Vec3{.003, .004, .012}
	switch o.Studio {
	case "black":
		background = matrix.Vec3{}
	case "studio":
		background = matrix.Vec3{.15, .15, .15}
	case "day":
		background = matrix.Vec3{.67, .82, 1}
	}
	if o.Transparent {
		background = matrix.Vec3{}
	}
	s, err := o.replay(ctx, data)
	if err != nil {
		return mcp.Result{}, err
	}
	defer s.player.Release()
	masks := make(map[string]*image.Gray)
	for i, visible := range s.visible {
		id := s.plan.Texture(i)
		if _, ok := vfx.BuiltinTexture(id); !visible || !ok || masks[id] != nil {
			continue
		}
		masks[id], err = vfx.DecodeTextureMask(id)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, o.Width, o.Height))
	w, h := o.Width/o.Columns, o.Height/o.Rows()
	pixels := make([]vfxPixel, w*h)
	frames := make([]Args, len(o.Times))
	budget := 64_000_000
	for _, i := range o.Order() {
		if err := s.advance(ctx, o.Times[i], nil); err != nil {
			return mcp.Result{}, err
		}
		clear(pixels)
		before := budget
		live := 0
		instances := 0
		for _, additive := range []bool{false, true} {
			if additive {
				for j := range pixels {
					pixels[j].resolve(background)
				}
			}
			for j, selected := range s.visible {
				if !selected || s.plan.Additive(j) != additive {
					continue
				}
				live += len(s.player.Sprites(j))
				if s.plan.Light(j) || s.plan.Distortion(j) {
					continue
				}
				sprites := s.player.RenderSprites(j)
				instances += len(sprites)
				appearance := &s.layers[j].Appearance
				mask := masks[appearance.Texture]
				for k, sprite := range sprites {
					if k%1024 == 0 && ctx.Err() != nil {
						return mcp.Result{}, ctx.Err()
					}
					if err := o.drawSprite(ctx, pixels, w, h, sprite, appearance, mask, additive, &budget); err != nil {
						return mcp.Result{}, err
					}
				}
			}
		}
		x0, y0 := (i%o.Columns)*w, (i/o.Columns)*h
		for j, p := range pixels {
			base := img.PixOffset(x0+j%w, y0+j/w)
			alpha := byte(255)
			if o.Transparent {
				alpha = byte(255 * p.coverage)
			}
			if o.Overdraw != nil && *o.Overdraw {
				n := matrix.Float(p.hits)
				p.rgb = matrix.Vec3{max(0, n-2) * .25, min(1, n*.25), min(1, n) * .5}
			}
			for k, c := range p.rgb {
				img.Pix[base+k] = byte(255 * matrix.Sqrt(1-1/(1+c*o.Exposure)))
				alpha = max(alpha, img.Pix[base+k])
			}
			img.Pix[base+3] = alpha
		}
		frames[i] = Args{"time": o.Times[i], "tick": s.tick, "visible": live, "renderInstances": instances, "spriteRectPixels": before - budget, "moving": s.moving, "trigger": s.trigger, "yaw": o.Yaw, "pitch": o.Pitch, "studio": o.Studio, "exposure": o.Exposure}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return mcp.Result{}, err
	}
	result := Args{"target": "vfx", "name": s.plan.Name(), "renderer": "CPU sprite diagnostic",
		"limitations": "Approximate geometry, decals and blending. No project textures, cinematic shading, volumes, scene depth, lights, distortion or post-processing. Use editor capture for final appearance.",
		"width":       o.Width, "height": o.Height, "columns": o.Columns, "rows": o.Rows(), "frames": frames,
		"lookAt": o.LookAt, "span": o.Span, "solo": o.Solo, "moving": s.moving, "trigger": s.trigger, "overrides": o.Parameters.Clone()}
	if len(frames) == 1 {
		result["time"] = o.Times[0]
	}
	return mcp.Result{Data: result, PNG: buf.Bytes()}, ctx.Err()
}

// Resolve weighted sprites onto the dark background before the additive pass.
type vfxPixel struct {
	rgb              matrix.Vec3
	weight, coverage matrix.Float
	hits             uint32
}

func (p *vfxPixel) resolve(base matrix.Vec3) {
	if p.weight == 0 {
		p.rgb = base
		return
	}
	p.rgb = base.Scale(1 - p.coverage).Add(p.rgb.Scale(p.coverage / p.weight))
}

func (o *VFXOptions) project(v matrix.Vec3) matrix.Vec2 {
	return matrix.Vec2{v.Dot(o.right), v.Dot(o.up)}
}

func (o *VFXOptions) drawSprite(ctx context.Context, pixels []vfxPixel, w, h int, s vfx.Sprite, appearance *vfx.Appearance, texture *image.Gray, additive bool, budget *int) error {
	if s.Color.A() <= 0 || s.Width <= 0 || s.Height <= 0 {
		return nil
	}
	scale := matrix.Float(h) / o.Span
	center := o.project(s.Position.Subtract(o.LookAt)).Scale(scale)
	up := matrix.Vec2{0, 1}
	shape := appearance.Shape
	switch shape {
	case "flame", "spark":
		if v := o.project(s.Velocity); v.Length() > .01 {
			up = v.Normal()
		}
	case "beam", "ribbon":
		axis := o.project(s.Velocity)
		s.Height = axis.Length()
		if s.Height > 0 {
			up = axis.Normal()
		}
	case "decal":
		s.Height = s.Width * matrix.Abs(o.up[2]*o.right[0]-o.up[0]*o.right[2])
	case "sigil", "shockwave":
		s.Height *= matrix.Abs(o.up[2]*o.right[0] - o.up[0]*o.right[2])
	case "arc":
		angle := 6.283185*s.Phase + .38*s.Age
		base := matrix.Vec3{.33 * s.Width * matrix.Cos(angle), 0, .33 * s.Width * matrix.Sin(angle)}
		center.AddAssign(o.project(base).Scale(scale * .5))
		if s.Height <= s.Width {
			base = base.Negative()
		}
		base[1] = s.Height
		axis := o.project(base)
		s.Width, s.Height = .33*s.Width, axis.Length()
		if s.Height > 0 {
			up = axis.Normal()
		}
	case "shard", "mesh":
		angle := s.Spin * (.48 + .75*s.Age)
		up = matrix.Vec2{matrix.Sin(angle), matrix.Cos(angle)}
	}
	right := matrix.Vec2{up[1], -up[0]}
	rx, ry := max(.95, s.Width*scale*.5), max(.95, s.Height*scale*.5)
	x, y := matrix.Float(w)*.5+center[0], matrix.Float(h)*.5-center[1]
	dx := matrix.Abs(right[0])*rx + matrix.Abs(up[0])*ry
	dy := matrix.Abs(right[1])*rx + matrix.Abs(up[1])*ry
	// Clip before converting potentially enormous world coordinates to int.
	if !(x+dx >= 0 && y+dy >= 0 && x-dx < matrix.Float(w) && y-dy < matrix.Float(h)) {
		return nil
	}
	x0, x1 := int(max(0, x-dx)), int(matrix.Ceil(min(matrix.Float(w), x+dx)))
	y0, y1 := int(max(0, y-dy)), int(matrix.Ceil(min(matrix.Float(h), y+dy)))
	*budget -= (x1 - x0) * (y1 - y0)
	if *budget < 0 {
		return errors.New("vfx: capture exceeds 64 million sprite pixels, reduce resolution or isolate layers")
	}
	rgb := matrix.NewVec3(s.Color.R(), s.Color.G(), s.Color.B())
	// vfx.vert selects a row-major frame by normalized particle age. As
	// in vfx.frag, a textured decal replaces the default scorched ring.
	var size, start int
	if texture != nil {
		cols, rows := max(1, appearance.Flipbook.Columns), max(1, appearance.Flipbook.Rows)
		frame := min(int(s.Age*matrix.Float(cols*rows)), cols*rows-1)
		size = texture.Rect.Dx() / cols
		start = size * (frame%cols + texture.Stride*(frame/cols))
		if shape == "decal" {
			shape = "sprite"
		}
	}
	for j := y0; j < y1; j++ {
		if j%64 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		for i := x0; i < x1; i++ {
			v := matrix.Vec2{matrix.Float(i) + .5 - x, y - matrix.Float(j) - .5}
			u, t := matrix.Vec2Dot(v, right)/rx, matrix.Vec2Dot(v, up)/ry
			mask := vfxMask(shape, u, t, s.Age, s.Phase)
			if !(mask > 0) {
				continue
			}
			if texture != nil {
				x := int((u+1)*.5*matrix.Float(size-1) + .5)
				y := int((1-t)*.5*matrix.Float(size-1) + .5)
				mask *= matrix.Float(texture.Pix[start+y*texture.Stride+x]) / 255
			}
			p := &pixels[j*w+i]
			alpha := min(1, mask*matrix.Float(s.Color.A()))
			if alpha > 0 {
				p.hits++
			}
			if !additive {
				p.coverage += (1 - p.coverage) * alpha
				p.weight += alpha
			}
			p.rgb.AddAssign(rgb.Scale(alpha))
		}
	}
	return nil
}

func vfxMask(shape string, x, y, age, phase matrix.Float) matrix.Float {
	if max(matrix.Abs(x), matrix.Abs(y)) > 1 {
		return 0
	}
	r := x*x + y*y
	switch shape {
	case "flame":
		x *= 1.18 + .55*y
		return 1 - x*x - y*y
	case "smoke":
		return .55 * (1 - r)
	case "sigil":
		a := matrix.Atan2(y, x) - 6.283185*age
		return 1 - 22*min(matrix.Abs(r-.72), matrix.Abs(r-.5), matrix.Abs(r-.23-.18*matrix.Cos(6*a)))
	case "orb":
		return 1 - 2.1*matrix.Abs(r-.4)
	case "sprite":
		return 1
	case "arc":
		d := x - (.19*matrix.Sin(19*y+70*phase)+.06*matrix.Sin(62*y+age))*(1-y*y)
		return 1 - 15*matrix.Abs(d)
	case "beam", "ribbon":
		return 1 - x*x
	case "shard", "mesh":
		return 1 - matrix.Abs(x) - matrix.Abs(y)
	case "shockwave", "decal":
		return 1 - 9*matrix.Abs(r-.66)
	default: // glow and spark
		return (1 - r) * (1 - r) * (1 - r)
	}
}
