package motiondoc

import (
	"context"
	"fmt"
	"math"
	"time"

	"kaijuengine.com/automation/scripting"
	"kaijuengine.com/engine/motion"
)

// Use the existing fresh, memory- and instruction-limited VM. Only this
// trusted prelude gets the Go data bridge. Don't expose table iteration
// order, random reseeding or object addresses as procedural inputs.
const framePrelude = `
local frame = __call("frame")
__call, print, pairs, next, pcall, xpcall = nil, nil, nil, nil, nil, nil
time, width, height, parameters = frame.time, frame.width, frame.height, frame.parameters
math.randomseed(frame.seed)
math.randomseed = nil
local str, fmt, kind, find, check = tostring, string.format, type, string.find, assert
local function scalar(v)
    check(kind(v)~="table" and kind(v)~="function", "expected scalar")
    return v
end
function tostring(v) return str(scalar(v)) end
local n = select
function string.format(pattern, ...)
    check(not find(pattern, "%%[-+ #0-9%.]*p"), "unsupported format")
    for i=1,n("#", ...) do scalar(n(i,...)) end
    return fmt(pattern, ...)
end
`

func (b builder) procedure(script string, seed int, params map[string]any) {
	w, h := b.canvas.Size()
	// Keep the authored resource counts, but never retain or mutate the
	// source canvas or its ID index from the callback.
	c := b.canvas
	b.canvas, b.ids = nil, nil
	c.OnFrameContext(func(ctx context.Context, frame *motion.Canvas, t float64) error {
		ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		stage := b
		stage.canvas = frame
		_, err := stage.scriptShapes(ctx, script, seed, params, t, float64(w), float64(h))
		return err
	})
}

func (b builder) scriptShapes(ctx context.Context, script string, seed int, params map[string]any, t, w, h float64) ([]any, error) {
	raw, _, err := scripting.Run(ctx, script, framePrelude, func(string, map[string]any) (any, error) {
		return map[string]any{"time": t, "parameters": params, "width": w, "height": h, "seed": seed}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("motion script: %w", err)
	}
	o := read(map[string]any{"shapes": raw})
	items := o.list("shapes", maxShapes-b.shapes)
	if err := o.finish(); err != nil {
		return nil, fmt.Errorf("motion script: %w", err)
	}
	b.ids = make(map[string]*motion.Shape)
	if err := b.add(items, 1, 1); err != nil {
		return nil, fmt.Errorf("motion script shapes%w", err)
	}
	return items, ctx.Err()
}

// FreezeFrame returns the authored shapes followed by the script's drawing
// at absolute seconds. Only the script is evaluated. The caller can replace
// shapes and remove script and seed in one edit, retaining authored bindings.
func (d Document) FreezeFrame(ctx context.Context, t float64) ([]any, error) {
	if !(t >= 0) || math.IsInf(t, 0) {
		return nil, fmt.Errorf("expected finite nonnegative time")
	}
	if d["script"] == nil {
		return nil, fmt.Errorf("motion: no frame script to convert")
	}
	resolved, c, err := d.resolve(nil)
	if err != nil {
		return nil, err
	}
	o := read(map[string]any(resolved))
	w, h := o.integer("width", 1, 8192), o.integer("height", 1, 8192)
	seed := 0
	if o.has("seed") {
		seed = o.integer("seed", 0, 1<<24)
	}
	script := o.str("script")
	if o.err != nil {
		return nil, o.err
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	b := builder{canvas: motion.New(1, 1), accept: assetID}
	defer b.canvas.Close()
	generated, err := b.scriptShapes(ctx, script, seed, c.Parameters, t, float64(w), float64(h))
	if err != nil {
		return nil, err
	}
	authored, _ := d["shapes"].([]any)
	items := make([]any, 0, len(authored)+len(generated))
	items = append(items, authored...)
	items = append(items, generated...)
	assignShapeIDs(items)
	return items, nil
}
