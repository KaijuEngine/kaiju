package terrainvt

import (
	"cmp"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

type sourceIndex struct {
	writer   uint64
	triangle int
}

type virtualPage struct {
	refs      []sourceIndex
	slot      int // one-based, zero if absent
	x, z, mip int
	distance  float64
	empty     bool
	direct    bool // contents live only on the bound GPU atlas
}

type writerBin struct {
	settings  WriterSettings
	triangles []Triangle
	pages     []int
	regions   []int
	levels    int
}

// Cache owns a fixed-size physical pool. With a BatchRenderer the CPU Atlas
// only stages CPU and baked pages. Upload exactly AtlasChanges and publish
// TableChanges after both those patches and all direct GPU writes.
type Cache struct {
	Table, Atlas               *image.NRGBA
	AtlasChanges, TableChanges []image.Rectangle
	config                     vt.Asset
	lo, hi                     matrix.Vec3
	pages                      []virtualPage
	levels                     []int
	sources                    map[uint64]writerBin
	requests, lastRequests     []uint8
	feedbackRequests           int
	feedbackHold               int
	lastEye                    matrix.Vec3
	order, free                []int
	ordered                    bool
	used, dirty                int
	tile, surface, extended    *image.NRGBA
	depth                      []float64
	next                       []byte
	stats                      Stats
	adaptive                   *adaptiveTable
	bake                       *bakedPages
	raster                     rasterBatch
}

func (c *Cache) Stats() Stats { return c.stats }

// New retains the original 32x32 single-layer, exact-residency shader ABI.
func New(lo, hi matrix.Vec3, triangles []Triangle) (*Cache, error) {
	return newCache(lo, hi, triangles, vt.DefaultAsset(), false)
}

// NewRVT enables the self-describing page table and mip fallback.
func NewRVT(lo, hi matrix.Vec3, triangles []Triangle, config vt.Asset) (*Cache, error) {
	return newCache(lo, hi, triangles, config, true)
}

func newCache(lo, hi matrix.Vec3, triangles []Triangle, config vt.Asset, mip bool) (*Cache, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if lo.IsInf(0) || hi.IsInf(0) || lo.IsNaN() || hi.IsNaN() || lo.X() >= hi.X() || lo.Y() >= hi.Y() || lo.Z() >= hi.Z() {
		return nil, errors.New("terrain texture bounds must be finite with positive size on all axes")
	}
	side, pool := config.VirtualSide, config.PhysicalSide
	stride := config.TileSize + 2*config.Border
	atlas := pool * stride
	cols, rows, layers := side, side, 1
	var adaptive *adaptiveTable
	first, fine := side, 0
	if config.Adaptive {
		adaptive = newAdaptiveTable(side, pool)
		cols, rows = adaptive.dimensions()
		first, fine = adaptive.side, adaptive.shift
	}
	if mip {
		rows++
	}
	if config.Layout == vt.LayoutSurface {
		layers = 2
	} else if config.Layout == vt.LayoutExtended {
		layers = 3
	}
	c := &Cache{
		config: config, lo: lo, hi: hi, sources: make(map[uint64]writerBin),
		Table:    image.NewNRGBA(image.Rect(0, 0, cols, rows)),
		Atlas:    image.NewNRGBA(image.Rect(0, 0, atlas, atlas*layers)),
		tile:     image.NewNRGBA(image.Rect(0, 0, stride, stride)),
		depth:    make([]float64, stride*stride),
		adaptive: adaptive,
		levels:   make([]int, fine),
		free:     make([]int, 0, pool*pool),
		pages:    make([]virtualPage, 0, first*first*4/3+1),
	}
	c.next = make([]byte, cols*rows*4)
	if mip {
		c.next = c.next[:len(c.next)-cols*4]
	}
	if layers >= 2 {
		c.surface = image.NewNRGBA(c.tile.Rect)
	}
	if layers == 3 {
		c.extended = image.NewNRGBA(c.tile.Rect)
	}
	c.stats = Stats{Capacity: pool * pool, VirtualSide: side, PhysicalSide: pool, TileSize: config.TileSize, Border: config.Border, Bytes: len(c.Atlas.Pix) + len(c.Table.Pix)}
	for i := range len(c.next) / 4 {
		c.Table.Pix[i*4+3] = 255
	}
	if mip {
		// Metadata is one final row, excluded from the virtual coordinate space.
		// Extra atlas layers are stacked in the same physical image.
		metadata := c.Table.Pix[len(c.next):]
		metadata[0], metadata[1], metadata[2], metadata[3] = byte(config.Border), byte(pool), byte(layers), 255
		if adaptive != nil {
			c.stats.Adaptive, c.stats.RegionCapacity = true, adaptive.capacity
			metadata[3] = adaptive.header
		}
		for i, v := range [...]matrix.Float{lo[0], lo[1], lo[2], hi[0], hi[1], hi[2]} {
			binary.LittleEndian.PutUint32(metadata[4*(i+1):], math.Float32bits(float32(v)))
		}
	}
	for n := first; n >= 1; n /= 2 {
		level := len(c.levels)
		c.levels = append(c.levels, len(c.pages))
		for z := range n {
			for x := range n {
				c.pages = append(c.pages, virtualPage{x: x, z: z, mip: level})
			}
		}
		if !mip {
			break
		}
	}
	c.requests, c.lastRequests = make([]uint8, len(c.pages)), make([]uint8, len(c.pages))
	if err := c.SetWriter(0, triangles); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Cache) invalidate(id int) {
	p := &c.pages[id]
	if p.direct {
		p.direct = false
		c.stats.DirectResident--
	}
	if p.slot > 0 {
		c.free = append(c.free, p.slot)
		p.slot = 0
		c.dirty++
	}
	p.empty = false
	c.ordered = false
}

// SetWriter replaces only one contribution. Its old and new footprints
// include borders at every level. Other resident slots stay untouched.
// Pass nil to remove a writer. Validate first so failures are atomic.
func (c *Cache) SetWriter(key uint64, tris []Triangle) error {
	return c.TakeWriter(key, slices.Clone(tris))
}

// TakeWriter transfers exclusive ownership of transformed triangles to
// avoid a second copy of large projected meshes.
func (c *Cache) TakeWriter(key uint64, tris []Triangle) error {
	return c.TakeWriterWithSettings(key, tris, WriterSettings{})
}

// WriterSettings affect an entire projected mesh. Minimum coverage is a
// base-two exponent in texels and, when set, supersedes explicit mip skips.
type WriterSettings struct {
	SortPriority, SkipMips, MinCoverage int
}

func (w WriterSettings) Validate() error {
	if w.SortPriority < -32768 || w.SortPriority > 32767 {
		return errors.New("RVT sort priority must fit a signed 16-bit integer")
	}
	if w.SkipMips < 0 || w.SkipMips > 7 || w.MinCoverage < 0 || w.MinCoverage > 7 {
		return errors.New("RVT skip mips and minimum coverage must be between 0 and 7")
	}
	return nil
}

func (c *Cache) TakeWriterWithSettings(key uint64, tris []Triangle, w WriterSettings) error {
	if err := w.Validate(); err != nil {
		return err
	}
	bounds := matrix.NewVec3MinMax()
	for i := range tris {
		for j, p := range tris[i].P {
			if w.MinCoverage > 0 {
				bounds.Min = matrix.Vec3Min(bounds.Min, p)
				bounds.Max = matrix.Vec3Max(bounds.Max, p)
			}
			if p.IsInf(0) || p.IsNaN() {
				return errors.New("invalid terrain texture vertex")
			}
			for _, v := range tris[i].Color[j][:3] {
				if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
					return errors.New("invalid terrain texture color")
				}
			}
		}
	}
	if c.bake != nil {
		c.clearBake()
	}
	if old, ok := c.sources[key]; ok {
		if c.adaptive != nil {
			c.adaptive.removeWriter(key, old.regions)
		}
		for _, id := range old.pages {
			p := &c.pages[id]
			p.refs = slices.DeleteFunc(p.refs, func(r sourceIndex) bool { return r.writer == key })
			c.invalidate(id)
		}
		delete(c.sources, key)
	}
	if len(tris) == 0 {
		return nil
	}
	levels := len(c.levels)
	if w.MinCoverage > 0 {
		// Use a conservative bounding sphere diameter. A narrow writer must
		// be tested as one object, not as each of its tessellated triangles.
		span := c.hi.Subtract(c.lo)
		pixels := bounds.Max.Subtract(bounds.Min).Length() * matrix.Float(c.config.TileSize*c.config.VirtualSide) / max(span.X(), span.Z())
		for levels > 0 && pixels < matrix.Float(int(1)<<(w.MinCoverage+levels-1)) {
			levels--
		}
	} else if levels > 1 {
		levels = max(0, levels-w.SkipMips)
	}
	if levels == 0 {
		return nil
	}
	source := writerBin{triangles: tris, settings: w, levels: levels}
	fine := 0
	if c.adaptive != nil {
		fine = c.adaptive.shift
	}
	var reorder []int
	gutter := float64(c.config.Border) / float64(c.config.TileSize)
	for i := range tris {
		t := &tris[i]
		t.Priority = int16(w.SortPriority)
		a, b, d := t.P[0], t.P[1], t.P[2]
		if t.Writer == nil && (max(a.Y(), b.Y(), d.Y()) < c.lo.Y() || min(a.Y(), b.Y(), d.Y()) > c.hi.Y()) {
			continue
		}
		ax, az := c.grid(a)
		bx, bz := c.grid(b)
		dx, dz := c.grid(d)
		if (bz-az)*(dx-ax) <= (bx-ax)*(dz-az) {
			continue
		}
		scale := float64(int(1) << fine)
		ax, az, bx, bz, dx, dz = ax/scale, az/scale, bx/scale, bz/scale, dx/scale, dz/scale
		for mip := fine; mip < max(levels, fine+1); mip++ {
			base := c.levels[mip]
			n := c.config.VirtualSide >> mip
			x0, x1 := pageFloor(min(ax, bx, dx)-gutter, n), pageFloor(max(ax, bx, dx)+gutter, n)
			z0, z1 := pageFloor(min(az, bz, dz)-gutter, n), pageFloor(max(az, bz, dz)+gutter, n)
			for z := max(0, z0); z <= min(n-1, z1); z++ {
				for x := max(0, x0); x <= min(n-1, x1); x++ {
					cx, cz := float64(x)+.5, float64(z)+.5
					if outsideEdge(cx, cz, ax, az, bx, bz, gutter) || outsideEdge(cx, cz, bx, bz, dx, dz, gutter) || outsideEdge(cx, cz, dx, dz, ax, az, gutter) {
						continue
					}
					id := base + z*n + x
					if c.adaptive != nil && mip == fine {
						c.adaptive.bin(id, sourceIndex{key, i}, &source)
						if mip >= levels {
							continue
						}
					}
					p := &c.pages[id]
					if len(p.refs) == 0 || p.refs[len(p.refs)-1].writer != key {
						if len(p.refs) > 0 && p.refs[len(p.refs)-1].writer > key {
							reorder = append(reorder, id)
						}
						source.pages = append(source.pages, id)
						c.invalidate(id)
					}
					p.refs = append(p.refs, sourceIndex{key, i})
				}
			}
			ax, az, bx, bz, dx, dz = ax*.5, az*.5, bx*.5, bz*.5, dx*.5, dz*.5
		}
	}
	c.sources[key] = source
	// Preserve tie order for overlapping surfaces when an early writer moves.
	for _, id := range reorder {
		slices.SortFunc(c.pages[id].refs, func(a, b sourceIndex) int {
			return cmp.Or(cmp.Compare(a.writer, b.writer), cmp.Compare(a.triangle, b.triangle))
		})
	}
	return nil
}

