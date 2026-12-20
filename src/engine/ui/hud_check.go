// Copyright (c) 2015-present Brent Farris. MIT License.
package ui

import (
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// HUDCheck inspects settled native text layout on the host thread. It checks
// measured text extents, not glyph alpha, sibling paint order or scene pixels.
// Safe holds left, top, right and bottom insets in window pixels.
type HUDCheck struct {
	Width, Height      int
	Safe               matrix.Vec4
	MinContrast        float32
	boxes              []hudBox
	limited            bool
	failures, warnings []HUDFinding
}

type HUDFinding struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

type HUDReport struct {
	Checked  int          `json:"checked"`
	Failures []HUDFinding `json:"failures"`
	Warnings []HUDFinding `json:"warnings"`
	Passed   bool         `json:"passed"`
}

type hudBox struct {
	path                   string
	minX, minY, maxX, maxY float32
}

// Bound pairwise comparisons and the amount of evidence returned over MCP.
const hudLimit = 512
const hudFindingLimit = 128

func (c *HUDCheck) fail(kind, path, msg string) {
	if len(c.failures) < hudFindingLimit {
		c.failures = append(c.failures, HUDFinding{kind, path, msg})
	}
}

func (c *HUDCheck) warn(kind, path, msg string) {
	if len(c.warnings) < hudFindingLimit {
		c.warnings = append(c.warnings, HUDFinding{kind, path, msg})
	}
}

// Add checks one nonempty, active label. Only the caller's path goes into
// the report. Player-entered text never appears in the diagnostic.
func (c *HUDCheck) Add(path string, l *Label) {
	if !l.Base().IsActive() || strings.TrimSpace(l.Text()) == "" {
		return
	}
	if len(c.boxes) >= hudLimit {
		if !c.limited {
			c.fail("limit", "", "more than 512 active labels, incomplete HUD inspection")
			c.limited = true
		}
		return
	}
	m := l.Base().PaintModel()
	size, text := l.layout.PixelSize(), l.Measure()
	if size[0] <= 0 || size[1] <= 0 || text[0] <= 0 || text[1] <= 0 {
		c.fail("bounds", path, "empty text layout or unavailable font metrics")
		return
	}
	if text[0] > size[0]+1 || text[1] > size[1]+1 {
		c.fail("overflow", path, fmt.Sprintf("measured text %.1f × %.1f exceeds %.1f × %.1f px", text[0], text[1], size[0], size[1]))
	}
	// Transform the measured block inside the layout box, respecting label
	// alignment. Centered, full-width label containers can legitimately overlap.
	w, h := text[0]/size[0], text[1]/size[1]
	var x, y float32
	switch l.Justify() {
	case rendering.FontJustifyLeft:
		x = float32((w - 1) * .5)
	case rendering.FontJustifyRight:
		x = float32((1 - w) * .5)
	}
	switch l.LabelData().baseline {
	case rendering.FontBaselineTop:
		y = float32((1 - h) * .5)
	case rendering.FontBaselineBottom:
		y = float32((h - 1) * .5)
	}
	box := hudBox{path, math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	corners := [4]matrix.Vec2{}
	for i := range corners {
		u, v := x+(float32(i%2)-.5)*float32(w), y+(float32(i/2)-.5)*float32(h)
		p := matrix.Vec2{m[12] + m[0]*matrix.Float(u) + m[4]*matrix.Float(v), m[13] + m[1]*matrix.Float(u) + m[5]*matrix.Float(v)}
		corners[i] = p
		box.minX, box.maxX = min(box.minX, float32(p[0])), max(box.maxX, float32(p[0]))
		box.minY, box.maxY = min(box.minY, float32(p[1])), max(box.maxY, float32(p[1]))
	}
	c.addBox(box)
	ld := l.LabelData()
	fg, bg := l.resolveFontColors(ld.fgColor, ld.bgColor)
	opaque := ld.bgColor.A() >= 1
	opacity := float32(1)
	clipped := false
	for e := l.entity.Parent; e != nil; e = e.Parent {
		p := FirstPanelOnEntity(e)
		if p == nil || p.Base().IsType(ElementTypeLabel) {
			continue
		}
		opaque = opaque || p.ownCalculatedFill().A() >= 1
		opacity *= p.CSSOpacity()
		cx, cy := p.clipsPaintAxes()
		if !cx && !cy || clipped {
			continue
		}
		pm := p.Base().childClipModel()
		for _, pt := range corners {
			x, y, ok := localPaintPoint(pm, pt)
			if !ok || cx && matrix.Abs(x) > .5001 || cy && matrix.Abs(y) > .5001 {
				c.fail("clip", path, "text extends beyond an ancestor clip")
				clipped = true
				break
			}
		}
	}
	switch {
	case opacity <= 0 || ld.fgColor.A() <= 0:
		c.fail("opacity", path, "transparent text")
	case bg.A() < 1 || opacity < 1 || len(ld.colorRanges) > 0:
		c.warn("contrast", path, "contrast unverified for cutout, translucent or multicolored text")
	default:
		if !opaque {
			c.warn("background", path, "text blends against the root backdrop. Check glyph backgrounds over the game.")
		}
		a, b := hudLuminance(matrix.ColorOver(fg, bg)), hudLuminance(bg)
		ratio := (max(a, b) + .05) / (min(a, b) + .05)
		if ratio < c.MinContrast {
			c.fail("contrast", path, fmt.Sprintf("resolved text contrast %.3g below %.3g", ratio, c.MinContrast))
		}
	}
}

// Relative luminance of a normalized sRGB color.
func hudLuminance(c matrix.Color) float32 {
	linear := func(v float32) float32 {
		if v <= .04045 {
			return v / 12.92
		}
		return matrix.Pow((v+.055)/1.055, 2.4)
	}
	return .2126*linear(c.R()) + .7152*linear(c.G()) + .0722*linear(c.B())
}

func (c *HUDCheck) addBox(b hudBox) {
	c.boxes = append(c.boxes, b)
	if !(b.maxX > b.minX && b.maxY > b.minY) {
		c.fail("bounds", b.path, "invalid or collapsed paint bounds")
		return
	}
	w, h := float32(c.Width)*.5, float32(c.Height)*.5
	if b.minX < -w+float32(c.Safe[0])-.001 || b.maxX > w-float32(c.Safe[2])+.001 || b.minY < -h+float32(c.Safe[3])-.001 || b.maxY > h-float32(c.Safe[1])+.001 {
		c.fail("safe", b.path, "text extends outside the safe viewport")
	}
	for _, prev := range c.boxes[:len(c.boxes)-1] {
		dx := min(prev.maxX, b.maxX) - max(prev.minX, b.minX)
		dy := min(prev.maxY, b.maxY) - max(prev.minY, b.minY)
		if dx > .001 && dy > .001 {
			c.fail("overlap", b.path, fmt.Sprintf("text overlaps %q by %.2f × %.2f px", prev.path, dx, dy))
			break
		}
	}
}

func (c *HUDCheck) Report() HUDReport {
	out := HUDReport{Checked: len(c.boxes), Failures: c.failures, Warnings: c.warnings}
	if out.Failures == nil {
		out.Failures = []HUDFinding{}
	}
	if out.Warnings == nil {
		out.Warnings = []HUDFinding{}
	}
	if out.Checked == 0 && len(out.Failures) == 0 {
		out.Failures = []HUDFinding{{Kind: "empty", Message: "no active nonempty labels to check"}}
	}
	out.Passed = len(out.Failures) == 0
	return out
}
