package decoders

// stbvorbis_decode.go — the decode path of the stb_vorbis port: residue
// decoding, the inverse MDCT, floor synthesis, packet decode and the setup
// parser (start_decoder). See stbvorbis.go for the port's deviation list.

import (
	"bytes"
	"math"
	"sort"
)

// predict_point mirrors the C predict_point.
func predict_point(x, x0, x1, y0, y1 int) int {
	dy := y1 - y0
	adx := x1 - x0
	// @OPTIMIZE: force int division to round in the right direction... is
	// this necessary on x86?
	err := iabs(dy) * (x - x0)
	off := err / adx
	if dy < 0 {
		return y0 - off
	}
	return y0 + off
}

// draw_line mirrors the C draw_line (LINE_OP(a,b) is `a *= b` with
// STB_VORBIS_NO_DEFER_FLOOR undefined; STB_VORBIS_DIVIDE_TABLE is undefined).
func draw_line(output []float32, x0, y0, x1, y1, n int) {
	dy := y1 - y0
	adx := x1 - x0
	ady := iabs(dy)
	base := 0
	x, y := x0, y0
	err := 0
	sy := 0

	base = dy / adx
	if dy < 0 {
		sy = base - 1
	} else {
		sy = base + 1
	}
	ady -= iabs(base) * adx
	if x1 > n {
		x1 = n
	}
	if x < x1 {
		output[x] *= inverse_db_table[y&255]
		for x++; x < x1; x++ {
			err += ady
			if err >= adx {
				err -= adx
				y += sy
			} else {
				y += base
			}
			output[x] *= inverse_db_table[y&255]
		}
	}
}

// residue_decode mirrors the C residue_decode.
func residue_decode(f *StbVorbis, book *Codebook, target []float32, offset int, n int, rtype int) int {
	if rtype == 0 {
		step := n / book.dimensions
		for k := 0; k < step; k++ {
			if codebook_decode_step(f, book, target[offset+k:], n-offset-k, step) == 0 {
				return 0
			}
		}
	} else {
		for k := 0; k < n; {
			if codebook_decode(f, book, target[offset:], n-k) == 0 {
				return 0
			}
			k += book.dimensions
			offset += book.dimensions
		}
	}
	return 1
}

// decode_residue mirrors the C decode_residue. n is 1/2 of the blocksize
// (specification: "Correct per-vector decode length is [n]/2"). The C's
// `goto done` sites become labeled breaks; the temp_block_array part_classdata
// becomes [][]uint8 (per channel, part_read entries of the classdata rows).
func decode_residue(f *StbVorbis, residue_buffers [][]float32, ch int, n int, rn int, do_not_decode []bool) {
	r := &f.residue_config[rn]
	rtype := int(f.residue_types[rn])
	c := int(r.classbook)
	classwords := f.codebooks[c].dimensions
	var actual_size uint32
	if rtype == 2 {
		actual_size = uint32(n * 2)
	} else {
		actual_size = uint32(n)
	}
	limit_r_begin := r.begin
	if r.begin >= actual_size {
		limit_r_begin = actual_size
	}
	limit_r_end := r.end
	if r.end >= actual_size {
		limit_r_end = actual_size
	}
	n_read := int(limit_r_end - limit_r_begin)
	part_read := n_read / int(r.part_size)
	part_classdata := make([][][]uint8, f.channels)
	for i := range part_classdata {
		part_classdata[i] = make([][]uint8, part_read)
	}

	for i := 0; i < ch; i++ {
		if !do_not_decode[i] {
			for j := 0; j < n; j++ {
				residue_buffers[i][j] = 0
			}
		}
	}

	if rtype == 2 && ch != 1 {
		j := 0
		for j = 0; j < ch; j++ {
			if !do_not_decode[j] {
				break
			}
		}
		if j == ch {
			return // goto done
		}

	passLoop:
		for pass := 0; pass < 8; pass++ {
			pcount, class_set := 0, 0
			if ch == 2 {
				for pcount < part_read {
					z := int(r.begin + uint32(pcount)*r.part_size)
					c_inter := z & 1
					p_inter := z >> 1
					if pass == 0 {
						cb := &f.codebooks[r.classbook]
						q := decode(f, cb)
						if q == EOP {
							break passLoop
						}
						part_classdata[0][class_set] = r.classdata[q]
					}
					i := 0
					for i = 0; i < classwords && pcount < part_read; i, pcount = i+1, pcount+1 {
						z := int(r.begin + uint32(pcount)*r.part_size)
						cc := int(part_classdata[0][class_set][i])
						b := int(r.residue_books[cc][pass])
						if b >= 0 {
							book := &f.codebooks[b]
							// (the DIVIDES_IN_CODEBOOK branch is identical)
							if codebook_decode_deinterleave_repeat(f, book, residue_buffers, ch, &c_inter, &p_inter, n, int(r.part_size)) == 0 {
								break passLoop
							}
						} else {
							z += int(r.part_size)
							c_inter = z & 1
							p_inter = z >> 1
						}
					}
					class_set++
				}
			} else if ch > 2 {
				for pcount < part_read {
					z := int(r.begin + uint32(pcount)*r.part_size)
					c_inter := z % ch
					p_inter := z / ch
					if pass == 0 {
						cb := &f.codebooks[r.classbook]
						q := decode(f, cb)
						if q == EOP {
							break passLoop
						}
						part_classdata[0][class_set] = r.classdata[q]
					}
					i := 0
					for i = 0; i < classwords && pcount < part_read; i, pcount = i+1, pcount+1 {
						z := int(r.begin + uint32(pcount)*r.part_size)
						cc := int(part_classdata[0][class_set][i])
						b := int(r.residue_books[cc][pass])
						if b >= 0 {
							book := &f.codebooks[b]
							if codebook_decode_deinterleave_repeat(f, book, residue_buffers, ch, &c_inter, &p_inter, n, int(r.part_size)) == 0 {
								break passLoop
							}
						} else {
							z += int(r.part_size)
							c_inter = z % ch
							p_inter = z / ch
						}
					}
					class_set++
				}
			}
		}
		return // goto done
	}

passLoopGen:
	for pass := 0; pass < 8; pass++ {
		pcount, class_set := 0, 0
		for pcount < part_read {
			if pass == 0 {
				for j := 0; j < ch; j++ {
					if !do_not_decode[j] {
						cb := &f.codebooks[r.classbook]
						temp := decode(f, cb)
						if temp == EOP {
							break passLoopGen
						}
						part_classdata[j][class_set] = r.classdata[temp]
					}
				}
			}
			i := 0
			for i = 0; i < classwords && pcount < part_read; i, pcount = i+1, pcount+1 {
				for j := 0; j < ch; j++ {
					if !do_not_decode[j] {
						cc := int(part_classdata[j][class_set][i])
						b := int(r.residue_books[cc][pass])
						if b >= 0 {
							target := residue_buffers[j]
							offset := int(r.begin + uint32(pcount)*r.part_size)
							pn := int(r.part_size)
							book := &f.codebooks[b]
							if residue_decode(f, book, target, offset, pn, rtype) == 0 {
								break passLoopGen
							}
						}
					}
				}
			}
			class_set++
		}
	}
	// done: (temp_free / temp_alloc_restore are no-ops in the Go port)
}

// ---------------------------------------------------------------------------
// Inverse MDCT ("The use of multirate filter banks for coding of high quality
// digital audio"). The C's float* walks (including negative indexing) become
// int offsets into the buffer slices.
// ---------------------------------------------------------------------------

func imdct_step3_iter0_loop(n int, e []float32, i_off int, k_off int, A []float32) {
	ee0 := i_off
	ee2 := ee0 + k_off
	a := 0

	for i := n >> 2; i > 0; i-- {
		var k00_20, k01_21 float32
		k00_20 = e[ee0+0] - e[ee2+0]
		k01_21 = e[ee0-1] - e[ee2-1]
		e[ee0+0] += e[ee2+0]
		e[ee0-1] += e[ee2-1]
		e[ee2+0] = k00_20*A[a+0] - k01_21*A[a+1]
		e[ee2-1] = k01_21*A[a+0] + k00_20*A[a+1]
		a += 8

		k00_20 = e[ee0-2] - e[ee2-2]
		k01_21 = e[ee0-3] - e[ee2-3]
		e[ee0-2] += e[ee2-2]
		e[ee0-3] += e[ee2-3]
		e[ee2-2] = k00_20*A[a+0] - k01_21*A[a+1]
		e[ee2-3] = k01_21*A[a+0] + k00_20*A[a+1]
		a += 8

		k00_20 = e[ee0-4] - e[ee2-4]
		k01_21 = e[ee0-5] - e[ee2-5]
		e[ee0-4] += e[ee2-4]
		e[ee0-5] += e[ee2-5]
		e[ee2-4] = k00_20*A[a+0] - k01_21*A[a+1]
		e[ee2-5] = k01_21*A[a+0] + k00_20*A[a+1]
		a += 8

		k00_20 = e[ee0-6] - e[ee2-6]
		k01_21 = e[ee0-7] - e[ee2-7]
		e[ee0-6] += e[ee2-6]
		e[ee0-7] += e[ee2-7]
		e[ee2-6] = k00_20*A[a+0] - k01_21*A[a+1]
		e[ee2-7] = k01_21*A[a+0] + k00_20*A[a+1]
		a += 8
		ee0 -= 8
		ee2 -= 8
	}
}

