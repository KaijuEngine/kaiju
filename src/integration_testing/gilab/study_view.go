package gilab

import (
	"fmt"
	"image"
	"image/color"

	"kaijuengine.com/matrix"
)

const (
	litMap = iota
	noiseMap
	rayMap
	donorMap
	budgetMap
	rateMap
)

func (l *Lab) Measuring() bool { return l.study != nil }

func (l *Lab) StudyComplete() bool {
	return l.study != nil && len(l.study.series) == l.study.length()
}

func (l *Lab) openStudy() {
	l.study = newStudy(studyConfig{scene: l.opts.scene, rays: l.cache.rays, columns: 12, adaptive: l.cache.adaptive != nil, spatial: l.cache.spatial != nil})
}

func (c canvas) drawStudy() {
	l, m := c.Lab, c.study
	r := m.series[len(m.series)-1]
	start := func(o studyConfig) {
		l.study = newStudy(o)
		if o.kind == m.kind {
			l.study.mode = m.mode
		}
		if m.kind == o.kind && m.scene == o.scene && m.columns == o.columns && (m.rays != o.rays || m.adaptive != o.adaptive || m.spatial != o.spatial) {
			l.study.previous = m.series
			l.study.previousRays = m.rays
			l.study.previousAdaptive = m.adaptive
			l.study.previousSpatial = m.spatial
		}
	}
	c.button(24, 16, 123, "<  Back to lab", "Return to your previous solver and selection.", false, func() { l.study = nil })
	for i, name := range studyNames {
		x := []int{157, 306, 456, 570}[i]
		width := []int{143, 144, 108, 110}[i]
		help := []string{"Follow indirect error from a cold start. Change the fixture or number of rays to rerun.", "Warm the cache, switch off for 320 updates, then restore the lamp. Compare the two history policies.", "Replay five fixed 24-update shots with camera cuts, a light change and door movement.", "Increase geometry density in the same room and look for missed requests."}[i]
		c.button(x, 16, width, name, help, m.kind == i, func() { o := m.studyConfig; o.kind = i; o.scene = 0; o.rays = 4; start(o) })
	}
	if m.kind == scaling {
		c.button(688, 16, 123, fmt.Sprintf("%d columns", m.columns*m.columns), "Cycle between 1, 16, 64, 144 and 256 columns.", false, func() {
			o := m.studyConfig
			for i, n := range columnCounts {
				if o.columns == n {
					o.columns = columnCounts[(i+1)%len(columnCounts)]
					break
				}
			}
			start(o)
		})
	} else if m.kind == convergence {
		c.button(688, 16, 123, scenes[m.scene], "Run on the next of seven scenes using its standard camera.", false, func() {
			o := m.studyConfig
			o.scene = (o.scene + 1) % len(scenes)
			start(o)
		})
	}
	if m.kind == response || m.kind == replay {
		c.label(697, 36, 14, mint, m.event(r.phase))
	}
	rayLabel := fmt.Sprintf("%d rays", m.rays)
	if m.adaptive {
		rayLabel = fmt.Sprintf("Max %d rays", m.rays)
	}
	c.button(819, 16, 101, rayLabel, "Change rays per resident tile and restart the run. Each count uses the same reference.", false, func() {
		o := m.studyConfig
		o.rays *= 2
		if o.rays > maxGather {
			o.rays = 1
		}
		start(o)
	})
	pause := "Pause"
	if m.paused {
		pause = "Resume"
	}
	done := r.frame == m.length()
	if done {
		pause = "Run again"
	}
	c.button(942, 16, 108, pause, "Freeze the plot and the current batch of rays. Completed runs stop automatically.", m.paused, func() {
		if done {
			start(m.studyConfig)
		} else {
			m.paused = !m.paused
		}
	})
	c.button(1056, 16, 88, "Step", "Pause and advance a single update. At the end, return to update one.", false, func() {
		if done {
			start(m.studyConfig)
		} else {
			m.next()
		}
		l.study.paused = true
	})
	c.button(1150, 16, 106, "Restart", "Repeat this measurement with identical starting conditions.", false, func() { start(m.studyConfig) })
	for i, name := range []string{"Lighting", "Uncertainty", "Ray share", "Donors"} {
		help := []string{"Filtered illumination with patch shadows. The graph measures indirect light only.", "Standard deviation of fresh indirect brightness over recent updates. Changing lighting also raises it.", "Fraction of each tile's incoming bounce light supplied by its strongest ray. The bars below show individual contributions.", "Sum of fresh indirect brightness sent to other patches in this batch. This is sampled influence, not physical power."}[i]
		c.button(24+109*i, 67, 103, name, help, m.mode == i, func() { m.mode = i })
	}
	c.button(460, 67, 60, "Rate", "Refresh schedule on each surface. Dim tiles reused their last estimate. Pause and step to watch the pattern rotate.", m.mode == rateMap, func() { m.mode = rateMap })
	c.button(526, 67, 81, "Budget", "Ray count relative to the ceiling. Coral means local history was rejected this update.", m.mode == budgetMap, func() { m.mode = budgetMap })
	c.button(613, 67, 112, "3  Adaptive", "Toggle adaptive budgets. Turning this off also disables spatial sampling. The last curve stays blue.", m.adaptive, func() {
		o := m.studyConfig
		o.adaptive, o.spatial = !o.adaptive, false
		start(o)
	})
	c.button(731, 67, 106, "5  Spatial", "Share off-screen lighting and stagger surface updates. Choose Rate to inspect the schedule. Turn off to compare with Experiment 3.", m.spatial, func() {
		o := m.studyConfig
		o.adaptive, o.spatial = true, !o.spatial
		start(o)
	})
	c.label(852, 87, 13, text, fmt.Sprintf("%d / %d", r.frame, m.length()))
	c.studyImage(m)
	c.studyInspector(m, r)
	c.studyPlot(m, r)
}

