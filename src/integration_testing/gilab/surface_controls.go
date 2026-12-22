package gilab

import (
	"fmt"
	"image"
	"image/color"

	"kaijuengine.com/matrix"
)

// The live view redraws continuously. Index in sqrt space to preserve
// shadow detail and avoid three expensive powers per pixel. Error metrics
// always use linear radiance before this display conversion.
var displayGamma = func() [4097]byte {
	var table [4097]byte
	for i := range table {
		x := scalar(i) / 4096
		table[i] = byte(255*matrix.Pow(x*x, scalar(1.0/2.2)) + .5)
	}
	return table
}()

func cacheTone(c vec, exposure scalar) color.RGBA {
	channel := func(x scalar) byte {
		v := max(0, x*exposure)
		return displayGamma[int(4096*matrix.Sqrt(v/(1+v))+.5)]
	}
	return color.RGBA{channel(c[0]), channel(c[1]), channel(c[2]), 255}
}

func (c canvas) cacheControls() {
	l, a := c.Lab, c.cache
	if l.opts.scene != 5 {
		c.button(352, 604, 98, "Sweep", "Move the light continuously using patch shadows. Stop to restore pixel shadows. The path tracer also stops motion before comparison.", l.sweeping(), func() {
			if l.sweeping() {
				l.stopSweep()
			} else {
				l.startSweep()
			}
		})
	}
	c.button(541, 67, 62, "Rays", "Show this update's actual hemisphere rays. Choose Pause and Step to see where the next batch goes.", l.overlay == rays, func() {
		if l.overlay == rays {
			l.overlay = none
		} else {
			l.overlay = rays
		}
	})
	c.button(609, 67, 81, "Raw", "Bypass the time average and neighbor filter. Direct shadows still use the camera samples unless Patches is on.", a.raw, func() {
		a.raw = !a.raw
		a.resolve(l.solution)
		a.residency = false
	})
	c.button(696, 67, 115, "Residency", "Where does the cache spend its samples? New tiles appear in gold. Fly to reveal tiles discovered by reflected rays.", a.residency && l.view == shaded, func() {
		a.residency = !a.residency || l.view != shaded
		l.view = shaded
	})
	c.button(817, 67, 103, "Restart", "Discard history and show the first update. Pause first to study how higher bounces fill in.", false, func() {
		l.resetHistory()
	})
}

func (l *Lab) resetHistory() {
	a := l.cache
	clear(l.values)
	clear(a.lookup)
	a.slots = a.slots[:0]
	a.frame = 0
	a.still = 0
	a.advance(l.solution, l.picked)
}

func (c canvas) cacheHint() {
	a := c.cache
	hint := "Pause, then Restart. Step one frame at a time and watch the higher bounces fill in."
	if c.sweeping() {
		hint = "Moving light uses patch shadows and shorter history. Turn off Sweep to restore pixel shadows."
	}
	if a.raw {
		hint = "Raw samples from one update. Toggle Raw again to compare with the filtered result."
	}
	if c.overlay == rays {
		hint = "Blue rays hit a surface. Gold rays escape. Step to trace a new set from the same patch."
	}
	if a.residency && c.view == shaded {
		c.label(24, 587, 15, mint, "View requests")
		c.label(163, 587, 15, sky, "Other residents")
		c.label(319, 587, 15, amber, "First update")
		c.label(455, 587, 15, muted, "No history")
		return
	}
	c.label(24, 587, 15, mint, hint)
}

