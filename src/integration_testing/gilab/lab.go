package gilab

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"slices"
	"time"

	"kaijuengine.com/matrix"
)

const (
	Width  = 1280
	Height = 720
	vx     = 24
	vy     = 112
	vw     = 896
	vh     = vw / 2
)
const (
	shaded = iota
	albedo
	normals
	referenceView
	difference
)
const (
	none = iota
	rays
	connections
	single
	chain
	refreshOverlay
)

type Lab struct {
	*solution
	study                                     *study
	cache                                     *surfaceCache
	hits                                      []hit
	directLight                               []vec
	ref                                       reference
	results                                   chan reference
	cancel                                    context.CancelFunc
	picked                                    int
	view, overlay, bounce, rayIndex, exposure int
	grid, only                                bool
	buttons                                   []button
	tips                                      []tooltip
	hover                                     hoverState
	fonts                                     typefaces
	reused                                    bool
	viewTime                                  time.Duration
	meanError                                 scalar
	cameraIndex                               int
	free, preview                             bool
	guide, hop                                int
}

func New() *Lab {
	l := &Lab{bounce: bounces, exposure: 1, fonts: loadFonts()}
	l.configure(settings{samples: 192, size: .2})
	return l
}

// NewSurfaceLab opens the streaming solver without building the fixed graph.
func NewSurfaceLab() *Lab {
	l := &Lab{bounce: bounces, exposure: 1, fonts: loadFonts(), cache: &surfaceCache{rays: 4}}
	l.configure(settings{samples: 192, size: .2})
	return l
}

func (l *Lab) switchSolver() {
	l.overlay, l.hop, l.rayIndex = none, 0, 0
	// Both solvers use the same continuous camera hits and reference.
	// Keep the reference, including a pending trace, when switching.
	if l.preview || l.cache != nil && l.cache.sweep != 0 {
		l.stopSweep()
		l.Settle()
	}
	camera := l.camera
	if l.cache == nil {
		l.solution, l.cache = newSurface(l.opts, 4)
		l.cache.discover(l.solution, l.hits, false)
		l.cache.advance(l.solution, l.picked)
	} else {
		l.cache = nil
		l.solution = solve(l.opts)
		l.reused = false
	}
	l.camera = camera
}
func (l *Lab) Close() {
	if l.cancel != nil {
		l.cancel()
	}
	for _, f := range l.fonts {
		f.Close()
	}
}
func (l *Lab) configure(o settings) {
	l.reused = false
	reset := l.solution == nil || o.scene != l.opts.scene
	if reset {
		l.free = false
		l.cameraIndex = 2
		if o.scene == 0 || o.scene == 6 {
			l.cameraIndex = 0
		}
	}
	var saved camera
	if !reset {
		saved = l.camera
		// In adaptive mode, use the same change detector for the manual
		// lamp arrows, continuous motion and scripted measurements.
		if l.cache != nil && l.cache.adaptive != nil && o.scene != 5 {
			changed := l.opts
			changed.step = o.step
			if changed == o && l.opts.step != o.step {
				w := *l.world
				w.light = o.emitter()
				l.world = &w
				l.transport.light = w.light
				l.opts = o
				l.cache.sweep = 0
				if l.cache.shutter {
					l.cache.shutter = false
					l.setShutter()
				}
				l.cache.advance(l.solution, l.picked)
				l.setCamera(saved, false)
				return
			}
		}
		prev := l.opts
		prev.paint = o.paint
		if o.scene != 5 {
			prev.step = o.step
		}
		l.reused = prev == o && l.cache == nil && l.targets != nil
	}
	if l.reused {
		l.opts = o
		l.relight(fixture(o))
	} else {
		var old hit
		if !reset {
			old = l.origins[l.picked]
		}
		if c := l.cache; c != nil {
			l.solution, l.cache = newSurface(o, c.rays)
			if c.simplifiedEnabled() {
				l.cache.enableSimplified(l.solution)
			} else if c.recoveryEnabled() {
				l.cache.enableRecovery(l.solution)
			} else if c.correctionEnabled() {
				l.cache.enableCorrection(l.solution)
			} else if c.visibilityEnabled() {
				l.cache.enableVisibility(l.solution)
			} else if c.guidedEnabled() {
				l.cache.enableGuided(l.solution)
			} else if c.localized != nil {
				l.cache.enableLocalized(l.solution)
			} else if c.confidenceEnabled() {
				l.cache.enableConfidence(l.solution)
			} else if c.temporal != nil {
				l.cache.enableTemporal(l.solution)
			} else if c.hold != nil && c.hold.speedResponse {
				l.cache.enableSpeed(l.solution)
			} else if c.schedule != nil && c.schedule.ranked {
				l.cache.enableRanked(l.solution)
			} else if c.schedule != nil {
				l.cache.enableUniform(l.solution)
			} else if c.events != nil {
				l.cache.enableEvents(l.solution)
			} else if c.hold != nil {
				l.cache.enableHold(l.solution)
			} else if c.pipeline != nil {
				l.cache.enablePipeline(l.solution)
			} else if c.direct != nil {
				l.cache.enableDirect(l.solution)
			} else if c.selective() {
				l.cache.enableSelective(l.solution)
			} else if c.predictive != nil {
				l.cache.enablePredictive(l.solution)
			} else if c.spatial != nil {
				l.cache.enableSpatial(l.solution)
			} else if c.adaptive != nil {
				l.cache.enableAdaptive()
			}
			l.cache.paused, l.cache.raw, l.cache.residency = c.paused, c.raw, c.residency
		} else {
			l.solution = solve(o)
		}
		l.rayIndex = 0
		l.picked = l.patch(l.pick(.64, .37))
		if !reset && old.face < len(l.faces) && o.scene != 5 {
			l.picked = l.patch(old)
		}
	}
	if reset {
		saved = preset(l.cameraIndex)
	}
	l.setCamera(saved, false)
}

