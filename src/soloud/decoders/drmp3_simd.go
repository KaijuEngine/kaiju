//go:build amd64 || arm64

// drmp3_simd.go — SIMD dispatch for the dr_mp3 port on targets that always
// have vector units (the C's DR_MP3_ONLY_SIMD configuration: "x64 always have
// SSE2, arm64 always have neon, no need for generic code").
//
// The kernels live in drmp3_amd64.s (SSE2) and drmp3_arm64.s (NEON) and mirror
// the six #if DRMP3_HAVE_SIMD sites of dr_mp3.h v0.5.5 1:1:
//
//	drmp3_L3_midside_stereo   drmp3__simd_midside
//	drmp3_L3_antialias        drmp3__simd_antialias_band (per band)
//	drmp3_L3_imdct36 (tail)   drmp3__simd_imdct36_tail   (per band)
//	drmp3d_synth (per row)    drmp3__simd_synth_row
//	drmp3d_DCT_II             drmp3__simd_dct_ii
//	drmp3dec_f32_to_s16       drmp3__simd_f32_to_s16
//
// dr_mp3 0.5.5's SIMD paths are NOT bit-identical to its scalar paths for
// drmp3d_DCT_II (the vector output stage computes t[2][i] + (t[3][i] +
// t[3][i+1]) where the scalar computes (t[2][i] + t[3][i]) + t[3][i+1]) and
// drmp3dec_f32_to_s16 (cvtps round-half-even vs the scalar "(short)(s+.5f)
// away from zero"). The other four sites are bit-identical to the scalar code.
// The committed .simd reference fixtures (testdata/drmp3/*.simdref) come from
// a second oracle built WITHOUT DR_MP3_NO_SIMD; see
// testdata/gen_drmp3_simd_fixture.cpp.

package decoders

// drmp3HaveSIMD is a compile-time constant mirroring DRMP3_HAVE_SIMD.
const drmp3HaveSIMD = true

//go:noescape
func drmp3__simd_midside(left []float32, right []float32, n int) int

//go:noescape
func drmp3__simd_antialias_band(grbuf []float32, aa *[2][8]float32)

//go:noescape
func drmp3__simd_imdct36_tail(grbuf []float32, overlap []float32, window []float32, co []float32, si []float32, twid []float32)

//go:noescape
func drmp3__simd_synth_row(lins []float32, zlinOfs int, i int, w []float32, ab *[8]float32)

//go:noescape
func drmp3__simd_dct_ii(grbuf []float32, n int, sec []float32)

//go:noescape
func drmp3__simd_f32_to_s16(in []float32, out []int16, numSamples int) int
