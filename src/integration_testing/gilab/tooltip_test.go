package gilab

import (
	"bytes"
	"image"
	"testing"
	"time"

	"golang.org/x/image/font"
)

func TestTooltipHover(t *testing.T) {
	l := New()
	defer l.Close()
	frame := l.Draw()
	original := bytes.Clone(frame.Pix)
	start := time.Unix(0, 0)
	if l.Hover(720, 80, false, start) || l.Hover(750, 80, false, start.Add(hoverDelay-1)) {
		t.Fatal("tooltip appeared early")
	}
	now := start.Add(hoverDelay)
	if !l.Hover(750, 80, false, now) || l.hover.target.title != "Connections" {
		t.Fatal("missing tooltip")
	}
	if bytes.Equal(l.WithTooltip(frame).Pix, original) || !bytes.Equal(frame.Pix, original) {
		t.Fatal("tooltip must overlay a copy of the frame")
	}
	if l.Hover(751, 80, false, now) {
		t.Fatal("movement within a control caused redraw")
	}
	if !l.Hover(751, 80, true, now) || l.Hover(751, 80, false, now.Add(time.Second)) {
		t.Fatal("click dismissal failed")
	}
	l.Hover(1010, 200, false, now)
	if !l.Hover(1010, 200, false, now.Add(hoverDelay)) || l.hover.target.title != "Direct" {
		t.Fatal("bounce tooltip missing")
	}
	if !l.Hover(-1, -1, false, now.Add(time.Second)) || l.WithTooltip(frame) != frame {
		t.Fatal("tooltip persisted outside lab")
	}
}

func TestTooltipBounds(t *testing.T) {
	l := New()
	defer l.Close()
	for _, mode := range []int{connections, single} {
		l.overlay = mode
		l.Draw()
		for _, b := range l.buttons {
			found := false
			for _, tip := range l.tips {
				if b.rect.In(tip.rect) && tip.body != "" {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("missing help at %v", b.rect)
			}
		}
		for _, tip := range l.tips {
			r, lines := l.tooltipLayout(tip)
			if !r.In(image.Rect(0, 0, Width, Height)) || r.Overlaps(tip.rect) {
				t.Errorf("%s placement %v", tip.title, r)
			}
			for _, line := range lines {
				if font.MeasureString(l.fonts[15], line).Ceil() > r.Dx()-32 {
					t.Errorf("line clipped: %q", line)
				}
			}
		}
	}
}
