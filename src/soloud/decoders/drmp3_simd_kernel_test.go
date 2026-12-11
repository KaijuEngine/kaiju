package decoders

// drmp3_simd_kernel_test.go — per-kernel SIMD vs scalar isolation for the
// four dr_mp3 sites the C documents as bit-identical between its
// DRMP3_HAVE_SIMD and scalar configurations (dr_mp3.h v0.5.5). Written in
// Phase 7 after the dr_mp3 SIMD replay tests were found silently skipping
// (a reference-filename mismatch) while the SSE2/NEON dct_ii kernel had a
// g_sec broadcast bug: these checks fail immediately if any of the four
// kernels ever diverges from the scalar path, independent of the fixtures.
//
// drmp3d_DCT_II and drmp3dec_f32_to_s16 are NOT bit-identical between the
// two configurations (documented in drmp3_simd.go) and are covered by the
// .f32simdref/.s16simdref fixture replays instead.

import (
	"math"
	"math/rand"
	"testing"
)

func TestDrmp3SimdPCM16Rounding(t *testing.T) {
	if !drmp3HaveSIMD {
		t.Skip("scalar target")
	}
	const unit = 1.0 / 32768
	input := []float32{
		-2.5 * unit, -1.5 * unit, -0.5 * unit, 0.5 * unit,
		2.5 * unit, 1.5 * unit, 3.5 * unit, -3.5 * unit,
		-2, -1, 1, 2,
		float32(math.Inf(-1)), float32(math.Inf(1)), float32(math.NaN()), 0,
	}
	want := [...]int16{-2, -2, 0, 0, 2, 2, 4, -4, -32768, -32768, 32767, 32767, -32768, 32767, 32767, 0}
	var got [len(want)]int16
	Drmp3decF32ToS16(input, got[:], len(input))
	if got != want {
		t.Fatalf("PCM16 samples = %v, want %v", got, want)
	}
}

func lcgF32(r *rand.Rand, n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = float32(r.Intn(20001)-10000) / 10000.0
	}
	return out
}

func requireEqualF32(t *testing.T, name string, got, want []float32) {
	t.Helper()
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: element %d = %v, want %v (SIMD kernel diverged from the scalar path)", name, i, got[i], want[i])
		}
	}
}

// TestDrmp3SimdMidside: the SIMD midside must be bit-identical to the
// scalar a+b / a-b loop.
func TestDrmp3SimdMidside(t *testing.T) {
	if !drmp3HaveSIMD {
		t.Skip("scalar target")
	}
	r := rand.New(rand.NewSource(1))
	left := lcgF32(r, 576)
	right := lcgF32(r, 576)
	const n = 576

	lSim := append([]float32(nil), left...)
	rSim := append([]float32(nil), right...)
	simdN := drmp3__simd_midside(lSim, rSim, n)
	for i := simdN; i < n; i++ {
		a, b := lSim[i], rSim[i]
		lSim[i] = a + b
		rSim[i] = a - b
	}

	lSc := append([]float32(nil), left...)
	rSc := append([]float32(nil), right...)
	for i := 0; i < n; i++ {
		a, b := lSc[i], rSc[i]
		lSc[i] = a + b
		rSc[i] = a - b
	}

	requireEqualF32(t, "midside left", lSim, lSc)
	requireEqualF32(t, "midside right", rSim, rSc)
}

// TestDrmp3SimdAntialias: the SIMD antialias band must be bit-identical to
// the scalar 8-iteration loop. The band reads 8 floats into the next
// band's territory (the C's grbuf[18+i] with i<8), so the buffer carries
// one extra band of slack.
func TestDrmp3SimdAntialias(t *testing.T) {
	if !drmp3HaveSIMD {
		t.Skip("scalar target")
	}
	r := rand.New(rand.NewSource(2))
	grbuf := lcgF32(r, 18*4+8)

	sim := append([]float32(nil), grbuf...)
	for band := 0; band < 4; band++ {
		drmp3__simd_antialias_band(sim[band*18:], &drmp3_g_aa)
	}

	sca := append([]float32(nil), grbuf...)
	for band := 0; band < 4; band++ {
		ofs := band * 18
		for i := 0; i < 8; i++ {
			u := sca[ofs+18+i]
			d := sca[ofs+17-i]
			sca[ofs+18+i] = float32(u*drmp3_g_aa[0][i]) - float32(d*drmp3_g_aa[1][i])
			sca[ofs+17-i] = float32(u*drmp3_g_aa[1][i]) + float32(d*drmp3_g_aa[0][i])
		}
	}

	requireEqualF32(t, "antialias", sim, sca)
}

