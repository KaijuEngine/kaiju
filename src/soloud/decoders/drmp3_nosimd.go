//go:build !amd64 && !arm64

// drmp3_nosimd.go — non-SIMD fallback for the dr_mp3 port (js/wasm,
// windows/386, riscv, ...). This mirrors the C's generic configuration
// (DRMP3_HAVE_SIMD 0): the #if DRMP3_HAVE_SIMD blocks are compiled out and
// the scalar loops run over the whole range. The *_simd wrappers are never
// called (drmp3HaveSIMD is false) but must exist so the dispatch sites
// compile on every target.

package decoders

// drmp3HaveSIMD is a compile-time constant mirroring DRMP3_HAVE_SIMD.
const drmp3HaveSIMD = false

func drmp3__simd_midside(left []float32, right []float32, n int) int {
	_ = left
	_ = right
	_ = n
	return 0
}

func drmp3__simd_antialias_band(grbuf []float32, aa *[2][8]float32) {
	_ = grbuf
	_ = aa
}

func drmp3__simd_imdct36_tail(grbuf []float32, overlap []float32, window []float32, co []float32, si []float32, twid []float32) {
	_ = grbuf
	_ = overlap
	_ = window
	_ = co
	_ = si
	_ = twid
}

func drmp3__simd_synth_row(lins []float32, zlinOfs int, i int, w []float32, ab *[8]float32) {
	_ = lins
	_ = zlinOfs
	_ = i
	_ = w
	_ = ab
}

func drmp3__simd_dct_ii(grbuf []float32, n int, sec []float32) {
	_ = grbuf
	_ = n
	_ = sec
}

func drmp3__simd_f32_to_s16(in []float32, out []int16, numSamples int) int {
	_ = in
	_ = out
	_ = numSamples
	return 0
}
