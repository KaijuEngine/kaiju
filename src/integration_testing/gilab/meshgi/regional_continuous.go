package meshgi

import "kaijuengine.com/matrix"

// Compress a continuous piecewise-trilinear unit-lamp field independently
// at one oriented receiver. Keep the original knot positions and exact
// zeros. Chart selection and visibility across boundaries belong upstream.
//
// The 144-knot short format stores a shared chromaticity at the brightest
// centroid, six square-root luminance ratios and 3 bits per knot. The
// larger format spends 14 words on independent RGB centroids and uses
// 4 bits per knot. Index zero is reserved for black in either format.
func regionalContinuous(values []vec, dims [3]int, budget int) []uint32 {
	n := len(values)
	if n == 0 || n != dims[0]*dims[1]*dims[2] || budget <= 0 {
		panic("invalid continuous field")
	}
	code := make([]uint32, budget)
	if budget >= n {
		for i, v := range values {
			code[i] = sharedPack(v)
		}
		return code
	}
	colors := 7
	if budget*32 >= 14*32+4*n {
		colors = 14
	} else if budget*32 < 80+3*n {
		panic("continuous field exceeds knot capacity")
	}

	// Greedily bisect the bucket with the largest squared error at its
	// mean. Fit in linear space so averaging preserves integrated samples
	// before quantization. The long format can also split by channel when
	// distinct colors have similar luminance.
	var labels [144]uint8
	ids := labels[:]
	if n > len(ids) {
		ids = make([]uint8, n)
	}
	var count [15]int
	var sums, mean [15]vec
	for i, v := range values {
		if v != (vec{}) {
			ids[i] = 1
			sums[1].AddAssign(v)
			count[1]++
		}
	}
	if count[1] == 0 {
		return code
	}
	for k := 1; ; k++ {
		for j := 1; j <= k; j++ {
			mean[j] = sums[j].Scale(1 / scalar(count[j]))
		}
		if k == colors {
			break
		}
		var variance [15][4]scalar
		for i, v := range values {
			id := ids[i]
			diff := v.Subtract(mean[id])
			y := luminance(diff)
			variance[id][3] += y * y
			if colors == 14 {
				for axis, x := range diff {
					variance[id][axis] += .0625 * x * x
				}
			}
		}
		var worst scalar
		var bucket, axis int
		for j := 1; j <= k; j++ {
			if count[j] > 1 {
				for a, e := range variance[j] {
					if e > worst {
						worst, bucket, axis = e, j, a
					}
				}
			}
		}
		if worst == 0 {
			break
		}
		// Accumulate both children directly. Subtraction can erase a
		// small response next to a high-intensity outlier.
		count[bucket], sums[bucket] = 0, vec{}
		for i, v := range values {
			if int(ids[i]) != bucket {
				continue
			}
			delta := v.Subtract(mean[bucket])
			if axis == 3 && luminance(delta) > 0 || axis < 3 && delta[axis] > 0 {
				ids[i] = uint8(k + 1)
			}
			count[ids[i]]++
			sums[ids[i]].AddAssign(v)
		}
		if count[bucket] == 0 || count[k+1] == 0 {
			// Identical inputs may differ slightly from their arithmetic
			// mean. Undo this last split.
			for i := range values {
				if ids[i] == uint8(k+1) {
					ids[i] = uint8(bucket)
				}
			}
			break
		}
	}
	if colors == 14 {
		for j := 1; j <= 14; j++ {
			code[j-1] = sharedPack(mean[j])
		}
		for i := range values {
			code[14+i/8] |= uint32(ids[i]) << (4 * (i % 8))
		}
		return code
	}
	var sum vec
	peak := 1
	for j := 1; j <= 7; j++ {
		if luminance(mean[j]) > luminance(mean[peak]) {
			peak = j
		}
	}
	for _, v := range values {
		sum.AddAssign(v)
	}
	mean[7], mean[peak] = mean[peak], mean[7]
	y := luminance(mean[7])
	if y == 0 {
		return code
	}
	code[0] = sharedPack(sum.Scale(y / luminance(sum)))
	for j := 1; j < 7; j++ {
		ratio := matrix.Sqrt(luminance(mean[j]) / y)
		code[1+(j-1)/4] |= uint32(255*ratio+.5) << (8 * ((j - 1) % 4))
	}
	for i := range values {
		id := uint32(ids[i])
		if id == uint32(peak) {
			id = 7
		} else if id == 7 {
			id = uint32(peak)
		}
		bit := 80 + 3*i
		word, shift := bit/32, bit%32
		code[word] |= id << shift
		if shift > 29 {
			code[word+1] |= id >> (32 - shift)
		}
	}
	return code
}

func regionalContinuousKnot(code []uint32, n, i int) vec {
	if len(code) >= n {
		return sharedUnpack(code[i])
	}
	if len(code)*32 >= 14*32+4*n {
		id := code[14+i/8] >> (4 * (i % 8)) & 15
		if id == 0 {
			return vec{}
		}
		return sharedUnpack(code[id-1])
	}
	bit := 80 + 3*i
	word, shift := bit/32, bit%32
	id := code[word] >> shift
	if shift > 29 {
		id |= code[word+1] << (32 - shift)
	}
	id &= 7
	if id == 0 {
		return vec{}
	}
	v := sharedUnpack(code[0])
	if id == 7 {
		return v
	}
	s := scalar(code[1+(id-1)/4]>>(8*((id-1)%4))&255) / 255
	return v.Scale(s * s)
}

func regionalContinuousAt(code []uint32, dims [3]int, uvw vec) vec {
	stride := [3]int{1, dims[0], dims[0] * dims[1]}
	n := stride[2] * dims[2]
	var base int
	var frac vec
	for k, u := range uvw {
		x := max(0, min(1, u)) * scalar(dims[k]-1)
		cell := int(x)
		base += cell * stride[k]
		frac[k] = x - scalar(cell)
	}
	var sum vec
	for j := range 8 {
		w, i := scalar(1), base
		for k, a := range frac {
			if j&(1<<k) == 0 {
				w *= 1 - a
			} else {
				w *= a
				i += stride[k]
			}
		}
		if w > 0 {
			sum.AddAssign(regionalContinuousKnot(code, n, i).Scale(w))
		}
	}
	return sum
}