func (l *Lab) cameraView(preview bool) {
	if l.cancel != nil {
		l.cancel()
	}
	l.ref = reference{}
	l.results = nil
	l.preview = preview
	if preview {
		if l.cache != nil {
			l.cache.discover(l.solution, nil, true)
		}
		// Draw the moving view directly from the existing patch graph. The
		// previous full-resolution hits may still be read by a cancelled job.
		return
	}
	start := time.Now()
	l.hits = make([]hit, vw*vh)
	l.directLight = make([]vec, vw*vh)
	parallel(vh, func(y int) {
		for x := range vw {
			i := y*vw + x
			h := l.pick((scalar(x)+.5)/vw, (scalar(y)+.5)/vh)
			l.hits[i] = h
			if h.face >= 0 && !l.sweeping() {
				l.directLight[i] = l.area(h, 32, uint32(i+1))
			}
		}
	})
	l.viewTime = time.Since(start)
	if c := l.cache; c != nil {
		c.discover(l.solution, l.hits, false)
		if c.frame == 0 {
			c.advance(l.solution, l.picked)
		}
	}
	l.ensureReference()
}
func (l *Lab) ensureReference() {
	if l.preview || l.view < referenceView || l.results != nil {
		return
	}
	l.stopSweep()
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	l.results = make(chan reference)
	go l.world.refine(ctx, l.hits, l.results)
}
func (l *Lab) Poll() bool {
	return l.Tick(1.0 / 60)
}

func (l *Lab) Tick(dt float64) bool {
	if m := l.study; m != nil {
		return !m.paused && m.next()
	}
	updated := false
	if c := l.cache; c != nil && !c.paused {
		l.updateCache(scalar(min(dt, .075)))
		updated = true
	}
	select {
	case l.ref = <-l.results:
		return updated || l.view >= referenceView
	default:
		return updated
	}
}

func (l *Lab) ReferenceReady() bool { return l.ref.samples == 256 }

func (l *Lab) Click(x, y int) bool {
	if InViewport(x, y) {
		if m := l.study; m != nil {
			id := m.s.patch(m.hits[(y-vy)*vw+x-vx])
			if id < 0 {
				return false
			}
			m.picked = id
			return true
		}
		h := l.pick((scalar(x-vx)+.5)/vw, (scalar(y-vy)+.5)/vh)
		if h.face < 0 {
			return false
		}
		l.picked = l.patch(h)
		l.hop, l.guide = 0, 0
		l.rayIndex = 0
		return true
	}
	for _, b := range l.buttons {
		if image.Pt(x, y).In(b.rect) {
			// Exploring a control dismisses the walkthrough unless its
			// handler explicitly selects a lesson.
			l.guide = 0
			old, mode, depth, selected := l.opts, l.overlay, l.bounce, l.picked
			b.click()
			if old != l.opts || mode != l.overlay || depth != l.bounce || selected != l.picked {
				l.hop = 0
			}
			return true
		}
	}
	return false
}

func (l *Lab) Step(delta int) {
	if m := l.study; m != nil {
		m.paused = true
		if delta > 0 {
			m.next()
		}
		return
	}
	l.guide, l.hop = 0, 0
	if l.overlay == single {
		l.rayIndex = (l.rayIndex + delta + l.opts.samples) % l.opts.samples
	} else {
		l.bounce = (l.bounce + delta + bounces + 1) % (bounces + 1)
	}
}

type link struct {
	id, count int
	energy    scalar
}

// Group rays by hit patch. Rank by incoming contribution to the selected
// bounce before interpolation and tone mapping.
func (l *Lab) donors() ([]link, int) {
	counts := map[int]int{}
	for _, id := range l.links(l.picked) {
		counts[int(id)]++
	}
	misses := counts[-1]
	delete(counts, -1)
	list := make([]link, 0, len(counts))
	rho := l.faces[l.origins[l.picked].face].rho
	for id, n := range counts {
		var e scalar
		if l.bounce > 0 {
			c := l.values[id].sum(l.bounce-1, l.only)
			e = luminance(rho.Multiply(c)) * scalar(n) / scalar(l.opts.samples)
		}
		list = append(list, link{id, n, e})
	}
	slices.SortFunc(list, func(a, b link) int {
		if a.energy != b.energy {
			return cmp.Compare(b.energy, a.energy)
		}
		if a.count != b.count {
			return b.count - a.count
		}
		return a.id - b.id
	})
	return list, misses
}

