package gilab

import (
	"fmt"
	"image"
)

// Draw produces an immutable frame for Kaiju's render thread.
func (l *Lab) Draw() *image.RGBA {
	l.buttons = l.buttons[:0]
	l.tips = l.tips[:0]
	c := canvas{image.NewRGBA(image.Rect(0, 0, Width, Height)), l}
	c.rect(0, 0, Width, Height, bg)
	if l.study != nil {
		c.drawStudy()
		return c.RGBA
	}
	c.button(24, 16, 80, "1  Graph", "Experiment 1 builds a fixed graph. Use it to inspect individual light paths.", l.cache == nil, func() {
		if l.cache != nil {
			l.switchSolver()
		}
	})
	c.button(109, 16, 91, "2  Cache", "Experiment 2 discovers patches as it runs. Watch fresh rays refine the lighting every frame.", l.cache != nil, func() {
		if l.cache == nil {
			l.switchSolver()
		}
	})
	x := 208
	for i, name := range scenes {
		width := []int{113, 119, 110, 138, 104, 139, 103}[i]
		c.button(x, 16, width, name, sceneTips[i], l.opts.scene == i, func() {
			o := l.opts
			o.scene, o.closed, o.stale, o.step = i, i == 6, false, 0
			l.configure(o)
		})
		x += width + 6
	}
	cameraLabel := "View: " + []string{"Right", "Left", "Center"}[l.cameraIndex]
	if l.free {
		cameraLabel = "Reset (R)"
	}
	c.button(1090, 16, 100, cameraLabel, "Hold the right mouse button over the room to look around. Use WASD to fly, Q and E to descend and climb, Shift for speed and Ctrl for precision. Press R to return, or click to cycle preset views.", false, func() {
		if !l.free {
			l.cameraIndex = (l.cameraIndex + 1) % 3
		}
		l.ResetCamera()
	})
	c.button(1196, 16, 60, "Focus", "Move in front of the selected patch, even if it is hidden. Press F to focus, then use the wheel to move closer or farther away.", false, l.Focus)
	x = vx
	for i, name := range []string{"Lighting", "Paint", "Normals", "Path trace", "Error"} {
		w := []int{88, 63, 82, 97, 61}[i]
		c.button(x, 67, w, name, viewTips[i], l.view == i, func() { l.view = i; l.ensureReference() })
		x += w + 5
	}
	c.button(454, 67, 81, "Patches", "Each tile stores one estimate of the light on that surface. In Lighting, switch this on to see the raw tiles and off to blend them together.", l.grid, func() { l.grid = !l.grid })
	if l.cache != nil {
		c.cacheControls()
	} else {
		for i, name := range []string{"Rays", "One ray", "Connections", "Light path"} {
			x := []int{541, 609, 696, 817}[i]
			w := []int{62, 81, 115, 103}[i]
			mode := []int{rays, single, connections, chain}[i]
			c.button(x, 67, w, name, overlayTips[mode], l.overlay == mode, func() {
				if l.overlay == mode {
					l.overlay = none
					return
				}
				l.overlay = mode
				if mode == connections && l.bounce == 0 {
					l.bounce = 1
				}
			})
		}
	}
	c.rect(vx, vy, vw, vh, rgb(0x05080a))
	l.render(c.RGBA)
	var list []link
	var misses int
	if l.cache == nil {
		list, misses = l.donors()
	}
	var path []vertex
	if l.overlay == chain {
		path = l.lightPath(l.picked, l.bounce)
	}
	c.overlayPaths(list, path)
	c.inspector(list, misses, path)
	c.sceneControls()
	return c.RGBA
}

