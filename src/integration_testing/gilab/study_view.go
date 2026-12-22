package gilab

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"kaijuengine.com/matrix"
)

const (
	litMap = iota
	noiseMap
	rayMap
	donorMap
	budgetMap
	rateMap
	reuseMap
	directMap
	profileMap
)

func (l *Lab) Measuring() bool { return l.study != nil }

func (l *Lab) StudyComplete() bool {
	return l.study != nil && len(l.study.series) == l.study.length()
}

// StudyLampMoved lets the native capture script freeze the exact update
// on which replay moves the lamp, independent of display frame rate.
func (l *Lab) StudyLampMoved() bool {
	m := l.study
	return m != nil && m.kind == replay && len(m.series) == 2*shotFrames+1
}

func (l *Lab) openStudy() {
	speed := l.cache.hold != nil && l.cache.hold.speedResponse
	confidence := l.cache.confidenceEnabled()
	recovery := l.cache.recoveryEnabled()
	correction := l.cache.correctionEnabled()
	visibility := l.cache.visibilityEnabled()
	guided := l.cache.guidedEnabled()
	localized := l.cache.localizedEnabled()
	simplified := l.cache.simplifiedEnabled()
	temporal := l.cache.temporal != nil && !confidence && l.cache.localized == nil
	l.study = newStudy(studyConfig{
		speed: speed, temporal: temporal, confidence: confidence, localized: localized, guided: guided, visibility: visibility, correction: correction, recovery: recovery, simplified: simplified,
		scene: l.opts.scene, rays: l.cache.rays, columns: 12,
		adaptive: l.cache.adaptive != nil, spatial: l.cache.spatial != nil,
		predictive: l.cache.predictive != nil, selective: l.cache.selective(),
		direct: l.cache.direct != nil, pipeline: l.cache.pipeline != nil && l.cache.hold == nil,
		hold: !speed && l.cache.temporal == nil && l.cache.hold != nil && l.cache.events == nil && l.cache.schedule == nil, events: l.cache.events != nil && l.cache.schedule == nil,
		ranked: l.cache.schedule != nil && l.cache.schedule.ranked, uniform: l.cache.schedule != nil && !l.cache.schedule.ranked,
	})
}