func (c canvas) studyImage(m *study) {
	s, a := m.s, m.c
	d := a.diagnostics
	// Per-frame scales are displayed alongside the legend.
	if m.mode == litMap {
		a.prepare(s, bounces, false, m.kind != response)
	}
	parallel(vh, func(y int) {
		for x := range vw {
			h := m.hits[y*vw+x]
			if h.face < 0 {
				continue
			}
			var col color.RGBA
			if m.mode == litMap {
				light := a.estimate(s, h)
				if m.kind != response {
					light = light.Add(s.emitted(h))
				}
				col = cacheTone(light, 4)
			} else {
				id := s.patch(h)
				t := d.tiles[id]
				var v scalar
				switch m.mode {
				case noiseMap:
					v = t.deviation() / max(d.maxDeviation, 1e-12)
				case rayMap:
					v = t.peakRay / max(t.received, 1e-12)
				case donorMap:
					v = t.sent / max(d.maxSent, 1e-12)
				case budgetMap:
					if k := a.lookup[id]; k > 0 {
						v = scalar(a.batchSize(k-1)) / scalar(m.rays)
					}
				}
				col = heat(v)
				if m.mode == rateMap {
					col = amber
					if k := a.lookup[id]; a.spatial != nil && k > 0 {
						switch a.spatial.tiles[k-1].period {
						case 2:
							col = mint
						case 4:
							col = sky
						}
						if a.batchSize(k-1) == 0 {
							col.R, col.G, col.B = col.R/3, col.G/3, col.B/3
						}
					}
				}
				if m.mode != donorMap && a.age(id) == 0 {
					col = raised
				}
				if k := a.lookup[id]; m.mode == budgetMap && k > 0 && a.adaptive != nil && a.adaptive.tiles[k-1].change >= .5 {
					col = coral
				}
			}
			c.SetRGBA(x+vx, y+vy, col)
		}
	})
	if m.picked >= 0 {
		overlay := c
		overlay.Lab = &Lab{solution: s, picked: m.picked}
		overlay.overlayPaths(nil, nil)
	}
	if m.mode == litMap {
		hint := "Select a tile to inspect the light it receives and sends. Change the ray count to compare the previous run."
		if m.kind == response {
			hint = "Indirect light only. The lamp switches off after update 128 and back on after 448. Toggle Adaptive to compare."
		}
		if m.kind == replay {
			hint = "Camera cuts keep history. Compare the lamp change across policies. Door changes rebuild the cache."
		}
		if m.kind == scaling {
			hint = "Watch skipped requests as the cache fills. Use the column count above to change the scene density."
		}
		c.label(24, 584, 14, muted, hint)
	} else if m.mode == rateMap {
		r := m.series[len(m.series)-1]
		c.label(24, 584, 14, amber, "Every update")
		c.label(132, 584, 14, mint, "Every 2")
		c.label(205, 584, 14, sky, "Every 4")
		c.label(282, 584, 14, muted, fmt.Sprintf("Dim = reused    /    %d refreshed    /    %d reused    /    %d hidden addresses merged", r.gathered, r.reused, r.merged))
	} else {
		for i := range 100 {
			c.rect(24+i, 574, 1, 10, heat(scalar(i)/99))
		}
		key := fmt.Sprintf("0 to %.5f    /    Recent variation in incoming bounce light", d.maxDeviation)
		if m.mode == rayMap {
			key = "0 to 100%    /    Brightest ray's share of the tile's indirect light"
		}
		if m.mode == donorMap {
			key = fmt.Sprintf("0 to %.5f    /    Light supplied to other tiles this update", d.maxSent)
		}
		if m.mode == budgetMap {
			r := m.series[len(m.series)-1]
			key = fmt.Sprintf("0 to %d rays   /   Tile %d   /   Mean %.2f   /   Coral marks %d rejected histories", m.rays, m.tileRays(), scalar(r.traced)/scalar(max(1, r.gathered)), r.rejected)
		}
		c.label(136, 584, 14, muted, key)
	}
}