func imdct_step3_inner_r_loop(lim int, e []float32, d0 int, k_off int, A []float32, k1 int) {
	e0 := d0
	e2 := e0 + k_off
	a := 0

	for i := lim >> 2; i > 0; i-- {
		k00_20 := e[e0-0] - e[e2-0]
		k01_21 := e[e0-1] - e[e2-1]
		e[e0-0] += e[e2-0]
		e[e0-1] += e[e2-1]
		e[e2-0] = (k00_20)*A[a+0] - (k01_21)*A[a+1]
		e[e2-1] = (k01_21)*A[a+0] + (k00_20)*A[a+1]

		a += k1

		k00_20 = e[e0-2] - e[e2-2]
		k01_21 = e[e0-3] - e[e2-3]
		e[e0-2] += e[e2-2]
		e[e0-3] += e[e2-3]
		e[e2-2] = (k00_20)*A[a+0] - (k01_21)*A[a+1]
		e[e2-3] = (k01_21)*A[a+0] + (k00_20)*A[a+1]

		a += k1

		k00_20 = e[e0-4] - e[e2-4]
		k01_21 = e[e0-5] - e[e2-5]
		e[e0-4] += e[e2-4]
		e[e0-5] += e[e2-5]
		e[e2-4] = (k00_20)*A[a+0] - (k01_21)*A[a+1]
		e[e2-5] = (k01_21)*A[a+0] + (k00_20)*A[a+1]

		a += k1

		k00_20 = e[e0-6] - e[e2-6]
		k01_21 = e[e0-7] - e[e2-7]
		e[e0-6] += e[e2-6]
		e[e0-7] += e[e2-7]
		e[e2-6] = (k00_20)*A[a+0] - (k01_21)*A[a+1]
		e[e2-7] = (k01_21)*A[a+0] + (k00_20)*A[a+1]

		e0 -= 8
		e2 -= 8

		a += k1
	}
}

func imdct_step3_inner_s_loop(n int, e []float32, i_off int, k_off int, A []float32, a_off int, k0 int) {
	A0 := A[0]
	A1 := A[0+1]
	A2 := A[0+a_off]
	A3 := A[0+a_off+1]
	A4 := A[0+a_off*2+0]
	A5 := A[0+a_off*2+1]
	A6 := A[0+a_off*3+0]
	A7 := A[0+a_off*3+1]

	ee0 := i_off
	ee2 := ee0 + k_off

	for i := n; i > 0; i-- {
		k00 := e[ee0+0] - e[ee2+0]
		k11 := e[ee0-1] - e[ee2-1]
		e[ee0+0] = e[ee0+0] + e[ee2+0]
		e[ee0-1] = e[ee0-1] + e[ee2-1]
		e[ee2+0] = (k00)*A0 - (k11)*A1
		e[ee2-1] = (k11)*A0 + (k00)*A1

		k00 = e[ee0-2] - e[ee2-2]
		k11 = e[ee0-3] - e[ee2-3]
		e[ee0-2] = e[ee0-2] + e[ee2-2]
		e[ee0-3] = e[ee0-3] + e[ee2-3]
		e[ee2-2] = (k00)*A2 - (k11)*A3
		e[ee2-3] = (k11)*A2 + (k00)*A3

		k00 = e[ee0-4] - e[ee2-4]
		k11 = e[ee0-5] - e[ee2-5]
		e[ee0-4] = e[ee0-4] + e[ee2-4]
		e[ee0-5] = e[ee0-5] + e[ee2-5]
		e[ee2-4] = (k00)*A4 - (k11)*A5
		e[ee2-5] = (k11)*A4 + (k00)*A5

		k00 = e[ee0-6] - e[ee2-6]
		k11 = e[ee0-7] - e[ee2-7]
		e[ee0-6] = e[ee0-6] + e[ee2-6]
		e[ee0-7] = e[ee0-7] + e[ee2-7]
		e[ee2-6] = (k00)*A6 - (k11)*A7
		e[ee2-7] = (k11)*A6 + (k00)*A7

		ee0 -= k0
		ee2 -= k0
	}
}

// iter_54 mirrors the C iter_54; z is the index of the (logically) pointed-at
// element in e.
func iter_54(z []float32, zI int) {
	k00 := z[zI-0] - z[zI-4]
	y0 := z[zI-0] + z[zI-4]
	y2 := z[zI-2] + z[zI-6]
	k22 := z[zI-2] - z[zI-6]

	z[zI-0] = y0 + y2 // z0 + z4 + z2 + z6
	z[zI-2] = y0 - y2 // z0 + z4 - z2 - z6

	// done with y0,y2

	k33 := z[zI-3] - z[zI-7]

	z[zI-4] = k00 + k33 // z0 - z4 + z3 - z7
	z[zI-6] = k00 - k33 // z0 - z4 - z3 + z7

	// done with k33

	k11 := z[zI-1] - z[zI-5]
	y1 := z[zI-1] + z[zI-5]
	y3 := z[zI-3] + z[zI-7]

	z[zI-1] = y1 + y3   // z1 + z5 + z3 + z7
	z[zI-3] = y1 - y3   // z1 + z5 - z3 - z7
	z[zI-5] = k11 - k22 // z1 - z5 + z2 - z6
	z[zI-7] = k11 + k22 // z1 - z5 - z2 + z6
}

func imdct_step3_inner_s_loop_ld654(n int, e []float32, i_off int, A []float32, base_n int) {
	a_off := base_n >> 3
	A2 := A[0+a_off]
	z := i_off
	base := z - 16*n

	for z > base {
		k00 := e[z-0] - e[z-8]
		k11 := e[z-1] - e[z-9]
		e[z-0] = e[z-0] + e[z-8]
		e[z-1] = e[z-1] + e[z-9]
		e[z-8] = k00
		e[z-9] = k11

		k00 = e[z-2] - e[z-10]
		k11 = e[z-3] - e[z-11]
		e[z-2] = e[z-2] + e[z-10]
		e[z-3] = e[z-3] + e[z-11]
		e[z-10] = (k00 + k11) * A2
		e[z-11] = (k11 - k00) * A2

		k00 = e[z-12] - e[z-4] // reverse to avoid a unary negation
		k11 = e[z-5] - e[z-13]
		e[z-4] = e[z-4] + e[z-12]
		e[z-5] = e[z-5] + e[z-13]
		e[z-12] = k11
		e[z-13] = k00

		k00 = e[z-14] - e[z-6] // reverse to avoid a unary negation
		k11 = e[z-7] - e[z-15]
		e[z-6] = e[z-6] + e[z-14]
		e[z-7] = e[z-7] + e[z-15]
		e[z-14] = (k00 + k11) * A2
		e[z-15] = (k00 - k11) * A2

		iter_54(e, z)
		iter_54(e, z-8)
		z -= 16
	}
}