func outsideEdge(x, z, ax, az, bx, bz, gutter float64) bool {
	nx, nz := bz-az, ax-bx
	radius := (.5 + gutter) * (matrix.Abs(nx) + matrix.Abs(nz))
	return (x-ax)*nx+(z-az)*nz < -radius
}
func pageFloor(x float64, side int) int { return int(matrix.Floor(matrix.Clamp(x, -1, float64(side)))) }
func (c *Cache) grid(v matrix.Vec3) (float64, float64) {
	x, z, n := float64(c.lo.X()), float64(c.lo.Z()), float64(c.config.VirtualSide)
	return (float64(v.X()) - x) * n / (float64(c.hi.X()) - x), (float64(v.Z()) - z) * n / (float64(c.hi.Z()) - z)
}
func (c *Cache) world(x, z float64, y matrix.Float) matrix.Vec3 {
	n := float64(c.config.VirtualSide)
	return matrix.Vec3{matrix.Float(matrix.Lerp(float64(c.lo.X()), float64(c.hi.X()), x/n)), y, matrix.Float(matrix.Lerp(float64(c.lo.Z()), float64(c.hi.Z()), z/n))}
}

// Request gives a receiver's XZ page priority for the next Update only.
func (c *Cache) Request(position matrix.Vec3) {
	x, z := c.grid(position)
	n := c.config.VirtualSide
	if x >= 0 && x <= float64(n) && z >= 0 && z <= float64(n) {
		if c.adaptive != nil {
			c.adaptive.request(0, min(int(x), n-1), min(int(z), n-1), 1)
			return
		}
		id := min(int(z), n-1)*n + min(int(x), n-1)
		c.requests[id] = max(c.requests[id], 1)
	}
}