func heat(v scalar) color.RGBA {
	v = matrix.Sqrt(min(1, max(0, v)))
	lo, hi := bg, sky
	if v > .5 {
		lo, hi = sky, amber
		v -= .5
	}
	mix := func(a, b byte) byte { return byte(scalar(a) + 2*v*(scalar(b)-scalar(a))) }
	return color.RGBA{mix(lo.R, hi.R), mix(lo.G, hi.G), mix(lo.B, hi.B), 255}
}

func (m *study) tileRays() int {
	if m.picked >= 0 {
		if k := m.c.lookup[m.picked]; k != 0 && k <= m.c.gathered {
			return m.c.batchSize(k - 1)
		}
	}
	return 0
}

func (c canvas) studyInspector(m *study, r measurement) {
	const x = 960
	c.rect(942, 67, 314, 637, panel)
	c.label(x, 95, 17, text, "Cache activity")
	stat := func(y int, title, val, tip string) {
		c.label(x, y, 14, muted, title)
		c.label(1114, y, 14, text, val)
		c.tip(image.Rect(x-4, y-17, 1244, y+5), title, tip)
	}
	stat(124, "Indirect error", fmt.Sprintf("%.6f", r.mae), "Mean absolute error in linear RGB at visible probes, compared with 256 paths per probe. Direct light is excluded.")
	stat(150, "CPU update", fmt.Sprintf("%.2f ms", float64(r.elapsed.Microseconds())/1000), "Wall time for one instrumented cache update. Excludes camera setup, reference paths, statistics reduction and drawing.")
	stat(176, "Solver storage", fmt.Sprintf("%.2f MiB", float64(r.bytes)/(1<<20)), "Allocated capacity of patch, geometry and BVH arrays. Excludes UI, instrumentation, reference and allocator overhead.")
	stat(202, "Resident / total", fmt.Sprintf("%d / %d", r.active, r.slots), "Allocated history slots out of all tile addresses. Up to 8,192 slots are available.")
	stat(228, "Retired / skipped", fmt.Sprintf("%d / %d", r.evictions, r.dropped), "Evicted tiles and requests refused at the capacity limit this update. Repeated requests count separately.")
	stat(254, "History misses", fmt.Sprintf("%d / %d", r.misses, r.lookups), "Hits on usable tiles without previous lighting, out of all usable bounce hits.")
	stat(280, "Rays with light", fmt.Sprintf("%d / %d", r.positive, r.traced), "Hemisphere rays returning positive indirect brightness out of all hemisphere rays, including escapes.")
	stat(306, "Escapes", fmt.Sprint(r.escapes), "Rays that left the open room. They contribute zero light.")
	c.rect(x, 323, 275, 1, raised)
	if m.picked >= 0 {
		d := m.c.diagnostics
		t := d.tiles[m.picked]
		c.label(x, 351, 17, amber, fmt.Sprintf("#%d   %s", m.picked, m.s.faces[m.s.origins[m.picked].face].name))
		stat(378, "Variation", fmt.Sprintf("%.6f", t.deviation()), "Weighted standard deviation of fresh indirect luminance. The averaging weight reaches 1/32 after 32 updates.")
		stat(404, "Received / sent", fmt.Sprintf("%.4f / %.4f", t.received, t.sent), "Fresh indirect luminance received and the sum of contributions to sampled receivers.")
		n := m.tileRays()
		c.label(x, 435, 14, text, fmt.Sprintf("Share of received light    /    %d rays", n))
		c.rect(x, 447, 274, 56, bg)
		if m.c.age(m.picked) > 0 && t.received > 0 {
			i := (m.c.lookup[m.picked] - 1) * m.rays
			for j, sample := range d.samples[i : i+n] {
				h := int(56*sample.energy/t.received + .5)
				left, right := j*274/n, (j+1)*274/n
				ink := mint
				if sample.energy == t.peakRay {
					ink = amber
				}
				c.rect(x+left+1, 503-h, right-left-2, h, ink)
				c.tip(image.Rect(x+left, 447, x+right, 503), fmt.Sprintf("Ray %d", j+1), fmt.Sprintf("%.2f%% of this tile's indirect light.", 100*sample.energy/t.received))
			}
			c.label(x, 524, 14, amber, fmt.Sprintf("Largest share   %.1f%%", 100*t.peakRay/t.received))
		} else {
			status := "No light in this batch"
			if n == 0 && m.c.age(m.picked) > 0 {
				status = "Reused prior lighting"
			}
			c.label(x+12, 480, 14, muted, status)
		}
	}
	c.rect(x, 540, 275, 1, raised)
	if m.kind == response {
		c.label(x, 567, 17, text, "Updates to threshold")
		c.label(x, 596, 14, muted, "Change           50%          90%          99%")
		for i, name := range []string{"Off", "On"} {
			y := 625 + i*28
			c.label(x, y, 14, text, name)
			for j, n := range m.crossings[i] {
				label := "–"
				if n > 0 {
					label = fmt.Sprint(n)
				}
				c.label(x+83+j*70, y, 14, mint, label)
			}
		}
		c.label(x, 683, 13, muted, "First crossing relative to warm brightness")
	} else {
		c.label(x, 570, 17, text, "Reference")
		c.label(x, 599, 14, muted, fmt.Sprintf("%d probes    /    256 paths each", len(m.points)))
		stat(630, "First error", fmt.Sprintf("%.6f", m.series[0].mae), "Error at the first update of this run.")
		stat(657, "View requests", fmt.Sprint(r.visible), "Distinct tiles requested by the current view.")
		stat(684, "Diagnostics", fmt.Sprintf("%.2f MiB", float64(r.scratch)/(1<<20)), "Storage for the diagnostic samples and tile statistics, separate from the solver.")
	}
}