// inverse_mdct mirrors the C inverse_mdct (the optimized kernel; the naive
// variants are #if 0 in the C and omitted).
func inverse_mdct(buffer []float32, n int, f *StbVorbis, blocktype int) {
	n2 := n >> 1
	n4 := n >> 2
	n8 := n >> 3
	buf2 := make([]float32, n2)
	// twiddle factors
	A := f.A[blocktype]

	// merged:
	//   copy and reflect spectral data
	//   step 0
	//
	// note that it turns out that the items added together during this step
	// are, in fact, being added to themselves (as reflected by step 0); so
	// there's a missing 'times 2' here (for adding X to itself), which
	// propagates through linearly to the end, where the numbers are 1/2 too
	// small, and need to be compensated for.
	{
		d := n2 - 2
		aa := 0
		e := 0
		e_stop := n2
		for e != e_stop {
			buf2[d+1] = (buffer[e+0]*A[aa+0] - buffer[e+2]*A[aa+1])
			buf2[d+0] = (buffer[e+0]*A[aa+1] + buffer[e+2]*A[aa+0])
			d -= 2
			aa += 2
			e += 4
		}

		e = n2 - 3
		for d >= 0 {
			buf2[d+1] = (-buffer[e+2]*A[aa+0] - -buffer[e+0]*A[aa+1])
			buf2[d+0] = (-buffer[e+2]*A[aa+1] + -buffer[e+0]*A[aa+0])
			d -= 2
			aa += 2
			e -= 4
		}
	}

	// now we use symbolic names for these, so that we can possibly swap
	// their meaning as we change which operations are in place.
	// u = buffer; v = buf2

	// step 2 (paper output is w, now u)
	// this could be in place, but the data ends up in the wrong place...
	{
		aa := n2 - 8

		e0 := n4
		e1 := 0

		d0 := n4
		d1 := 0

		for aa >= 0 {
			var v40_20, v41_21 float32

			v41_21 = buf2[e0+1] - buf2[e1+1]
			v40_20 = buf2[e0+0] - buf2[e1+0]
			buffer[d0+1] = buf2[e0+1] + buf2[e1+1]
			buffer[d0+0] = buf2[e0+0] + buf2[e1+0]
			buffer[d1+1] = v41_21*A[aa+4] - v40_20*A[aa+5]
			buffer[d1+0] = v40_20*A[aa+4] + v41_21*A[aa+5]

			v41_21 = buf2[e0+3] - buf2[e1+3]
			v40_20 = buf2[e0+2] - buf2[e1+2]
			buffer[d0+3] = buf2[e0+3] + buf2[e1+3]
			buffer[d0+2] = buf2[e0+2] + buf2[e1+2]
			buffer[d1+3] = v41_21*A[aa+0] - v40_20*A[aa+1]
			buffer[d1+2] = v40_20*A[aa+0] + v41_21*A[aa+1]

			aa -= 8

			d0 += 4
			d1 += 4
			e0 += 4
			e1 += 4
		}
	}

	// step 3 (ld = ilog(n) - 1; ilog is off-by-one from normal definitions).
	// The original step3 loop can be nested r inside s or s inside r; two
	// copies switch between them halfway.
	ld := ilog(n) - 1

	// this is iteration 0 of step 3
	imdct_step3_iter0_loop(n>>4, buffer, n2-1-n4*0, -(n >> 3), A)
	imdct_step3_iter0_loop(n>>4, buffer, n2-1-n4*1, -(n >> 3), A)

	// this is iteration 1 of step 3
	imdct_step3_inner_r_loop(n>>5, buffer, n2-1-n8*0, -(n >> 4), A, 16)
	imdct_step3_inner_r_loop(n>>5, buffer, n2-1-n8*1, -(n >> 4), A, 16)
	imdct_step3_inner_r_loop(n>>5, buffer, n2-1-n8*2, -(n >> 4), A, 16)
	imdct_step3_inner_r_loop(n>>5, buffer, n2-1-n8*3, -(n >> 4), A, 16)

	l := 2
	for ; l < (ld-3)>>1; l++ {
		k0 := n >> (l + 2)
		k0_2 := k0 >> 1
		lim := 1 << (l + 1)
		for i := 0; i < lim; i++ {
			imdct_step3_inner_r_loop(n>>(l+4), buffer, n2-1-k0*i, -k0_2, A, 1<<(l+3))
		}
	}

	for ; l < ld-6; l++ {
		k0 := n >> (l + 2)
		k1 := 1 << (l + 3)
		k0_2 := k0 >> 1
		rlim := n >> (l + 6)
		lim := 1 << (l + 1)
		a0 := 0
		i_off := n2 - 1
		for r := rlim; r > 0; r-- {
			imdct_step3_inner_s_loop(lim, buffer, i_off, -k0_2, A[a0:], k1, k0)
			a0 += k1 * 4
			i_off -= 8
		}
	}

	// iterations with count: ld-6,-5,-4 all interleaved together (the big
	// win comes from getting rid of needless flops due to the constants on
	// pass 5 & 4 being all 1 and 0)
	imdct_step3_inner_s_loop_ld654(n>>5, buffer, n2-1, A, n)

	// output is u (buffer)

	// step 4, 5, and 6 — cannot be in-place because of step 5
	{
		bitrev := f.bit_reverse[blocktype]
		bitrevIdx := 0
		// weirdly, I'd have thought reading sequentially and writing
		// erratically would have been better than vice-versa, but in fact
		// that's not what my testing showed.
		d0 := n4 - 4
		d1 := n2 - 4
		for d0 >= 0 {
			k4 := int(bitrev[bitrevIdx+0])
			buf2[d1+3] = buffer[k4+0]
			buf2[d1+2] = buffer[k4+1]
			buf2[d0+3] = buffer[k4+2]
			buf2[d0+2] = buffer[k4+3]

			k4 = int(bitrev[bitrevIdx+1])
			buf2[d1+1] = buffer[k4+0]
			buf2[d1+0] = buffer[k4+1]
			buf2[d0+1] = buffer[k4+2]
			buf2[d0+0] = buffer[k4+3]

			d0 -= 4
			d1 -= 4
			bitrevIdx += 2
		}
	}
	// (paper output is u, now v) — data must be in buf2

	// step 7 (paper output is v, now v) — this is now in place
	{
		C := f.C[blocktype]
		c := 0
		d := 0
		e := n2 - 4

		for d < e {
			var a02, a11, b0, b1, b2, b3 float32

			a02 = buf2[d+0] - buf2[e+2]
			a11 = buf2[d+1] + buf2[e+3]

			b0 = C[c+1]*a02 + C[c+0]*a11
			b1 = C[c+1]*a11 - C[c+0]*a02

			b2 = buf2[d+0] + buf2[e+2]
			b3 = buf2[d+1] - buf2[e+3]

			buf2[d+0] = b2 + b0
			buf2[d+1] = b3 + b1
			buf2[e+2] = b2 - b0
			buf2[e+3] = b1 - b3

			a02 = buf2[d+2] - buf2[e+0]
			a11 = buf2[d+3] + buf2[e+1]

			b0 = C[c+3]*a02 + C[c+2]*a11
			b1 = C[c+3]*a11 - C[c+2]*a02

			b2 = buf2[d+2] + buf2[e+0]
			b3 = buf2[d+3] - buf2[e+1]

			buf2[d+2] = b2 + b0
			buf2[d+3] = b3 + b1
			buf2[e+0] = b2 - b0
			buf2[e+1] = b1 - b3

			c += 4
			d += 4
			e -= 4
		}
	}

	// step 8+decode (paper output is X, now buffer) — this generates pairs
	// of data a la 8 and pushes them directly through the decode kernel
	// (pushing rather than pulling) to avoid having to make another pass
	// later. This cannot POSSIBLY be in place, so we refer to the buffers
	// directly.
	{
		B := f.B[blocktype]
		b := n2 - 8
		e := n2 - 8 // e = buf2 + n2 - 8
		d0 := 0
		d1 := n2 - 4
		d2 := n2
		d3 := n - 4
		for e >= 0 {
			var p0, p1, p2, p3 float32

			p3 = buf2[e+6]*B[b+7] - buf2[e+7]*B[b+6]
			p2 = -buf2[e+6]*B[b+6] - buf2[e+7]*B[b+7]

			buffer[d0+0] = p3
			buffer[d1+3] = -p3
			buffer[d2+0] = p2
			buffer[d3+3] = p2

			p1 = buf2[e+4]*B[b+5] - buf2[e+5]*B[b+4]
			p0 = -buf2[e+4]*B[b+4] - buf2[e+5]*B[b+5]

			buffer[d0+1] = p1
			buffer[d1+2] = -p1
			buffer[d2+1] = p0
			buffer[d3+2] = p0

			p3 = buf2[e+2]*B[b+3] - buf2[e+3]*B[b+2]
			p2 = -buf2[e+2]*B[b+2] - buf2[e+3]*B[b+3]

			buffer[d0+2] = p3
			buffer[d1+1] = -p3
			buffer[d2+2] = p2
			buffer[d3+1] = p2

			p1 = buf2[e+0]*B[b+1] - buf2[e+1]*B[b+0]
			p0 = -buf2[e+0]*B[b+0] - buf2[e+1]*B[b+1]

			buffer[d0+3] = p1
			buffer[d1+0] = -p1
			buffer[d2+3] = p0
			buffer[d3+0] = p0

			b -= 8
			e -= 8
			d0 += 4
			d2 += 4
			d1 -= 4
			d3 -= 4
		}
	}

	// temp_free(f,buf2); temp_alloc_restore(f,save_point) — no-ops (GC)
}

// get_window mirrors the C get_window.
func get_window(f *StbVorbis, length int) []float32 {
	length <<= 1
	if length == f.blocksize_0 {
		return f.window[0]
	}
	if length == f.blocksize_1 {
		return f.window[1]
	}
	return nil
}

// do_floor mirrors the C do_floor (YTYPE is int16 with
// STB_VORBIS_NO_DEFER_FLOOR undefined; the step2_flag parameter is only used
// by the NO_DEFER_FLOOR configuration and is NULL at the only call site).
func do_floor(f *StbVorbis, map_ *Mapping, i int, n int, target []float32, finalY []int16, step2_flag []bool) int {
	n2 := n >> 1
	s := int(map_.chan_[i].mux)
	floor := int(map_.submap_floor[s])
	if f.floor_types[floor] == 0 {
		return stbError(f, VORBIS_invalid_stream)
	}
	g := &f.floor_config[floor].floor1
	lx := 0
	ly := int(finalY[0]) * int(g.floor1_multiplier)
	for q := 1; q < g.values; q++ {
		j := int(g.sorted_order[q])
		if finalY[j] >= 0 {
			hy := int(finalY[j]) * int(g.floor1_multiplier)
			hx := int(g.Xlist[j])
			if lx != hx {
				draw_line(target, lx, ly, hx, hy, n2)
			}
			lx, ly = hx, hy
		}
	}
	if lx < n2 {
		// optimization of: draw_line(target, lx,ly, n,ly, n2);
		for j := lx; j < n2; j++ {
			target[j] *= inverse_db_table[ly&255]
		}
	}
	_ = step2_flag
	return 1
}

