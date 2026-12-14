package automation

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"slices"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/matrix"
)

// Union sampled render geometry, including expanded beam and ribbon segments.
// Light falloff radii aren't geometry and can dwarf the rest of the effect.
type effectBounds struct {
	lo, hi, center matrix.Vec3
	radius         matrix.Float
	count          int
}

func (b *effectBounds) include(p effectBounds) {
	if p.count == 0 {
		return
	}
	if b.count == 0 {
		*b = p
		return
	}
	b.lo, b.hi = matrix.Vec3Min(b.lo, p.lo), matrix.Vec3Max(b.hi, p.hi)
	b.count += p.count
	// Grow a sphere in one pass without storing every sampled sprite. Using
	// the AABB diagonal alone wastes most of the frame on circular effects.
	delta := p.center.Subtract(b.center)
	d := delta.Length()
	if d+b.radius <= p.radius {
		b.center, b.radius = p.center, p.radius
	} else if d+p.radius > b.radius {
		r := .5 * (d + p.radius + b.radius)
		b.center = b.center.Add(delta.Scale((r - b.radius) / d))
		b.radius = r
	}
}

func (b effectBounds) framing() (matrix.Vec3, matrix.Float) {
	if 2*b.radius <= b.hi.Subtract(b.lo).Length() {
		return b.center, max(.01, b.radius*2.16)
	}
	return b.lo.Add(b.hi).Scale(.5), max(.01, b.hi.Subtract(b.lo).Length()*1.08)
}

func (b effectBounds) report() Args {
	out := Args{"instances": b.count, "measurement": "Seeded CPU render bounds across sampled ticks, excluding lights"}
	if b.count > 0 {
		out["min"], out["max"] = b.lo, b.hi
		out["lookAt"], out["span"] = b.framing()
	}
	return out
}

func sampleBounds(ctx context.Context, data []byte, a, preview Args) (effectBounds, error) {
	var b effectBounds
	o, err := VFXSamples(a, true)
	if err != nil {
		return b, err
	}
	s, err := o.replay(ctx, data)
	if err != nil {
		return b, err
	}
	defer s.player.Release()
	if preview["reversed"] == true {
		s.player.SetWind(s.plan.Wind().Negative())
	}
	muted, _ := preview["muted"].([]string)
	for i := range s.visible {
		if slices.Contains(muted, s.plan.LayerName(i)) {
			s.visible[i] = false
		}
	}
	for _, k := range o.Order() {
		if err := s.advance(ctx, o.Times[k], nil); err != nil {
			return b, err
		}
		for i, visible := range s.visible {
			if !visible || s.plan.Light(i) {
				continue
			}
			for j, p := range s.player.RenderSprites(i) {
				if j%4096 == 0 && ctx.Err() != nil {
					return b, ctx.Err()
				}
				if p.Width <= 0 || p.Height <= 0 || p.Color.A() <= 0 {
					continue
				}
				height := p.Height
				shape := s.layers[i].Appearance.Shape
				if shape == "beam" || shape == "ribbon" {
					height = p.Velocity.Length()
				}
				r := matrix.Sqrt(p.Width*p.Width+height*height) * .5
				e := matrix.Vec3{r, r, r}
				if shape == "sigil" || shape == "shockwave" {
					r = max(p.Width, height) * .5
					e = matrix.Vec3{r, 0, r}
				}
				b.include(effectBounds{lo: p.Position.Subtract(e), hi: p.Position.Add(e), center: p.Position, radius: r, count: 1})
			}
		}
	}
	if center, span := b.framing(); center.IsNaN() || center.IsInf(0) || !(span <= 1e6) {
		return b, errors.New("vfx: invalid or excessive framing bounds")
	}
	return b, nil
}

