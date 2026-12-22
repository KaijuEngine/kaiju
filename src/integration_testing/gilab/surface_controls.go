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
		c.button(300, 604, 75, "Shutter", "Start Sweep with a moving black screen. The blue outline shows its location. Turn off Shutter to keep only the lamp moving.", a.shutter, func() {
			if !l.sweeping() {
				l.startSweep()
			}
			a.shutter = !a.shutter
			l.setShutter()
			l.resetHistory()
		})
		c.button(380, 604, 70, "Sweep", "Move the light continuously using patch shadows. Stop to restore pixel shadows. The path tracer also stops motion before comparison.", l.sweeping(), func() {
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
	c.button(696, 67, 81, "Residency", "Where does the cache spend its samples? New tiles appear in gold. Fly to reveal tiles discovered by reflected rays.", a.residency && l.view == shaded, func() {
		a.residency = !a.residency || l.view != shaded
		if l.overlay == refreshOverlay {
			l.overlay = none
		}
		l.view = shaded
	})
	c.button(783, 67, 49, "Rate", "Show tile updates or predictions. With Recovery or Simplified, pause a sweep, turn Sweep off, then Step to inspect history replacement.", l.overlay == refreshOverlay && l.view == shaded, func() {
		if l.overlay == refreshOverlay && l.view == shaded {
			l.overlay = none
			return
		}
		l.overlay = refreshOverlay
		l.view = shaded
		a.residency = false
	})
	c.button(838, 67, 82, "Restart", "Discard history and show the first update. Pause first to study how higher bounces fill in.", false, func() {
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
	if a.spatial != nil {
		a.spatial.refreshUntil = 0
	}
	if a.predictive != nil {
		a.predictive.until = 0
	}
	if a.localized != nil {
		a.localized.ready = false
	}
	if a.hold != nil {
		a.hold.invalidate()
	}
	if a.schedule != nil {
		a.schedule.invalidate()
	}
	if a.events != nil {
		a.events.invalidate()
	}
	a.advance(l.solution, l.picked)
}

func (a *surfaceCache) selective() bool {
	return a.predictive != nil && a.predictive.selective
}

func (a *surfaceCache) confidenceEnabled() bool {
	return a.localized == nil && a.temporal != nil && a.temporal.confidence != nil
}

func (a *surfaceCache) guidedEnabled() bool {
	return a.localized != nil && a.localized.guided != nil && a.localized.guided.visibility == nil
}

func (a *surfaceCache) localizedEnabled() bool {
	return a.localized != nil && a.localized.guided == nil && !a.simplifiedEnabled()
}

// Tile IDs are stable surface addresses. Only the region map is indexed
// by ID. The solver shares one confidence value across an entire region.
func (a *surfaceCache) regionalTrust(id int) (scalar, bool) {
	r := a.localized
	if !a.guidedEnabled() || !a.temporal.active || !r.ready || id < 0 || id >= len(r.region) {
		return 0, false
	}
	return r.guided.trust[r.region[id]], true
}

func (c canvas) cacheHint() {
	a := c.cache
	if a.shutter && c.world.shutter.active {
		// The test shutter absorbs light but does not hide the receivers
		// from the camera. Mark its projection over the visible surfaces.
		corners := c.world.shutter.corners()
		for i, p := range corners {
			q := corners[(i+1)%len(corners)]
			c.segment(p, q, bg, 1.8, .9)
			c.segment(p, q, sky, .85, 1)
		}
	}
	hint := "Pause, then Restart. Step one frame at a time and watch the higher bounces fill in."
	if a.predictive != nil {
		hint = "In Measure, choose Replay and Reuse to watch known paths pick up new light at update 49."
	}
	if a.direct != nil {
		hint = "Choose Measure, Replay and Lamp map to see how many samples each tile spends on the lamp at update 49."
	}
	if a.pipeline != nil {
		hint = "Choose Measure, then CPU profile to compare time spent on each stage of the lighting update."
	}
	if a.hold != nil {
		hint = "Hold lets mature tiles skip sampling. Choose Measure and Rate to find them in blue."
	}
	if a.events != nil {
		hint = "Changed lighting wakes nearby and distant tiles. Choose Sweep and Rate to see which ones respond."
	}
	if c.sweeping() {
		hint = "Moving light uses patch shadows and shorter history. Turn off Sweep to restore pixel shadows."
		if a.predictive != nil {
			hint = "The lamp moves while geometry stays fixed. Cached directions can pick up new light without retracing their paths."
		}
		if a.selective() {
			hint = "Watch the selected tile. It can trace every ray again when its cached paths look unreliable."
		}
		if a.direct != nil {
			hint = "Select a surface to see how many lamp samples it uses. Try Flashlight to see how the beam affects the cost."
		}
		if a.events != nil {
			hint = "As the lamp moves, surfaces that gain or lose light can wake other tiles along cached paths."
		}
	}
	if a.schedule != nil {
		hint = "Choose Sweep and Rate to see how fresh rays are distributed across the room."
		if a.schedule.active {
			hint = "Uniform spreads fresh rays across tiles in turn. Choose Rate to see the current batch."
			if a.schedule.ranked {
				hint = "Ranked gives priority to tiles affected by lighting changes. Choose Rate to see where fresh rays go."
			}
		}
	}
	if a.simplifiedEnabled() {
		hint = "Choose Sweep and Rate to see regional changes. Pause, turn Sweep off and Step to inspect recovery."
	} else if a.recoveryEnabled() {
		hint = "Choose Rate. Start Sweep, pause, turn Sweep off and Step to inspect recovery at rest."
	} else if a.correctionEnabled() {
		hint = "Choose Shutter and Rate to see which surfaces receive corrections as bounce paths change."
	} else if a.visibilityEnabled() {
		hint = "Choose Shutter and Rate to see where the moving screen blocks or reveals light paths."
	} else if a.guidedEnabled() {
		hint = "Choose Shutter and Rate to see where the solver trusts its regional predictions."
	} else if a.localized != nil {
		hint = "Choose Shutter and Rate to see how nearby surfaces react as the light is blocked."
	} else if a.confidenceEnabled() {
		hint = "Choose Sweep and Rate to see confidence in the first bounce correction. Try Shutter for moving shadows."
	} else if a.temporal != nil {
		hint = "Choose Flashlight, Sweep and Rate to see which cached directions now carry more or less light."
	} else if a.hold != nil && a.hold.speedResponse {
		hint = "Speed shortens the lighting history during fast lamp motion. Choose Sweep and compare with 13 Temporal."
	}
	if a.shutter {
		hint = "The blue outline marks the moving shutter. It blocks light while the camera sees through it."
	}
	if a.raw {
		hint = "Raw samples from one update. Toggle Raw again to compare with the filtered result."
	}
	if c.overlay == rays {
		hint = "Blue rays hit a surface. Gold rays escape. Step to trace a new set from the same patch."
		if a.predictive != nil {
			hint = "Blue rays hit a surface. Gold rays escape. This batch can include directions traced in an earlier update."
		}
		if a.shutter {
			hint = "Coral rays stop at the shutter. Blue rays hit a surface. Gold rays escape."
		}
	}
	if c.overlay == refreshOverlay && c.view == shaded {
		c.rateLegend(a, a.sampledTiles())
		return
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

const speedHelp = "Use Hold's rays and shorten history when the lamp moves quickly. Try Sweep in the live lab. Turn off to return to Hold."
const temporalHelp = "Predict indirect lighting during motion using Hold's rays. Try Flashlight and Sweep in the live lab. Turn off to compare with Speed."
const confidenceHelp = "Weight the first bounce prediction by confidence. Try Sweep, Shutter and Rate in the live lab. Turn off to compare with Temporal."
const guidedHelp = "Weight regional light changes by agreement. Choose Shutter and Rate to see regional trust. Turn off to compare with Localized."
const simplifiedHelp = "Predict lighting for a whole region at once. Choose Sweep and Rate to see the first bounce change. Turn off Simplified to compare with Recovery."
const recoveryHelp = "Refresh stale lighting after motion stops. In the live lab choose Rate, run Sweep, pause, turn Sweep off and Step. Turn off Recovery to compare with Correction."
const correctionHelp = "Correct specific bounce paths as they open or close. Try Shutter and Rate in the live lab. Turn off to compare with Visibility."
const visibilityHelp = "Frozen solver v1. Predict changes when paths close or reopen. Try Shutter and Rate. Turn off to compare with Guided."
const localizedHelp = "Predict bounce light from local changes. Try Shutter and Rate in the live lab. Turn off to compare with Confidence."

func (c canvas) cacheInspector() {
	l, a := c.Lab, c.cache
	name := "Pause"
	if a.paused {
		name = "Resume"
	}
	c.button(960, 496, 78, "16 Guided", guidedHelp, a.guidedEnabled(), func() {
		a.schedule, a.events = nil, nil
		if a.guidedEnabled() {
			a.enableLocalized(l.solution)
		} else {
			a.enableGuided(l.solution)
		}
		l.resetHistory()
	})
	c.button(1042, 496, 87, "17 Visibility", visibilityHelp, a.visibilityEnabled(), func() {
		a.schedule, a.events = nil, nil
		if a.visibilityEnabled() {
			a.enableGuided(l.solution)
		} else {
			a.enableVisibility(l.solution)
		}
		l.resetHistory()
	})
	c.button(1133, 496, 102, "18 Correction", correctionHelp, a.correctionEnabled(), func() {
		a.schedule, a.events = nil, nil
		if a.correctionEnabled() {
			a.enableVisibility(l.solution)
		} else {
			a.enableCorrection(l.solution)
		}
		l.resetHistory()
	})
	c.button(952, 527, 60, name, "Freeze lighting updates. Camera and reference controls stay available.", a.paused, func() { a.paused = !a.paused })
	c.button(1015, 527, 48, "Step", "Pause and advance one batch. Each update can carry light one surface farther.", false, func() { a.paused = true; l.updateCache(1.0 / 60) })
	c.button(1066, 527, 87, "19 Recovery", recoveryHelp, a.recoveryEnabled(), func() {
		a.schedule, a.events = nil, nil
		if a.recoveryEnabled() {
			a.enableCorrection(l.solution)
		} else {
			a.enableRecovery(l.solution)
		}
		l.resetHistory()
	})
	c.button(1156, 527, 90, "20 Simplified", simplifiedHelp, a.simplifiedEnabled(), func() {
		a.schedule, a.events = nil, nil
		if a.simplifiedEnabled() {
			a.enableRecovery(l.solution)
		} else {
			a.enableSimplified(l.solution)
		}
		l.resetHistory()
	})
	age := a.age(l.picked)
	c.label(960, 574, 14, sky, fmt.Sprintf("Frame %d     /     Tile age %d", a.frame, age))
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
	c.label(960, 590, 14, muted, state)
	c.label(960, 606, 14, text, fmt.Sprintf("%d new     /     %d retired     /     %d skipped", a.added, a.evicted, a.dropped))
	c.tip(image.Rect(952, 558, 1240, 610), "Tile history", "Age counts traced batches. New and retired count tiles this frame. Skipped counts requests over the cache budget.")
	state = fmt.Sprintf("Filtered    /    History limit %d updates", a.historyLimit())
	if a.adaptive != nil {
		n, cached := 0, 0
		if slot := a.lookup[l.picked]; slot > 0 {
			n = a.batchSize(slot - 1)
			if a.predictive != nil && n > 0 {
				cached = a.predictive.tiles[slot-1].reused
			}
		}
		state = fmt.Sprintf("Tile rays %d / %d    ·    %d histories reset", n, a.rays, a.adaptive.rejected)
		if a.predictive != nil {
			state = fmt.Sprintf("Tile     /     %d fresh     /     %d cached", n-cached, cached)
		}
		if a.direct != nil && a.direct.active && n > 0 {
			state = fmt.Sprintf("Tile    /    %d lamp samples    /    %d fresh rays", a.direct.samples[a.lookup[l.picked]-1], n-cached)
		}
		if a.recovering() && l.overlay == refreshOverlay {
			state = "No recovery at stop"
			if d, ok := a.recoveryChange(l.picked); ok {
				state = fmt.Sprintf("Recovery %.1f%%    /    Update %d", 100*d, a.recoveryState().step)
			}
		} else if a.localized != nil && a.temporal.active && l.overlay == refreshOverlay {
			if i := a.lookup[l.picked] - 1; i >= 0 && i < a.gathered && n > 0 {
				if a.simplifiedEnabled() {
					state = "No regional prediction"
					if d, ok := a.simplifiedChange(l.picked); ok {
						state = fmt.Sprintf("First bounce %+.1f%%    /    %d fresh rays", 100*d, n-cached)
					}
				} else if a.correctionEnabled() || a.recoveryEnabled() {
					state = "No paired replay"
					if d, ok := a.correctionChange(l.picked); ok {
						state = fmt.Sprintf("Net corrected %+.1f%%    /    %d replays", 100*d, cached)
					}
				} else if a.visibilityEnabled() {
					state = "No visibility prediction"
					if d, ok := a.visibilityChange(l.picked); ok {
						state = fmt.Sprintf("Net visibility %+.1f%%    /    %d replays", 100*d, cached)
					}
				} else if a.guidedEnabled() {
					state = "No regional prediction"
					if trust, ok := a.regionalTrust(l.picked); ok {
						state = fmt.Sprintf("Regional trust %.1f%%    /    %d fresh rays", 100*trust, n-cached)
					}
				} else {
					state = fmt.Sprintf("Local change %+.1f%%    /    %d fresh rays", 100*a.localized.drift[i], n-cached)
				}
			}
		}
	}
	if a.raw {
		state = "Raw    /    Current samples only"
	}
	c.label(960, 622, 14, mint, state)
	speed := a.hold != nil && a.hold.speedResponse
	c.button(960, 630, 67, "Speed", speedHelp, speed, func() {
		a.localized, a.temporal, a.schedule, a.events = nil, nil, nil, nil
		if speed {
			a.hold.speedResponse = false
		} else {
			a.enableSpeed(l.solution)
		}
		l.resetHistory()
	})
	temporal := a.temporal != nil && a.localized == nil && !a.confidenceEnabled()
	c.button(1032, 630, 93, "13 Temporal", temporalHelp, temporal, func() {
		a.schedule, a.events = nil, nil
		if temporal {
			a.temporal = nil
			a.enableSpeed(l.solution)
		} else {
			a.enableTemporal(l.solution)
		}
		l.resetHistory()
	})
	c.button(1130, 630, 105, "14 Confidence", confidenceHelp, a.confidenceEnabled(), func() {
		a.schedule, a.events = nil, nil
		if a.confidenceEnabled() {
			a.enableTemporal(l.solution)
		} else {
			a.enableConfidence(l.solution)
		}
		l.resetHistory()
	})
	c.button(960, 664, 67, "Uniform", "Stagger fresh rays across tiles in turn during a sweep. Turn off to return to Hold.", a.schedule != nil && !a.schedule.ranked, func() {
		a.localized, a.temporal = nil, nil
		if a.schedule != nil && !a.schedule.ranked {
			a.schedule = nil
		} else {
			a.events = nil
			a.enableUniform(l.solution)
		}
		l.resetHistory()
	})
	c.button(1032, 664, 93, "12 Ranked", "Prioritize fresh rays using changes in incoming light. Choose Sweep and Rate to see the selection. Turn off to compare with Uniform.", a.schedule != nil && a.schedule.ranked, func() {
		a.localized, a.temporal = nil, nil
		if a.schedule != nil && a.schedule.ranked {
			a.events = nil
			a.enableUniform(l.solution)
		} else {
			a.enableRanked(l.solution)
		}
		l.resetHistory()
	})
	localized := a.localizedEnabled()
	c.button(1130, 664, 105, "15 Localized", localizedHelp, localized, func() {
		a.schedule, a.events = nil, nil
		if localized {
			a.enableConfidence(l.solution)
		} else {
			a.enableLocalized(l.solution)
		}
		l.resetHistory()
	})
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
	c.button(803, 663, 117, "2.5  Measure", "Run a controlled test with error plots, per-ray energy, light response and cache pressure.", false, l.openStudy)
	c.button(24, 663, 79, "11 Events", "Wake dependent tiles when light changes. Choose Sweep and Rate to see how light spreads. Turn off to compare with Hold.", a.events != nil && a.schedule == nil, func() {
		a.localized, a.temporal = nil, nil
		if a.schedule != nil || a.events == nil {
			a.schedule = nil
			a.enableEvents(l.solution)
		} else {
			a.events = nil
		}
		l.resetHistory()
	})
	holding := a.hold != nil && !a.hold.speedResponse && a.temporal == nil && a.events == nil && a.schedule == nil
	c.button(107, 663, 45, "Hold", "Use the lightweight control. Mature tiles skip samples on a schedule. Turn off to compare with Experiment 9.", holding, func() {
		a.localized, a.temporal, a.schedule, a.events = nil, nil, nil, nil
		if holding {
			a.hold = nil
		} else if a.hold == nil {
			a.enableHold(l.solution)
		} else {
			a.hold.speedResponse = false
		}
		l.resetHistory()
	})
	c.button(156, 663, 75, "9 Pipeline", "Run the restructured lighting pipeline. Choose Measure, then CPU profile to see where the time goes. Turn off to compare with Experiment 8.", a.pipeline != nil && a.hold == nil, func() {
		a.localized, a.temporal, a.schedule = nil, nil, nil
		if a.pipeline == nil {
			a.enablePipeline(l.solution)
		} else if a.hold != nil {
			a.events, a.hold = nil, nil
		} else {
			a.pipeline = nil
		}
		l.resetHistory()
	})
	c.button(235, 663, 64, "8 Direct", "Spend fewer lamp samples when relighting a tile. Open Measure, Replay and Lamp map to see the cost. Turn off to compare with Experiment 7.", a.direct != nil, func() {
		a.localized, a.temporal, a.schedule = nil, nil, nil
		a.events, a.hold, a.pipeline = nil, nil, nil
		if a.direct == nil {
			a.enableDirect(l.solution)
		} else {
			a.direct = nil
		}
		l.resetHistory()
	})
	c.button(303, 663, 86, "7 Selective", "Let each tile decide when to trace every ray again. Open Measure, Replay and Reuse to see its choices. Turn off to compare with Experiment 6.", a.selective(), func() {
		a.localized, a.temporal, a.schedule = nil, nil, nil
		a.events, a.hold, a.pipeline, a.direct = nil, nil, nil, nil
		if a.selective() {
			a.enablePredictive(l.solution)
		} else {
			a.enableSelective(l.solution)
		}
		l.resetHistory()
	})
	c.button(393, 663, 103, "6 Predictive", "Learn where rays land and relight those paths when the lamp moves. Includes spatial updates. Turn off to compare with Experiment 5.", a.predictive != nil, func() {
		a.localized, a.temporal, a.schedule = nil, nil, nil
		a.events, a.hold, a.pipeline, a.direct = nil, nil, nil, nil
		if a.predictive == nil {
			a.enablePredictive(l.solution)
		} else {
			a.predictive = nil
		}
		l.resetHistory()
	})
	c.button(500, 663, 83, "5 Spatial", "Share hidden donors and refresh smooth surfaces in rotating groups. Turning this off also disables prediction.", a.spatial != nil, func() {
		if a.spatial == nil {
			a.enableSpatial(l.solution)
		} else {
			l.disableSpatial()
		}
		l.resetHistory()
	})
	c.button(587, 663, 97, "3 Adaptive", "Stable tiles trace fewer rays. Turning this off also disables spatial sampling and prediction. Switching starts cold.", a.adaptive != nil, func() {
		if a.adaptive == nil {
			a.enableAdaptive()
		} else {
			l.disableSpatial()
			a.adaptive = nil
		}
		l.resetHistory()
	})
	c.tip(image.Rect(688, 654, 799, 695), "CPU update", fmt.Sprintf("%d of %d tiles resident. Cache time includes allocation, tracing, history and filtering. View time covers camera and direct shadows. Both exclude drawing.", len(a.slots), l.count))
	c.label(698, 670, 13, text, fmt.Sprintf("Cache %.2f ms", float64(a.elapsed.Microseconds())/1000))
	c.label(698, 689, 13, text, fmt.Sprintf("View %.1f ms", float64(l.viewTime.Microseconds())/1000))
	note := "Camera motion keeps surface history. Use Measure to compare solvers."
	if a.spatial != nil {
		note = fmt.Sprintf("Spatial    /    %d refreshed    /    %d reused    /    %d hidden addresses merged", a.sampledTiles(), a.spatial.reused, a.spatial.merged)
	}
	if a.schedule != nil {
		name := "Uniform"
		if a.schedule.ranked {
			name = "Ranked"
		}
		note = fmt.Sprintf("%s    /    %d fresh rays    /    %d cached directions    /    %d tiles held", name, a.traced, a.predictive.predicted, a.hold.held)
		if a.schedule.active {
			note = fmt.Sprintf("%s    /    %d fresh rays    /    %d cached directions    /    Queue %.3f ms", name, a.traced, a.predictive.predicted, float64(a.schedule.elapsed)/1e6)
			c.tip(image.Rect(24, 695, 920, 719), "Queue", "Scheduling time included in the cache update. Per-tile signal detection is part of direct lighting.")
		}
	} else if a.events != nil {
		note = fmt.Sprintf("Events    /    %d changed donors    /    %d tiles woken    /    %d held    /    %d fresh rays", a.events.sent, a.events.woken, a.hold.held, a.traced)
	} else if a.hold != nil {
		name := "Hold"
		if a.temporal != nil {
			name = "Temporal"
			if a.simplifiedEnabled() {
				name = "Simplified"
			} else if a.recoveryEnabled() {
				name = "Recovery"
			} else if a.correctionEnabled() {
				name = "Correction"
			} else if a.visibilityEnabled() {
				name = "Visibility"
			} else if a.guidedEnabled() {
				name = "Guided"
			} else if a.localized != nil {
				name = "Localized"
			} else if a.confidenceEnabled() {
				name = "Confidence"
			}
			if a.temporal.active {
				name += " (predicting)"
			} else if a.recovering() {
				name += fmt.Sprintf(" (stopped %d)", a.recoveryState().step)
			} else {
				name += " (inactive)"
			}
		} else if a.hold.speedResponse {
			name = "Speed"
		}
		note = fmt.Sprintf("%s    /    %d tiles held    /    %d fresh rays    /    %d cached directions", name, a.hold.held, a.traced, a.predictive.predicted)
	} else if a.pipeline != nil {
		note = fmt.Sprintf("Pipeline    /    %d resident tiles    /    %d fresh rays    /    %d cached directions", len(a.slots), a.traced, a.predictive.predicted)
	} else if a.direct != nil {
		note = fmt.Sprintf("Direct    /    %d fresh rays    /    %d cached directions    /    %d tiles rejected reuse", a.traced, a.predictive.predicted, a.predictive.fallbacks)
	} else if a.selective() {
		note = fmt.Sprintf("Selective    /    %d fresh rays    /    %d cached directions    /    %d tiles rejected reuse", a.traced, a.predictive.predicted, a.predictive.fallbacks)
	} else if a.predictive != nil {
		note = fmt.Sprintf("Predictive    /    %d fresh rays    /    %d cached directions    /    %d tiles held", a.traced, a.predictive.predicted, a.spatial.reused)
	} else {
		note = fmt.Sprintf("%d rays    /    %s", a.traced, note)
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
	l.cache.localized, l.cache.temporal, l.cache.schedule = nil, nil, nil
	l.cache.events, l.cache.hold = nil, nil
	l.cache.pipeline = nil
	l.cache.direct = nil
	l.cache.predictive = nil
	if l.cache.spatial != nil {
		l.cache.spatial = nil
		l.transport.accel = buildBVH(l.world)
	}
}