// ---------------------------------------------------------------------------
// Packet decode
// ---------------------------------------------------------------------------

// vorbis_decode_initial mirrors the C vorbis_decode_initial (the `retry:`
// label becomes the for loop).
func vorbis_decode_initial(f *StbVorbis, p_left_start *int, p_left_end *int, p_right_start *int, p_right_end *int, mode *int) int {
	var m *Mode
	var i, n, prev, next, window_center int
	f.channel_buffer_start = 0
	f.channel_buffer_end = 0

	for {
		if f.eof {
			return 0
		}
		if maybe_start_packet(f) == 0 {
			return 0
		}
		// check packet type
		if get_bits(f, 1) != 0 {
			if f.push_mode {
				return stbError(f, VORBIS_bad_packet_type)
			}
			for get8_packet(f) != EOP {
			}
			continue // goto retry
		}
		break
	}

	i = int(get_bits(f, ilog(f.mode_count-1)))
	if i == EOP {
		return 0
	}
	if i >= f.mode_count {
		return 0
	}
	*mode = i
	m = &f.mode_config[i]
	if m.blockflag != 0 {
		n = f.blocksize_1
		prev = int(get_bits(f, 1))
		next = int(get_bits(f, 1))
	} else {
		prev, next = 0, 0
		n = f.blocksize_0
	}

	// WINDOWING
	window_center = n >> 1
	if m.blockflag != 0 && prev == 0 {
		*p_left_start = (n - f.blocksize_0) >> 2
		*p_left_end = (n + f.blocksize_0) >> 2
	} else {
		*p_left_start = 0
		*p_left_end = window_center
	}
	if m.blockflag != 0 && next == 0 {
		*p_right_start = (n*3 - f.blocksize_0) >> 2
		*p_right_end = (n*3 + f.blocksize_0) >> 2
	} else {
		*p_right_start = window_center
		*p_right_end = n
	}

	return 1
}

// vorbis_decode_packet_rest mirrors the C vorbis_decode_packet_rest. The C's
// `error:` label (jumped to from the floor decode on INVALID_BITS, and the
// else-branch target) becomes the `decoded` flag.
func vorbis_decode_packet_rest(f *StbVorbis, length *int, m *Mode, left_start int, left_end int, right_start int, right_end int, p_left *int) int {
	var map_ *Mapping
	var i, j, k, n, n2 int
	var zero_channel [256]bool
	var really_zero_channel [256]bool

	// WINDOWING
	n = f.blocksize[m.blockflag]
	map_ = &f.mapping[m.mapping]

	// FLOORS
	n2 = n >> 1

	for i = 0; i < f.channels; i++ {
		s := int(map_.chan_[i].mux)
		floor := int(map_.submap_floor[s])
		zero_channel[i] = false
		if f.floor_types[floor] == 0 {
			return stbError(f, VORBIS_invalid_stream)
		}
		g := &f.floor_config[floor].floor1
		decoded := false
		if get_bits(f, 1) != 0 {
			var step2_flag [256]bool
			var range_list = [4]int{256, 128, 86, 64}
			rng := range_list[g.floor1_multiplier-1]
			offset := 2
			finalY := f.finalY[i]
			finalY[0] = int16(get_bits(f, ilog(rng)-1))
			finalY[1] = int16(get_bits(f, ilog(rng)-1))
			valid := true
			for j = 0; j < int(g.partitions); j++ {
				pclass := int(g.partition_class_list[j])
				cdim := int(g.class_dimensions[pclass])
				cbits := int(g.class_subclasses[pclass])
				csub := (1 << uint(cbits)) - 1
				cval := 0
				if cbits != 0 {
					c := &f.codebooks[g.class_masterbooks[pclass]]
					cval = decode(f, c)
				}
				for k = 0; k < cdim; k++ {
					book := int(g.subclass_books[pclass][cval&csub])
					cval >>= uint(cbits)
					if book >= 0 {
						c := &f.codebooks[book]
						temp := decode(f, c)
						finalY[offset] = int16(temp)
						offset++
					} else {
						finalY[offset] = 0
						offset++
					}
				}
			}
			if f.valid_bits == INVALID_BITS {
				valid = false // behavior according to spec (goto error)
			}
			if valid {
				step2_flag[0] = true
				step2_flag[1] = true
				for j = 2; j < g.values; j++ {
					low := int(g.neighbors[j][0])
					high := int(g.neighbors[j][1])
					// neighbors(g->Xlist, j, &low, &high);
					pred := predict_point(int(g.Xlist[j]), int(g.Xlist[low]), int(g.Xlist[high]), int(finalY[low]), int(finalY[high]))
					val := int(finalY[j])
					highroom := rng - pred
					lowroom := pred
					var room int
					if highroom < lowroom {
						room = highroom * 2
					} else {
						room = lowroom * 2
					}
					if val != 0 {
						step2_flag[low] = true
						step2_flag[high] = true
						step2_flag[j] = true
						if val >= room {
							if highroom > lowroom {
								finalY[j] = int16(val - lowroom + pred)
							} else {
								finalY[j] = int16(pred - val + highroom - 1)
							}
						} else {
							if val&1 != 0 {
								finalY[j] = int16(pred - ((val + 1) >> 1))
							} else {
								finalY[j] = int16(pred + (val >> 1))
							}
						}
					} else {
						step2_flag[j] = false
						finalY[j] = int16(pred)
					}
				}

				// (STB_VORBIS_NO_DEFER_FLOOR is undefined) defer final floor
				// computation until _after_ residue
				for j = 0; j < g.values; j++ {
					if !step2_flag[j] {
						finalY[j] = -1
					}
				}
				decoded = true
			}
		}
		if !decoded {
			zero_channel[i] = true // error: label / else branch
		}
		// So we just defer everything else to later

		// at this point we've decoded the floor into buffer
	}
	// at this point we've decoded all floors

	// re-enable coupled channels if necessary
	copy(really_zero_channel[:f.channels], zero_channel[:f.channels])
	for i = 0; i < int(map_.coupling_steps); i++ {
		if !zero_channel[map_.chan_[i].magnitude] || !zero_channel[map_.chan_[i].angle] {
			zero_channel[map_.chan_[i].magnitude] = false
			zero_channel[map_.chan_[i].angle] = false
		}
	}

	// RESIDUE DECODE
	for i = 0; i < int(map_.submaps); i++ {
		var residue_buffers [STB_VORBIS_MAX_CHANNELS][]float32
		var do_not_decode [256]bool
		ch := 0
		for j = 0; j < f.channels; j++ {
			if int(map_.chan_[j].mux) == i {
				if zero_channel[j] {
					do_not_decode[ch] = true
					residue_buffers[ch] = nil
				} else {
					do_not_decode[ch] = false
					residue_buffers[ch] = f.channel_buffers[j]
				}
				ch++
			}
		}
		r := int(map_.submap_residue[i])
		decode_residue(f, residue_buffers[:ch], ch, n2, r, do_not_decode[:])
	}

	// INVERSE COUPLING
	for i = int(map_.coupling_steps) - 1; i >= 0; i-- {
		n2 := n >> 1
		m := f.channel_buffers[map_.chan_[i].magnitude]
		a := f.channel_buffers[map_.chan_[i].angle]
		for j = 0; j < n2; j++ {
			var a2, m2 float32
			if m[j] > 0 {
				if a[j] > 0 {
					m2 = m[j]
					a2 = m[j] - a[j]
				} else {
					a2 = m[j]
					m2 = m[j] + a[j]
				}
			} else {
				if a[j] > 0 {
					m2 = m[j]
					a2 = m[j] + a[j]
				} else {
					a2 = m[j]
					m2 = m[j] - a[j]
				}
			}
			m[j] = m2
			a[j] = a2
		}
	}

	// finish decoding the floors (STB_VORBIS_NO_DEFER_FLOOR is undefined)
	for i = 0; i < f.channels; i++ {
		if really_zero_channel[i] {
			for j := 0; j < n2; j++ {
				f.channel_buffers[i][j] = 0
			}
		} else {
			do_floor(f, map_, i, n, f.channel_buffers[i], f.finalY[i], nil)
		}
	}

	// INVERSE MDCT
	for i = 0; i < f.channels; i++ {
		inverse_mdct(f.channel_buffers[i], n, f, int(m.blockflag))
	}

	// this shouldn't be necessary, unless we exited on an error
	// and want to flush to get to the next packet
	flush_packet(f)

	if f.first_decode {
		// assume we start so first non-discarded sample is sample 0
		// this isn't to spec, but spec would require us to read ahead
		// and decode the size of all current frames--could be done,
		// but presumably it's not a commonly used feature
		f.current_loc = uint32(-n2) // start of first frame is positioned for discard
		// we might have to discard samples "from" the next frame too,
		// if we're lapping a large block then a small at the start?
		f.discard_samples_deferred = n - right_end
		f.current_loc_valid = true
		f.first_decode = false
	} else if f.discard_samples_deferred != 0 {
		if f.discard_samples_deferred >= right_start-left_start {
			f.discard_samples_deferred -= right_start - left_start
			left_start = right_start
			*p_left = left_start
		} else {
			left_start += f.discard_samples_deferred
			*p_left = left_start
			f.discard_samples_deferred = 0
		}
	} else if f.previous_length == 0 && f.current_loc_valid {
		// we're recovering from a seek... that means we're going to discard
		// the samples from this packet even though we know our position from
		// the last page header, so we need to update the position based on
		// the discarded samples here
		// but wait, the code below is going to add this in itself even
		// on a discard, so we don't need to do it here...
	}

	// check if we have ogg information about the sample # for this packet
	if f.last_seg_which == f.end_seg_with_known_loc {
		// if we have a valid current loc, and this is final:
		if f.current_loc_valid && (f.page_flag&PAGEFLAG_last_page) != 0 {
			current_end := f.known_loc_for_packet
			// then let's infer the size of the (probably) short final frame
			if current_end < f.current_loc+uint32(right_end-left_start) {
				if current_end < f.current_loc {
					// negative truncation, that's impossible!
					*length = 0
				} else {
					*length = int(current_end - f.current_loc)
				}
				*length += left_start // this doesn't seem right, but has no ill effect on my test files
				if *length > right_end {
					*length = right_end // this should never happen
				}
				f.current_loc += uint32(*length)
				return 1
			}
		}
		// otherwise, just set our sample loc
		// guess that the ogg granule pos refers to the _middle_ of the
		// last frame?
		// set f->current_loc to the position of left_start
		f.current_loc = f.known_loc_for_packet - uint32(n2-left_start)
		f.current_loc_valid = true
	}
	if f.current_loc_valid {
		f.current_loc += uint32(right_start - left_start)
	}

	*length = right_end // ignore samples after the window goes to 0

	return 1
}