// Keep the artist's camera fixed across comparisons even if a candidate is
// smaller. The suggested sphere fits a portrait or landscape cell at any yaw.
func (w *workspace) frameShots(ctx context.Context, shots []Args) (Args, error) {
	var total effectBounds
	var state Args
	if w.fx.live {
		raw, err := w.a.Invoke(ctx, "vfx.current", nil)
		if err != nil {
			return nil, err
		}
		state, _ = raw.(Args)
		if state == nil {
			return nil, errors.New("missing VFX preview")
		}
	}
	// Different camera angles, backgrounds and lighting budgets commonly
	// share a simulation. Only replay each distinct set of inputs once.
	sampled := make(map[string]effectBounds)
	for _, a := range shots {
		var data []byte
		var preview Args
		if w.fx.live && a["time"] == nil && a["times"] == nil {
			a["time"] = state["time"]
		}
		opts := maps.Clone(a)
		if w.fx.live {
			if opts["moving"] == nil {
				opts["moving"] = state["moving"]
			}
			if a["variation"] != nil {
				snap, err := w.fx.variant(a)
				if err != nil {
					return nil, err
				}
				data = snap.Data
			} else {
				preview = Args{"reversed": state["reversed"]}
				data, _ = state["data"].([]byte)
				if opts["trigger"] == nil && state["trigger"] != nil {
					opts["trigger"] = state["trigger"]
				}
				if opts["parameters"] == nil && state["overrides"] != nil {
					opts["parameters"] = state["overrides"]
				}
				if opts["solo"] == nil && opts["layer"] == nil && state["solo"] != nil {
					opts["solo"] = state["solo"]
					preview["muted"] = state["muted"]
				}
			}
		} else {
			var err error
			data, err = w.effectSource(ctx, opts)
			if err != nil {
				return nil, err
			}
		}
		key, err := json.Marshal([]any{opts["variation"], opts["time"], opts["times"], opts["trigger"], opts["moving"], opts["parameters"], opts["solo"], opts["layer"], preview}, json.Deterministic(true))
		if err != nil {
			return nil, err
		}
		b, found := sampled[string(key)]
		if !found {
			b, err = sampleBounds(ctx, data, opts, preview)
			if err != nil {
				return nil, err
			}
			sampled[string(key)] = b
		}
		total.include(b)
	}
	if total.count == 0 {
		return nil, errors.New("vfx: no visible geometry at these sample times")
	}
	center, span := total.framing()
	for _, a := range shots {
		if a["span"] != nil || a["lookAt"] != nil {
			return nil, errors.New("vfx: choose autoFrame or explicit span and lookAt")
		}
		o, err := VFXSamples(a, true)
		if err != nil {
			return nil, err
		}
		a["lookAt"] = center
		if w.fx.live {
			a["span"] = span
		} else {
			a["span"] = span * max(1, matrix.Float(o.Height/o.Rows())/matrix.Float(o.Width/o.Columns))
		}
	}
	return total.report(), nil
}

type captureFunc func(context.Context, Args) (mcp.Result, error)

// Capture controls are kept outside project mutations. All columns are rendered
// by the same session adapter as a regular capture, including variation lookup.
func (w *workspace) directVFX(ctx context.Context, a Args, capture captureFunc) (mcp.Result, error) {
	a = maps.Clone(a)
	auto, ok := a["autoFrame"].(bool)
	if _, has := a["autoFrame"]; has && !ok {
		return mcp.Result{}, errors.New("vfx: autoFrame must be boolean")
	}
	delete(a, "autoFrame")
	if _, has := a["temporal"]; has {
		return w.temporalCapture(ctx, a, auto, capture)
	}
	if _, has := a["shots"]; has {
		return w.shotSheet(ctx, a, auto, capture)
	}
	if a["gpuBudgetMs"] != nil || a["maxError"] != nil {
		return mcp.Result{}, errors.New("vfx: GPU comparison requires shots")
	}
	if _, has := a["flipbook"]; has {
		return w.flipbook(ctx, a, auto, capture)
	}
	var bounds Args
	if auto {
		var err error
		bounds, err = w.frameShots(ctx, []Args{a})
		if err != nil {
			return mcp.Result{}, err
		}
	}
	r, err := capture(ctx, a)
	if meta, ok := r.Data.(Args); ok && auto {
		meta["bounds"] = bounds
	}
	return r, err
}

func shotLayout(a Args, n int) (VFXOptions, error) {
	opts := maps.Clone(a)
	delete(opts, "time")
	opts["times"] = make([]float64, n)
	return VFXSamples(opts, true)
}

