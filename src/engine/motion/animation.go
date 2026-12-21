package motion

import (
	"context"
	"errors"
	"fmt"
	"image"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// ID names a shape or group for procedural edits and inspection.
// Empty names are ignored. Other names must be unique in the composition.
func (s *Shape) ID(name string) *Shape { s.id = name; return s }

func (s *Shape) descendants(yield func(*Shape) bool) {
	s.visitChildren(yield)
}

func (s *Shape) visitChildren(yield func(*Shape) bool) bool {
	for _, child := range s.children {
		if !yield(child) || !child.visitChildren(yield) {
			return false
		}
	}
	return true
}

// Find returns the first shape with the given nonempty ID, or nil.
func (c *Canvas) Find(id string) *Shape {
	if id != "" {
		for s := range c.root.descendants {
			if s.id == id {
				return s
			}
		}
	}
	return nil
}

func (c *Canvas) ValidateAnimation() error {
	d := c.timing.Duration
	if !(d >= 0) || matrix.IsInf(d, 0) {
		return errors.New("motion: invalid duration")
	}
	ids := map[string]bool{}
	for s := range c.root.descendants {
		if s.id != "" {
			if ids[s.id] {
				return fmt.Errorf("motion: duplicate ID %q", s.id)
			}
			ids[s.id] = true
		}
		if err := s.ValidateTracks(); err != nil {
			return fmt.Errorf("motion: shape %q: %w", s.id, err)
		}
	}
	return nil
}

// OnFrame installs a procedural pass after the tracks. Edit the supplied
// frame, never the source. Derive every value from t and fixed inputs so
// seeking is independent of previous frames. Pass nil to remove the pass.
func (c *Canvas) OnFrame(fn func(*Canvas, float64) error) *Canvas {
	if fn == nil {
		return c.OnFrameContext(nil)
	}
	return c.OnFrameContext(func(_ context.Context, frame *Canvas, t float64) error { return fn(frame, t) })
}

// OnFrameContext is OnFrame with cancellation for script evaluators.
func (c *Canvas) OnFrameContext(fn func(context.Context, *Canvas, float64) error) *Canvas {
	c.onFrame = fn
	return c
}

// Sample into fresh shape handles so callbacks, failed draws and repeated
// seeks never accumulate changes. Paths are shared immutable geometry.
func (s *Shape) sampleChildren(src *Shape, t float64) {
	if len(src.children) == 0 {
		return
	}
	nodes := make([]Shape, len(src.children))
	s.children = make([]*Shape, len(nodes))
	for i, child := range src.children {
		dst := &nodes[i]
		*dst = *child
		dst.parent = s
		dst.sampleTracks(t)
		dst.tracks = nil
		dst.sampleChildren(child, t)
		s.children[i] = dst
	}
}

// AtTime returns a static canvas at an absolute timestamp. Use Player.Time
// for looping, reverse or ping-pong playback. Call DrawAt for repeated GPU draws.
func (c *Canvas) AtTime(t float64) (*Canvas, error) { return c.AtTimeContext(context.Background(), t) }

func (c *Canvas) validateSample(ctx context.Context, t float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !(t >= 0) || matrix.IsInf(t, 0) {
		return errors.New("motion: expected finite nonnegative time")
	}
	return c.ValidateAnimation()
}

func (c *Canvas) AtTimeContext(ctx context.Context, t float64) (*Canvas, error) {
	if err := c.validateSample(ctx, t); err != nil {
		return nil, err
	}
	out := New(c.width, c.height)
	out.SetAssets(c.media.db)
	out.root.sampleChildren(&c.root, t)
	if c.onFrame != nil {
		if err := c.onFrame(ctx, out, t); err != nil {
			return nil, err
		}
		if err := out.ValidateAnimation(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Only procedural callbacks need mutable handles to the whole sampled
// graph. Otherwise sample tracks as we visit each shape during compilation.
func (c *Canvas) compileAt(ctx context.Context, h *engine.Host, w, height int, t float64) error {
	if c.onFrame == nil {
		if err := c.validateSample(ctx, t); err != nil {
			return err
		}
		return c.compileRoot(h, w, height, &c.root, &t)
	}
	scene, err := c.AtTimeContext(ctx, t)
	if err != nil {
		return err
	}
	return c.compileRoot(h, w, height, &scene.root, nil)
}

// DrawAt reuses the source canvas's GPU batches and compiler buffers.
func (c *Canvas) DrawAt(h *engine.Host, t float64) error {
	if h == nil || !h.HasRenderer() {
		return errors.New("motion: DrawAt needs a rendering host")
	}
	if err := c.compileAt(context.Background(), h, h.Window.Width(), h.Window.Height(), t); err != nil {
		return err
	}
	return c.gpu.draw(h, c.tris)
}

// PreviewAt renders the same frame on the CPU, reusing decoded media.
func (c *Canvas) PreviewAt(ctx context.Context, w, h int, t float64) (*image.RGBA, error) {
	if err := c.compileAt(ctx, nil, w, h, t); err != nil {
		return nil, err
	}
	return raster(ctx, w, h, c.tris)
}

// PreviewInto renders at absolute seconds into an existing RGBA image,
// replacing all pixels in its bounds. Reuse the destination for sequences
// after the encoder has consumed the previous frame. On error discard the
// partial frame. The canvas does not retain the destination.
func (c *Canvas) PreviewInto(ctx context.Context, dst *image.RGBA, t float64) error {
	if dst == nil {
		return errors.New("motion: missing capture image")
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	if err := c.compileAt(ctx, nil, w, h, t); err != nil {
		return err
	}
	_, err := rasterInto(ctx, dst, w, h, c.tris)
	return err
}

func paintValue(p Paint) any {
	if p.kind == 0 {
		return p.a.Hex()
	}
	kind := "linear"
	if p.kind == 2 {
		kind = "radial"
	}
	return map[string]any{kind: []string{p.a.Hex(), p.b.Hex()}}
}

// Snapshot returns local properties keyed by ID. Sample with AtTime first
// to inspect animation. Glyph transforms run later during font layout.
func (c *Canvas) Snapshot() map[string]any {
	result := map[string]any{}
	for s := range c.root.descendants {
		if s.id == "" {
			continue
		}
		v := map[string]any{"x": s.x, "y": s.y, "scale": s.scale, "pivot": s.pivot, "rotation": s.rotation, "opacity": s.opacity, "order": s.order}
		if s.kind != iGroup {
			v["fill"] = paintValue(s.fill)
			if s.kind != iText && s.kind != iImage {
				v["stroke"], v["strokeWidth"], v["blur"] = paintValue(s.stroke), s.width, s.blur
			}
		}
		switch s.kind {
		case iMesh:
			if s.path != nil {
				v["pathLength"] = s.path.Length()
				v["trimStart"], v["trimEnd"] = s.path.trimRange()
			}
		case iText:
			v["text"], v["size"], v["tracking"] = s.text.value, s.text.size, s.text.tracking
		case iRect, iEllipse, iImage:
			v["width"], v["height"] = s.w, s.h
			if s.kind == iRect {
				v["radius"] = s.radius
			}
			if s.kind == iEllipse && s.w == s.h {
				v["radius"] = s.w / 2
			}
		}
		result[s.id] = v
	}
	return result
}

// SnapshotWithGlyphs includes each named text shape's glyph quads as
// axis-aligned logical canvas bounds before clipping. Call on a sampled
// canvas with CPU assets. Opacity includes parent and per-glyph animation.
func (c *Canvas) SnapshotWithGlyphs() (map[string]any, error) {
	result := c.Snapshot()
	var visit func(*Shape, basis, matrix.Float) error
	visit = func(s *Shape, parent basis, alpha matrix.Float) error {
		m := parent.local(s)
		alpha *= s.opacity
		if s.kind == iText && s.id != "" {
			local := *s
			local.x, local.y = 0, 0
			quads, err := c.media.layout(nil, &local)
			if err != nil {
				return err
			}
			glyphs := make([]map[string]any, len(quads))
			for i, q := range quads {
				lo := m.point(q.pos[0])
				hi := lo
				for _, corner := range q.pos[1:] {
					p := m.point(corner)
					for axis := range 2 {
						lo[axis] = min(lo[axis], p[axis])
						hi[axis] = max(hi[axis], p[axis])
					}
				}
				glyphs[i] = map[string]any{"x": lo[0], "y": lo[1], "width": hi[0] - lo[0], "height": hi[1] - lo[1], "opacity": alpha * q.opacity}
			}
			result[s.id].(map[string]any)["glyphs"] = glyphs
		}
		for _, child := range s.children {
			if err := visit(child, m, alpha); err != nil {
				return err
			}
		}
		return nil
	}
	return result, visit(&c.root, basis{x: matrix.Vec2{1, 0}, y: matrix.Vec2{0, 1}}, 1)
}