// vorbis_decode_packet mirrors the C vorbis_decode_packet.
func vorbis_decode_packet(f *StbVorbis, length *int, p_left *int, p_right *int) int {
	var mode, left_end, right_end int
	if vorbis_decode_initial(f, p_left, &left_end, p_right, &right_end, &mode) == 0 {
		return 0
	}
	return vorbis_decode_packet_rest(f, length, &f.mode_config[mode], *p_left, left_end, *p_right, right_end, p_left)
}

// vorbis_finish_frame mirrors the C vorbis_finish_frame.
func vorbis_finish_frame(f *StbVorbis, length int, left int, right int) int {
	var prev, i, j int
	// we use right&left (the start of the right- and left-window sin()-regions)
	// to determine how much to return, rather than inferring from the rules

	// mixin from previous window
	if f.previous_length != 0 {
		n := f.previous_length
		w := get_window(f, n)
		if w == nil {
			return 0
		}
		for i = 0; i < f.channels; i++ {
			for j = 0; j < n; j++ {
				f.channel_buffers[i][left+j] =
					f.channel_buffers[i][left+j]*w[j] +
						f.previous_window[i][j]*w[n-1-j]
			}
		}
	}

	prev = f.previous_length

	// last half of this data becomes previous window
	f.previous_length = length - right

	// @OPTIMIZE: could avoid this copy by double-buffering the
	// output (flipping previous_window with channel_buffers), but
	// then previous_window would have to be 2x as large, and
	// channel_buffers couldn't be temp mem
	for i = 0; i < f.channels; i++ {
		for j = 0; right+j < length; j++ {
			f.previous_window[i][j] = f.channel_buffers[i][right+j]
		}
	}

	if prev == 0 {
		// there was no previous packet, so this data isn't valid...
		// this isn't entirely true, only the would-have-overlapped data
		// isn't valid, but this seems to be what the spec requires
		return 0
	}

	// truncate a short frame
	if length < right {
		right = length
	}

	f.samples_output += uint32(right - left)

	return right - left
}

// vorbis_pump_first_frame mirrors the C vorbis_pump_first_frame.
func vorbis_pump_first_frame(f *StbVorbis) int {
	var length, right, left, res int
	res = vorbis_decode_packet(f, &length, &left, &right)
	if res != 0 {
		vorbis_finish_frame(f, length, left, right)
	}
	return res
}

// is_whole_packet_present mirrors the C is_whole_packet_present (pushdata
// only). p is an index into f.streamBuf.
func is_whole_packet_present(f *StbVorbis) int {
	// make sure that we have the packet available before continuing...
	// this requires a full ogg parse, but we know we can fetch from f->stream

	s := f.next_seg
	first := true
	p := f.stream

	if s != -1 { // if we're not starting the packet with a 'continue on next page' flag
		for ; s < f.segment_count; s++ {
			p += int(f.segments[s])
			if f.segments[s] < 255 { // stop at first short segment
				break
			}
		}
		// either this continues, or it ends it...
		if s == f.segment_count {
			s = -1 // set 'crosses page' flag
		}
		if p > f.stream_end {
			return stbError(f, VORBIS_need_more_data)
		}
		first = false
	}
	for s == -1 {
		var q int
		var n int

		// check that we have the page header ready
		if p+26 >= f.stream_end {
			return stbError(f, VORBIS_need_more_data)
		}
		// validate the page
		if !bytes.Equal(f.streamBuf[p:p+4], ogg_page_header[:]) {
			return stbError(f, VORBIS_invalid_stream)
		}
		if f.streamBuf[p+4] != 0 {
			return stbError(f, VORBIS_invalid_stream)
		}
		if first { // the first segment must NOT have 'continued_packet', later ones MUST
			if f.previous_length != 0 {
				if f.streamBuf[p+5]&PAGEFLAG_continued_packet != 0 {
					return stbError(f, VORBIS_invalid_stream)
				}
			}
			// if no previous length, we're resynching, so we can come in on a
			// continued-packet, which we'll just drop
		} else {
			if f.streamBuf[p+5]&PAGEFLAG_continued_packet == 0 {
				return stbError(f, VORBIS_invalid_stream)
			}
		}
		n = int(f.streamBuf[p+26]) // segment counts
		q = p + 27                 // q points to segment table
		p = q + n                  // advance past header
		// make sure we've read the segment table
		if p > f.stream_end {
			return stbError(f, VORBIS_need_more_data)
		}
		s = 0
		for ; s < n; s++ {
			p += int(f.streamBuf[q+s])
			if f.streamBuf[q+s] < 255 {
				break
			}
		}
		if s == n {
			s = -1 // set 'crosses page' flag
		}
		if p > f.stream_end {
			return stbError(f, VORBIS_need_more_data)
		}
		first = false
	}
	return 1
}

// ---------------------------------------------------------------------------
// start_decoder — the setup header parser
// ---------------------------------------------------------------------------

