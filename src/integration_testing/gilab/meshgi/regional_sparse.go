package meshgi

import "math"

// Start with one mean for the entire lamp region. Spend each correction
// splitting the box with the largest reducible RGB squared error. Encode
// the corrected children as absolute means, avoiding signed cancellation.
// Keep an exact support bit per node when the grid contains dark nodes.
// Support at grid vertices alone does not certify a query across a wall.
type regionalBox struct {
	lo, hi           [3]int
	axis, cut, child int
	mean             vec
	gain             scalar
}

// Evaluate all axis planes by accumulating one histogram per axis.
// Dark vertices use the implicit zero in the support map and contribute
// neither to the mean nor to the squared error of a box.
func (b *regionalBox) fit(values []vec, dims [3]int, masked bool) {
	type bin struct {
		sum vec
		n   int
	}
	var planes [3][32]bin
	var total bin
	for z := b.lo[2]; z < b.hi[2]; z++ {
		for y := b.lo[1]; y < b.hi[1]; y++ {
			row := (z*dims[1] + y) * dims[0]
			for x := b.lo[0]; x < b.hi[0]; x++ {
				v := values[row+x]
				if masked && v == (vec{}) {
					continue
				}
				total.n++
				total.sum.AddAssign(v)
				for axis, k := range [3]int{x, y, z} {
					p := &planes[axis][k]
					p.n++
					p.sum.AddAssign(v)
				}
			}
		}
	}
	if total.n == 0 {
		return
	}
	b.mean = total.sum.Scale(1 / scalar(total.n))
	for axis := range dims {
		var left bin
		for k := b.lo[axis]; k+1 < b.hi[axis]; k++ {
			p := planes[axis][k]
			left.n += p.n
			left.sum.AddAssign(p.sum)
			if left.n == 0 || left.n == total.n {
				continue
			}
			// Between-group sum of squares, obtained without summing
			// squared samples or subtracting two nearly equal costs.
			d := left.sum.Subtract(b.mean.Scale(scalar(left.n)))
			gain := d.LengthSquared() * scalar(total.n) / scalar(left.n*(total.n-left.n))
			if gain > b.gain {
				b.gain, b.axis, b.cut = gain, axis, k+1
			}
		}
	}
}

// Low 23 bits per word hold an RGB666E5 leaf. Round down so that packing
// cannot raise a channel above the largest trained value in that leaf.
func regionalSparseColor(v vec) uint32 {
	_, e := math.Frexp(float64(max(v[0], v[1], v[2])))
	e = min(16, max(-15, e))
	scale := scalar(math.Ldexp(1, 6-e))
	p := uint32(e+15) << 18
	for k, x := range v {
		p |= uint32(min(63, x*scale)) << (6 * k)
	}
	return p
}

func regionalSparse(values []vec, dims [3]int, budget int) []uint32 {
	if budget < 1 || min(dims[0], dims[1], dims[2]) < 1 || max(dims[0], dims[1], dims[2]) > 32 || len(values) != dims[0]*dims[1]*dims[2] {
		panic("invalid sparse lamp grid")
	}
	code := make([]uint32, budget)
	if budget >= len(values) {
		for i, v := range values {
			code[i] = sharedPack(v)
		}
		return code
	}
	words := code
	mask := (len(values) + 31) / 32
	if budget > mask {
		for _, v := range values {
			if v == (vec{}) {
				words = code[mask:]
				for i, u := range values {
					if u != (vec{}) {
						code[i/32] |= 1 << (i % 32)
					}
				}
				code[budget-1] = 1 << 31
				break
			}
		}
	}
	// A split descriptor occupies nine bits. Encode the absolute
	// plane rank and the left leaf count in mixed radix.
	planes := dims[0] + dims[1] + dims[2] - 3
	limit := min(len(words), 256, 1+512/planes)
	var local [63]regionalBox
	nodes := local[:]
	if limit > 32 {
		nodes = make([]regionalBox, 2*limit-1)
	}
	masked := len(words) != budget
	nodes[0].hi = dims
	nodes[0].fit(values, dims, masked)
	leaves := 1
	for leaves < limit {
		best := -1
		var gain scalar
		for i := range 2*leaves - 1 {
			if nodes[i].gain > gain {
				best, gain = i, nodes[i].gain
			}
		}
		if best < 0 {
			break
		}
		b := &nodes[best]
		b.gain = 0
		b.child = 2*leaves - 1
		l, r := &nodes[b.child], &nodes[b.child+1]
		l.lo, l.hi, r.lo, r.hi = b.lo, b.hi, b.lo, b.hi
		l.hi[b.axis], r.lo[b.axis] = b.cut, b.cut
		l.fit(values, dims, masked)
		r.fit(values, dims, masked)
		leaves++
	}
	// Emit preorder split descriptors and left-to-right leaf values
	// in parallel streams. The last descriptor slot holds the header.
	words[len(words)-1] |= uint32(leaves-1) << 23
	var split, leaf int
	var emit func(int)
	emit = func(i int) {
		b := &nodes[i]
		if b.child == 0 {
			words[leaf] |= regionalSparseColor(b.mean)
			leaf++
			return
		}
		pos, first := split, leaf
		split++
		emit(b.child)
		rank := b.cut - 1
		for k := range b.axis {
			rank += dims[k] - 1
		}
		words[pos] |= uint32(rank*(leaves-1)+leaf-first-1) << 23
		emit(b.child + 1)
	}
	emit(0)
	return code
}

func regionalSparseVertex(code []uint32, dims, xyz [3]int) vec {
	i := xyz[0] + dims[0]*(xyz[1]+dims[1]*xyz[2])
	n := dims[0] * dims[1] * dims[2]
	if len(code) >= n {
		return sharedUnpack(code[i])
	}
	header := code[len(code)-1]
	if header>>31 != 0 {
		if code[i/32]&(1<<(i%32)) == 0 {
			return vec{}
		}
		code = code[(n+31)/32:]
	}
	stride := int((header >> 23) & 255)
	split, leaf, count := 0, 0, stride+1
	for count > 1 {
		d := int(code[split] >> 23)
		rank, left := d/stride, d%stride+1
		axis := 0
		for rank >= dims[axis]-1 {
			rank -= dims[axis] - 1
			axis++
		}
		if xyz[axis] <= rank {
			count = left
			split++
		} else {
			count -= left
			leaf += left
			split += left
		}
	}
	v := code[leaf]
	scale := scalar(math.Ldexp(1, int((v>>18)&31)-21))
	return vec{scalar(v&63) * scale, scalar((v>>6)&63) * scale, scalar((v>>12)&63) * scale}
}

func regionalSparseAt(code []uint32, dims [3]int, uvw vec) vec {
	var low [3]int
	var frac vec
	for k, v := range uvw {
		x := max(0, min(1, v)) * scalar(dims[k]-1)
		low[k] = int(x)
		frac[k] = x - scalar(low[k])
	}
	var sum vec
	for corner := range 8 {
		xyz, w := low, scalar(1)
		for k, x := range frac {
			if corner&(1<<k) != 0 {
				xyz[k]++
				w *= x
			} else {
				w *= 1 - x
			}
		}
		if w > 0 {
			sum.AddAssign(regionalSparseVertex(code, dims, xyz).Scale(w))
		}
	}
	return sum
}
