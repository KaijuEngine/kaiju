// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"cmp"
	"log/slog"
	"slices"
	"time"

	"kaijuengine.com/matrix"
)

const (
	localShadowAtlasSize   = 4096
	localShadowFaceWords   = 28
	localShadowGuard       = 2
	localShadowRetryFrames = 120
)

// LocalShadowStats describes the last local shadow plan for a view.
// A point light requests six faces. A spotlight normally requests one.
type LocalShadowStats struct {
	Lights, Faces, Cached, Draws, Deferred, Evictions int
	MaxWaitFrames, TileSize, AtlasBytes, Budget       int
}

func (v *RenderView) LocalShadowStats() LocalShadowStats {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.localShadowStats
}

// Matrix already includes the filtering guard. Always use the entire tile
// as viewport. Backends with load-preserving partial clears may restrict
// the clear and scissor together to the dirty region of a resident tile.
type localShadowDraw struct {
	Matrix     matrix.Mat4
	X, Y, Size int
	Offset     uint32 // absolute word address of Matrix in LocalLightGrid.Words
	damage     localShadowRect
}

type localShadowKey struct {
	id   uint64
	side uint8
}

type localShadowProjection struct {
	position, direction matrix.Vec3
	far, cone           matrix.Float
}

type localShadowFace struct {
	key        localShadowKey
	projection localShadowProjection
	matrix     matrix.Mat4
	frame      uint64
	offset     uint32
	tile       int
	size       int
	score      matrix.Float
	wait       int
	// A changed projection invalidates the entire face. A changed caster
	// invalidates only receivers in the projection of its swept volume.
	valid  bool
	damage localShadowRect
}

// One planner per physical atlas. A backend must invalidate on image
// replacement, a skipped draw or a failed submission. No readback is needed.
type localShadowAtlas struct {
	casters           localShadowCasters
	faces             map[localShadowKey]*localShadowFace
	spare             []*localShadowFace
	tiles             localShadowTiles
	pending           []*localShadowFace
	residents         []*localShadowFace
	draws             []localShadowDraw
	frame             uint64
	tile, lowPressure int
	stats             LocalShadowStats
	sample            uint64
	budget            int
	texelBytes        int
	retryFrames       int
	allocationWarned  bool
}

// Allocate before planning. Without a depth target the fresh grid still
// contains all direct lights and ray markers, with zero raster face offsets.
// Only eligible frames count toward the next attempt.
func (a *localShadowAtlas) allocateDepth(view RenderViewFrame, create func() error) bool {
	if a.retryFrames > 0 {
		a.retryFrames--
		return false
	}
	// An expired target may still have cached tiles in the planner.
	a.clear(view.Key())
	if err := create(); err != nil {
		a.retryFrames = localShadowRetryFrames
		if !a.allocationWarned {
			slog.Warn("Local shadow atlas unavailable, continuing without raster local shadows", "view", view.Name(), "error", err)
			a.allocationWarned = true
		}
		return false
	}
	a.allocationWarned = false
	return true
}

func (a *localShadowAtlas) clear(v *RenderView) {
	if a.stats == (LocalShadowStats{}) && len(a.faces) == 0 {
		return
	}
	a.invalidate()
	a.stats = LocalShadowStats{}
	a.publish(v)
}

func (a *localShadowAtlas) invalidate() {
	clear(a.faces)
	clear(a.spare)
	a.spare = a.spare[:0]
	a.tile = 0
	a.lowPressure = 0
	a.draws = a.draws[:0]
	clear(a.pending)
	clear(a.residents)
	a.pending = a.pending[:0]
	a.residents = a.residents[:0]
	a.tiles = localShadowTiles{}
	a.casters = localShadowCasters{}
}

// Reserve two guard texels at each edge by widening the projection. Shared
// convention with cascades: NDC Y increases down, depth runs from 0 to 1.
func (p localShadowProjection) clip(side uint8, size int) matrix.Mat4 {
	dir := p.direction
	focal := matrix.Float(1)
	if dir == (matrix.Vec3{}) {
		if side&1 == 0 {
			dir[side/2] = 1
		} else {
			dir[side/2] = -1
		}
	} else {
		c := min(matrix.Float(.999999), max(matrix.Float(.001), p.cone))
		focal = c / matrix.Sqrt(1-c*c)
	}
	up := matrix.Vec3Up()
	if matrix.Abs(dir[1]) > .999 {
		up = matrix.Vec3{0, 0, 1}
	}
	// Build the basis at zero to avoid subtracting nearly equal coordinates.
	view := matrix.Mat4LookAt(matrix.Vec3{}, dir, up)
	view.SetTranslation(view.TransformPoint(p.position).Negative())
	near := min(matrix.Float(.05), p.far*.01)
	focal *= 1 - 2*localShadowGuard/matrix.Float(size)
	z := p.far / (near - p.far)
	proj := matrix.Mat4{0: focal, 5: -focal, 10: z, 11: -1, 14: z * near}
	return matrix.Mat4Multiply(view, proj)
}