// start_decoder mirrors the C start_decoder. The C's setup_malloc calls are
// make() + the accounting helper; the alloc_buffer asserts are dropped.
func start_decoder(f *StbVorbis) int {
	var header [6]byte
	var x, y uint8
	var i, j, k, length int
	max_submaps := 0
	longest_floorlist := 0

	// first page, first packet
	f.first_decode = true

	if start_page(f) == 0 {
		return 0
	}
	// validate page flag
	if f.page_flag&PAGEFLAG_first_page == 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	if f.page_flag&PAGEFLAG_last_page != 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	if f.page_flag&PAGEFLAG_continued_packet != 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	// check for expected packet length
	if f.segment_count != 1 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	if f.segments[0] != 30 {
		// check for the Ogg skeleton fishead identifying header to refine our error
		if f.segments[0] == 64 &&
			getn(f, header[:], 6) != 0 &&
			header[0] == 'f' &&
			header[1] == 'i' &&
			header[2] == 's' &&
			header[3] == 'h' &&
			header[4] == 'e' &&
			header[5] == 'a' &&
			get8(f) == 'd' &&
			get8(f) == 0 {
			return stbError(f, VORBIS_ogg_skeleton_not_supported)
		}
		return stbError(f, VORBIS_invalid_first_page)
	}

	// read packet
	// check packet header
	if get8(f) != VORBIS_packet_id {
		return stbError(f, VORBIS_invalid_first_page)
	}
	if getn(f, header[:], 6) == 0 {
		return stbError(f, VORBIS_unexpected_eof)
	}
	if !vorbis_validate(header[:]) {
		return stbError(f, VORBIS_invalid_first_page)
	}
	// vorbis_version
	if get32(f) != 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	f.channels = int(get8(f))
	if f.channels == 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	if f.channels > STB_VORBIS_MAX_CHANNELS {
		return stbError(f, VORBIS_too_many_channels)
	}
	f.sample_rate = get32(f)
	if f.sample_rate == 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}
	get32(f) // bitrate_maximum
	get32(f) // bitrate_nominal
	get32(f) // bitrate_minimum
	x = get8(f)
	{
		log0 := int(x & 15)
		log1 := int(x >> 4)
		f.blocksize_0 = 1 << uint(log0)
		f.blocksize_1 = 1 << uint(log1)
		if log0 < 6 || log0 > 13 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if log1 < 6 || log1 > 13 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if log0 > log1 {
			return stbError(f, VORBIS_invalid_setup)
		}
	}

	// framing_flag
	x = get8(f)
	if x&1 == 0 {
		return stbError(f, VORBIS_invalid_first_page)
	}

	// second packet!
	if start_page(f) == 0 {
		return 0
	}

	if start_packet(f) == 0 {
		return 0
	}

	if next_segment(f) == 0 {
		return 0
	}

	if get8_packet(f) != VORBIS_packet_comment {
		return stbError(f, VORBIS_invalid_setup)
	}
	for i = 0; i < 6; i++ {
		header[i] = uint8(get8_packet(f))
	}
	if !vorbis_validate(header[:]) {
		return stbError(f, VORBIS_invalid_setup)
	}
	// file vendor
	length = int(get32_packet(f))
	setup_malloc(f, length+1) // sizeof(char) * (len+1)
	vendor := make([]byte, length)
	for i = 0; i < length; i++ {
		vendor[i] = uint8(get8_packet(f))
	}
	f.vendor = string(vendor)
	// user comments
	f.comment_list_length = int(get32_packet(f))
	setup_malloc(f, 8*f.comment_list_length) // sizeof(char*) * count
	f.comment_list = make([]string, f.comment_list_length)

	for i = 0; i < f.comment_list_length; i++ {
		length = int(get32_packet(f))
		setup_malloc(f, length+1) // sizeof(char) * (len+1)
		comment := make([]byte, length)
		for j = 0; j < length; j++ {
			comment[j] = uint8(get8_packet(f))
		}
		f.comment_list[i] = string(comment)
	}

	// framing_flag
	x = uint8(get8_packet(f))
	if x&1 == 0 {
		return stbError(f, VORBIS_invalid_setup)
	}

	skip(f, int(f.bytes_in_seg))
	f.bytes_in_seg = 0

	for {
		length = next_segment(f)
		skip(f, length)
		f.bytes_in_seg = 0
		if length == 0 {
			break
		}
	}

	// third packet!
	if start_packet(f) == 0 {
		return 0
	}

	if f.push_mode {
		if is_whole_packet_present(f) == 0 {
			// convert error in ogg header to write type
			if f.error == VORBIS_invalid_stream {
				f.error = VORBIS_invalid_setup
			}
			return 0
		}
	}

	crc32_init() // always init it, to avoid multithread race conditions

	if get8_packet(f) != VORBIS_packet_setup {
		return stbError(f, VORBIS_invalid_setup)
	}
	for i = 0; i < 6; i++ {
		header[i] = uint8(get8_packet(f))
	}
	if !vorbis_validate(header[:]) {
		return stbError(f, VORBIS_invalid_setup)
	}

	// codebooks

	f.codebook_count = int(get_bits(f, 8)) + 1
	setup_malloc(f, stbSizeofCodebook*f.codebook_count) // sizeof(*f->codebooks) * count
	f.codebooks = make([]Codebook, f.codebook_count)    // + memset 0
	for i = 0; i < f.codebook_count; i++ {
		var values []uint32
		var ordered int
		var sorted_count int
		total := 0
		var lengths []uint8
		c := &f.codebooks[i]
		x = uint8(get_bits(f, 8))
		if x != 0x42 {
			return stbError(f, VORBIS_invalid_setup)
		}
		x = uint8(get_bits(f, 8))
		if x != 0x43 {
			return stbError(f, VORBIS_invalid_setup)
		}
		x = uint8(get_bits(f, 8))
		if x != 0x56 {
			return stbError(f, VORBIS_invalid_setup)
		}
		x = uint8(get_bits(f, 8))
		c.dimensions = int(get_bits(f, 8)<<8) + int(x)
		x = uint8(get_bits(f, 8))
		y = uint8(get_bits(f, 8))
		c.entries = int(get_bits(f, 8)<<16) + (int(y) << 8) + int(x)
		ordered = int(get_bits(f, 1))
		if ordered != 0 {
			c.sparse = 0
		} else {
			c.sparse = uint8(get_bits(f, 1))
		}

		if c.dimensions == 0 && c.entries != 0 {
			return stbError(f, VORBIS_invalid_setup)
		}

		if c.sparse != 0 {
			setup_temp_malloc(f, c.entries)
			lengths = make([]uint8, c.entries)
		} else {
			setup_malloc(f, c.entries)
			c.codeword_lengths = make([]uint8, c.entries)
			lengths = c.codeword_lengths
		}

		if ordered != 0 {
			current_entry := 0
			current_length := int(get_bits(f, 5)) + 1
			for current_entry < c.entries {
				limit := c.entries - current_entry
				n := int(get_bits(f, ilog(limit)))
				if current_length >= 32 {
					return stbError(f, VORBIS_invalid_setup)
				}
				if current_entry+n > c.entries {
					return stbError(f, VORBIS_invalid_setup)
				}
				for z := 0; z < n; z++ {
					lengths[current_entry+z] = uint8(current_length) // memset(lengths+current_entry, current_length, n)
				}
				current_entry += n
				current_length++
			}
		} else {
			for j = 0; j < c.entries; j++ {
				present := 1
				if c.sparse != 0 {
					present = int(get_bits(f, 1))
				}
				if present != 0 {
					lengths[j] = uint8(get_bits(f, 5) + 1)
					total++
					if lengths[j] == 32 {
						return stbError(f, VORBIS_invalid_setup)
					}
				} else {
					lengths[j] = NO_CODE
				}
			}
		}

		if c.sparse != 0 && total >= c.entries>>2 {
			// convert sparse items to non-sparse!
			if uint32(c.entries) > f.setup_temp_memory_required {
				f.setup_temp_memory_required = uint32(c.entries)
			}

			setup_malloc(f, c.entries)
			c.codeword_lengths = make([]uint8, c.entries)
			copy(c.codeword_lengths, lengths)
			// setup_temp_free(f, lengths, c->entries) — note this is only
			// safe if there have been no intervening temp mallocs! (GC)
			lengths = c.codeword_lengths
			c.sparse = 0
		}

		// compute the size of the sorted tables
		if c.sparse != 0 {
			sorted_count = total
		} else {
			sorted_count = 0
			// STB_VORBIS_NO_HUFFMAN_BINARY_SEARCH is undefined
			for j = 0; j < c.entries; j++ {
				if lengths[j] > STB_VORBIS_FAST_HUFFMAN_LENGTH && lengths[j] != NO_CODE {
					sorted_count++
				}
			}
		}

		c.sorted_entries = sorted_count
		values = nil

		if c.sparse == 0 {
			setup_malloc(f, 4*c.entries) // sizeof(c->codewords[0]) * entries
			c.codewords = make([]uint32, c.entries)
		} else {
			var size uint32
			if c.sorted_entries != 0 {
				setup_malloc(f, c.sorted_entries) // codeword_lengths
				c.codeword_lengths = make([]uint8, c.sorted_entries)
				setup_temp_malloc(f, 4*c.sorted_entries) // codewords
				c.codewords = make([]uint32, c.sorted_entries)
				setup_temp_malloc(f, 4*c.sorted_entries) // values
				values = make([]uint32, c.sorted_entries)
			}
			size = uint32(c.entries) + (4+4)*uint32(c.sorted_entries) // sizeof(*codewords)+sizeof(*values)
			if size > f.setup_temp_memory_required {
				f.setup_temp_memory_required = size
			}
		}

		if compute_codewords(c, lengths, c.entries, values) == 0 {
			// if (c->sparse) setup_temp_free(f, values, 0) — GC
			return stbError(f, VORBIS_invalid_setup)
		}

		if c.sorted_entries != 0 {
			// allocate an extra slot for sentinels
			setup_malloc(f, 4*(c.sorted_entries+1)) // sorted_codewords
			c.sorted_codewords = make([]uint32, c.sorted_entries+1)
			// allocate an extra slot at the front so that c->sorted_values[-1]
			// is defined so that we can catch that case without an extra if
			setup_malloc(f, 4*(c.sorted_entries+1)) // sorted_values
			c.sorted_values = make([]int, c.sorted_entries)
			c.sorted_values_sentinel = -1 // c->sorted_values[-1] = -1
			compute_sorted_huffman(c, lengths, values)
		}

		if c.sparse != 0 {
			// setup_temp_free(values/codewords/lengths) — GC
			c.codewords = nil
		}

		compute_accelerated_huffman(c)

		c.lookup_type = uint8(get_bits(f, 4))
		if c.lookup_type > 2 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if c.lookup_type > 0 {
			c.minimum_value = float32_unpack(get_bits(f, 32))
			c.delta_value = float32_unpack(get_bits(f, 32))
			c.value_bits = uint8(get_bits(f, 4) + 1)
			c.sequence_p = uint8(get_bits(f, 1))
			if c.lookup_type == 1 {
				values1 := lookup1_values(c.entries, c.dimensions)
				if values1 < 0 {
					return stbError(f, VORBIS_invalid_setup)
				}
				c.lookup_values = uint32(values1)
			} else {
				c.lookup_values = uint32(c.entries * c.dimensions)
			}
			if c.lookup_values == 0 {
				return stbError(f, VORBIS_invalid_setup)
			}
			setup_temp_malloc(f, 2*int(c.lookup_values)) // sizeof(mults[0]) * lookup_values
			mults := make([]uint16, c.lookup_values)
			for j = 0; j < int(c.lookup_values); j++ {
				q := int(get_bits(f, int(c.value_bits)))
				if q == EOP {
					return stbError(f, VORBIS_invalid_setup)
				}
				mults[j] = uint16(q)
			}

			// STB_VORBIS_DIVIDES_IN_CODEBOOK is undefined: pre-expand the
			// lookup1-style multiplicands, to avoid a divide in the inner loop
			if c.lookup_type == 1 {
				sparse := int(c.sparse)
				last := float32(0)
				skipExpand := false
				if sparse != 0 {
					if c.sorted_entries == 0 {
						skipExpand = true // goto skip
					} else {
						setup_malloc(f, 4*c.sorted_entries*c.dimensions)
						c.multiplicands = make([]float32, c.sorted_entries*c.dimensions)
					}
				} else {
					setup_malloc(f, 4*c.entries*c.dimensions)
					c.multiplicands = make([]float32, c.entries*c.dimensions)
				}
				if !skipExpand {
					lenn := c.entries
					if sparse != 0 {
						lenn = c.sorted_entries
					}
					for j = 0; j < lenn; j++ {
						var z uint32
						if sparse != 0 {
							z = uint32(c.sorted_values[j])
						} else {
							z = uint32(j)
						}
						div := uint32(1)
						for k = 0; k < c.dimensions; k++ {
							off := int((z / div) % c.lookup_values)
							val := float32(mults[off]) // dead store in the C, kept for parity
							val = float32(mults[off])*c.delta_value + c.minimum_value + last
							c.multiplicands[j*c.dimensions+k] = val
							if c.sequence_p != 0 {
								last = val
							}
							if k+1 < c.dimensions {
								if div > math.MaxUint32/uint32(c.lookup_values) {
									return stbError(f, VORBIS_invalid_setup)
								}
								div *= c.lookup_values
							}
						}
					}
					c.lookup_type = 2
				}
			} else {
				last := float32(0)
				setup_malloc(f, 4*int(c.lookup_values)) // multiplicands
				c.multiplicands = make([]float32, c.lookup_values)
				for j = 0; j < int(c.lookup_values); j++ {
					val := float32(mults[j])*c.delta_value + c.minimum_value + last
					c.multiplicands[j] = val
					if c.sequence_p != 0 {
						last = val
					}
				}
			}
			// skip: setup_temp_free(f, mults, ...) — GC
		}
	}

	// time domain transfers (notused)

	x = uint8(get_bits(f, 6) + 1)
	for i = 0; i < int(x); i++ {
		z := get_bits(f, 16)
		if z != 0 {
			return stbError(f, VORBIS_invalid_setup)
		}
	}

	// Floors

	f.floor_count = int(get_bits(f, 6)) + 1
	setup_malloc(f, stbSizeofFloor*f.floor_count)
	f.floor_config = make([]Floor, f.floor_count)
	for i = 0; i < f.floor_count; i++ {
		f.floor_types[i] = uint16(get_bits(f, 16))
		if f.floor_types[i] > 1 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if f.floor_types[i] == 0 {
			g := &f.floor_config[i].floor0
			g.order = uint8(get_bits(f, 8))
			g.rate = uint16(get_bits(f, 16))
			g.bark_map_size = uint16(get_bits(f, 16))
			g.amplitude_bits = uint8(get_bits(f, 6))
			g.amplitude_offset = uint8(get_bits(f, 8))
			g.number_of_books = uint8(get_bits(f, 4) + 1)
			for j = 0; j < int(g.number_of_books); j++ {
				g.book_list[j] = uint8(get_bits(f, 8))
			}
			return stbError(f, VORBIS_feature_not_supported)
		}
		var p [31*8 + 2]stbv__floor_ordering
		g := &f.floor_config[i].floor1
		max_class := -1
		g.partitions = uint8(get_bits(f, 5))
		for j = 0; j < int(g.partitions); j++ {
			g.partition_class_list[j] = uint8(get_bits(f, 4))
			if int(g.partition_class_list[j]) > max_class {
				max_class = int(g.partition_class_list[j])
			}
		}
		for j = 0; j <= max_class; j++ {
			g.class_dimensions[j] = uint8(get_bits(f, 3) + 1)
			g.class_subclasses[j] = uint8(get_bits(f, 2))
			if g.class_subclasses[j] != 0 {
				g.class_masterbooks[j] = uint8(get_bits(f, 8))
				if int(g.class_masterbooks[j]) >= f.codebook_count {
					return stbError(f, VORBIS_invalid_setup)
				}
			}
			for k = 0; k < (1 << uint(g.class_subclasses[j])); k++ {
				g.subclass_books[j][k] = int16(get_bits(f, 8) - 1)
				if int(g.subclass_books[j][k]) >= f.codebook_count {
					return stbError(f, VORBIS_invalid_setup)
				}
			}
		}
		g.floor1_multiplier = uint8(get_bits(f, 2) + 1)
		g.rangebits = uint8(get_bits(f, 4))
		g.Xlist[0] = 0
		g.Xlist[1] = 1 << uint(g.rangebits)
		g.values = 2
		for j = 0; j < int(g.partitions); j++ {
			c := int(g.partition_class_list[j])
			for k = 0; k < int(g.class_dimensions[c]); k++ {
				g.Xlist[g.values] = uint16(get_bits(f, int(g.rangebits)))
				g.values++
			}
		}
		// precompute the sorting
		for j = 0; j < g.values; j++ {
			p[j].x = g.Xlist[j]
			p[j].id = uint16(j)
		}
		ps := p[:g.values]
		sort.Slice(ps, func(a, b int) bool { return ps[a].x < ps[b].x }) // point_compare
		for j = 0; j < g.values-1; j++ {
			if p[j].x == p[j+1].x {
				return stbError(f, VORBIS_invalid_setup)
			}
		}
		for j = 0; j < g.values; j++ {
			g.sorted_order[j] = uint8(p[j].id)
		}
		// precompute the neighbors
		for j = 2; j < g.values; j++ {
			low, hi := 0, 0
			neighbors(g.Xlist[:], j, &low, &hi)
			g.neighbors[j][0] = uint8(low)
			g.neighbors[j][1] = uint8(hi)
		}

		if g.values > longest_floorlist {
			longest_floorlist = g.values
		}
	}

	// Residue

	f.residue_count = int(get_bits(f, 6)) + 1
	setup_malloc(f, stbSizeofResidue*f.residue_count)
	f.residue_config = make([]Residue, f.residue_count)
	for i = 0; i < f.residue_count; i++ {
		var residue_cascade [64]uint8
		r := &f.residue_config[i]
		f.residue_types[i] = uint16(get_bits(f, 16))
		if f.residue_types[i] > 2 {
			return stbError(f, VORBIS_invalid_setup)
		}
		r.begin = get_bits(f, 24)
		r.end = get_bits(f, 24)
		if r.end < r.begin {
			return stbError(f, VORBIS_invalid_setup)
		}
		r.part_size = get_bits(f, 24) + 1
		r.classifications = uint8(get_bits(f, 6) + 1)
		r.classbook = uint8(get_bits(f, 8))
		if int(r.classbook) >= f.codebook_count {
			return stbError(f, VORBIS_invalid_setup)
		}
		for j = 0; j < int(r.classifications); j++ {
			high_bits := uint8(0)
			low_bits := uint8(get_bits(f, 3))
			if get_bits(f, 1) != 0 {
				high_bits = uint8(get_bits(f, 5))
			}
			residue_cascade[j] = high_bits*8 + low_bits
		}
		setup_malloc(f, 16*int(r.classifications)) // sizeof(residue_books[0]) = 8 * int16
		r.residue_books = make([][8]int16, r.classifications)
		for j = 0; j < int(r.classifications); j++ {
			for k = 0; k < 8; k++ {
				if residue_cascade[j]&(1<<uint(k)) != 0 {
					r.residue_books[j][k] = int16(get_bits(f, 8))
					if int(r.residue_books[j][k]) >= f.codebook_count {
						return stbError(f, VORBIS_invalid_setup)
					}
				} else {
					r.residue_books[j][k] = -1
				}
			}
		}
		// precompute the classifications[] array to avoid inner-loop
		// mod/divide; call it 'classdata' since we already have
		// r->classifications
		setup_malloc(f, 8*f.codebooks[r.classbook].entries) // sizeof(*classdata) * entries
		r.classdata = make([][]uint8, f.codebooks[r.classbook].entries)
		for j = 0; j < f.codebooks[r.classbook].entries; j++ {
			classwords := f.codebooks[r.classbook].dimensions
			temp := j
			setup_malloc(f, classwords) // sizeof(classdata[j][0]) * classwords
			r.classdata[j] = make([]uint8, classwords)
			for k = classwords - 1; k >= 0; k-- {
				r.classdata[j][k] = uint8(temp % int(r.classifications))
				temp /= int(r.classifications)
			}
		}
	}

	f.mapping_count = int(get_bits(f, 6)) + 1
	setup_malloc(f, stbSizeofMapping*f.mapping_count)
	f.mapping = make([]Mapping, f.mapping_count)
	for i = 0; i < f.mapping_count; i++ {
		m := &f.mapping[i]
		mapping_type := int(get_bits(f, 16))
		if mapping_type != 0 {
			return stbError(f, VORBIS_invalid_setup)
		}
		setup_malloc(f, stbSizeofMappingChannel*f.channels)
		m.chan_ = make([]MappingChannel, f.channels)
		if get_bits(f, 1) != 0 {
			m.submaps = uint8(get_bits(f, 4) + 1)
		} else {
			m.submaps = 1
		}
		if int(m.submaps) > max_submaps {
			max_submaps = int(m.submaps)
		}
		if get_bits(f, 1) != 0 {
			m.coupling_steps = uint16(get_bits(f, 8) + 1)
			if int(m.coupling_steps) > f.channels {
				return stbError(f, VORBIS_invalid_setup)
			}
			for k = 0; k < int(m.coupling_steps); k++ {
				m.chan_[k].magnitude = uint8(get_bits(f, ilog(f.channels-1)))
				m.chan_[k].angle = uint8(get_bits(f, ilog(f.channels-1)))
				if int(m.chan_[k].magnitude) >= f.channels {
					return stbError(f, VORBIS_invalid_setup)
				}
				if int(m.chan_[k].angle) >= f.channels {
					return stbError(f, VORBIS_invalid_setup)
				}
				if m.chan_[k].magnitude == m.chan_[k].angle {
					return stbError(f, VORBIS_invalid_setup)
				}
			}
		} else {
			m.coupling_steps = 0
		}

		// reserved field
		if get_bits(f, 2) != 0 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if m.submaps > 1 {
			for j = 0; j < f.channels; j++ {
				m.chan_[j].mux = uint8(get_bits(f, 4))
				if int(m.chan_[j].mux) >= int(m.submaps) {
					return stbError(f, VORBIS_invalid_setup)
				}
			}
		} else {
			// @SPECIFICATION: this case is missing from the spec
			for j = 0; j < f.channels; j++ {
				m.chan_[j].mux = 0
			}
		}

		for j = 0; j < int(m.submaps); j++ {
			get_bits(f, 8) // discard
			m.submap_floor[j] = uint8(get_bits(f, 8))
			m.submap_residue[j] = uint8(get_bits(f, 8))
			if int(m.submap_floor[j]) >= f.floor_count {
				return stbError(f, VORBIS_invalid_setup)
			}
			if int(m.submap_residue[j]) >= f.residue_count {
				return stbError(f, VORBIS_invalid_setup)
			}
		}
	}

	// Modes

	f.mode_count = int(get_bits(f, 6)) + 1
	for i = 0; i < f.mode_count; i++ {
		m := &f.mode_config[i]
		m.blockflag = uint8(get_bits(f, 1))
		m.windowtype = uint16(get_bits(f, 16))
		m.transformtype = uint16(get_bits(f, 16))
		m.mapping = uint8(get_bits(f, 8))
		if m.windowtype != 0 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if m.transformtype != 0 {
			return stbError(f, VORBIS_invalid_setup)
		}
		if int(m.mapping) >= f.mapping_count {
			return stbError(f, VORBIS_invalid_setup)
		}
	}

	flush_packet(f)

	f.previous_length = 0

	for i = 0; i < f.channels; i++ {
		setup_malloc(f, 4*f.blocksize_1)     // channel_buffers
		setup_malloc(f, 4*(f.blocksize_1/2)) // previous_window
		setup_malloc(f, 2*longest_floorlist) // finalY
		f.channel_buffers[i] = make([]float32, f.blocksize_1)
		f.previous_window[i] = make([]float32, f.blocksize_1/2)
		f.finalY[i] = make([]int16, longest_floorlist)
	}

	if init_blocksize(f, 0, f.blocksize_0) == 0 {
		return 0
	}
	if init_blocksize(f, 1, f.blocksize_1) == 0 {
		return 0
	}
	f.blocksize[0] = f.blocksize_0
	f.blocksize[1] = f.blocksize_1

	// (STB_VORBIS_DIVIDE_TABLE is undefined: no integer_divide_table)

	// compute how much temporary memory is needed

	// 1.
	{
		imdct_mem := uint32(f.blocksize_1*4) >> 1
		var classify_mem uint32
		max_part_read := 0
		for i = 0; i < f.residue_count; i++ {
			r := &f.residue_config[i]
			actual_size := uint32(f.blocksize_1 / 2)
			limit_r_begin := r.begin
			if r.begin >= actual_size {
				limit_r_begin = actual_size
			}
			limit_r_end := r.end
			if r.end >= actual_size {
				limit_r_end = actual_size
			}
			n_read := int(limit_r_end - limit_r_begin)
			part_read := n_read / int(r.part_size)
			if part_read > max_part_read {
				max_part_read = part_read
			}
		}
		// STB_VORBIS_DIVIDES_IN_RESIDUE is undefined
		classify_mem = uint32(f.channels) * (8 + uint32(max_part_read)*8) // sizeof(void*) + max_part_read * sizeof(uint8*)

		// maximum reasonable partition size is f->blocksize_1

		f.temp_memory_required = classify_mem
		if imdct_mem > f.temp_memory_required {
			f.temp_memory_required = imdct_mem
		}
	}

	// (the alloc_buffer temp-memory check is dropped with the pool)

	// @TODO: stb_vorbis_seek_start expects first_audio_page_offset to point
	// to a page without PAGEFLAG_continued_packet, so this either points to
	// the first page, or the page after the end of the headers.
	if f.next_seg == -1 {
		f.first_audio_page_offset = StbVorbisGetFileOffset(f)
	} else {
		f.first_audio_page_offset = 0
	}

	return 1
}