func (c canvas) studyPlot(m *study, r measurement) {
	title := "Indirect error"
	value := func(v measurement) scalar { return v.mae }
	if m.kind == response {
		title = "Bounce light"
		value = func(v measurement) scalar { return v.brightness }
	}
	var peak scalar
	for _, v := range m.series {
		peak = max(peak, value(v))
	}
	for _, v := range m.previous {
		peak = max(peak, value(v))
	}
	c.label(24, 616, 17, text, title)
	c.label(24, 644, 23, mint, fmt.Sprintf("%.5f", value(r)))
	if len(m.previous) > 0 {
		policy := func(adaptive, spatial bool, n int) string {
			if spatial {
				return fmt.Sprintf("Spatial max %d", n)
			}
			if adaptive {
				return fmt.Sprintf("Adaptive max %d", n)
			}
			return fmt.Sprintf("Fixed × %d", n)
		}
		c.label(24, 673, 14, mint, policy(m.adaptive, m.spatial, m.rays))
		c.label(24, 696, 14, sky, policy(m.previousAdaptive, m.previousSpatial, m.previousRays))
	} else {
		c.label(24, 673, 14, muted, "Per update")
		c.label(24, 696, 14, muted, "Linear light")
	}
	const left = 233
	const right = 919
	c.rect(left, 606, right-left+1, 86, panel)
	c.label(164, 615, 14, muted, fmt.Sprintf("%.5f", peak))
	c.label(204, 691, 14, muted, "0")
	x := func(i int) int { return left + (right-left)*i/(m.length()-1) }
	y := func(v measurement) int { return 690 - int(82*value(v)/max(peak, 1e-12)) }
	c.rect(left, 647, right-left, 1, raised)
	for i := 0; i < m.length(); i++ {
		phase, step := m.phase(i + 1)
		if step == 1 && (m.kind == response || m.kind == replay) {
			if phase > 0 {
				c.rect(x(i), 606, 1, 86, muted)
			}
			c.label(x(i)+16, 709, 13, muted, m.event(phase))
		}
	}
	drawLine := func(series []measurement, ink color.RGBA) {
		for i, v := range series {
			j := max(0, i-1)
			x0, x1, y0, y1 := x(j), x(i), y(series[j]), y(v)
			n := max(1, x1-x0, matrix.Abs(y1-y0))
			for k := 0; k <= n; k++ {
				c.rect(x0+(x1-x0)*k/n, y0+(y1-y0)*k/n, 2, 2, ink)
			}
		}
	}
	drawLine(m.previous, sky)
	drawLine(m.series, mint)
	c.rect(x(r.frame-1)-2, y(r)-2, 5, 5, amber)
	c.label(left, 709, 13, muted, "1")
	if m.kind != response && m.kind != replay {
		c.label(550, 709, 13, muted, "Update")
	}
	c.label(895, 709, 13, muted, fmt.Sprint(m.length()))
}
