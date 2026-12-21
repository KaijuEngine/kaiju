package motiondoc

import (
	"context"
	"fmt"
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
		raw, _, err := scripting.Run(ctx, script, framePrelude, func(string, map[string]any) (any, error) {
			return map[string]any{"time": t, "parameters": params, "width": float64(w), "height": float64(h), "seed": seed}, nil
		})
		if err != nil {
			return fmt.Errorf("motion script: %w", err)
		}
		o := read(map[string]any{"shapes": raw})
		items := o.list("shapes", maxShapes-b.shapes)
		if err := o.finish(); err != nil {
			return fmt.Errorf("motion script: %w", err)
		}
		stage := b
		stage.canvas = frame
		stage.ids = make(map[string]*motion.Shape)
		if err := stage.add(items, 1, 1); err != nil {
			return fmt.Errorf("motion script shapes%w", err)
		}
		return ctx.Err()
	})
}