// stbSizeof* are the x86-64 oracle build's struct sizes, used only for the
// setup_memory_required accounting (stb_vorbis_info.setup_memory_required).
// Measured from the oracle build of the unmodified header (see
// testdata/gen_stbvorbis_fixture.cpp, which prints them). stbSizeofStbVorbis
// is the vorbis_alloc allocation.
const (
	stbSizeofStbVorbis      = 1904
	stbSizeofCodebook       = 2120
	stbSizeofFloor          = 1596
	stbSizeofResidue        = 32
	stbSizeofMapping        = 48
	stbSizeofMappingChannel = 3
)

// vorbis_deinit mirrors the C vorbis_deinit. Every setup_free is a no-op
// (GC); the only side effect kept is the C's fclose of an owned FILE* (the
// filehack fclose deletes the File).
func vorbis_deinit(p *StbVorbis) {
	if p.close_on_free {
		if c, ok := p.f.(interface{ Close() }); ok {
			c.Close()
		}
	}
}

// StbVorbisClose mirrors stb_vorbis_close.
func StbVorbisClose(p *StbVorbis) {
	if p == nil {
		return
	}
	vorbis_deinit(p)
	// setup_free(p, p) — GC
}

// vorbis_init mirrors the C vorbis_init (the memset is the Go zero value;
// the explicit assignments mirror the C's post-memset state).
func vorbis_init(p *StbVorbis) {
	p.eof = false
	p.error = VORBIS__no_error
	p.streamBuf = nil
	p.codebooks = nil
	p.page_crc_tests = -1
	p.close_on_free = false
	p.f = nil
}

