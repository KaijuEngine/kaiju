package virtual_geometry

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"

	"kaijuengine.com/matrix"
)

// CookVersion invalidates cached mesh conversions when the simplification
// policy changes independently of the on-disk BlobFormat.
const CookVersion = 2

// A frontier cluster keeps its inherited bounds separate from its spatial
// sorting key. The latter describes only the local triangles.
type frontierCluster struct {
	indices   []uint32
	refined   int
	key       uint32
	center    matrix.Vec3
	low, high matrix.Vec3
}

type builder struct {
	verts     []Vertex
	remap     []uint32
	fixed     []bool
	foliage   bool
	head      []int
	low, span matrix.Vec3
}

// Build cooks a section in isolation. Pass the positions shared with other
// material sections in locked, in this section's coordinate space.
func Build(verts []Vertex, indices []uint32, locked map[matrix.Vec3]bool) (*Hierarchy, error) {
	return build(verts, indices, locked, false)
}

func build(verts []Vertex, indices []uint32, locked map[matrix.Vec3]bool, foliage bool) (*Hierarchy, error) {
	if len(verts) == 0 || len(indices) == 0 || len(indices)%3 != 0 || uint64(len(verts)) > 1<<32-1 || uint64(len(indices)) > 1<<32-1 {
		return nil, errors.New("invalid virtualized geometry input")
	}
	for _, i := range indices {
		if uint64(i) >= uint64(len(verts)) {
			return nil, fmt.Errorf("invalid source vertex %d", i)
		}
	}
	b := builder{verts: verts, remap: make([]uint32, len(verts)), fixed: make([]bool, len(verts)), foliage: foliage}
	if err := b.prepare(locked); err != nil {
		return nil, err
	}
	frontier := b.partition(indices, -1)
	h := &Hierarchy{Indices: make([]uint32, 0, len(indices))}
	// The frontier shrinks each round. Reuse each worker's local
	// adjacency, face and candidate storage for the entire cook.
	scratch := make([]simplifier, min(runtime.GOMAXPROCS(0), 8))
	for depth := 0; len(frontier) > 0; depth++ {
		frontier = b.group(frontier)
		count := (len(frontier) + ClustersPerGroup - 1) / ClustersPerGroup
		start := len(h.Groups)
		type bounds struct{ low, high matrix.Vec3 }
		boxes := make([]bounds, count)
		for group := range count {
			// Balance the final groups to avoid stranding one small region.
			batch := frontier[group*len(frontier)/count : (group+1)*len(frontier)/count]
			g := Group{Depth: depth, Clusters: make([]Cluster, 0, len(batch))}
			low, high := batch[0].low, batch[0].high
			for _, c := range batch {
				if uint64(len(h.Indices))+uint64(len(c.indices)) > 1<<32-1 {
					return nil, errors.New("virtualized geometry exceeds 32-bit index offsets")
				}
				g.Clusters = append(g.Clusters, Cluster{Refined: c.refined, First: uint32(len(h.Indices)), Count: uint32(len(c.indices))})
				h.Indices = append(h.Indices, c.indices...)
				if c.refined >= 0 {
					g.Error = max(g.Error, h.Groups[c.refined].Error)
				}
				low, high = matrix.Vec3Min(low, c.low), matrix.Vec3Max(high, c.high)
			}
			g.Center = low.Add(high).Scale(.5)
			g.Radius = high.Subtract(low).Scale(.5).Length()
			boxes[group] = bounds{low, high}
			h.Groups = append(h.Groups, g)
		}
		// All groups in this frontier are independent. Collect results in
		// input order so changing CPU count cannot change a cooked asset.
		next := make([][]frontierCluster, count)
		workers := min(len(scratch), count)
		var wg sync.WaitGroup
		for k := range workers {
			wg.Go(func() {
				for i := k; i < count; i += workers {
					g := &h.Groups[start+i]
					first, last := g.Clusters[0], g.Clusters[len(g.Clusters)-1]
					in := h.Indices[first.First : last.First+last.Count]
					if len(in) <= 32*3 {
						continue
					}
					reduced, deviation := scratch[k].reduce(&b, in)
					// A section can end with several pinned roots when
					// material boundaries or topology prevent reduction.
					if len(reduced) == 0 || len(reduced)*100 > len(in)*85 {
						continue
					}
					g.Error += deviation
					out := b.partition(reduced, start+i)
					// Repartitioning may distribute clusters among several
					// parents. Every parent must cover all child triangles.
					for j := range out {
						out[j].low, out[j].high = boxes[i].low, boxes[i].high
					}
					next[i] = out
				}
			})
		}
		wg.Wait()
		clear(frontier)
		frontier = frontier[:0]
		for _, batch := range next {
			frontier = append(frontier, batch...)
		}
	}
	if err := h.Validate(len(verts)); err != nil {
		return nil, err
	}
	return h, nil
}

