package gilab

import (
	"fmt"
	"image"
)

// Each stop is a reproducible preset. Use the same receiver throughout so
// changes in the bars reflect the experiment rather than a different pick.
var lessons = []struct {
	title, note               string
	depth, overlay            int
	grid, only, closed, stale bool
}{
	{"Direct light", "Only the lamp lights the room. Look at the dark fronts of the blocks on the right.", 0, none, false, false, false, false},
	{"One reflection", "Light now bounces off another surface first. Look for a coral tint on the ceiling.", 1, none, false, false, false, false},
	{"Five reflections", "The room fills in. Each bar shows how much one layer adds at the gold tile.", 5, none, false, false, false, false},
	{"Surface patches", "Each square shares one lighting estimate. The gold square is our receiver.", 5, none, true, false, false, false},
	{"Looking for light", "The tile looks out in many directions. Rays leaving the open front bring back no light.", 5, rays, false, false, false, false},
	{"A single sample", "This ray found a bright surface. Light travels back along the line toward the gold tile.", 5, single, false, false, false, false},
	{"Connections", "The strongest contributors are listed on the right. Several rays can find the same tile.", 5, connections, false, false, false, false},
	{"One route from the lamp", "Follow L to 0, then 1 and 2. Click a numbered stop on the right to explore this route.", 2, chain, false, false, false, false},
	{"Second bounce alone", "Direct light and all other layers are hidden. The remaining glow took two reflections.", 2, none, false, true, false, false},
	{"A broken shortcut", "The door has shut. The old connection in red still carries light through it.", 5, single, false, false, true, true},
	{"Check visibility again", "The same ray now stops at the door. All six bars on the far wall are dark.", 5, single, false, false, true, false},
}

func (l *Lab) lesson(index int) {
	l.guide = index
	if index == 0 {
		return
	}
	step := lessons[index-1]
	l.cache = nil
	l.view, l.bounce, l.overlay, l.hop = shaded, step.depth, step.overlay, 0
	l.exposure, l.only, l.grid = 1, step.only, step.grid
	o := settings{size: .2, samples: 192, closed: step.closed, stale: step.stale}
	if l.opts != o || l.targets == nil {
		l.configure(o)
	}
	if l.free || l.cameraIndex != 0 || l.preview {
		l.free, l.cameraIndex = false, 0
		l.setCamera(preset(0), false)
	}
	l.picked = l.patch(l.pick(.64, .37))
	l.rayIndex = 0
	if step.overlay != single {
		return
	}
	if !step.closed {
		path := l.lightPath(l.picked, l.bounce)
		l.rayIndex = path[len(path)-1].sample
		return
	}
	// Find a lit donor well beyond the doorway, using the same open
	// geometry to choose the ray for both versions of the experiment.
	open := fixture(settings{size: o.size, samples: o.samples})
	var best scalar
	for k := range o.samples {
		p, d := l.directionSample(l.picked, k)
		stop := l.trace(p, d, 100)
		if stop.face < l.doorStart {
			continue
		}
		h := open.trace(p, d, 100)
		if h.face >= 0 {
			h.pos = open.faces[h.face].center(open.patch(h))
			score := luminance(open.area(h, 64, 0)) * h.pos.Subtract(stop.pos).Length()
			if score > best {
				best, l.rayIndex = score, k
			}
		}
	}
}

func (c canvas) lessonControls() {
	i := c.guide
	step := lessons[i-1]
	c.label(24, 677, 17, mint, fmt.Sprintf("%02d / %02d     %s", i, len(lessons), step.title))
	c.label(24, 701, 15, text, step.note)
	if i > 1 {
		c.button(684, 667, 72, "Back", "Return to the previous experiment.", false, func() { c.Lab.lesson(i - 1) })
	}
	if i < len(lessons) {
		c.button(762, 667, 78, "Next", "Show the next experiment with the same selected patch.", true, func() { c.Lab.lesson(i + 1) })
	} else {
		c.button(762, 667, 78, "Restart", "Reopen the doorway and go back to direct light.", true, func() { c.Lab.lesson(1) })
	}
	c.button(846, 667, 74, "Exit", "Leave the guide and keep the current experiment.", false, func() { c.Lab.lesson(0) })
}

func (c canvas) pathControls(path []vertex) {
	const x = 960
	c.label(x, 520, 17, text, "Follow one light path")
	for i := range path {
		label := "All"
		help := "Show the entire route, starting at the lamp. Numbered stops highlight one segment without changing the chosen path."
		if i > 0 {
			label = fmt.Sprint(i - 1)
			help = "Highlight the incoming segment at this stop. The white ring marks the receiving tile. The bars above still describe the final tile."
		}
		lesson := c.guide
		c.button(x+i*40, 532, 36, label, help, c.hop == i, func() { c.Lab.hop, c.Lab.guide = i, lesson })
	}
	if c.hop == 0 {
		c.label(x, 590, 15, amber, "L to 0     Direct from the lamp")
		c.label(x, 615, 14, muted, "Choose a number to inspect one")
		c.label(x, 636, 14, muted, "step. The other segments fade.")
		c.label(x, 672, 14, mint, "The bars sum all paths per layer.")
		return
	}
	v := path[c.hop]
	f := c.faces[c.origins[v.patch].face]
	from, sample := "Lamp", "Lamp sample"
	if c.hop > 1 {
		from = fmt.Sprintf("Patch #%d", path[c.hop-1].patch)
		sample = "Ray"
	}
	c.label(x, 589, 15, mint, fmt.Sprintf("%s  to  #%d", from, v.patch))
	c.rect(x, 602, 17, 17, tone(f.rho, 1))
	c.label(x+26, 616, 14, text, f.name)
	c.tip(image.Rect(x, 600, x+265, 624), "Surface paint", "The swatch shows the diffuse color of this stop before illumination, with fixed display exposure.")
	c.label(x, 644, 14, text, fmt.Sprintf("%s %d supplies %.2f%%", sample, v.sample+1, 100*v.share))
	c.label(x, 665, 14, muted, "of this layer at this stop.")
	c.tip(image.Rect(x, 625, x+265, 670), "Sample share", "The brightness from one sample divided by the complete layer at this stop. Other routes also contribute to that sample's source.")
	if c.hop > 1 {
		c.button(x, 670, 160, "Inspect this ray", "Select this receiver and replay the exact ray. Its hit can be away from the center of the source tile.", false, func() {
			c.Lab.picked, c.Lab.rayIndex, c.Lab.overlay = v.patch, v.sample, single
			c.Lab.bounce, c.Lab.only = c.hop-1, true
		})
	}
}