// SetFeedbackID fills the reserved metadata texel before the initial upload.
// Zero keeps CPU-only demand. Legacy tables have no metadata row.
func (c *Cache) SetFeedbackID(id uint16) {
	if len(c.levels) > 1 {
		binary.LittleEndian.PutUint16(c.Table.Pix[len(c.next)+7*4:], id)
		c.stats.FeedbackID = int(id)
	}
}

// RequestPage adds one decoded GPU request. Ignore malformed coordinates
// and duplicate requests before sorting the active set.
func (c *Cache) RequestPage(mip, x, z int) {
	if mip < 0 || mip >= len(c.levels) {
		return
	}
	n := c.config.VirtualSide >> mip
	if x < 0 || z < 0 || x >= n || z >= n {
		return
	}
	if c.adaptive != nil && mip < c.adaptive.shift {
		if c.adaptive.request(mip, x, z, 2) {
			c.feedbackRequests++
		}
		return
	}
	id := c.levels[mip] + z*n + x
	if c.requests[id] < 2 {
		c.requests[id] = 2
		c.feedbackRequests++
	}
}

func (c *Cache) renderCPU(p *virtualPage) bool {
	switch {
	case c.restoreTile(p):
		c.stats.BakedPages++
	default:
		c.rasterTile(p)
		c.stats.CPUPages++
	}
	b := c.config.Border
	for row := b; row < b+c.config.TileSize; row++ {
		for col := b; col < b+c.config.TileSize; col++ {
			if c.tile.Pix[row*c.tile.Stride+4*col+3] != 0 {
				return true
			}
		}
	}
	p.empty = true
	return false
}

