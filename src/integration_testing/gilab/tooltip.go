package gilab

import (
	"image"
	"strings"
	"time"

	"golang.org/x/image/font"
)

var sceneTips = [...]string{
	"One lamp lights two rooms through a doorway. Close the door, then try Stale links to see what happens when old light paths survive.",
	"A test room for color bleeding. Watch the white blocks pick up color from the walls as you add bounces.",
	"Move a narrow beam across the room. A small bright spot can fall between patch centers. Compare Lighting with Path trace.",
	"A glowing panel outside the picture lights the room. This tests whether the solver can find light sources the camera cannot see.",
	"A narrow beam enters from the side. Move it to see how a bright patch of sunlight lights nearby surfaces.",
	"Move the figure to change which surfaces can see each other. Watch the shadows and indirect light change together.",
	"A wall just 2 cm thick separates the rooms. Each side has its own patches so the closed wall can block light even with large tiles.",
}
var viewTips = [...]string{
	"Show the patch solver's lighting. Select a bar in the inspector to change how many reflections you see.",
	"Show the color of each surface before lighting. Compare with Lighting to see which colors came from another surface.",
	"A normal is the direction a surface faces. Red, green and blue show its X, Y and Z components. Opposite sides of a wall face opposite ways.",
	"Trace paths from each pixel without using the patch grid. The picture gets less noisy as more samples arrive. Use it as a reference.",
	"Compare the patch estimate with the path trace. Dark areas agree closely. Bright areas show differences, including noise in the reference.",
}
var overlayTips = [...]string{
	rays:        "See 48 directions sampled from the selected patch. Blue rays hit a surface. Gold rays leave the room. Lines stay visible through walls.",
	single:      "Inspect one ray at a time. Use the left and right arrow keys to step through the samples. Follow hit jumps to the patch the ray found.",
	connections: "See up to 12 patches that send the most light to the selection. Thicker lines mean more light. Click a donor in the inspector to explore it.",
	chain:       "Follow one route from the lamp (L) to the selection. The first patch (0) receives direct light. Each higher number adds one reflection.",
}
var doorTips = [...]string{
	"Open the doorway and rebuild the connections so light can travel between rooms.",
	"Shut the door and check all paths again. The right room should go dark because the door blocks both direct and reflected light.",
	"Deliberately keep the old indirect paths after closing the door. The glow in the right room shows why moving geometry needs new visibility checks.",
}

type tooltip struct {
	rect        image.Rectangle
	title, body string
}

func (c canvas) tip(rect image.Rectangle, title, body string) {
	c.tips = append(c.tips, tooltip{rect, title, body})
}

type hoverState struct {
	target             tooltip
	since              time.Time
	visible, dismissed bool
}

const hoverDelay = 350 * time.Millisecond

// Hover reports only transitions that need a new frame. Keep the timer
// stable while the pointer moves within the same control.
func (l *Lab) Hover(x, y int, pressed bool, now time.Time) bool {
	var target tooltip
	for _, t := range l.tips {
		if image.Pt(x, y).In(t.rect) {
			target = t
			break
		}
	}
	h := &l.hover
	wasVisible := h.visible
	if target != h.target {
		*h = hoverState{target: target, since: now}
	}
	if pressed {
		h.dismissed = true
	}
	h.visible = target.body != "" && !h.dismissed && now.Sub(h.since) >= hoverDelay
	return h.visible != wasVisible
}

func (l *Lab) tooltipLayout(t tooltip) (image.Rectangle, []string) {
	const width = 350
	var lines []string
	for _, word := range strings.Fields(t.body) {
		if n := len(lines); n > 0 {
			joined := lines[n-1] + " " + word
			if font.MeasureString(l.fonts[15], joined).Ceil() <= width-32 {
				lines[n-1] = joined
				continue
			}
		}
		lines = append(lines, word)
	}
	height := 26 + 20*len(lines)
	if len(t.title) > 1 {
		height += 25
	}
	x := max(10, min(Width-width-10, t.rect.Min.X+(t.rect.Dx()-width)/2))
	y := t.rect.Max.Y + 10
	if y+height > Height-10 {
		y = t.rect.Min.Y - height - 10
	}
	return image.Rect(x, y, x+width, y+height), lines
}

// WithTooltip preserves the clean frame for screenshots and avoids
// computing lighting again just to show or dismiss help.
func (l *Lab) WithTooltip(frame *image.RGBA) *image.RGBA {
	if !l.hover.visible {
		return frame
	}
	t := l.hover.target
	r, lines := l.tooltipLayout(t)
	c := canvas{image.NewRGBA(frame.Bounds()), l}
	copy(c.Pix, frame.Pix)
	x, y := r.Min.X, r.Min.Y
	c.rect(x, y, r.Dx(), r.Dy(), rgb(0x567485))
	c.rect(x+1, y+1, r.Dx()-2, r.Dy()-2, bg)
	c.rect(x, y, 3, r.Dy(), mint)
	if len(t.title) > 1 {
		c.label(x+16, y+26, 17, mint, t.title)
		y += 25
	}
	for i, line := range lines {
		c.label(x+16, y+26+i*20, 15, text, line)
	}
	return c.RGBA
}