// StbVorbisGetSampleOffset mirrors stb_vorbis_get_sample_offset.
func StbVorbisGetSampleOffset(f *StbVorbis) int {
	if f.current_loc_valid {
		return int(f.current_loc)
	}
	return -1
}

// StbVorbisGetInfo mirrors stb_vorbis_get_info.
func StbVorbisGetInfo(f *StbVorbis) StbVorbisInfo {
	var d StbVorbisInfo
	d.Channels = f.channels
	d.SampleRate = f.sample_rate
	d.SetupMemoryRequired = f.setup_memory_required
	d.SetupTempMemoryRequired = f.setup_temp_memory_required
	d.TempMemoryRequired = f.temp_memory_required
	d.MaxFrameSize = f.blocksize_1 >> 1
	return d
}

// StbVorbisGetComment mirrors stb_vorbis_get_comment.
func StbVorbisGetComment(f *StbVorbis) StbVorbisComment {
	var d StbVorbisComment
	d.Vendor = f.vendor
	d.CommentListLength = f.comment_list_length
	d.CommentList = f.comment_list
	return d
}

// StbVorbisGetError mirrors stb_vorbis_get_error (returns the last error and
// clears it).
func StbVorbisGetError(f *StbVorbis) int {
	e := int(f.error)
	f.error = VORBIS__no_error
	return e
}