func (c *Cache) tileBounds(p *virtualPage) (matrix.Vec3, matrix.Vec3) {
	scale := float64(int(1) << p.mip)
	x, z := float64(p.x), float64(p.z)
	gutter := float64(c.config.Border) / float64(c.config.TileSize)
	lo := c.world((x-gutter)*scale, (z-gutter)*scale, c.lo.Y())
	hi := c.world((x+1+gutter)*scale, (z+1+gutter)*scale, c.hi.Y())
	return lo, hi
}

func (c *Cache) rasterTile(p *virtualPage) {
	lo, hi := c.tileBounds(p)
	rasterSamples(len(p.refs), func(i int) *Triangle {
		ref := p.refs[i]
		return &c.sources[ref.writer].triangles[ref.triangle]
	}, lo, hi, c.tile, c.surface, c.extended, c.depth)
}

func (c *Cache) prioritize(eye matrix.Vec3) {
	if c.ordered && c.lastEye.X() == eye.X() && c.lastEye.Z() == eye.Z() && slices.Equal(c.lastRequests, c.requests) {
		return
	}
	c.lastEye, c.ordered = eye, true
	copy(c.lastRequests, c.requests)
	c.order = c.order[:0]
	n := float64(c.config.VirtualSide)
	unit := min(float64(c.hi.X())-float64(c.lo.X()), float64(c.hi.Z())-float64(c.lo.Z())) / n
	for id := range c.pages {
		p := &c.pages[id]
		if len(p.refs) == 0 || p.empty {
			continue
		}
		scale := float64(int(1) << p.mip)
		center := c.world((float64(p.x)+.5)*scale, (float64(p.z)+.5)*scale, 0)
		dx, dz := float64(center.X())-float64(eye.X()), float64(center.Z())-float64(eye.Z())
		bias := unit * (scale - 1)
		p.distance = dx*dx + dz*dz + bias*bias
		if p.mip > 0 && p.mip == len(c.levels)-1 {
			p.distance = -2 // keep a volume-wide fallback before finer detail
		}
		c.order = append(c.order, id)
	}
	slices.SortFunc(c.order, func(i, j int) int {
		priority := func(id int) int {
			if c.pages[id].distance < 0 {
				return 0
			}
			return 3 - int(c.requests[id])
		}
		if d := priority(i) - priority(j); d != 0 {
			return d
		}
		return cmp.Or(cmp.Compare(c.pages[i].distance, c.pages[j].distance), cmp.Compare(i, j))
	})
}