func (l *Lab) estimate(i int, h hit) vec {
	if l.grid {
		return l.values[l.patch(h)].sum(l.bounce, l.only)
	}
	// Keep high frequency direct shadows out of the patch approximation.
	var c vec
	patchDirect := l.preview || l.sweeping()
	if !patchDirect && (!l.only || l.bounce == 0) {
		c = l.directLight[i]
	}
	if !patchDirect && l.bounce == 0 {
		return c
	}
	if l.cache != nil {
		return c.Add(l.cache.estimate(l.solution, h))
	}
	f := l.faces[h.face]
	u, v := f.coords(h.pos)
	u, v = u-.5, v-.5
	x, y := int(matrix.Floor(u)), int(matrix.Floor(v))
	a, b := u-scalar(x), v-scalar(y)
	sample := func(x, y int) vec {
		layers := l.values[f.index(x, y)]
		if l.only {
			return layers[l.bounce]
		}
		if l.preview {
			return layers.sum(l.bounce, false)
		}
		return layers.sum(l.bounce, false).Subtract(layers[0])
	}
	row := func(y int) vec { return sample(x, y).Scale(1 - a).Add(sample(x+1, y).Scale(a)) }
	return c.Add(row(y).Scale(1 - b)).Add(row(y + 1).Scale(b))
}

func tone(c vec, exposure scalar) color.RGBA {
	channel := func(v scalar) byte {
		v = max(0, v*exposure)
		return byte(255*matrix.Pow(v/(1+v), scalar(1.0/2.2)) + .5)
	}
	return color.RGBA{channel(c[0]), channel(c[1]), channel(c[2]), 255}
}

var gains = []scalar{1, 4, 16, 64, 256}

func (l *Lab) render(dst *image.RGBA) {
	if l.cache != nil {
		l.cache.prepare(l.solution, l.bounce, l.only, l.preview || l.sweeping())
	}
	var rows [vh]scalar
	var counts [vh]int
	step := 1
	if l.preview {
		step = 2
	}
	parallel(vh/step, func(row int) {
		y := row * step
		for x := 0; x < vw; x += step {
			i := y*vw + x
			h := l.hits[i]
			if l.preview {
				h = l.pick(scalar(x+1)/vw, scalar(y+1)/vh)
			}
			if h.face < 0 {
				continue
			}
			f := l.faces[h.face]
			var pixel color.RGBA
			switch l.view {
			case normals:
				n := vec{.5, .5, .5}
				n[f.axis] += .5 * f.sign
				pixel = color.RGBA{byte(n[0] * 255), byte(n[1] * 255), byte(n[2] * 255), 255}
			case albedo:
				pixel = color.RGBA{byte(255 * matrix.Sqrt(f.rho[0])), byte(255 * matrix.Sqrt(f.rho[1])), byte(255 * matrix.Sqrt(f.rho[2])), 255}
			default:
				if l.overlay == refreshOverlay && l.cache != nil && l.view == shaded {
					id := l.patch(h)
					pixel = raised
					if l.cache.age(id) > 0 {
						pixel = l.cache.rateColor(id)
					}
					break
				}
				if l.cache != nil && l.cache.residency && l.view == shaded {
					id := l.patch(h)
					pixel = muted
					if l.cache.age(id) > 0 {
						pixel = sky
						if l.cache.seen[id] {
							pixel = mint
						}
						if l.cache.age(id) == 1 {
							pixel = amber
						}
					}
					break
				}
				c := l.estimate(i, h)
				if l.view >= referenceView && l.ref.samples != 0 {
					ref := l.ref.pixels[i].sum(l.bounce, l.only)
					if l.view == referenceView {
						c = ref
					} else {
						d := c.Subtract(ref)
						c = vec{matrix.Abs(d[0]), matrix.Abs(d[1]), matrix.Abs(d[2])}
						rows[y] += (c[0] + c[1] + c[2]) / 3
						counts[y]++
					}
				}
				if (!l.only || l.bounce == 0) && l.view != difference {
					c = c.Add(l.emitted(h))
				}
				if l.cache != nil {
					pixel = cacheTone(c, gains[l.exposure])
				} else {
					pixel = tone(c, gains[l.exposure])
				}
			}
			if l.grid {
				u, v := f.coords(h.pos)
				if u-matrix.Floor(u) < .065 || v-matrix.Floor(v) < .065 {
					pixel = color.RGBA{pixel.R/3 + 16, pixel.G/3 + 27, pixel.B/3 + 33, 255}
				}
			}
			dst.SetRGBA(x+vx, y+vy, pixel)
			if step == 2 {
				dst.SetRGBA(x+vx+1, y+vy, pixel)
				dst.SetRGBA(x+vx, y+vy+1, pixel)
				dst.SetRGBA(x+vx+1, y+vy+1, pixel)
			}
		}
	})
	var count int
	l.meanError = 0
	for y := range rows {
		l.meanError += rows[y]
		count += counts[y]
	}
	l.meanError /= scalar(max(count, 1))
}