func (c canvas) drawStudy() {
	l, m := c.Lab, c.study
	r := m.series[len(m.series)-1]
	start := func(o studyConfig) {
		l.study = newStudy(o)
		if o.kind == m.kind {
			l.study.mode = m.mode
		}
		if m.kind == o.kind && m.scene == o.scene && m.columns == o.columns && m.studyConfig != o {
			l.study.previous = m.series
			l.study.previousConfig = m.studyConfig
		}
	}
	c.button(24, 16, 54, "< Lab", "Return to your previous solver and selection.", false, func() { l.study = nil })
	for i, name := range studyNames {
		x := []int{82, 185, 279, 339}[i]
		width := []int{99, 90, 56, 60}[i]
		help := []string{"Follow indirect error from a cold start. Change the fixture or number of rays to rerun.", "Warm the cache, switch off for 320 updates, then restore the lamp. Compare the two history policies.", "Replay five fixed 24-update shots with camera cuts, a light change and door movement.", "Increase geometry density in the same room and look for missed requests."}[i]
		c.button(x, 16, width, name, help, m.kind == i, func() { o := m.studyConfig; o.kind = i; o.scene = 0; o.rays = 4; start(o) })
	}
	if m.kind == scaling {
		c.button(403, 16, 105, fmt.Sprintf("%d columns", m.columns*m.columns), "Cycle between 1, 16, 64, 144 and 256 columns.", false, func() {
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
		c.button(403, 16, 105, scenes[m.scene], "Run on the next of seven scenes using its standard camera.", false, func() {
			o := m.studyConfig
			o.scene = (o.scene + 1) % len(scenes)
			start(o)
		})
	}
	if m.kind == response || m.kind == replay {
		c.label(407, 36, 14, mint, m.event(r.phase))
	}
	// Switching solvers clears all mutually exclusive policies. Retain the
	// scene, ray limit and lower-level features for the next comparison.
	base := m.studyConfig
	base.pipeline, base.hold, base.events = false, false, false
	base.uniform, base.ranked, base.speed = false, false, false
	base.temporal, base.confidence, base.localized = false, false, false
	base.guided, base.visibility, base.correction, base.recovery, base.simplified = false, false, false, false, false
	c.button(511, 16, 60, "Uniform", "Stagger fresh rays across moving-light updates. Try Sweep in the live lab. Turn off to return to Hold.", m.uniform, func() {
		o := base
		o.uniform, o.hold = !m.uniform, m.uniform
		start(o)
	})
	c.button(574, 16, 56, "Ranked", "Use lighting changes to prioritize fresh rays. Try Sweep and Rate in the live lab. Turn off to compare with Uniform.", m.ranked, func() {
		o := base
		o.ranked, o.uniform = !m.ranked, m.ranked
		start(o)
	})
	c.button(633, 16, 49, "Speed", speedHelp, m.speed, func() {
		o := base
		o.speed, o.hold = !m.speed, m.speed
		start(o)
	})
	c.button(685, 16, 68, "Temporal", temporalHelp, m.temporal, func() {
		o := base
		o.temporal, o.speed = !m.temporal, m.temporal
		start(o)
	})
	c.button(756, 16, 80, "Confidence", confidenceHelp, m.confidence, func() {
		o := base
		o.confidence, o.temporal = !m.confidence, m.confidence
		start(o)
	})
	c.button(839, 16, 71, "Localized", localizedHelp, m.localized, func() {
		o := base
		o.localized, o.confidence = !m.localized, m.localized
		start(o)
	})
	c.button(913, 16, 59, "Guided", guidedHelp, m.guided, func() {
		o := base
		o.guided, o.localized = !m.guided, m.guided
		start(o)
	})
	c.button(975, 16, 62, "Visibility", visibilityHelp, m.visibility, func() {
		o := base
		o.visibility, o.guided = !m.visibility, m.visibility
		start(o)
	})
	c.button(1040, 16, 74, "Correction", correctionHelp, m.correction, func() {
		o := base
		o.correction, o.visibility = !m.correction, m.correction
		start(o)
	})
	c.button(1117, 16, 65, "Recovery", recoveryHelp, m.recovery, func() {
		o := base
		o.recovery, o.correction = !m.recovery, m.recovery
		start(o)
	})
	c.button(1185, 16, 71, "Simplified", simplifiedHelp, m.simplified, func() {
		o := base
		o.simplified, o.recovery = !m.simplified, m.simplified
		start(o)
	})
	for i, name := range []string{"Lighting", "Uncertainty", "Ray share", "Donors"} {
		help := []string{"Filtered illumination with patch shadows. The graph measures indirect light only.", "Standard deviation of fresh indirect brightness over recent updates. Changing lighting also raises it.", "Fraction of each tile's incoming bounce light supplied by its strongest ray. The bars below show individual contributions.", "Sum of fresh indirect brightness sent to other patches in this batch. This is sampled influence, not physical power."}[i]
		x := [...]int{24, 95, 251, 408}[i]
		width := [...]int{67, 97, 74, 56}[i]
		c.button(x, 67, width, name, help, m.mode == i, func() { m.mode = i })
	}
	c.button(196, 67, 51, "Reuse", "Inspect the share of bounce light arriving along cached directions. The plot counts fresh hemisphere rays. In Replay the lamp moves at update 49.", m.mode == reuseMap, func() { m.mode = reuseMap })
	c.button(329, 67, 75, "Lamp map", "Colors show the shared direct-light samples evaluated at each tile. The plot counts all lamp evaluations, including exact ray hits.", m.mode == directMap, func() { m.mode = directMap })
	c.button(468, 67, 48, "Rate", "Refresh schedule on each surface. Large jumps use the full pipeline. Try Sweep and Rate in the live lab for smaller lamp moves.", m.mode == rateMap, func() { m.mode = rateMap })
	c.button(520, 67, 64, "Budget", "Sample count relative to the ceiling, including reused intersections. Coral means local history was rejected this update.", m.mode == budgetMap, func() { m.mode = budgetMap })
	c.button(588, 67, 89, "3 Adaptive", "Toggle adaptive budgets. Turning this off also disables spatial sampling and prediction. The last curve stays blue.", m.adaptive, func() {
		o := base
		o.adaptive, o.spatial, o.predictive, o.selective, o.direct = !o.adaptive, false, false, false, false
		start(o)
	})
	c.button(681, 67, 103, "5 Spatial", "Share off-screen lighting and stagger surface updates. Choose Rate to inspect the schedule. Turn off to disable prediction and compare with Experiment 3.", m.spatial, func() {
		o := base
		o.adaptive, o.spatial, o.predictive, o.selective, o.direct = true, !o.spatial, false, false, false
		start(o)
	})
	c.button(788, 67, 90, "6 Predictive", "Reuse known intersections and evaluate their lighting again. Choose Reuse to inspect fresh work. Turn off to compare with Experiment 5.", m.predictive, func() {
		o := base
		o.adaptive, o.spatial, o.predictive, o.selective, o.direct = true, true, !o.predictive, false, false
		start(o)
	})
	c.button(882, 67, 86, "7 Selective", "Let tiles reject cached paths and trace every direction again. Choose Replay and Reuse to spot these tiles in coral. Turn off to compare with Experiment 6.", m.selective, func() {
		o := base
		o.adaptive, o.spatial, o.predictive, o.selective, o.direct = true, true, true, !o.selective, false
		start(o)
	})
	c.button(972, 67, 66, "8 Direct", "Skip lamp samples that cannot light a surface. Choose Replay and Lamp map to see the work per tile. Turn off to compare with Experiment 7.", m.direct, func() {
		o := base
		o.adaptive, o.spatial, o.predictive, o.selective, o.direct = true, true, true, true, !o.direct
		start(o)
	})
	c.button(1042, 67, 76, "9 Pipeline", "Run the restructured transport pipeline. Click CPU profile to compare the stages. Turn off to compare with Experiment 8.", m.pipeline, func() {
		o := base
		o.direct, o.pipeline = true, !m.pipeline
		start(o)
	})
	c.button(1122, 67, 48, "Hold", "Use the lightweight control. Mature tiles can skip samples on a schedule. Turn off to compare with Experiment 9.", m.hold, func() {
		o := base
		o.pipeline, o.hold = m.hold, !m.hold
		start(o)
	})
	c.button(1174, 67, 82, "11 Events", "Changed lighting wakes dependent surfaces. Use Sweep and Rate in the live lab. Turn off to compare with Hold.", m.events, func() {
		o := base
		o.events, o.hold = !m.events, m.events
		start(o)
	})
	c.studyImage(m)
	c.studyInspector(m, r)
	c.button(952, 114, 60, "Restart", "Repeat this measurement with identical starting conditions.", false, func() { start(m.studyConfig) })
	pause := "Pause"
	if m.paused {
		pause = "Resume"
	}
	done := r.frame == m.length()
	if done {
		pause = "Rerun"
	}
	c.button(1016, 114, 58, pause, "Freeze the plot and the current batch of rays. Completed runs stop automatically.", m.paused, func() {
		if done {
			start(m.studyConfig)
		} else {
			m.paused = !m.paused
		}
	})
	c.button(1078, 114, 42, "Step", "Pause and advance a single update. At the end, return to update one.", false, func() {
		if done {
			start(m.studyConfig)
		} else {
			m.next()
		}
		l.study.paused = true
	})
	rayLabel := fmt.Sprintf("%d rays", m.rays)
	if m.adaptive {
		rayLabel = fmt.Sprintf("Max %d", m.rays)
	}
	c.button(1185, 114, 64, rayLabel, "Change rays per resident tile and restart the run. Each count uses the same reference.", false, func() {
		o := m.studyConfig
		o.rays *= 2
		if o.rays > maxGather {
			o.rays = 1
		}
		start(o)
	})
	c.studyPlot(m, r)
}

func (c canvas) studyImage(m *study) {
	s, a := m.s, m.c
	d := a.diagnostics
	// Per-frame scales are displayed alongside the legend.
	showLighting := m.mode == litMap || m.mode == profileMap || m.mode == directMap && !a.sharingLamp()
	if showLighting {
		a.prepare(s, bounces, false, m.kind != response)
	}
	// Sum once per receiver rather than once per pixel. Two tiles can
	// reuse the same number of paths but get very different light from them.
	var reuse []color.RGBA
	if m.mode == reuseMap {
		reuse = make([]color.RGBA, a.gathered)
		for i := range reuse {
			reuse[i] = a.reuseColor(i)
		}
	}
	parallel(vh, func(y int) {
		for x := range vw {
			h := m.hits[y*vw+x]
			if h.face < 0 {
				continue
			}
			var col color.RGBA
			if showLighting {
				light := a.estimate(s, h)
				if m.kind != response {
					light = light.Add(s.emitted(h))
				}
				col = cacheTone(light, 4)
				if m.mode == directMap {
					v := (int(col.R) + int(col.G) + int(col.B)) / 6
					col = color.RGBA{byte(v), byte(v), byte(v), 255}
				}
			} else if m.mode == directMap {
				col = panel
				if n := a.lampSamples(s.patch(h)); n >= 0 {
					col = lampColors[n]
				}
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
				if m.mode == reuseMap {
					col = panel
					if k := a.lookup[id]; k > 0 && k <= len(reuse) {
						col = reuse[k-1]
					}
				}
				if m.mode == rateMap {
					col = a.rateColor(id)
				}
				if m.mode != donorMap && m.mode != reuseMap && a.age(id) == 0 {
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
	if m.mode == profileMap {
		c.label(24, 584, 14, muted, "The plot tracks CPU time per update. Bars compare stage averages. Switch policies to keep the previous run in blue.")
	} else if m.mode == litMap {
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
		if m.predictive {
			hint = "Choose Replay, then Reuse. At update 49 the lamp moves and known paths can carry new lighting."
		}
		if m.selective {
			hint = "Choose Replay, then Reuse. At update 49, coral marks tiles that rejected cached paths and traced every ray again."
		}
		if m.direct {
			hint = "Choose Replay, then Lamp map. At update 49, the lamp moves and each tile can skip unnecessary samples."
		}
		if m.pipeline {
			hint = "Click CPU profile on the right to compare average time for each stage of the lighting update."
		}
		if m.simplified {
			hint = "Choose CPU profile to compare stage times with Recovery. In the live lab try Sweep and Rate to see regional changes."
		} else if m.recovery {
			hint = "To inspect recovery in the live lab, choose Rate, run Sweep, pause, turn Sweep off and Step."
		} else if m.correction {
			hint = "Try Shutter and Rate in the live lab to see where corrections restore or remove bounce light."
		} else if m.visibility {
			hint = "Choose Shutter and Rate in the live lab to see newly blocked and reopened bounce paths."
		} else if m.guided {
			hint = "Use Shutter and Rate in the live lab to inspect regional trust. These studies measure fixed poses."
		} else if m.localized {
			hint = "The studies use fixed poses. Choose Shutter and Rate in the live lab to see local predictions during motion."
		} else if m.confidence {
			hint = "These studies use fixed geometry. In the live lab choose Shutter and Rate to see confidence under moving shadows."
		} else if m.temporal || m.speed {
			hint = "Try Flashlight and Sweep in the live lab. Compare how quickly indirect light catches up with a moving lamp."
		} else if m.ranked || m.uniform {
			hint = "Try Sweep and Rate in the live lab. Large lamp jumps and stationary tests use the regular Hold schedule."
		} else if m.events {
			hint = fmt.Sprintf("Events held %d tiles. Large jumps use the full pipeline. Choose Sweep and Rate in the live lab for gradual motion.", a.hold.held)
		} else if m.hold {
			hint = fmt.Sprintf("Hold skipped %d extra tiles. Choose Rate to find them in blue or switch to 11 Events to compare.", a.hold.held)
		}
		c.label(24, 584, 14, muted, hint)
	} else if m.mode == directMap {
		if a.sharingLamp() {
			c.label(24, 584, 14, text, "Lamp samples per tile")
			for i, ink := range lampColors {
				x := 195 + i*55
				c.rect(x, 572, 14, 14, ink)
				c.label(x+21, 584, 14, text, fmt.Sprint(i))
			}
			c.label(480, 584, 14, muted, "0 means all skipped. The plot includes exact hits too.")
		} else {
			c.label(24, 584, 14, muted, "Gray means no shared lamp pass. Choose 8 Direct and Replay, then step to update 49 to see the samples.")
		}
	} else if m.mode == reuseMap {
		c.label(24, 584, 14, amber, "Fresh paths")
		c.label(118, 584, 14, sky, "Mixed")
		c.label(180, 584, 14, mint, "Cached paths")
		if m.selective {
			c.label(307, 584, 14, coral, fmt.Sprintf("Rejected reuse   %d tiles", m.series[len(m.series)-1].fallbacks))
			c.label(522, 584, 14, muted, "Select a coral tile to inspect its fresh directions.")
		} else {
			c.label(307, 584, 14, muted, "Dark tiles had no light in this batch. Select a tile to inspect its split.")
		}
	} else if m.mode == rateMap {
		r := m.series[len(m.series)-1]
		c.rateLegend(a, r.gathered)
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
			key = fmt.Sprintf("0 to %d samples   /   Tile %d   /   Mean %.2f   /   Coral marks %d rejected histories", m.rays, m.tileRays(), scalar(r.traced+r.predicted)/scalar(max(1, r.gathered)), r.rejected)
		}
		c.label(136, 584, 14, muted, key)
	}
}

func (c canvas) rateLegend(a *surfaceCache, sampled int) {
	if a.recovering() {
		c.label(24, 584, 14, sky, "0%")
		c.label(90, 584, 14, mint, "50%")
		c.label(161, 584, 14, amber, "100%")
		c.label(237, 584, 14, muted, "Dim = no recovery")
		c.label(398, 584, 14, text, fmt.Sprintf("Recovery strength at stop    /    Update %d", a.recoveryState().step))
		return
	}
	if a.simplifiedEnabled() && a.temporal.active {
		c.label(24, 584, 14, mint, "Brighter")
		c.label(108, 584, 14, coral, "Darker")
		c.label(180, 584, 14, muted, "Dim = little or no signal")
		c.label(372, 584, 14, text, "Regional change in first bounce lighting")
		return
	}
	if (a.correctionEnabled() || a.recoveryEnabled()) && a.temporal.active {
		c.label(24, 584, 14, coral, "Net loss")
		c.label(144, 584, 14, sky, "No net change")
		c.label(269, 584, 14, mint, "Net gain")
		c.label(361, 584, 14, muted, "Dim = no pair")
		c.label(502, 584, 14, text, "Replayed rays corrected for opening or closing paths")
		return
	}
	if a.visibilityEnabled() && a.temporal.active {
		c.label(24, 584, 14, coral, "Newly blocked")
		c.label(144, 584, 14, sky, "No net change")
		c.label(269, 584, 14, mint, "Reopened")
		c.label(361, 584, 14, muted, "Dim = no pair")
		c.label(502, 584, 14, text, "Net change in visibility along replayed bounce rays")
		return
	}
	if a.guidedEnabled() && a.temporal.active {
		c.label(24, 584, 14, coral, "Low trust")
		c.label(110, 584, 14, sky, "Medium")
		c.label(186, 584, 14, mint, "High trust")
		c.label(279, 584, 14, muted, "Dim = no regional signal")
		c.label(493, 584, 14, text, "Confidence in the predicted regional change")
		return
	}
	if a.localized != nil && a.temporal.active {
		c.label(24, 584, 14, mint, "Brighter")
		c.label(108, 584, 14, coral, "Darker")
		c.label(180, 584, 14, muted, "Dim = little change")
		c.label(349, 584, 14, text, "Local change in lighting used for prediction")
		return
	}
	if a.confidenceEnabled() && a.temporal.active {
		c.label(24, 584, 14, coral, "Low confidence")
		c.label(159, 584, 14, sky, "Medium")
		c.label(241, 584, 14, mint, "High")
		c.label(303, 584, 14, amber, "Fresh rays")
		c.label(422, 584, 14, text, "Confidence in each cached correction")
		return
	}
	if tr := a.temporal; tr != nil && tr.active {
		c.label(24, 584, 14, mint, "Brighter")
		c.label(108, 584, 14, coral, "Darker")
		c.label(180, 584, 14, amber, "Fresh rays")
		c.label(281, 584, 14, muted, "Dim = little change")
		c.label(449, 584, 14, text, "First bounce change along cached directions")
		return
	}
	if a.schedule != nil && a.schedule.active {
		c.label(24, 584, 14, amber, "Fresh rays")
		c.label(125, 584, 14, sky, "Cached only")
		c.label(235, 584, 14, muted, "Dim = reused")
		c.label(370, 584, 14, text, fmt.Sprintf("%d fresh rays and %d cached directions in this update.", a.traced, a.predictive.predicted))
		return
	}
	if a.hold != nil {
		c.label(24, 584, 14, amber, "Scheduled")
		c.label(125, 584, 14, sky, fmt.Sprintf("%d held", a.hold.held))
		c.label(235, 584, 14, muted, "Dim = spatial reuse")
		if a.schedule != nil {
			c.label(398, 584, 14, text, "Use Sweep in the live lab to see fresh ray selection.")
		} else if a.temporal != nil || a.hold.speedResponse {
			c.label(398, 584, 14, text, "Uses Hold's ray batches. Turn off Rate to inspect indirect light.")
		} else if a.events == nil {
			c.label(398, 584, 14, text, "Hold only. Select 11 Events to see which tiles wake up.")
		} else if !a.events.active {
			c.label(398, 584, 14, text, "No notifications. Try gradual lamp motion with Sweep.")
		} else {
			c.label(398, 584, 14, mint, fmt.Sprintf("%d woken", a.events.woken))
			c.label(521, 584, 14, text, fmt.Sprintf("%d donors changed their outgoing light.", a.events.sent))
		}
		return
	}
	c.label(24, 584, 14, amber, "Every update")
	if a.spatial == nil {
		return
	}
	c.label(132, 584, 14, mint, "Every 2")
	c.label(205, 584, 14, sky, "Every 4")
	c.label(282, 584, 14, muted, fmt.Sprintf("Dim = reused    /    %d refreshed    /    %d reused    /    %d hidden addresses merged", sampled, a.spatial.reused, a.spatial.merged))
}

func (a *surfaceCache) rateColor(id int) color.RGBA {
	if a.recovering() {
		if d, ok := a.recoveryChange(id); ok {
			return ramp(sky, mint, amber, d)
		}
		return raised
	}
	i := a.lookup[id] - 1
	if tr := a.temporal; tr != nil && tr.active {
		if i < 0 || i >= a.gathered || a.batchSize(i) == 0 {
			return raised
		}
		if a.simplifiedEnabled() {
			if d, ok := a.simplifiedChange(id); ok {
				return ramp(coral, raised, mint, .5+.5*d/(.05+matrix.Abs(d)))
			}
			return raised
		}
		if v := a.visibilityState(); v != nil {
			var d scalar
			var ok bool
			if v.correction != nil {
				d, ok = a.correctionChange(id)
			} else {
				d, ok = a.visibilityChange(id)
			}
			if !ok {
				return raised
			}
			// Emphasize a single changed direction even at large ray budgets.
			return ramp(coral, sky, mint, .5+.5*d/(.1+matrix.Abs(d)))
		}
		if a.guidedEnabled() {
			if trust, ok := a.regionalTrust(id); ok {
				return ramp(coral, sky, mint, trust)
			}
			return raised
		}
		if a.localized != nil {
			// Both fresh and replayed receivers can use the local signal.
			d := a.localized.drift[i]
			return ramp(coral, raised, mint, .5+.5*d/(.05+matrix.Abs(d)))
		}
		if a.predictive.tiles[i].reused == 0 {
			return amber
		}
		if tr.confidence != nil {
			return ramp(coral, sky, mint, tr.confidence[i])
		}
		// Show the signed input to the predictor. A soft scale lets a
		// small shift in a dark corner remain visible beside the beam.
		d := luminance(tr.change[i])
		return ramp(coral, raised, mint, .5+.5*d/(.002+matrix.Abs(d)))
	}
	if i < 0 || a.spatial == nil {
		return amber
	}
	if a.schedule != nil && a.schedule.active {
		if i >= a.gathered || a.batchSize(i) == 0 {
			return raised
		}
		if a.schedule.fresh(i) {
			return amber
		}
		return sky
	}
	if a.hold != nil {
		switch {
		case a.events != nil && a.events.awake(i):
			return mint
		case a.hold.tiles[i].skipped:
			return sky
		case a.batchSize(i) == 0:
			return raised
		default:
			return amber
		}
	}
	col := amber
	switch a.spatial.tiles[i].period {
	case 2:
		col = mint
	case 4:
		col = sky
	}
	if a.batchSize(i) == 0 {
		col.R, col.G, col.B = col.R/3, col.G/3, col.B/3
	}
	return col
}

var lampColors = [...]color.RGBA{raised, sky, mint, amber, coral}

func (a *surfaceCache) sharingLamp() bool {
	if a.direct != nil {
		return a.direct.active
	}
	return a.predictive != nil && a.gathered > 0 && a.frame <= a.predictive.until
}

// A zero means every sample was skipped. Missing receivers and
// inactive passes have no sample count.
func (a *surfaceCache) lampSamples(id int) int {
	if id >= 0 && a.sharingLamp() {
		if k := a.lookup[id]; k > 0 && k <= a.gathered {
			if a.direct != nil {
				return int(a.direct.samples[k-1])
			}
			return min(4, a.rays)
		}
	}
	return -1
}

// Cached directions occupy the prefix of the batch. Use their actual
// energy for this update, excluding any accumulated or filtered history.
func (a *surfaceCache) cachedShare(slot int) scalar {
	received := a.diagnostics.tiles[a.slots[slot].id].received
	if a.predictive == nil || received <= 0 || a.batchSize(slot) == 0 {
		return 0
	}
	first := slot * a.rays
	var energy scalar
	for _, sample := range a.diagnostics.samples[first : first+a.predictive.tiles[slot].reused] {
		energy += sample.energy
	}
	return min(1, energy/received)
}

func (a *surfaceCache) reuseColor(slot int) color.RGBA {
	if a.selective() && a.predictive.tiles[slot].fallback {
		return coral
	}
	if a.diagnostics.tiles[a.slots[slot].id].received <= 0 {
		return panel
	}
	return ramp(amber, sky, mint, a.cachedShare(slot))
}

func heat(v scalar) color.RGBA {
	return ramp(bg, sky, amber, matrix.Sqrt(min(1, max(0, v))))
}

func ramp(low, middle, high color.RGBA, v scalar) color.RGBA {
	lo, hi := low, middle
	if v > .5 {
		lo, hi = middle, high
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
	c.rect(942, 112, 314, 592, panel)
	c.label(1126, 134, 13, mint, fmt.Sprintf("%d/%d", r.frame, m.length()))
	c.tip(image.Rect(1123, 114, 1181, 144), "Update", "Current update and total length of this run.")
	stat := func(y int, title, val, tip string) {
		c.label(x, y, 14, muted, title)
		c.label(1114, y, 14, text, val)
		c.tip(image.Rect(x-4, y-17, 1244, y+5), title, tip)
	}
	stat(160, "Indirect error", fmt.Sprintf("%.6f", r.mae), "Mean absolute error in linear RGB at visible probes, compared with 256 paths per probe. Direct light is excluded.")
	profile := m.mode == profileMap
	ink, fill := text, raised
	if profile {
		ink, fill = bg, mint
	}
	c.rect(x-4, 165, 282, 23, fill)
	c.label(x, 182, 14, ink, "CPU profile")
	c.label(1114, 182, 14, ink, fmt.Sprintf("%.3f ms", float64(r.elapsed)/float64(time.Millisecond)))
	c.label(1218, 182, 14, ink, ">")
	c.control(image.Rect(x-4, 165, 1238, 188), "CPU profile", "Click to switch between tile details and average stage timings. This update excludes camera setup, reference paths, statistics reduction and drawing.", func() {
		m.mode = profileMap
		if profile {
			m.mode = litMap
		}
	})
	if profile {
		c.studyProfile(m)
		return
	}
	stat(204, "Solver storage", fmt.Sprintf("%.2f MiB", float64(r.bytes)/(1<<20)), "Allocated capacity of patch, geometry and BVH arrays. Excludes UI, instrumentation, reference and allocator overhead.")
	stat(226, "Resident / total", fmt.Sprintf("%d / %d", r.active, r.slots), "Allocated history slots out of all tile addresses. Up to 8,192 slots are available.")
	stat(248, "Retired / skipped", fmt.Sprintf("%d / %d", r.evictions, r.dropped), "Evicted tiles and requests refused at the capacity limit this update. Repeated requests count separately.")
	stat(270, "History misses", fmt.Sprintf("%d / %d", r.misses, r.lookups), "Hits on usable tiles without previous lighting, out of all usable bounce hits.")
	stat(292, "Samples with light", fmt.Sprintf("%d / %d", r.positive, r.traced+r.predicted), "Samples returning positive indirect brightness out of all directions evaluated, including cached intersections and escapes.")
	if m.predictive || m.mode == reuseMap {
		stat(314, "Fresh / cached", fmt.Sprintf("%d / %d", r.traced, r.predicted), "Fresh hemisphere rays and previously traced directions used this update. These counts exclude shadow tests.")
	} else {
		stat(314, "Escapes", fmt.Sprint(r.escapes), "Rays that left the open room. They contribute zero light.")
	}
	c.rect(x, 329, 275, 1, raised)
	if m.picked >= 0 {
		d := m.c.diagnostics
		t := d.tiles[m.picked]
		c.label(x, 351, 17, amber, fmt.Sprintf("#%d   %s", m.picked, m.s.faces[m.s.origins[m.picked].face].name))
		stat(378, "Variation", fmt.Sprintf("%.6f", t.deviation()), "Weighted standard deviation of fresh indirect luminance. The averaging weight reaches 1/32 after 32 updates.")
		stat(404, "Received / sent", fmt.Sprintf("%.4f / %.4f", t.received, t.sent), "Fresh indirect luminance received and the sum of contributions to sampled receivers.")
		n := m.tileRays()
		if m.mode == directMap {
			c.label(x, 435, 14, text, "Shared lamp samples on this tile")
		} else if m.mode == reuseMap && m.selective && n > 0 && m.c.predictive.tiles[m.c.lookup[m.picked]-1].fallback {
			c.label(x, 435, 14, coral, "Reuse rejected · all directions fresh")
		} else if m.mode == reuseMap {
			c.label(x, 435, 14, text, "Sample directions this update")
		} else {
			c.label(x, 435, 14, text, fmt.Sprintf("Light per sample    /    %d samples", n))
		}
		c.rect(x, 447, 274, 56, bg)
		if m.mode == directMap {
			samples := m.c.lampSamples(m.picked)
			if samples < 0 {
				c.label(x+12, 480, 14, muted, "No shared samples here")
			} else {
				limit := min(4, m.rays)
				for i := range limit {
					ink := raised
					if i < samples {
						ink = lampColors[samples]
					}
					c.rect(x+274*i/limit+2, 458, 274/limit-4, 34, ink)
				}
				c.label(x, 524, 14, text, fmt.Sprintf("%d evaluated    /    %d skipped", samples, limit-samples))
			}
			c.tip(image.Rect(x, 447, x+274, 532), "Lamp samples", "Each colored block is one direct-light evaluation shared with other tiles. Skipped samples do not contribute light.")
		} else if m.mode == reuseMap && n > 0 {
			cached := 0
			if m.c.predictive != nil {
				cached = m.c.predictive.tiles[m.c.lookup[m.picked]-1].reused
			}
			fresh := n - cached
			c.rect(x, 458, 274*fresh/n, 34, amber)
			c.rect(x+274*fresh/n, 458, 274-274*fresh/n, 34, mint)
			c.label(x, 524, 14, amber, fmt.Sprintf("%d fresh", fresh))
			c.label(x+70, 524, 14, mint, fmt.Sprintf("%d cached", cached))
			if t.received > 0 {
				share := m.c.cachedShare(m.c.lookup[m.picked] - 1)
				c.label(x+160, 524, 14, text, fmt.Sprintf("%.0f%% of light", 100*share))
			} else {
				c.label(x+160, 524, 14, muted, "No light")
			}
			c.tip(image.Rect(x, 447, x+274, 532), "Cached paths", "The bar counts fresh and cached directions. The percentage measures how much of this batch's indirect light came from cached directions.")
		} else if m.c.age(m.picked) > 0 && t.received > 0 {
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

// Compare only the common prefix, so a partial replay cannot compare its
// first camera with a full run that includes the later door changes.
func meanStages(rows []measurement) (stages [6]time.Duration, total time.Duration) {
	for i := range rows {
		total += rows[i].elapsed
		for j, d := range rows[i].stages {
			stages[j] += d
		}
	}
	n := time.Duration(max(1, len(rows)))
	for j := range stages {
		stages[j] /= n
	}
	return stages, total / n
}

func (c canvas) studyProfile(m *study) {
	const x, width = 960, 274
	n := len(m.series)
	compare := len(m.previous) > 0
	if compare {
		n = min(n, len(m.previous))
	}
	now, total := meanStages(m.series[:n])
	prev, prior := meanStages(m.previous[:min(n, len(m.previous))])
	peak := time.Nanosecond
	for i, d := range now {
		peak = max(peak, d, prev[i])
	}
	c.label(x, 217, 17, text, "Mean time (ms)")
	c.label(1110, 217, 14, mint, "Current")
	if compare {
		c.label(1177, 217, 14, sky, "Previous")
	}
	row := func(y int, title string, a, b time.Duration) {
		c.label(x, y, 14, text, title)
		c.label(1110, y, 14, mint, fmt.Sprintf("%.3f", float64(a)/float64(time.Millisecond)))
		if compare {
			c.label(1177, y, 14, sky, fmt.Sprintf("%.3f", float64(b)/float64(time.Millisecond)))
		}
	}
	row(245, "Whole update", total, prior)
	c.rect(x, 258, width, 1, raised)
	stages := [...]struct{ title, tip string }{
		{"Residency", "Retire old tiles and request surfaces visible in the current view."},
		{"Direct light", "Evaluate the shared lamp field before gathering. Individual lamp samples during tracing count toward Gather."},
		{"Gather", "Trace fresh rays, follow cached paths and read light from the previous update."},
		{"History", "Combine new samples with previous lighting. History and requests can overlap. Overlapping time counts only once."},
		{"Requests", "Process requests for additional surfaces. This can overlap history, with elapsed time counted only once."},
		{"Resolve", "Filter adjacent patches and publish the resulting light."},
	}
	for i, stage := range stages {
		y := 284 + i*61
		row(y, stage.title, now[i], prev[i])
		bar := func(y int, d time.Duration, ink color.RGBA) {
			c.rect(x, y, width, 7, bg)
			c.rect(x, y, int(d*width/peak), 7, ink)
		}
		bar(y+9, now[i], mint)
		if compare {
			bar(y+19, prev[i], sky)
		}
		c.tip(image.Rect(x-4, y-16, x+width, y+31), stage.title, stage.tip)
	}
	c.rect(x, 632, width, 1, raised)
	c.label(x, 657, 14, text, fmt.Sprintf("Averages over updates 1–%d", n))
	c.label(x, 682, 13, muted, "Bar scale uses the slowest stage.")
}

func (o studyConfig) policyLabel() string {
	var name string
	switch {
	case o.simplified:
		name = "Simplified"
	case o.recovery:
		name = "Recovery"
	case o.correction:
		name = "Correction"
	case o.visibility:
		name = "Visibility"
	case o.guided:
		name = "Guided"
	case o.localized:
		name = "Localized"
	case o.confidence:
		name = "Confidence"
	case o.temporal:
		name = "Temporal"
	case o.speed:
		name = "Speed"
	case o.ranked:
		name = "Ranked"
	case o.uniform:
		name = "Uniform"
	case o.events:
		name = "Events"
	case o.hold:
		name = "Hold"
	case o.pipeline:
		name = "Pipeline"
	case o.direct:
		name = "Direct"
	case o.selective:
		name = "Selective"
	case o.predictive:
		name = "Predictive"
	case o.spatial:
		name = "Spatial"
	case o.adaptive:
		name = "Adaptive"
	default:
		return fmt.Sprintf("Fixed × %d", o.rays)
	}
	return fmt.Sprintf("%s max %d", name, o.rays)
}

func (c canvas) studyPlot(m *study, r measurement) {
	title := "Indirect error"
	value := func(v measurement) scalar { return v.mae }
	format := "%.5f"
	if m.mode == profileMap {
		title = "CPU update (ms)"
		value = func(v measurement) scalar { return scalar(v.elapsed) / scalar(time.Millisecond) }
		format = "%.3f"
	} else if m.mode == directMap {
		title = "Lamp samples"
		value = func(v measurement) scalar { return scalar(v.directSamples) }
		format = "%.0f"
	} else if m.mode == reuseMap {
		title = "Fresh rays"
		value = func(v measurement) scalar { return scalar(v.traced) }
		format = "%.0f"
	} else if m.kind == response {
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
	c.label(24, 644, 23, mint, fmt.Sprintf(format, value(r)))
	if len(m.previous) > 0 {
		c.label(24, 673, 14, mint, m.studyConfig.policyLabel())
		c.label(24, 696, 14, sky, m.previousConfig.policyLabel())
	} else if m.mode == profileMap {
		c.label(24, 673, 14, muted, "Wall time")
		c.label(24, 696, 14, muted, "Per update")
	} else if m.mode == directMap {
		c.label(24, 673, 14, muted, "Per update")
		c.label(24, 696, 14, muted, "All lamp evaluations")
	} else if m.mode == reuseMap {
		c.label(24, 673, 14, muted, "Per update")
		c.label(24, 696, 14, muted, "Hemisphere rays")
	} else {
		c.label(24, 673, 14, muted, "Per update")
		c.label(24, 696, 14, muted, "Linear light")
	}
	const left = 233
	const right = 919
	c.rect(left, 606, right-left+1, 86, panel)
	c.label(164, 615, 14, muted, fmt.Sprintf(format, peak))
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