func (a *localShadowAtlas) resize(count int) {
	// This is the target for new tiles. Existing tiles stay valid until a
	// budgeted redraw can migrate them. Delay optional upgrades to avoid
	// churn as one light crosses the edge of the viewport repeatedly.
	size := 512
	for size > 64 && count > (localShadowAtlasSize/size)*(localShadowAtlasSize/size) {
		size /= 2
	}
	if a.tile > 0 && size > a.tile {
		a.lowPressure++
		if a.lowPressure < 120 {
			return
		}
	}
	a.lowPressure = 0
	a.tile = size
}

// Limit work in both tile pixels and caster submissions. Use a smoothed,
// bounded adjustment when completed GPU timings are available. When timing
// is off, still adapt to geometry complexity and the size of each tile.
func (a *localShadowAtlas) drawBudget(groups int, g *GPUDevice) int {
	// An 8-megapixel redraw allowance covers 128 faces at 256 px, or
	// 32 at 512 px. Bound CPU submission work separately for many groups.
	limit := min(160, max(4, 4096/max(1, groups)), 8*1024*1024/(a.tile*a.tile))
	if a.budget == 0 {
		a.budget = 128
	}
	if g != nil && g.timing.Load() != nil {
		s := g.GPUTiming()
		if s.Sequence != 0 && s.Sequence != a.sample && s.Duration > 0 {
			a.sample = s.Sequence
			switch {
			case s.Duration > time.Second/110:
				a.budget = max(8, a.budget-4)
			case s.Duration < time.Second/135:
				a.budget = min(160, a.budget+2)
			}
		}
	}
	return min(limit, a.budget)
}

func localShadowProjectionFor(l *Light) (localShadowProjection, int) {
	// Ray shadows only cover near-field pixels of ray-aware materials.
	if !l.CastsShadows() ||
		(l.lightType != LightTypePoint && l.lightType != LightTypeSpot) {
		return localShadowProjection{}, 0
	}
	p := localShadowProjection{position: l.position, far: matrix.Float(l.EffectiveRange())}
	if p.far <= 0 {
		p.far = 1024 // legacy unbounded attenuation still needs a finite frustum
	}
	// Cones spanning a hemisphere or more need cube faces. Keep this
	// cosine threshold synchronized with localVisibility in GLSL and WGSL.
	if l.lightType == LightTypeSpot && l.outerCutoff > .001 {
		if l.direction.LengthSquared() <= matrix.Tiny {
			p.direction = matrix.Vec3Down()
		} else {
			p.direction = l.direction.Normal()
		}
		p.cone = matrix.Float(l.outerCutoff)
		return p, 1
	}
	return p, 6
}