func (c canvas) cacheInspector() {
	l, a := c.Lab, c.cache
	name := "Pause"
	if a.paused {
		name = "Resume"
	}
	c.label(960, 520, 17, text, "Surface cache")
	c.button(960, 535, 134, name, "Freeze lighting updates. Camera and reference controls stay available.", a.paused, func() { a.paused = !a.paused })
	c.button(1101, 535, 134, "Step", "Pause and advance one batch. Each update can carry light one surface farther.", false, func() { a.paused = true; l.updateCache(1.0 / 60) })
	age := a.age(l.picked)
	c.label(960, 592, 14, sky, fmt.Sprintf("Frame %d     /     Tile age %d", a.frame, age))
	state := "Visible in the sampled view"
	if !a.seen[l.picked] {
		state = "Outside the sampled view"
	}
	if age == 0 {
		state = "No history yet"
	}
	if l.covered[l.picked] {
		state = "Center inside a solid"
	}
	c.label(960, 616, 14, muted, state)
	c.label(960, 644, 14, text, fmt.Sprintf("%d new     /     %d retired     /     %d skipped", a.added, a.evicted, a.dropped))
	c.tip(image.Rect(952, 572, 1240, 656), "Tile history", "Age counts traced batches. New and retired count tiles this frame. Skipped counts requests over the cache budget.")
	state = fmt.Sprintf("Filtered    /    History limit %d updates", a.historyLimit())
	if a.adaptive != nil {
		n := 0
		if slot := a.lookup[l.picked]; slot > 0 {
			n = a.batchSize(slot - 1)
		}
		state = fmt.Sprintf("Tile rays %d / %d    ·    %d histories reset", n, a.rays, a.adaptive.rejected)
	}
	if a.raw {
		state = "Raw    /    Current samples only"
	}
	c.label(960, 677, 14, mint, state)
}

func (c canvas) cacheStatus() {
	l, a := c.Lab, c.cache
	rayLabel := fmt.Sprintf("%d rays / update", a.rays)
	if a.adaptive != nil {
		rayLabel = fmt.Sprintf("Max %d rays", a.rays)
	}
	c.button(791, 604, 129, rayLabel, "Cycle through 1, 2, 4, 8, 16 and 32 rays per patch and restart history. More rays cost time but reduce noise.", false, func() {
		a.rays *= 2
		if a.rays > maxGather {
			a.rays = 1
		}
		a.hits = make([]int32, cap(a.slots)*a.rays)
		l.resetHistory()
	})
	c.button(773, 663, 147, "2.5  Measure", "Run a controlled test with error plots, per-ray energy, light response and cache pressure.", false, l.openStudy)
	c.button(501, 663, 114, "5  Spatial", "Share hidden donors and refresh smooth surfaces in rotating groups. Includes adaptive ray counts. Open Measure and choose Rate to see the schedule.", a.spatial != nil, func() {
		if a.spatial == nil {
			a.enableSpatial(l.solution)
		} else {
			l.disableSpatial()
		}
		l.resetHistory()
	})
	c.button(624, 663, 140, "3  Adaptive", "Stable tiles trace fewer rays. Turning this off also disables spatial sampling. Switching starts cold.", a.adaptive != nil, func() {
		if a.adaptive == nil {
			a.enableAdaptive()
		} else {
			l.disableSpatial()
			a.adaptive = nil
		}
		l.resetHistory()
	})
	c.tip(image.Rect(24, 654, 496, 685), "CPU update", "Cache time includes allocation, tracing, history and the patch filter. View time is the last full camera and direct shadow pass. Neither includes drawing the window or tracing the reference.")
	c.label(24, 677, 13, text, fmt.Sprintf("%d/%d tiles   /   %d rays   /   Cache %.2f ms   /   View %.1f ms", len(a.slots), l.count, a.traced, float64(a.elapsed.Microseconds())/1000, float64(l.viewTime.Microseconds())/1000))
	note := "Camera motion keeps surface history. Use Measure to compare solvers."
	if a.spatial != nil {
		note = fmt.Sprintf("Spatial    /    %d refreshed    /    %d reused    /    %d hidden addresses merged", a.sampledTiles(), a.spatial.reused, a.spatial.merged)
	}
	if l.preview {
		note = "Flight preview    /    Release to restore full resolution and per-pixel shadows."
	} else if l.view >= referenceView {
		note = fmt.Sprintf("Reference %d / 256 paths per pixel. The bars show the surface cache.", l.ref.samples)
		if l.view == difference && l.ref.samples > 0 {
			note = fmt.Sprintf("Reference %d / 256 paths per pixel. Mean absolute RGB error %.5f in linear light.", l.ref.samples, l.meanError)
		}
	}
	c.label(24, 710, 14, muted, note)
}

func (l *Lab) disableSpatial() {
	if l.cache.spatial != nil {
		l.cache.spatial = nil
		l.transport.accel = buildBVH(l.world)
	}
}