func (c *Cache) mapTable() {
	n, pool := c.Table.Rect.Dx(), c.config.PhysicalSide
	clear(c.next)
	for i := range len(c.next) / 4 {
		c.next[i*4+3] = 255
	}
	if c.adaptive != nil {
		c.adaptive.mapTable(c)
	} else {
		// Overlay resident descendants on their nearest resident ancestor.
		for id := len(c.pages) - 1; id >= 0; id-- {
			p := &c.pages[id]
			if p.slot == 0 {
				continue
			}
			size := 1 << p.mip
			x, z := p.x*size, p.z*size
			col, row := byte((p.slot-1)%pool), byte((p.slot-1)/pool)
			for j := z; j < z+size; j++ {
				for i := x; i < x+size; i++ {
					pix := c.next[(j*n+i)*4:][:4]
					pix[0], pix[1], pix[2], pix[3] = col, row, 255, 255-byte(p.mip)
				}
			}
		}
	}
	for z := range len(c.next) / (n * 4) {
		start, end := z*n*4, (z+1)*n*4
		row := c.Table.Pix[start:end]
		next := c.next[start:end]
		if slices.Equal(row, next) {
			continue
		}
		copy(row, next)
		if count := len(c.TableChanges); count > 0 && c.TableChanges[count-1].Max.Y == z {
			c.TableChanges[count-1].Max.Y++
		} else {
			c.TableChanges = append(c.TableChanges, image.Rect(0, z, n, z+1))
		}
	}
}

func (c *Cache) slotOrigin(p *virtualPage) image.Point {
	pool, stride := c.config.PhysicalSide, c.tile.Rect.Dx()
	return image.Pt((p.slot-1)%pool*stride, (p.slot-1)/pool*stride)
}

func (c *Cache) writeCPU(p *virtualPage) {
	rect := c.tile.Rect.Add(c.slotOrigin(p))
	for _, layer := range [...]*image.NRGBA{c.tile, c.surface, c.extended} {
		if layer == nil {
			break
		}
		draw.Draw(c.Atlas, rect, layer, image.Point{}, draw.Src)
		c.AtlasChanges = append(c.AtlasChanges, rect)
		rect = rect.Add(image.Pt(0, c.Atlas.Rect.Dx()))
	}
}

// Update admits up to budget successful page renders. Dirty entries whose
// turn has not arrived fall back to a resident parent or clear immediately.
func (c *Cache) Update(eye matrix.Vec3, budget int) bool {
	c.TableChanges = c.TableChanges[:0]
	c.AtlasChanges = c.AtlasChanges[:0]
	s := &c.stats
	c.raster.begin(c)
	s.Updated, s.Evicted, s.Pending = 0, 0, 0
	s.FeedbackRequests, c.feedbackRequests = c.feedbackRequests, 0
	if eye.IsNaN() || eye.IsInf(0) {
		budget = 0
	}
	if c.adaptive != nil {
		c.adaptive.prepare(c, eye, budget)
	}
	s.Dirty = c.dirty
	if budget > 0 {
		// The simulation can run between two completed feedback fences. Keep
		// the previous view's requests briefly instead of evicting them for
		// camera guesses and immediately reloading them next frame. Never
		// count held priorities as new GPU requests.
		if s.FeedbackRequests > 0 {
			c.feedbackHold = 2
		} else if c.feedbackHold > 0 {
			c.feedbackHold--
			if c.ordered && c.lastEye == eye {
				for i, demand := range c.lastRequests {
					if demand == 2 {
						c.requests[i] = 2
					}
				}
			} else {
				c.feedbackHold = 0
			}
		}
		c.prioritize(eye)
	}
	clear(c.requests)
	changed := c.dirty != 0
	c.dirty = 0
	back, needed := len(c.order)-1, s.Capacity
	for _, id := range c.order {
		if needed == 0 {
			break
		}
		p := &c.pages[id]
		if len(p.refs) == 0 || p.empty {
			continue
		}
		if p.slot != 0 {
			needed--
			continue
		}
		if budget <= 0 {
			s.Pending++
			needed--
			continue
		}
		gpu := c.raster.prepare(c, p)
		if !gpu && !c.renderCPU(p) {
			continue
		}
		if count := len(c.free); count > 0 {
			p.slot = c.free[count-1]
			c.free = c.free[:count-1]
		} else if c.used < s.Capacity {
			c.used++
			p.slot = c.used
		} else {
			for c.pages[c.order[back]].slot == 0 {
				back--
			}
			old := &c.pages[c.order[back]]
			back--
			p.slot, old.slot = old.slot, 0
			if old.direct {
				old.direct = false
				s.DirectResident--
			}
			s.Evicted++
		}
		if !gpu {
			c.writeCPU(p)
		}
		budget--
		needed--
		s.Updated++
		changed = true
	}
	c.raster.flush(c)
	if changed {
		c.mapTable()
		s.Resident, s.MipPages = c.used-len(c.free), 0
		start := c.config.VirtualSide * c.config.VirtualSide
		if c.adaptive != nil {
			start = 0
		}
		for _, p := range c.pages[start:] {
			if p.slot != 0 && p.mip != 0 {
				s.MipPages++
			}
		}
	}
	if s.GPUFallbacks == 0 && s.GPUPages > 0 {
		s.GPUError = ""
	}
	return changed
}
