// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"errors"
	"sync"
	"unsafe"

	"kaijuengine.com/matrix"
)

var (
	ErrRegionIdentity  = errors.New("incident: invalid region ID or generation")
	ErrRegionStale     = errors.New("incident: obsolete or reused region generation")
	ErrRegionMissing   = errors.New("incident: region unavailable, no coarse visibility fallback")
	ErrRegionTransport = errors.New("incident: cross-region visibility and lighting unsupported")
	ErrRegionPressure  = errors.New("incident: region storage or pin quota exhausted")
	ErrRegionReleased  = errors.New("incident: invalid or released region pin")
)

// RegionKey names a publication within a single world. IDs are one-based
// directory indices. Increase Generation on every reload or input change.
type RegionKey struct {
	ID         int
	Generation uint64
}

// RegionConfig.MaxBytes covers retained CPU charts and fixed metadata.
// Construction scratch, caller data, allocator overhead and GPU resources
// must be budgeted separately. MaxGenerations includes retired pinned charts.
type RegionConfig struct {
	Directions, Orders                            int
	Cell                                          matrix.Float
	MaxBytes, MaxRegions, MaxGenerations, MaxPins int
}

// RegionInput.Isolated asserts that all light and visibility dependencies
// are present in these opaque triangles and point sources. An unloaded
// neighbor through an opening invalidates that assertion.
type RegionInput struct {
	Key      RegionKey
	Isolated bool
	Faces    []Triangle
	Levels   []uint8
	Lights   []Point
}

type regionChart struct {
	key     RegionKey
	values  []matrix.Vec3
	lastUse uint64
	pins    int
	retired bool
}

func (c regionChart) bytes() int {
	return cap(c.values) * int(unsafe.Sizeof(matrix.Vec3{}))
}

type regionReader struct {
	ticket uint64
	chart  int
}

// Regions is a per-world immutable chart cache. Do not copy. Publication
// builds are serialized, but existing frames can pin and release during a
// build. The directory preserves generation watermarks across eviction.
type Regions struct {
	config    RegionConfig
	build, mu sync.Mutex
	latest    []uint64
	charts    []regionChart
	readers   []regionReader
	clock     uint64
	stats     RegionStats
}

type RegionStats struct {
	Bytes, PeakBytes      int
	Active, Retired, Pins int
	Evictions, Misses     uint64
}

func NewRegions(config RegionConfig) (*Regions, error) {
	// Bound metadata arithmetic even on 32-bit hosts.
	for _, n := range []int{config.MaxRegions, config.MaxGenerations, config.MaxPins} {
		if n < 1 || n > 1<<20 {
			return nil, errors.New("incident: invalid region pool size")
		}
	}
	bytes := int(unsafe.Sizeof(Regions{})) + config.MaxRegions*8 +
		config.MaxGenerations*int(unsafe.Sizeof(regionChart{})) +
		config.MaxPins*int(unsafe.Sizeof(regionReader{}))
	if config.Directions < 1 || config.Directions > 4096 || config.Orders < 1 || config.Orders > 16 ||
		!(config.Cell >= .0001 && config.Cell <= 1e6) || config.MaxBytes < bytes {
		return nil, errors.New("incident: invalid region limits")
	}
	return &Regions{
		config: config, latest: make([]uint64, config.MaxRegions),
		charts:  make([]regionChart, config.MaxGenerations),
		readers: make([]regionReader, config.MaxPins),
		stats:   RegionStats{Bytes: bytes, PeakBytes: bytes},
	}, nil
}

func (r *Regions) Stats() RegionStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

func (r *Regions) check(k RegionKey) error {
	if k.ID < 1 || k.ID > len(r.latest) || k.Generation == 0 {
		return ErrRegionIdentity
	}
	if k.Generation < r.latest[k.ID-1] {
		return ErrRegionStale
	}
	return nil
}

func (r *Regions) drop(c *regionChart) {
	r.stats.Bytes -= c.bytes()
	*c = regionChart{}
}

func (r *Regions) retire(c *regionChart) {
	r.stats.Active--
	if c.pins == 0 {
		r.drop(c)
	} else {
		c.retired = true
		r.stats.Retired++
	}
}

// Retire immediately stops new pins on an exact resident generation.
// Release still works for every outstanding frame.
func (r *Regions) Retire(k RegionKey) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(k); err != nil {
		return err
	}
	for i := range r.charts {
		c := &r.charts[i]
		if !c.retired && c.key == k {
			r.retire(c)
			return nil
		}
	}
	return ErrRegionMissing
}