func (c canvas) sceneControls() {
	l := c.Lab
	o := l.opts
	if l.cache != nil {
		c.cacheHint()
	} else {
		switch l.overlay {
		case chain:
			tip := "L is the lamp. Select a numbered stop in the inspector to follow this path. Arrows choose a new depth."
			if luminance(l.values[l.picked][l.bounce]) == 0 {
				tip = "No light reaches this patch at this depth. Select another patch or a different bounce."
			}
			c.label(24, 587, 15, mint, tip)
		case none:
			tip := "Click a patch to inspect it. Hold right mouse to look and fly with WASD. Wheel moves closer. F focuses."
			if l.grid {
				tip = "Each tile shares a lighting sample. Turn off Patches to restore smooth shading."
			}
			if l.view == normals {
				tip = "Surface orientation mapped to RGB. Red is X, green is Y and blue is Z."
			}
			if l.view == albedo {
				tip = "Diffuse reflectance before lighting. Change the paint to see where the color originates."
			}
			c.label(24, 587, 15, muted, tip)
		case rays:
			c.label(24, 587, 15, sky, "Blue hits a surface")
			c.label(175, 587, 15, amber, "Gold escapes")
			if o.stale {
				c.label(300, 587, 15, coral, "Red continues past a blocker that the stored ray missed.")
			} else {
				c.label(300, 587, 15, muted, "48 sampled directions from this patch, drawn through walls.")
			}
		case connections:
			c.label(24, 587, 15, mint, "Strongest donors")
			c.label(172, 587, 15, muted, "Up to 12 patch links. Thicker lines carry more indirect light to the selection.")
		case single:
			p, q := l.ray(l.picked, l.rayIndex)
			if stop, blocked := l.blocker(p, q); blocked && !l.covered[l.picked] {
				c.label(24, 587, 15, coral, fmt.Sprintf("Blocked by %s after %.2f m. The red section shows where the old ray went.", l.faces[stop.face].name, stop.pos.Subtract(p).Length()))
			} else {
				c.label(24, 587, 15, muted, "One sampled direction. Use the arrow keys to step through rays or follow a hit in the inspector.")
			}
		}
	}
	c.button(24, 604, 126, "Paint: "+paints[o.paint], "Cycle the paint color. Watch the reflected light tint nearby surfaces.", false, func() { o.paint = (o.paint + 1) % len(paints); l.configure(o) })
	if o.scene == 0 || o.scene == 6 {
		width := 89
		if l.cache != nil {
			width = 63 // Leave room for the moving shutter beside Sweep.
		}
		for i, name := range []string{"Open", "Closed", "Stale links"} {
			if l.cache != nil && i == 2 {
				break
			}
			c.button(164+(width+5)*i, 604, width, name, doorTips[i], (!o.closed && i == 0) || (o.closed && !o.stale && i == 1) || o.stale && i == 2, func() {
				o.closed, o.stale = i != 0, i == 2
				l.configure(o)
			})
		}
	}
	moving := "Light"
	moveTip := "Move the light one step and watch the shadows and reflected colors change."
	if o.scene == 5 {
		moving = "Figure"
		moveTip = "Move the figure one step. The lab checks visibility again because the figure can block a path or reveal a new one."
	}
	c.tip(image.Rect(467, 604, 562, 634), moving, moveTip)
	c.label(471, 624, 14, muted, fmt.Sprintf("%s  %+.1f", moving, scalar(o.step)*.5))
	c.button(562, 604, 36, "<", moveTip, false, func() { o.step = max(-4, o.step-1); l.configure(o) })
	c.button(603, 604, 36, ">", moveTip, false, func() { o.step = min(4, o.step+1); l.configure(o) })
	c.button(661, 604, 123, fmt.Sprintf("Patch  %.0f cm", o.size*100), "Switch between 20 and 40 cm tiles. Smaller patches can capture finer lighting changes but need more samples across the room.", false, func() {
		if o.size == .2 {
			o.size = .4
		} else {
			o.size = .2
		}
		l.configure(o)
	})
	c.rect(24, 652, 896, 1, raised)
	if l.cache != nil {
		c.cacheStatus()
		return
	}
	c.button(791, 604, 129, fmt.Sprintf("%d rays / patch", o.samples), "Switch between 48 and 192 directions per patch. More rays can find small bright surfaces more reliably, at a higher tracing cost.", false, func() {
		if o.samples == 192 {
			o.samples = 48
		} else {
			o.samples = 192
		}
		l.configure(o)
	})
	if l.guide > 0 {
		c.lessonControls()
		return
	}
	c.button(799, 667, 121, "Start guide", "Explore light transport step by step in Two rooms. This resets the experiment. You can stop at any step and keep exploring.", false, func() { l.lesson(1) })
	c.tip(image.Rect(24, 654, 790, 685), "CPU timings", "Trace finds connections. Relight calculates the light they carry. Camera + shadows times the view and direct shadows. These are milliseconds for the last update.")
	status := fmt.Sprintf("Trace %.1f ms", float64(l.buildTime.Microseconds())/1000)
	if l.reused {
		status = "Links reused"
	}
	c.label(24, 677, 14, text, fmt.Sprintf("CPU   /   %d patch slots     /     %s     /     Relight %.1f ms     /     Camera + shadows %.1f ms", l.count, status, float64(l.solveTime.Microseconds())/1000, float64(l.viewTime.Microseconds())/1000))
	note := []string{
		"Close the door. Then try Stale links to see light leak through a solid wall.",
		"Switch paint colors. Watch the neutral blocks pick up light from the walls.",
		"Move the narrow beam and compare direct shadows with the first bounce.",
		"The glowing panel sits on the open front of the room, outside the picture.",
		"A narrow beam enters from the left. Move it to change the illuminated surfaces.",
		"Move the figure across the room. Its surface samples and shadows change together.",
		"The partition is just 2 cm thick. Each side has its own patch grid.",
	}[o.scene]
	ink := muted
	if o.stale {
		note = "Intentional fault: direct shadows see the closed door. Indirect rays still pass through it."
		ink = amber
	}
	if l.view >= referenceView {
		c.tip(image.Rect(24, 685, 790, 712), "Reference progress", "The path tracer adds samples in batches up to 256 paths per pixel. Some noise remains. Error averages the absolute differences across all pixels and color channels before exposure.")
		note = fmt.Sprintf("Reference: %d / 256 paths per pixel. The inspector always describes the patch solver.", l.ref.samples)
		if l.view == difference {
			note = fmt.Sprintf("%d / 256 paths per pixel. Mean absolute RGB error %.5f in linear light. Darker pixels agree more closely.", l.ref.samples, l.meanError)
		}
		if l.ref.samples == 0 {
			note = "Tracing continuous paths... showing the patch estimate until the first four samples arrive."
		}
	}
	if l.preview {
		note = "Flight preview    /    WASD move     Q down     E up     Shift fast     Ctrl slow     F focus     R reset"
		ink = mint
	}
	c.label(24, 701, 14, ink, note)
}