// TestDrmp3SimdImdct36Tail: the SIMD tail (i=0..7) plus the scalar i=8
// iteration must equal the full scalar drmp3_L3_imdct36.
func TestDrmp3SimdImdct36Tail(t *testing.T) {
	if !drmp3HaveSIMD {
		t.Skip("scalar target")
	}
	r := rand.New(rand.NewSource(3))
	grbuf := lcgF32(r, 18*4)
	overlap := lcgF32(r, 9*4)
	window := drmp3_g_mdct_window[0][:]

	simGr := append([]float32(nil), grbuf...)
	simOv := append([]float32(nil), overlap...)
	for j := 0; j < 4; j++ {
		var co, si [9]float32
		ofs := j * 18
		co[0] = -simGr[ofs+0]
		si[0] = simGr[ofs+17]
		for i := 0; i < 4; i++ {
			si[8-2*i] = simGr[ofs+4*i+1] - simGr[ofs+4*i+2]
			co[1+2*i] = simGr[ofs+4*i+1] + simGr[ofs+4*i+2]
			si[7-2*i] = simGr[ofs+4*i+4] - simGr[ofs+4*i+3]
			co[2+2*i] = -(simGr[ofs+4*i+3] + simGr[ofs+4*i+4])
		}
		drmp3_L3_dct3_9(co[:])
		drmp3_L3_dct3_9(si[:])
		si[1] = -si[1]
		si[3] = -si[3]
		si[5] = -si[5]
		si[7] = -si[7]

		drmp3__simd_imdct36_tail(simGr[ofs:], simOv[j*9:], window, co[:], si[:], drmp3_g_twid9[:])
		for i := 8; i < 9; i++ {
			ovl := simOv[j*9+i]
			sum := float32(co[i]*drmp3_g_twid9[9+i]) + float32(si[i]*drmp3_g_twid9[0+i])
			simOv[j*9+i] = float32(co[i]*drmp3_g_twid9[0+i]) - float32(si[i]*drmp3_g_twid9[9+i])
			simGr[ofs+i] = float32(ovl*window[0+i]) - float32(sum*window[9+i])
			simGr[ofs+17-i] = float32(ovl*window[9+i]) + float32(sum*window[0+i])
		}
	}

	scaGr := append([]float32(nil), grbuf...)
	scaOv := append([]float32(nil), overlap...)
	drmp3_L3_imdct36(scaGr, scaOv, window, 4)

	requireEqualF32(t, "imdct36 grbuf", simGr, scaGr)
	requireEqualF32(t, "imdct36 overlap", simOv, scaOv)
}

// TestDrmp3SimdSynthRow: the SIMD synth row must be bit-identical to the
// S0/S2/S1/S2/S1/S2/S1/S2 scalar macro sequence (the float-output lane
// stores apply the same 1/32768 scale the C's SIMD path applies via
// DRMP3_VMUL(a, g_scale) — here compared pre-scale, both unscaled).
func TestDrmp3SimdSynthRow(t *testing.T) {
	if !drmp3HaveSIMD {
		t.Skip("scalar target")
	}
	r := rand.New(rand.NewSource(4))
	lins := lcgF32(r, 32*64)
	const zlinOfs = 15 * 64

	scalarRow := func(i int) (a, b [4]float32) {
		w := 0
		s0 := func(i int, a, b []float32) {
			w0 := drmp3_g_win[w]
			w1 := drmp3_g_win[w+1]
			w += 2
			vz := zlinOfs + 4*i - 0*64
			vy := zlinOfs + 4*i - 15*64
			for j := 0; j < 4; j++ {
				b[j] = float32(lins[vz+j]*w1) + float32(lins[vy+j]*w0)
				a[j] = float32(lins[vz+j]*w0) - float32(lins[vy+j]*w1)
			}
		}
		s1 := func(i, k int, a, b []float32) {
			w0 := drmp3_g_win[w]
			w1 := drmp3_g_win[w+1]
			w += 2
			vz := zlinOfs + 4*i - k*64
			vy := zlinOfs + 4*i - (15-k)*64
			for j := 0; j < 4; j++ {
				b[j] += float32(lins[vz+j]*w1) + float32(lins[vy+j]*w0)
				a[j] += float32(lins[vz+j]*w0) - float32(lins[vy+j]*w1)
			}
		}
		s2 := func(i, k int, a, b []float32) {
			w0 := drmp3_g_win[w]
			w1 := drmp3_g_win[w+1]
			w += 2
			vz := zlinOfs + 4*i - k*64
			vy := zlinOfs + 4*i - (15-k)*64
			for j := 0; j < 4; j++ {
				b[j] += float32(lins[vz+j]*w1) + float32(lins[vy+j]*w0)
				a[j] += float32(lins[vy+j]*w1) - float32(lins[vz+j]*w0)
			}
		}
		s0(i, a[:], b[:])
		s2(i, 1, a[:], b[:])
		s1(i, 2, a[:], b[:])
		s2(i, 3, a[:], b[:])
		s1(i, 4, a[:], b[:])
		s2(i, 5, a[:], b[:])
		s1(i, 6, a[:], b[:])
		s2(i, 7, a[:], b[:])
		return
	}

	for _, i := range []int{14, 13, 7, 1, 0} {
		var ab [8]float32
		drmp3__simd_synth_row(lins, zlinOfs, i, drmp3_g_win[0:16], &ab)
		aS, bS := scalarRow(i)
		requireEqualF32(t, "synth row a", ab[0:4], aS[:])
		requireEqualF32(t, "synth row b", ab[4:8], bS[:])
	}
}