// Publish solves from scratch and commits atomically. Supply immutable
// inputs until return. Failure leaves the old generation available only
// under its original key. Even after eviction a reload needs a new key.
func (r *Regions) Publish(in RegionInput) error {
	r.build.Lock()
	defer r.build.Unlock()
	k := in.Key
	// Only Publish writes watermarks, under both locks.
	if err := r.check(k); err != nil {
		return err
	}
	if k.Generation == r.latest[k.ID-1] {
		return ErrRegionStale
	}
	if !in.Isolated {
		return ErrRegionTransport
	}
	cfg := r.config
	f, err := NewGuidedPropagation(in.Faces, in.Levels, cfg.Directions, nil, cfg.Cell, cfg.Orders)
	if err != nil {
		return err
	}
	values, _, err := f.Update(in.Lights)
	if err != nil {
		return err
	}
	next := regionChart{key: k, values: values}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Check feasibility before evicting anything. The new generation
	// cannot displace pinned readers, even those for the same region.
	fixed, slots := r.stats.Bytes, 0
	for _, c := range r.charts {
		if c.pins == 0 {
			fixed -= c.bytes()
			slots++
		}
	}
	if slots == 0 || next.bytes() > cfg.MaxBytes-fixed || r.clock == ^uint64(0) {
		return ErrRegionPressure
	}
	for i := range r.charts {
		c := &r.charts[i]
		if c.key.ID == k.ID && !c.retired {
			r.retire(c)
		}
	}
	for {
		free, oldest := -1, -1
		for i := range r.charts {
			c := &r.charts[i]
			if c.values == nil {
				free = i
			} else if c.pins == 0 && (oldest < 0 || c.lastUse < r.charts[oldest].lastUse) {
				oldest = i
			}
		}
		if free >= 0 && next.bytes() <= cfg.MaxBytes-r.stats.Bytes {
			r.clock++
			next.lastUse = r.clock
			r.charts[free] = next
			r.latest[k.ID-1] = k.Generation
			r.stats.Bytes += next.bytes()
			r.stats.PeakBytes = max(r.stats.PeakBytes, r.stats.Bytes)
			r.stats.Active++
			return nil
		}
		r.retire(&r.charts[oldest])
		r.stats.Evictions++
	}
}

// RegionPin belongs to one frame. Copies share a single release. Hold it
// until the frame is complete. Copies never expose mutable cache storage.
type RegionPin struct {
	owner  *Regions
	index  int
	ticket uint64
}

// Pin requires an exact match. Treat ErrRegionMissing as unknown visibility.
func (r *Regions) Pin(k RegionKey) (RegionPin, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.check(k); err != nil {
		return RegionPin{}, err
	}
	for i := range r.charts {
		c := &r.charts[i]
		if c.retired || c.key != k {
			continue
		}
		for j, p := range r.readers {
			if p.ticket == 0 && r.clock != ^uint64(0) {
				r.clock++
				r.readers[j] = regionReader{ticket: r.clock, chart: i}
				c.lastUse = r.clock
				c.pins++
				r.stats.Pins++
				return RegionPin{owner: r, index: j, ticket: r.clock}, nil
			}
		}
		return RegionPin{}, ErrRegionPressure
	}
	r.stats.Misses++
	return RegionPin{}, ErrRegionMissing
}

// CopyTo writes all sites in Field.Update order. A nil destination queries
// the required length. Short buffers are left untouched.
func (p RegionPin) CopyTo(dst []matrix.Vec3) (int, error) {
	r := p.owner
	if r == nil {
		return 0, ErrRegionReleased
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	reader := r.readers[p.index]
	if reader.ticket != p.ticket {
		return 0, ErrRegionReleased
	}
	values := r.charts[reader.chart].values
	if dst != nil {
		if len(dst) < len(values) {
			return len(values), errors.New("incident: chart destination too small")
		}
		copy(dst, values)
	}
	return len(values), nil
}

func (p RegionPin) Release() error {
	r := p.owner
	if r == nil {
		return ErrRegionReleased
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	reader := &r.readers[p.index]
	if reader.ticket != p.ticket {
		return ErrRegionReleased
	}
	c := &r.charts[reader.chart]
	*reader = regionReader{}
	c.pins--
	r.stats.Pins--
	if c.retired && c.pins == 0 {
		r.drop(c)
		r.stats.Retired--
	}
	return nil
}
