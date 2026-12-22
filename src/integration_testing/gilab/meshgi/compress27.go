package meshgi

import (
	"math"
	"slices"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Candidate B. Factor the direct-to-indirect response into two gathers.
// Receiver entries address a local source basis. Each source has a
// preintegrated four-bounce response to that same basis. These are sampled
// paths, not repeated applications of a quantized one-bounce matrix.
// Source selection and path weights never depend on the measured lighting.
type compressed27 struct {
	scene            *Scene
	cfg              Config
	revision         uint64
	screen           Screen
	lamp             Light
	built            bool
	pitch            scalar
	receiver         []response27
	heads            []int32
	first            []uint16
	source           []source27
	suffix           []suffix27
	direct, outgoing []vec
	bytes            int
}

type response27 struct {
	p, n, indirect vec
	key            address
	next           int32
}

type source27 struct {
	p, n, rho vec
}

type suffix27 struct {
	id     uint16
	weight [3]uint16
}

const (
	first27 = 112
	paths27 = 24
	tail27  = paths27 * (depth - 1)
)

func newCompressed27(scene *Scene, cfg Config) Operator27 {
	return &compressed27{scene: scene, cfg: cfg}
}

func (op *compressed27) Update(camera Camera, lamp Light, screen Screen) Stats {
	t := time.Now()
	st := Stats{}
	rebuild := !op.built || op.revision != op.scene.revision || op.screen != screen
	if rebuild {
		op.compile(camera, screen, &st)
		op.revision, op.screen, op.built = op.scene.revision, screen, true
		st.Rebuilt = 1
		st.DiscoverTime = time.Since(t)
	}
	st.Bytes = op.bytes
	st.Resident = len(op.receiver) + len(op.source) - 1
	st.Parents = len(op.source) - 1
	st.Pages = (st.Resident + cells - 1) / cells
	st.TransferRegions = st.Parents
	if !rebuild && lamp == op.lamp {
		st.Total = time.Since(t)
		return st
	}
	op.lamp = lamp
	st.Active = st.Resident
	evaluator := Solver{scene: op.scene, Screen: screen}
	parallel(st.Parents, func(i int) {
		id := i + 1
		s := &op.source[id]
		op.direct[id] = evaluator.direct(s.p, s.n, vec{1, 1, 1}, lamp, uint32(id))
	})
	st.Direct = st.Parents
	ready := time.Now()
	st.TraceTime = ready.Sub(t) - st.DiscoverTime
	parallel(st.Parents, func(i int) {
		id := i + 1
		var suffix vec
		for _, e := range op.suffix[i*tail27 : (i+1)*tail27] {
			d := op.direct[e.id]
			suffix[0] += scalar(e.weight[0]) * d[0]
			suffix[1] += scalar(e.weight[1]) * d[1]
			suffix[2] += scalar(e.weight[2]) * d[2]
		}
		op.outgoing[id] = op.source[id].rho.Multiply(op.direct[id].Add(suffix.Scale(1. / (65535 * paths27))))
	})
	parallel(len(op.receiver), func(i int) {
		var sum vec
		for _, id := range op.first[i*first27 : (i+1)*first27] {
			sum.AddAssign(op.outgoing[id])
		}
		op.receiver[i].indirect = sum.Scale(1. / first27)
	})
	st.Edges = len(op.first)
	st.TransferEdges = st.Edges + len(op.suffix)
	st.LightingTime = time.Since(ready)
	st.Total = time.Since(t)
	return st
}

// A balanced spatial tree partitions hits by instance and dominant normal
// first. Within a chart, mean splits concentrate basis functions where
// many paths land. A leaf uses an actual surface hit near its centroid,
// so direct shadow rays never start at an average point in free space.
type chart27 struct {
	instance int
	face     int32
}
type split27 struct {
	axis        int
	cut         scalar
	left, right int
	id          uint16
}
type tree27 struct {
	roots  map[chart27]int
	ranges map[chart27][2]int
	nodes  []split27
}

func chartKey27(h Hit) chart27 {
	a := axisOf(h.Normal)
	if h.Normal[a] < 0 {
		return chart27{h.Instance, int32(a + 3)}
	}
	return chart27{h.Instance, int32(a)}
}

func (b *tree27) find(h Hit) uint16 {
	i, ok := b.roots[chartKey27(h)]
	if !ok {
		return 0
	}
	for {
		s := &b.nodes[i]
		if s.id != 0 {
			return s.id
		}
		if h.Position[s.axis] < s.cut {
			i = s.left
		} else {
			i = s.right
		}
	}
}

// The original walk validates the launch-to-hit segment. Compression adds
// a separate hit-to-source connection, which must also stay visible. A
// blocked match can use a nearby leaf within the original surface chart.
// Never transfer across an obstruction just because two normals agree.
func (b *tree27) connect(op *compressed27, h Hit, screen Screen, checks *int) uint16 {
	id := b.find(h)
	if id == 0 {
		return 0
	}
	visible := func(q source27) bool {
		// Lift both endpoints before testing a chord over curved tessellation.
		lift := max(offset, min(op.cfg.Spacing*.2, h.Position.Subtract(q.p).Length()*.25))
		p := h.Position.Add(h.Normal.Scale(lift))
		target := q.p.Add(q.n.Scale(lift))
		if screen.blocks(p, target) {
			return false
		}
		d := target.Subtract(p)
		if d == (vec{}) {
			return true
		}
		*checks++
		return !op.scene.Occluded(p, d, 1)
	}
	if visible(op.source[id]) {
		return id
	}
	// Neighbor leaves have consecutive IDs because partition emits the
	// leaves in depth-first order. Avoid distant aliases near split planes.
	bounds := b.ranges[chartKey27(h)]
	best := op.pitch * op.pitch * 4
	var result uint16
	for i := max(bounds[0], int(id)-4); i < min(bounds[1], int(id)+5); i++ {
		if i == int(id) {
			continue
		}
		src := op.source[i]
		d2 := src.p.Subtract(h.Position).LengthSquared()
		if d2 < best && src.n.Dot(h.Normal) > .9 && visible(src) {
			best = d2
			result = uint16(i)
		}
	}
	return result
}

func (b *tree27) partition(op *compressed27, hits []Hit, n int) int {
	i := len(b.nodes)
	b.nodes = append(b.nodes, split27{})
	lo, hi := hits[0].Position, hits[0].Position
	var mid vec
	for j := range hits {
		p := hits[j].Position
		mid.AddAssign(p)
		lo = matrix.Vec3Min(lo, p)
		hi = matrix.Vec3Max(hi, p)
	}
	inv := scalar(1) / scalar(len(hits))
	mid.ScaleAssign(inv)
	span := hi.Subtract(lo)
	a := axisOf(span)
	if n < 2 || len(hits) < 2 || span[a] < offset {
		best := matrix.FloatMax
		pick := 0
		var rho vec
		for j := range hits {
			d := hits[j].Position.Subtract(mid).LengthSquared()
			if d < best {
				best = d
				pick = j
			}
			rho.AddAssign(hits[j].Albedo)
		}
		h := hits[pick]
		b.nodes[i].id = uint16(len(op.source))
		op.source = append(op.source, source27{h.Position, h.Normal, rho.Scale(inv)})
		return i
	}
	// Split about the mean, assigning slots by sample mass.
	k := 0
	for j := range hits {
		if hits[j].Position[a] < mid[a] {
			hits[k], hits[j] = hits[j], hits[k]
			k++
		}
	}
	if k == 0 || k == len(hits) {
		// Rounding at large world coordinates.
		b.nodes[i].id = uint16(len(op.source))
		h := hits[0]
		op.source = append(op.source, source27{h.Position, h.Normal, h.Albedo})
		return i
	}
	left := min(n-1, max(1, (n*k+len(hits)/2)/len(hits)))
	l := b.partition(op, hits[:k], left)
	r := b.partition(op, hits[k:], n-left)
	b.nodes[i] = split27{axis: a, cut: mid[a], left: l, right: r}
	return i
}

func (op *compressed27) basis(hits []Hit, capacity int) tree27 {
	byKey := make(map[chart27][]Hit)
	var keys []chart27
	count := 0
	for _, h := range hits {
		if h.Instance < 0 {
			continue
		}
		key := chartKey27(h)
		if _, ok := byKey[key]; !ok {
			keys = append(keys, key)
		}
		byKey[key] = append(byKey[key], h)
		count++
	}
	// The zero slot absorbs escapes and missing source charts.
	op.source = make([]source27, 1, capacity+1)
	b := tree27{ranges: make(map[chart27][2]int), roots: make(map[chart27]int), nodes: make([]split27, 0, 2*capacity)}
	slices.SortStableFunc(keys, func(x, y chart27) int { return len(byKey[y]) - len(byKey[x]) })
	remaining := capacity
	for i, key := range keys {
		if remaining == 0 {
			break
		}
		g := byKey[key]
		n := max(1, min(remaining-(len(keys)-i-1), (remaining*len(g)+count/2)/count))
		start := len(op.source)
		b.roots[key] = b.partition(op, g, n)
		b.ranges[key] = [2]int{start, len(op.source)}
		remaining -= n
		count -= len(g)
	}
	return b
}

// Only the seed frustum and one sphere depend on the initial view. The
// other spheres retain off-camera surfaces. Later camera queries are
// read-only, including camera cuts.
func (op *compressed27) compile(c Camera, screen Screen, st *Stats) {
	cfg := op.cfg
	if cfg.Spacing <= 0 {
		cfg.Spacing = DefaultConfig().Spacing
	}
	if cfg.Pages <= 0 {
		cfg.Pages = DefaultConfig().Pages
	}
	capacity := min(4096, max(8, cfg.Pages*4))
	budget := min(1536, max(4, cfg.Pages*2))
	op.pitch = cfg.Spacing
	op.heads = make([]int32, capacity*2)
	op.receiver = make([]response27, 0, capacity)
	add := func(h Hit) {
		if h.Instance < 0 || len(op.receiver) == capacity {
			return
		}
		key, _, _ := cell(h, op.pitch, false)
		b := int(key.hash() % uint32(len(op.heads)))
		for i := op.heads[b] - 1; i >= 0; i = op.receiver[i].next - 1 {
			r := &op.receiver[i]
			if r.key == key && h.Normal.Dot(r.n) > .8 && matrix.Abs(h.Position.Subtract(r.p).Dot(r.n)) < op.pitch*.25 {
				return
			}
		}
		op.receiver = append(op.receiver, response27{p: h.Position, n: h.Normal, key: key, next: op.heads[b]})
		op.heads[b] = int32(len(op.receiver))
	}
	w, h := min(256, max(8, cfg.Width*2)), min(144, max(4, cfg.Height*2))
	q := Solver{scene: op.scene, cfg: Config{Width: w, Height: h}, view: make([]Hit, w*h)}
	q.discover(c)
	st.Discovery = len(q.view)
	// A deterministic permutation avoids filling the budget in scanline order.
	stride := 1
	for stride < len(q.view) {
		stride <<= 1
	}
	for j := range stride {
		if len(op.receiver) >= capacity/2 {
			break
		}
		k := int(uint32(j)*0x9e3779b9) & (stride - 1)
		if k < len(q.view) {
			add(q.view[k])
		}
	}
	// Project rays from inside major geometry clusters as well as the
	// camera. Use world bounds to spread the discovery budget in proportion
	// to area, so hidden rooms do not have to be rediscovered on camera cuts.
	type anchor struct {
		position   vec
		cumulative scalar
	}
	anchors := make([]anchor, 0, len(op.scene.Instances))
	var mass scalar
	for _, v := range op.scene.Instances {
		p := v.Transform.TransformPoint(v.Mesh.Positions[0])
		lo, hi := p, p
		for _, point := range v.Mesh.Positions[1:] {
			p = v.Transform.TransformPoint(point)
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
		d := hi.Subtract(lo)
		area := d[0]*d[1] + d[1]*d[2] + d[0]*d[2]
		if area <= 0 {
			continue
		}
		mass += area
		anchors = append(anchors, anchor{lo.Add(hi).Scale(.5), mass})
	}
	sphere := make([]Hit, capacity*3)
	parallel(len(sphere), func(i int) {
		y := 1 - 2*unit(hash(uint32(i)+911))
		origin := c.Eye
		if i%3 != 0 && len(anchors) > 0 {
			p := mass * unit(hash(uint32(i)+108355))
			k, _ := slices.BinarySearchFunc(anchors, p, func(a anchor, x scalar) int {
				if a.cumulative < x {
					return -1
				}
				if a.cumulative > x {
					return 1
				}
				return 0
			})
			origin = anchors[min(k, len(anchors)-1)].position
		}
		r := matrix.Sqrt(1 - y*y)
		a := unit(uint32(i)*0x9e3779b9) * 2 * math.Pi
		hit, ok := op.scene.Trace(origin, vec{r * matrix.Cos(a), y, r * matrix.Sin(a)}, matrix.FloatMax)
		if !ok {
			hit.Instance = -1
		}
		sphere[i] = hit
	})
	st.Discovery += len(sphere)
	for _, h := range sphere {
		add(h)
	}
	for _, h := range q.view {
		add(h)
	}
	const pilot = 12
	training := make([]Hit, len(op.receiver)*pilot)
	parallel(len(op.receiver), func(i int) {
		r := &op.receiver[i]
		start := r.p.Add(r.n.Scale(offset))
		for j := range pilot {
			d := direction(r.n, hash(uint32(i)), uint32(j))
			x, ok := op.scene.Trace(start, d, matrix.FloatMax)
			if !ok || screen.blocks(start, x.Position) {
				x.Instance = -1
			}
			training[i*pilot+j] = x
		}
	})
	st.Fresh = len(training)
	b := op.basis(training, budget)
	for _, h := range training {
		add(h)
	}
	st.Parents = len(op.source) - 1
	op.direct = make([]vec, len(op.source))
	op.outgoing = make([]vec, len(op.source))
	op.first = make([]uint16, len(op.receiver)*first27)
	op.suffix = make([]suffix27, st.Parents*tail27)
	// First-hit taps are 16-bit source IDs. Escapes remain zero and still
	// count against the original sample denominator.
	lost := make([]int, len(op.receiver)+st.Parents)
	checks := make([]int, len(lost))
	parallel(len(op.receiver), func(i int) {
		r := &op.receiver[i]
		start := r.p.Add(r.n.Scale(offset))
		seed := hash(uint32(i))
		for j := range first27 {
			var hit Hit
			if i*pilot < len(training) && j < pilot {
				hit = training[i*pilot+j]
				if hit.Instance < 0 {
					continue
				}
			} else {
				d := direction(r.n, seed, uint32(j))
				h, ok := op.scene.Trace(start, d, matrix.FloatMax)
				if !ok || screen.blocks(start, h.Position) {
					continue
				}
				hit = h
			}
			id := b.connect(op, hit, screen, &checks[i])
			if id == 0 {
				lost[i]++
			}
			op.first[i*first27+j] = id
		}
	})
	st.Fresh = len(op.first)
	launches := make([]int, st.Parents)
	parallel(st.Parents, func(i int) {
		s := &op.source[i+1]
		for j := range paths27 {
			weight := vec{1, 1, 1}
			p, n := s.p, s.n
			for k := range depth - 1 {
				start := p.Add(n.Scale(offset))
				seed := hash(uint32(i) + uint32(k)*0x91e10da5)
				seq := uint32(j)
				if k > 0 {
					seq = hash(seq + seed)
				}
				d := direction(n, seed, seq)
				hit, ok := op.scene.Trace(start, d, matrix.FloatMax)
				launches[i]++
				if !ok || screen.blocks(start, hit.Position) {
					break
				}
				weight = weight.Multiply(hit.Albedo)
				id := b.connect(op, hit, screen, &checks[len(op.receiver)+i])
				if id == 0 {
					lost[len(op.receiver)+i]++
				}
				e := &op.suffix[i*tail27+j*(depth-1)+k]
				e.id = id
				for c := range 3 {
					e.weight[c] = uint16(min(1, max(0, weight[c])) * 65535)
				}
				p, n = hit.Position, hit.Normal
			}
		}
	})
	for _, v := range launches {
		st.Fresh += v
	}
	for _, v := range lost {
		st.Unmapped += v
	}
	for _, v := range checks {
		st.Discovery += v
	}
	op.bytes = int(unsafe.Sizeof(*op)) + size(op.receiver) + size(op.heads) + size(op.first) + size(op.source) + size(op.suffix) + size(op.direct) + size(op.outgoing)
}

func (op *compressed27) Lookup(h Hit) (vec, bool) {
	if !op.built {
		return vec{}, false
	}
	key, x, y := cell(h, op.pitch, false)
	u, v := floor(x), floor(y)
	var sum vec
	var total scalar
	for j := v - 1; j <= v+1; j++ {
		for i := u - 1; i <= u+1; i++ {
			key.u, key.v = i, j
			b := int(key.hash() % uint32(len(op.heads)))
			for idx := op.heads[b] - 1; idx >= 0; idx = op.receiver[idx].next - 1 {
				p := &op.receiver[idx]
				if p.key != key {
					continue
				}
				cosine := p.n.Dot(h.Normal)
				if cosine < .68 {
					continue
				}
				d := p.p.Subtract(h.Position)
				if matrix.Abs(d.Dot(h.Normal)) > op.pitch*.35 {
					continue
				}
				w := scalar(1) / (1 + d.LengthSquared()*4/(op.pitch*op.pitch))
				w *= cosine * cosine
				sum.AddAssign(p.indirect.Scale(w))
				total += w
			}
		}
	}
	if total == 0 {
		// Nearest compatible support for low-density or tilted surfaces.
		// Sub-cell visibility boundaries can still mix at display time.
		best := op.pitch * op.pitch * 16
		for j := range op.receiver {
			p := &op.receiver[j]
			if p.key.instance != int32(h.Instance) || p.n.Dot(h.Normal) < .72 {
				continue
			}
			d := p.p.Subtract(h.Position)
			gap := d.LengthSquared()
			if gap >= best || matrix.Abs(d.Dot(h.Normal)) > op.pitch*.27 {
				continue
			}
			best = gap
			sum = p.indirect
			total = 1
		}
		if total == 0 {
			return vec{}, false
		}
	}
	return sum.Scale(1 / total).Multiply(h.Albedo), true
}
