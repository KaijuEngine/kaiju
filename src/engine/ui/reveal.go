package ui

import (
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// TextReveal controls paint only. Layout, accessibility text, wrapping, and the
// font's existing ligatures all see the full localized line at every sample.
type TextReveal struct {
	runs []revealRun
	ends []int // cumulative glyph count at each extended grapheme boundary
}
type revealRun struct {
	label      *Label
	text       string
	start, end int
}

// NewTextReveal takes the labels in reading order, including any nested rich
// text runs. Segmenting the joined string keeps even a style boundary inside
// a combining sequence or emoji from exposing a partial character.
func NewTextReveal(labels ...*Label) *TextReveal {
	r := &TextReveal{runs: make([]revealRun, len(labels))}
	for i, l := range labels {
		r.runs[i].label = l
	}
	r.rebuild()
	return r
}

func (r *TextReveal) refresh() {
	for i := range r.runs {
		run := &r.runs[i]
		if run.text != run.label.displayText() {
			r.rebuild()
			return
		}
	}
}

func (r *TextReveal) rebuild() {
	var all strings.Builder
	glyphs := 0
	for i := range r.runs {
		run := &r.runs[i]
		run.text = run.label.displayText()
		all.WriteString(run.text)
		run.start = glyphs
		glyphs += glyphCount(run.text)
		run.end = glyphs
	}
	clusters := graphemes.FromString(all.String())
	glyphs = 0
	r.ends = r.ends[:0]
	for clusters.Next() {
		glyphs += glyphCount(clusters.Value())
		r.ends = append(r.ends, glyphs)
	}
}

// EachWrappedGlyph emits one glyph per shaped rune except line breaks.
func glyphCount(s string) int {
	n := 0
	for _, ch := range s {
		if ch != '\n' {
			n++
		}
	}
	return n
}

func (r *TextReveal) Len() int { r.refresh(); return len(r.ends) }

// Show exposes the first count clusters. It supports backwards seeks and does
// not allocate or rewrite text on a normal frame.
func (r *TextReveal) Show(count int) {
	r.refresh()
	if count >= len(r.ends) {
		r.Complete()
		return
	}
	visible := 0
	if count > 0 {
		visible = r.ends[count-1]
	}
	for _, run := range r.runs {
		limit := 0
		if visible < run.end {
			limit = max(visible-run.start, 0) + 1
		}
		run.label.setRevealLimit(limit)
	}
}

func (r *TextReveal) Complete() {
	for _, run := range r.runs {
		run.label.setRevealLimit(0)
	}
}

func (d *labelData) visibleGlyphs() int {
	if d.revealLimit == 0 {
		return len(d.runeShaderData)
	}
	return min(d.revealLimit-1, len(d.runeShaderData))
}

func (l *Label) setRevealLimit(limit int) {
	d := l.LabelData()
	if d.revealLimit == limit {
		return
	}
	if d.revealLimit == 0 || limit == 0 {
		// A native label needs ordered paint only during a partial reveal.
		l.Base().paintStructureChanged()
	}
	d.revealLimit = limit
	l.Base().paintChanged()
}

// SetPresentationOpacity multiplies the current CSS opacity without replacing
// the authored value, hover state, keyframes or responsive media rules.
func (p *Panel) SetPresentationOpacity(opacity float32) {
	loss := 1 - max(0, min(1, opacity))
	if s := p.paintState(loss != 0); s != nil && s.fadeOut != loss {
		s.fadeOut = loss
		p.Base().paintChanged()
	}
}

// SetFrameVisible controls a visual frame independently of any opacity track.
// The frame's layout stays in place and screen dimensions never affect timing.
func (p *Panel) SetFrameVisible(visible bool) {
	if s := p.paintState(!visible); s != nil && s.frameHidden == visible {
		s.frameHidden = !visible
		p.Base().paintChanged()
	}
}
