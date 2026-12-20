package document

import (
	"net/url"
	"strconv"
	"strings"
	"weak"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func (e *Element) isHyperlink() bool {
	return e.Data == "a" && e.HasAttribute("href")
}

func (d *Document) focusable(e *Element) bool {
	return e.IsInput() || e.IsButton() || e.IsSelect() || e.IsTextArea() ||
		e.HasAttribute("tabindex") || d.StandardsMode && (e.isHyperlink() || e.isDisclosureSummary() || d.defaultSummaries[e] != nil)
}

func (d *Document) inTabOrder(e *Element) bool {
	if !d.focusable(e) || e.UI == nil || !e.UI.IsActive() || e.UI.IsDisabled() {
		return false
	}
	if d.StandardsMode && e.HasAttribute("tabindex") {
		index, _ := strconv.Atoi(strings.TrimSpace(e.Attribute("tabindex")))
		return index >= 0
	}
	return true
}

func (d *Document) followLink(link *Element) {
	href := strings.Trim(link.Attribute("href"), " \t\r\n\f")
	if link.HasAttribute("download") {
		return
	}
	if target := link.Attribute("target"); target != "" && !strings.EqualFold(target, "_self") {
		return
	}
	if !strings.HasPrefix(href, "#") {
		if d.OnNavigate != nil {
			d.OnNavigate(href)
		}
		return
	}
	fragment := href[1:]
	if decoded, err := url.PathUnescape(fragment); err == nil {
		fragment = decoded
	}
	d.ScrollToFragment(fragment)
}

// ScrollToFragment reveals a decoded HTML fragment once the document has laid out.
func (d *Document) ScrollToFragment(fragment string) {
	target, _ := d.GetElementById(fragment)
	if target == nil && fragment != "" {
		for _, anchor := range d.GetElementsByTagName("a") {
			if anchor.Attribute("name") == fragment {
				target = anchor
				break
			}
		}
	}
	if target == nil {
		if fragment == "" || strings.EqualFold(fragment, "top") {
			if body := d.GetElementsByTagName("body"); len(body) > 0 {
				body[0].UIPanel.SetScrollX(0)
				body[0].UIPanel.SetScrollY(0)
				d.FocusElement(nil)
			}
		}
		return
	}
	if target.UI == nil || !target.UI.IsActive() {
		return
	}
	scrollFragmentIntoView(target)
	if d.focusable(target) && !target.UI.IsDisabled() {
		d.FocusElement(target)
	} else {
		d.FocusElement(nil)
		d.fragmentStart = weak.Make(target)
	}
}

// Align the block start and reveal the nearest inline edge. Each inner
// scrollport moves the target for its ancestors by the amount it can scroll.
func scrollFragmentIntoView(target *Element) {
	size := target.UI.Layout().PixelSize()
	position := target.UI.Entity().Transform.WorldPosition()
	top, left := position.Y()+size.Y()/2, position.X()-size.X()/2
	for parent := target.Parent.Value(); parent != nil; parent = parent.Parent.Value() {
		p := parent.UIPanel
		if p == nil {
			continue
		}
		pos := p.Base().Entity().Transform.WorldPosition()
		box := p.Base().Layout().PixelSize()
		border := p.BorderSize()
		if p.ScrollDirection()&ui.PanelScrollDirectionVertical != 0 || p.CSSOverflowAxis(1) == "hidden" {
			delta := pos.Y() + box.Y()/2 - border.Top() - top
			y := matrix.Clamp(p.ScrollY()+float32(delta), 0, float32(p.MaxScroll().Y()))
			top += y - matrix.Float(p.ScrollY())
			p.SetScrollY(float32(y))
		}
		if p.ScrollDirection()&ui.PanelScrollDirectionHorizontal != 0 || p.CSSOverflowAxis(0) == "hidden" {
			start, end := pos.X()-box.X()/2+border.Left(), pos.X()+box.X()/2-border.Right()
			right := left + size.X()
			delta := float32(0)
			switch {
			case left < start && right <= end:
				delta = float32(max(left-start, right-end))
			case right > end && left >= start:
				delta = float32(min(left-start, right-end))
			}
			x := matrix.Clamp(p.ScrollX()+delta, 0, float32(p.MaxScroll().X()))
			left -= x - matrix.Float(p.ScrollX())
			p.SetScrollX(float32(x))
		}
	}
}
