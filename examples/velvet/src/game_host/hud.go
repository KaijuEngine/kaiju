package game_host

import (
	"fmt"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

var (
	cream = matrix.Color{1, .94, .81, 1}
	aqua  = matrix.Color{.38, 1, .84, 1}
	honey = matrix.Color{1, .78, .35, 1}
	coral = matrix.Color{1, .39, .46, 1}
	navy  = matrix.Color{.055, .067, .143, 1}
	lilac = matrix.Color{.74, .76, .92, 1}
)

type hud struct {
	man                                                           ui.Manager
	top, bottom, card, accent, meter                              *ui.Panel
	title, goal, stats, hint, power, timer, banner, detail, retry *ui.Label
	w, h, unit                                                    scalar
}

func (u *hud) panel(c matrix.Color, z scalar) *ui.Panel {
	p := u.man.Add().ToPanel()
	p.Init(nil, ui.ElementTypePanel)
	p.DontFitContent()
	p.SetColor(c)
	l := p.Base().Layout()
	l.SetPositioning(ui.PositioningAbsolute)
	l.SetZ(z)
	return p
}
func (u *hud) label(c matrix.Color, z scalar) *ui.Label {
	l := u.man.Add().ToLabel()
	l.Init(" ")
	l.SetBGColor(navy)
	l.SetFontWeight("bold")
	l.SetColor(c)
	l.SetWrap(false)
	l.SetJustify(rendering.FontJustifyCenter)
	l.SetBaseline(rendering.FontBaselineCenter)
	layout := l.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetZ(z)
	return l
}
func (u *hud) init(h *engine.Host) {
	u.man.Init(h)
	u.top = u.panel(navy, 1)
	u.bottom = u.panel(navy, 1)
	u.accent = u.panel(honey, 2)
	u.meter = u.panel(coral, 3)
	u.title = u.label(honey, 4)
	u.title.SetText("VELVET   /   THE JADE JOB")
	u.stats = u.label(cream, 4)
	u.goal = u.label(aqua, 4)
	u.hint = u.label(lilac, 4)
	u.power = u.label(aqua, 4)
	u.timer = u.label(honey, 4)
	u.card = u.panel(navy, 8)
	u.card.SetBorderRadius(20, 20, 20, 20)
	u.banner = u.label(honey, 10)
	u.detail = u.label(cream, 10)
	u.retry = u.label(aqua, 10)
}
func (u *hud) resize(w, h scalar) bool {
	if u.w == w && u.h == h {
		return false
	}
	u.w = w
	u.h = h
	s := min(w/1280, h/720)
	u.unit = s
	rect := func(p *ui.Panel, x, y, a, b scalar) {
		l := p.Base().Layout()
		l.Scale(a, b)
		l.SetOffset(x, y)
	}
	rect(u.top, 0, 0, w, 64*s)
	rect(u.accent, 0, 62*s, w, 2*s)
	rect(u.bottom, 0, h-52*s, w, 52*s)
	rect(u.card, w/2-298*s, h/2-101*s, 596*s, 202*s)
	txt := func(t *ui.Label, x, y, width, size scalar) {
		t.SetFontSize(s * size)
		l := t.Base().Layout()
		l.Scale(width*s, 50*s)
		l.SetOffset(x-width*s/2, y-16*s)
	}
	txt(u.title, 177*s, 31*s, 346, 21)
	txt(u.goal, w/2, 31*s, 510, 22)
	txt(u.stats, w-177*s, 31*s, 351, 19)
	txt(u.power, 171*s, h-26*s, 330, 18)
	txt(u.hint, w/2, h-26*s, 616, 17)
	txt(u.timer, w-155*s, h-26*s, 299, 18)
	txt(u.banner, w/2, h/2-48*s, 565, 36)
	txt(u.detail, w/2, h/2+6*s, 570, 19)
	txt(u.retry, w/2, h/2+57*s, 550, 18)
	return true
}
func (u *hud) draw(g *GameHost) {
	keys, loot := count(g.keys), count(g.rubies)
	u.stats.SetText(fmt.Sprintf("KEYS   %d / %d      RUBIES   %d / %d", keys, len(g.keys), loot, len(g.rubies)))
	goal := "Steal the golden keys"
	switch {
	case g.state == escaped:
		goal = "Jade Opal secured"
	case g.state == caught:
		goal = "The guards caught you"
	case g.alarm > 0:
		goal = "Spotted!   Break line of sight"
	case g.treasure:
		goal = "Escape down the carpet!"
	case keys == len(g.keys):
		goal = "Take the Jade Opal from the vault"
	}
	if g.state == escaped {
		u.goal.SetColor(honey)
	} else if g.alarm > 0 {
		u.goal.SetColor(coral)
	} else {
		u.goal.SetColor(aqua)
	}
	u.goal.SetText(goal)
	u.meter.Base().SetVisibility(g.alarm > 0)
	if g.alarm > 0 {
		l := u.meter.Base().Layout()
		l.SetOffset(0, 58*u.unit)
		l.Scale(u.w*min(1, g.alarm), 6*u.unit)
	}
	u.hint.SetText("WASD / Arrows    Move        P    Pause        R    Retry        M    Audio")
	power := "SPACE    Vanish"
	if g.smoke > 0 {
		power = "INVISIBLE"
	} else if g.cooldown > 0 {
		power = fmt.Sprintf("VANISH     %.1fs", g.cooldown)
	}
	u.power.SetText(power)
	sound := "ON"
	if g.band.muted {
		sound = "OFF"
	}
	seconds := int(g.elapsed)
	u.timer.SetText(fmt.Sprintf("%02d:%02d      AUDIO   %s", seconds/60, seconds%60, sound))
	modal := g.state == paused || g.state == caught || g.state == escaped
	for _, part := range []*ui.UI{u.card.Base(), u.banner.Base(), u.detail.Base(), u.retry.Base()} {
		part.SetVisibility(modal)
	}
	if !modal {
		return
	}
	title, info, prompt := "ON PAUSE", "The gold cases block the guards' view.", "P    Resume       /       R    Start over"
	if g.state == caught {
		title = "BUSTED!"
		info = "Duck behind a display or press Space to vanish."
		prompt = "R    Try again"
	}
	if g.state == escaped {
		title = "CLEAN GETAWAY"
		if loot == 3 {
			title = "THE PERFECT HEIST"
		}
		info = fmt.Sprintf("%d points     /     %d rubies     /     %.1fs", g.score(), loot, g.elapsed)
		prompt = fmt.Sprintf("R    Play again       /       Session best   %d", g.best)
	}
	u.banner.SetText(title)
	u.detail.SetText(info)
	u.retry.SetText(prompt)
}