// prepare appends shadow records to the grid before its upload. Faces of a
// cube projection are consecutive, in +X,-X,+Y,-Y,+Z,-Z order. Zero offset
// denotes a light that does not use raster shadows.
func (a *localShadowAtlas) prepare(grid *LocalLightGrid, lights LightsForRender, camera matrix.Vec3, damage localShadowDamage) []localShadowDraw {
	a.frame++
	a.stats = LocalShadowStats{}
	a.draws = a.draws[:0]
	clear(a.pending)
	a.pending = a.pending[:0]
	clear(a.residents)
	a.residents = a.residents[:0]
	var device *GPUDevice
	for i, src := range grid.Sources {
		r := grid.Record(i)
		r[27] = 0
		l := &lights.Lights[src]
		if _, n := localShadowProjectionFor(l); n > 0 {
			a.stats.Lights++
			a.stats.Faces += n
			device = l.device
		}
	}
	if a.stats.Faces == 0 {
		if len(a.faces) > 0 {
			a.invalidate()
		}
		a.publish(damage.view)
		return nil
	}
	if a.faces == nil {
		a.faces = make(map[localShadowKey]*localShadowFace, a.stats.Faces)
	}
	a.resize(a.stats.Faces)
	a.stats.TileSize = a.tile
	if a.texelBytes == 0 {
		a.texelBytes = 4
	}
	a.stats.AtlasBytes = localShadowAtlasSize * localShadowAtlasSize * a.texelBytes
	a.stats.Budget = a.drawBudget(damage.groups, device)
	base := len(grid.Words)
	if len(grid.Words) >= localLightHeaderWords && grid.Words[7] != 0 {
		// A retry after a failed submission can reuse the built grid.
		base = int(grid.Words[7])
		grid.Words = grid.Words[:base]
	}
	grid.Words = slices.Grow(grid.Words, a.stats.Faces*localShadowFaceWords)[:base+a.stats.Faces*localShadowFaceWords]
	for i, src := range grid.Sources {
		l := &lights.Lights[src]
		rec := grid.Record(i)
		p, n := localShadowProjectionFor(l)
		if n == 0 {
			continue
		}
		id := l.StableID()
		if id == 0 { // lights passed directly, outside an engine collection
			id = 1<<63 | uint64(src)
		}
		rec[27] = uint32(base)
		delta := camera.Subtract(p.position)
		coverage := p.far * p.far / (p.far*p.far + delta.LengthSquared())
		brightness := max(0, matrix.Float(l.intensity)) * max(0, l.diffuse[0], l.diffuse[1], l.diffuse[2])
		// Radius over distance estimates projected coverage even when the
		// emitter itself is off screen. Saturate each input smoothly so
		// even a very bright or high-priority light cannot starve old work.
		priority := matrix.Float(l.ShadowPriority())
		score := 4*coverage + 2*(brightness/(1+brightness)) + 8*(priority/(1+matrix.Abs(priority)))
		for side := range uint8(n) {
			key := localShadowKey{id, side}
			f := a.faces[key]
			if f == nil {
				if n := len(a.spare); n > 0 {
					f = a.spare[n-1]
					a.spare[n-1] = nil
					a.spare = a.spare[:n-1]
				} else {
					f = new(localShadowFace)
				}
				*f = localShadowFace{key: key, tile: -1, size: a.tile}
				a.faces[key] = f
			}
			if f.projection != p || f.frame+1 != a.frame {
				f.projection = p
				f.matrix = p.clip(side, f.size)
				f.valid = false
			}
			f.frame, f.offset = a.frame, uint32(base)
			base += localShadowFaceWords
			if damage.all {
				f.valid = false
			} else if f.valid {
				for _, box := range damage.boxes {
					if p.intersects(box) {
						f.damage.include(f.matrix, box, f.size)
					}
				}
			}
			f.score = score
			if f.tile >= 0 {
				f.score += .5 // small retention margin for current owners
			}
			if !f.valid || f.damage.active {
				f.wait++
				f.score += matrix.Float(f.wait) / 4
				if !f.valid && f.tile >= 0 {
					// A moving projection has no usable depth at all. A
					// damaged static projection still blocks its stale area.
					f.score += 4
				} else if f.damage.active {
					f.score += 2
				}
				a.pending = append(a.pending, f)
			} else if f.size != a.tile || a.stats.Faces > localShadowCells*localShadowCells {
				a.residents = append(a.residents, f)
			}
		}
	}
	for k, f := range a.faces {
		if f.frame != a.frame {
			if f.tile >= 0 {
				a.tiles.release(f.tile, f.size)
			}
			delete(a.faces, k)
			a.spare = append(a.spare, f)
		}
	}
	a.schedule()
	for _, f := range a.faces {
		f.pack(grid.Words[f.offset : f.offset+localShadowFaceWords])
		a.stats.MaxWaitFrames = max(a.stats.MaxWaitFrames, f.wait)
		if !f.valid || f.damage.active {
			a.stats.Deferred++
		}
	}
	a.stats.Draws = len(a.draws)
	a.stats.Cached = a.stats.Faces - a.stats.Deferred - a.stats.Draws
	a.publish(damage.view)
	return a.draws
}

func (a *localShadowAtlas) publish(v *RenderView) {
	if v != nil {
		v.mutex.Lock()
		v.localShadowStats = a.stats
		v.mutex.Unlock()
	}
}

func localShadowOrder(a, b *localShadowFace) int {
	if c := cmp.Compare(b.score, a.score); c != 0 {
		return c
	}
	if c := cmp.Compare(a.key.id, b.key.id); c != 0 {
		return c
	}
	return cmp.Compare(a.key.side, b.key.side)
}

func (f *localShadowFace) pack(dst []uint32) {
	for i, x := range f.matrix {
		dst[i] = floatWord(x)
	}
	x, y := localShadowXY(max(f.tile, 0))
	scale := matrix.Float(f.size) / localShadowAtlasSize
	dst[16], dst[17] = floatWord(scale/2), floatWord(scale/2)
	dst[18], dst[19] = floatWord(matrix.Float(x)/localShadowAtlasSize+scale/2), floatWord(matrix.Float(y)/localShadowAtlasSize+scale/2)
	d := f.damage
	if !f.valid {
		d = localShadowRect{active: true, rect: matrix.Vec4{-1, -1, 1, 1}}
	}
	for i, x := range d.rect {
		dst[20+i] = floatWord(x)
	}
	dst[24], dst[25], dst[26], dst[27] = floatWord(d.depth), 0, 0, floatWord(1.0/localShadowAtlasSize)
	if f.valid {
		dst[25] = floatWord(1)
	}
	if d.active {
		dst[26] = floatWord(1)
	}
}