func (b *builder) prepare(locked map[matrix.Vec3]bool) error {
	var byPosition map[matrix.Vec3]uint32
	if !b.foliage {
		byPosition = make(map[matrix.Vec3]uint32, len(b.verts))
	}
	lo, hi := b.verts[0].Position, b.verts[0].Position
	for i, v := range b.verts {
		p := v.Position
		if p.IsNaN() || p.IsInf(0) || v.Normal.IsNaN() || v.Normal.IsInf(0) ||
			!finite(v.UV0[0]) || !finite(v.UV0[1]) {
			return fmt.Errorf("invalid geometry vertex %d", i)
		}
		for j := range 4 {
			if !finite(v.Tangent[j]) || !finite(matrix.Float(v.Color[j])) {
				return fmt.Errorf("invalid geometry attributes at vertex %d", i)
			}
		}
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		b.remap[i] = uint32(i)
		b.fixed[i] = locked[p]
		if b.foliage {
			// Coincident corners can belong to overlapping cards or to
			// opposite sides of the same leaf. Never weld them together.
			if v.JointWeights != (matrix.Vec4{}) || v.JointIds != (matrix.Vec4i{}) || v.HasMorphTarget() {
				return errors.New("foliage cooking requires static vertices")
			}
			continue
		}
		// Temporarily link coincident corners backwards. Check every
		// normal pair so a chain of small changes cannot bridge a crease.
		if prev, ok := byPosition[p]; ok {
			b.remap[i] = prev
			// All other attributes must match exactly. This comparison
			// is transitive, so checking the previous corner suffices.
			normal := v.Normal
			v.Normal = b.verts[prev].Normal
			b.fixed[i] = b.fixed[prev] || v != b.verts[prev]
			for n := 1; !b.fixed[i]; n++ {
				if n >= maxFanSize || !compatibleNormals(normal, b.verts[prev].Normal) {
					b.fixed[i] = true
					break
				}
				if b.remap[prev] == prev {
					break
				}
				prev = b.remap[prev]
			}
		}
		byPosition[p] = uint32(i)
	}
	// A late seam pins the whole position, including earlier compatible
	// pairs. Flatten the remaining chains to their first topology ID.
	for i := len(b.remap) - 1; i >= 0; i-- {
		if b.fixed[i] {
			b.fixed[b.remap[i]] = true
			b.remap[i] = uint32(i)
		}
	}
	for i, prev := range b.remap {
		b.remap[i] = b.remap[prev]
	}
	b.low, b.span = lo, hi.Subtract(lo)
	if b.span.IsInf(0) {
		return errors.New("invalid geometry bounds")
	}
	return nil
}

// Split normals can share topology if no pair differs by more than 25
// degrees. A missing normal cannot be welded to an authored one.
func compatibleNormals(n, m matrix.Vec3) bool {
	if n == m {
		return true
	}
	const cos25 = .906307787
	dot := n.Dot(m)
	lengths := n.LengthSquared() * m.LengthSquared()
	return lengths > 0 && finite(lengths) && dot > 0 && dot*dot >= cos25*cos25*lengths
}

// spread interleaves a 10-bit coordinate into every third bit.
func spread(x uint32) uint32 {
	x = (x | x<<16) & 0x030000ff
	x = (x | x<<8) & 0x0300f00f
	x = (x | x<<4) & 0x030c30c3
	return (x | x<<2) & 0x09249249
}

func (b *builder) morton(p matrix.Vec3) uint32 {
	var key uint32
	for axis, span := range b.span {
		if span > 0 {
			t := min(matrix.Float(1), max(matrix.Float(0), (p[axis]-b.low[axis])/span))
			key |= spread(uint32(t*1023)) << axis
		}
	}
	return key
}

type triangleEntry struct{ key, first uint32 }

// partition packs nearby triangles into clusters without changing winding.
// Partitioning is repeated after each reduction, so groups are free to
// cross former boundaries and simplify those edges at the next level.
func (b *builder) partition(in []uint32, refined int) []frontierCluster {
	order := make([]triangleEntry, len(in)/3)
	for i := range order {
		j := 3 * i
		center := b.verts[in[j]].Position.Add(b.verts[in[j+1]].Position).Add(b.verts[in[j+2]].Position).Scale(1.0 / 3)
		order[i] = triangleEntry{b.morton(center), uint32(j)}
	}
	slices.SortFunc(order, func(a, c triangleEntry) int {
		if a.key != c.key {
			return cmp.Compare(a.key, c.key)
		}
		return cmp.Compare(a.first, c.first)
	})
	var cards []cardSize
	if b.foliage {
		cards = orderCards(in, order)
	}
	seen := make(map[uint32]bool, MaxClusterVertices)
	out := make([]frontierCluster, 0, 1+len(order)/MaxClusterTriangles)
	packed := make([]uint32, 0, len(in))
	start := 0
	cardEnd := 0
	for i, t := range order {
		tri := in[t.first : t.first+3]
		canSplit := i >= cardEnd
		if cards != nil && cards[i].triangles > 0 {
			cardEnd = i + cards[i].triangles
			if cardEnd-start > MaxClusterTriangles || len(seen)+cards[i].vertices > MaxClusterVertices {
				clear(seen)
			}
		}
		// Morton order can jump between distant islands. End an already
		// populated cluster when the next vertex lies more than a full
		// bounding box diagonal from its center.
		if i-start >= 32 && canSplit {
			c := out[len(out)-1]
			size := c.high.SquareDistance(c.low)
			if b.verts[tri[0]].Position.SquareDistance(c.low.Add(c.high).Scale(.5)) > size {
				clear(seen)
			}
		}
		if len(seen)+3 > MaxClusterVertices {
			n := len(seen)
			for _, v := range tri {
				if !seen[v] {
					n++
				}
			}
			if n > MaxClusterVertices {
				clear(seen)
			}
		}
		if i-start == MaxClusterTriangles {
			clear(seen)
		}
		if len(seen) == 0 {
			p := b.verts[tri[0]].Position
			out = append(out, frontierCluster{refined: refined, low: p, high: p})
			start = i
		}
		c := &out[len(out)-1]
		for _, v := range tri {
			seen[v] = true
			p := b.verts[v].Position
			c.low, c.high = matrix.Vec3Min(c.low, p), matrix.Vec3Max(c.high, p)
		}
		c.key = order[(start+i)/2].key
		packed = append(packed, tri...)
		c.indices = packed[start*3:]
	}
	for i, c := range out {
		out[i].center = c.low.Add(c.high).Scale(.5)
	}
	return out
}