func (c canvas) inspector(list []link, misses int, path []vertex) {
	l := c.Lab
	h := l.origins[l.picked]
	f := l.faces[h.face]
	c.rect(942, 67, 314, 637, panel)
	const x = 960
	title := fmt.Sprintf("SELECTED PATCH    /    %04d", l.picked)
	// A donor can be on the far side of a wall. Keep the selection pinned
	// through camera changes without implying it belongs to the nearer face.
	u, v := l.project(h.pos)
	if u < 0 || u > 1 || v < 0 || v > 1 {
		title += "    /    OFF VIEW"
	} else if l.pick(u, v).face != h.face {
		title += "    /    HIDDEN"
	}
	c.label(x, 94, 13, amber, title)
	c.tip(image.Rect(x-6, 78, x+282, 151), "Selected patch", "XYZ locates the tile center in meters. Hidden means another surface blocks it. Off view means it is outside the picture. Press F to bring it into view.")
	c.label(x, 121, 23, text, f.name)
	c.label(x, 145, 14, muted, fmt.Sprintf("X %.2f     Y %.2f     Z %.2f m", h.pos[0], h.pos[1], h.pos[2]))
	c.label(x, 175, 17, text, "Light per bounce")
	c.label(1164, 174, 13, muted, "Linear Y")
	c.tip(image.Rect(x-6, 152, x+282, 186), "Light per bounce", "Linear Y measures brightness at the patch center before exposure. Each bar shows one bounce. The brightest bar sets the scale for this patch.")
	values := l.values[l.picked]
	var peak scalar
	for _, v := range values {
		peak = max(peak, luminance(v))
	}
	for i, v := range values {
		y := 187 + 31*i
		energy := luminance(v)
		col := muted
		if i == l.bounce {
			c.rect(x-6, y, 288, 29, raised)
			col = text
		}
		name := fmt.Sprintf("Bounce %d", i)
		if i == 0 {
			name = "Direct"
		}
		c.label(x, y+20, 14, col, name)
		c.rect(x+78, y+11, 128, 8, bg)
		bar := mint
		if i == 0 {
			bar = amber
		}
		if peak > 0 && energy > 0 {
			c.rect(x+78, y+11, max(1, int(128*energy/peak)), 8, bar)
		}
		c.label(x+218, y+20, 14, col, fmt.Sprintf("%.4f", energy))
		help := fmt.Sprintf("Light reflected from %d other surfaces before reaching this patch. Select this depth, then choose Isolate to see just this bounce.", i)
		if i == 0 {
			help = "Light that reaches the patch straight from the lamp. Select this bar to see which surfaces the lamp can light directly."
		}
		if i == 1 {
			help = "Light reflected from one other surface before reaching this patch. Choose Isolate to see where that first reflection lands."
		}
		c.control(image.Rect(x-6, y, x+282, y+30), name, help, func() { l.bounce = i; l.viewIfMaterial() })
	}
	c.button(x, 385, 134, "Cumulative", "Add direct light and every bounce up to the selected bar. Step through the bars to watch light fill the room.", !l.only, func() { l.only = false; l.viewIfMaterial() })
	c.button(x+141, 385, 134, "Isolate", "Show only the selected bounce. Later bounces are often faint. Raise exposure to make them easier to see.", l.only, func() { l.only = true; l.viewIfMaterial() })
	message := fmt.Sprintf("Direct + bounces 1 through %d", l.bounce)
	if l.bounce == 1 {
		message = "Direct + first bounce"
	}
	if l.only {
		message = fmt.Sprintf("Only bounce %d", l.bounce)
	}
	if l.bounce == 0 {
		message = "Direct lighting only"
	}
	if l.view == albedo || l.view == normals {
		message = "Select a bar to return to lighting."
	}
	c.label(x, 438, 14, mint, message)
	c.label(x, 470, 14, muted, "Exposure")
	const exposureTip = "Change the displayed brightness to see faint light or recover bright details. The calculated light and inspector values stay the same."
	c.tip(image.Rect(x-6, 450, x+282, 480), "Exposure", exposureTip)
	c.button(x+79, 450, 36, "-", exposureTip, false, func() { l.exposure = max(0, l.exposure-1) })
	c.label(x+135, 470, 15, text, fmt.Sprintf("%.0fx", gains[l.exposure]))
	c.button(x+197, 450, 36, "+", exposureTip, false, func() { l.exposure = min(len(gains)-1, l.exposure+1) })
	c.rect(x, 494, 274, 1, raised)
	if l.cache != nil {
		c.cacheInspector()
		return
	}
	if len(path) != 0 {
		c.pathControls(path)
		return
	}
	c.label(x, 520, 17, text, "Visibility")
	c.tip(image.Rect(x-6, 500, x+282, 552), "Visibility", "Hits are rays that reach a surface. Escapes leave the open front. Donors are the distinct patches hit, since several rays can land on the same tile.")
	if l.covered[l.picked] {
		c.label(x, 548, 14, amber, "Patch center inside a solid.")
		c.label(x, 572, 14, muted, "This sample is excluded. Try a")
		c.label(x, 594, 14, muted, "smaller tile or a nearby patch.")
		return
	}
	c.label(x, 544, 14, muted, fmt.Sprintf("%d hits   /   %d escapes   /   %d donors", l.opts.samples-misses, misses, len(list)))
	if l.overlay == single {
		c.tip(image.Rect(x-6, 554, x+282, 610), "Ray distance", "The distance from the selected patch to the first surface along this ray, or to the open front if the ray escapes.")
		p, q := l.ray(l.picked, l.rayIndex)
		id := l.patch(q)
		c.label(x, 573, 15, sky, fmt.Sprintf("Ray %d of %d    /    %.2f m", l.rayIndex+1, l.opts.samples, q.pos.Subtract(p).Length()))
		label := "Escaped through the open front"
		if id >= 0 {
			label = fmt.Sprintf("Hit #%d   ·   %s", id, l.faces[q.face].name)
			c.button(x+92, 618, 132, "Follow hit", "Select the patch this ray reaches. You can now explore which other surfaces light that patch.", false, func() { l.picked = id; l.rayIndex = 0 })
		}
		c.label(x, 598, 14, text, label)
		c.button(x, 618, 38, "<", "Show the previous sampled ray. The left arrow key does the same.", false, func() { l.Step(-1) })
		c.button(x+44, 618, 38, ">", "Show the next sampled ray. The right arrow key does the same.", false, func() { l.Step(1) })
	} else {
		c.label(x, 574, 14, mint, "Brightest connections")
		c.tip(image.Rect(x-6, 555, x+282, 583), "Brightest connections", "These patches send the most reflected light to the selection. The numbers show their contributions for the current bounce mode.")
		if len(list) == 0 || list[0].energy <= 0 {
			c.label(x, 601, 14, muted, "No indirect light at this step.")
		}
		for i, e := range list[:min(3, len(list))] {
			if e.energy <= 0 {
				break
			}
			y := 584 + i*33
			name := l.faces[l.origins[e.id].face].name
			label := fmt.Sprintf("#%d   %s", e.id, name)
			help := "Select this patch to see where its light came from. The number on the right is how much brightness it contributes to your current selection."
			c.button(x, y, 191, label, help, false, func() { l.picked = e.id; l.rayIndex = 0 })
			c.tip(image.Rect(x+191, y, x+282, y+30), label, help)
			c.label(x+202, y+20, 14, text, fmt.Sprintf("%.5f", e.energy))
		}
	}
}
func (l *Lab) viewIfMaterial() {
	if l.view == albedo || l.view == normals {
		l.view = shaded
	}
}