func (w *workspace) shotSheet(ctx context.Context, a Args, auto bool, capture captureFunc) (mcp.Result, error) {
	raw, ok := a["shots"].([]any)
	if !ok || len(raw) == 0 || len(raw) > 16 || a["times"] != nil || a["flipbook"] != nil {
		return mcp.Result{}, errors.New("vfx: use 1..16 shots instead of times or flipbook")
	}
	layout, err := shotLayout(a, len(raw))
	if err != nil {
		return mcp.Result{}, err
	}
	width, height := layout.Width/layout.Columns, layout.Height/layout.Rows()
	shots := make([]Args, len(raw))
	delete(a, "shots")
	delete(a, "columns")
	// A playing editor advances between captures. Freeze all omitted times
	// once, including named variations (which otherwise default to 1s).
	if a["time"] == nil && a["path"] == nil && a["id"] == nil {
		if !w.fx.live && w.fx.options["time"] != nil {
			a["time"] = w.fx.options["time"]
		} else if w.fx.live && !auto {
			raw, err := w.a.Invoke(ctx, "vfx.current", nil)
			if err != nil {
				return mcp.Result{}, err
			}
			state, _ := raw.(Args)
			a["time"] = state["time"]
		}
	}
	budget, maxError := float64(0), float64(.1)
	if a["gpuBudgetMs"] != nil || a["maxError"] != nil {
		if !w.fx.live || layout.ProfileFrames == 0 {
			return mcp.Result{}, errors.New("vfx: GPU selection requires live profileFrames")
		}
		if err := readNumber(a["gpuBudgetMs"], &budget); err != nil || budget <= 0 {
			return mcp.Result{}, errors.New("vfx: expected positive gpuBudgetMs")
		}
		if v, ok := a["maxError"]; ok {
			if err := readNumber(v, &maxError); err != nil || maxError < 0 || maxError > 1 {
				return mcp.Result{}, errors.New("vfx: maxError must be in [0,1]")
			}
		}
		delete(a, "gpuBudgetMs")
		delete(a, "maxError")
	}
	for i, v := range raw {
		obj, ok := v.(Args)
		if !ok {
			return mcp.Result{}, fmt.Errorf("vfx: shot %d must be a table", i+1)
		}
		opts := maps.Clone(a)
		opts["width"], opts["height"] = width, height
		for k, value := range obj {
			switch k {
			case "label", "variation":
				if s, ok := value.(string); !ok || s == "" || len(s) > 128 {
					return mcp.Result{}, fmt.Errorf("vfx: invalid shot %s", k)
				}
			case "time", "yaw", "pitch", "studio", "exposure", "moving", "trigger", "parameters", "solo", "layer", "overdraw", "qualityPercent", "resolution":
			default:
				return mcp.Result{}, fmt.Errorf("vfx: unknown shot option %q", k)
			}
			opts[k] = value
		}
		if obj["layer"] != nil && obj["solo"] == nil {
			delete(opts, "solo")
		} else if obj["solo"] != nil && obj["layer"] == nil {
			delete(opts, "layer")
		}
		if opts["variation"] != nil {
			if _, err := w.fx.variant(opts); err != nil {
				return mcp.Result{}, err
			}
		}
		if _, err := VFXSamples(opts, false); err != nil {
			return mcp.Result{}, err
		}
		shots[i] = opts
	}
	frames := make([]Args, len(shots))
	meta := Args{"target": "vfx", "frames": frames, "width": layout.Width, "height": layout.Height, "columns": layout.Columns, "rows": layout.Rows(), "comparison": "Normalized RGBA RMS against the first cell, including background"}
	if auto {
		meta["bounds"], err = w.frameShots(ctx, shots)
		if err != nil {
			return mcp.Result{}, err
		}
	}
	sheet := image.NewRGBA(image.Rect(0, 0, layout.Width, layout.Height))
	var base *image.RGBA
	best, bestTime := 0, budget
	for i, opts := range shots {
		if err := ctx.Err(); err != nil {
			return mcp.Result{}, err
		}
		r, err := capture(ctx, opts)
		if err != nil {
			return mcp.Result{}, fmt.Errorf("vfx shot %d: %w", i+1, err)
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			return mcp.Result{}, err
		}
		rect := image.Rect(0, 0, width, height).Add(image.Pt(i%layout.Columns*width, i/layout.Columns*height))
		draw.Draw(sheet, rect, img, image.Point{}, draw.Src)
		cell := sheet.SubImage(rect).(*image.RGBA)
		if i == 0 {
			base = cell
		}
		difference := imageError(base, cell)
		details, _ := r.Data.(Args)
		samples, _ := details["frames"].([]Args)
		if len(samples) != 1 || samples[0] == nil {
			return mcp.Result{}, errors.New("vfx: capture did not return one frame")
		}
		frame := samples[0]
		frame["rmse"], frame["label"], frame["variation"], frame["solo"] = difference, opts["label"], opts["variation"], details["solo"]
		frames[i] = frame
		meta["renderer"] = details["renderer"]
		if v, ok := details["limitations"]; ok {
			meta["limitations"] = v
		}
		if budget > 0 {
			timing, _ := frame["gpu"].(Args)
			stats, _ := timing["frame"].(Args)
			ns, _ := stats["p50Ns"].(int64)
			ms := float64(ns) / 1e6
			if ns > 0 && ms <= bestTime && difference <= maxError && timing["droppedPasses"] == 0 {
				best, bestTime = i+1, ms
			}
		}
	}
	if budget > 0 {
		meta["gpuBudgetMs"], meta["maxError"], meta["matched"] = budget, maxError, best != 0
		if best != 0 {
			meta["recommendedShot"], meta["gpuFrameMs"] = best, bestTime
		}
	}
	return encodeSheet(ctx, sheet, meta)
}

func readNumber(v any, dst any) error {
	if v == nil {
		return errors.New("missing number")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func encodeSheet(ctx context.Context, img image.Image, meta Args) (mcp.Result, error) {
	if err := ctx.Err(); err != nil {
		return mcp.Result{}, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Data: meta, PNG: buf.Bytes()}, ctx.Err()
}

func imageError(a, b *image.RGBA) float64 {
	var sum uint64
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() * 4 {
			d := int(a.Pix[y*a.Stride+x]) - int(b.Pix[y*b.Stride+x])
			sum += uint64(d * d)
		}
	}
	return matrix.Sqrt(float64(sum)/float64(a.Rect.Dx()*a.Rect.Dy()*4)) / 255
}
