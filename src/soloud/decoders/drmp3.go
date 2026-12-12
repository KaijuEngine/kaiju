package decoders

// drmp3.go corresponds to src/audiosource/wav/dr_mp3.h (dr_mp3 v0.5.5,
// 2020-01-29) from the SoLoud 20200207 snapshot, ported 1:1 per Phase 6 of
// the port plan (kaiju/publishing/steam_sdk/tools/goldmaster/disk_assets/
// resources/soloud_go_port_plan.md §3.8-3.9). The tables live in
// drmp3_tables.go (mechanically extracted from the C source).
//
// Deviations from the C source (all deliberate, per the locked plan):
//   - dr_impl.cpp compiles dr_mp3 with DR_MP3_FLOAT_OUTPUT: the port is the
//     float-output configuration. drmp3d_sample_t is float32 and
//     drmp3d_scale_pcm is sample*(1/32768); the int16 scale_pcm variant and
//     the SIMD-only pack paths are absent. drmp3_read_pcm_frames_s16 still
//     exists (it converts through drmp3dec_f32_to_s16).
//   - DR_MP3_NO_STDIO: the stdio section has no FILE* to wrap. The decoders
//     take the File interface directly (plan §3.8); Drmp3InitFile installs
//     read/seek procs over a File. The C init_file takes ownership of the
//     FILE* and fcloses it in drmp3_uninit; the Go port keeps that rule via
//     an optional Close() on the owned File.
//   - DRMP3_MALLOC/REALLOC/FREE and drmp3_allocation_callbacks are dropped:
//     Go GC allocates. drmp3__realloc_from_callbacks grows a slice;
//     drmp3__full_read_and_close_* grow with append (capacity is not
//     observable). Drmp3Free is kept as a documented no-op.
//   - The Go port implements the scalar (DR_MP3_NO_SIMD) code paths. The
//     committed C oracle (testdata/gen_drmp3_fixture.cpp) is therefore built
//     with DR_MP3_NO_SIMD: on x86-64 the SSE2 drmp3d_DCT_II path performs
//     extra VSAVE2 lane-1 stores that land on granule positions the scalar
//     path fills with different values, and the SIMD drmp3dec_f32_to_s16
//     rounds differently (cvtps round-half-even vs the scalar
//     "(short)(s+.5f) away from zero"), so a SIMD oracle could not be
//     matched bit-exactly by any scalar port. This mirrors the DISABLE_SIMD
//     decision for the mixer oracle (plan §7.1).
//   - drmp3dec_scratch (and drmp3dec) are Go zero-initialized where the C
//     leaves stack garbage. The garbage is only reachable through malformed
//     streams (e.g. scfsi bits set on the very first granule); valid encoder
//     output never reads it, so behavior is identical for real streams.
//   - Bit reads past the end of the bitstream buffer return zero bytes
//     instead of reading past the allocation (the C prefetches up to 2 bytes
//     beyond bs->limit into adjacent scratch; those bits never influence
//     output of a valid stream).
//   - size_t is Go int (64-bit assumption, same as the x86-64 oracle).
//
// Naming: public C functions drmp3_x_y map to exported Drmp3XY; internal
// statics keep their verbatim drmp3__underscore names (legal Go
// identifiers). Constants keep their verbatim names. Integer math uses C widths.
// Explicit float32 conversions round products before addition, matching the
// reference decoder on architectures that fuse multiply-add instructions.

import (
	"math"
)

// ---------------------------------------------------------------------------
// Constants (dr_mp3.h)
// ---------------------------------------------------------------------------

const DRMP3_MAX_PCM_FRAMES_PER_MP3_FRAME = 1152
const DRMP3_MAX_SAMPLES_PER_FRAME = DRMP3_MAX_PCM_FRAMES_PER_MP3_FRAME * 2

const DR_MP3_DEFAULT_CHANNELS = 2
const DR_MP3_DEFAULT_SAMPLE_RATE = 44100

const DRMP3_SRC_CACHE_SIZE_IN_FRAMES = 512

const DRMP3_SEEK_LEADING_MP3_FRAMES = 2

const DRMP3_DATA_CHUNK_SIZE = 16384 // minimp3 recommends 16K data chunks.

const DRMP3_MAX_FREE_FORMAT_FRAME_SIZE = 2304 /* more than ISO spec's */
const DRMP3_MAX_FRAME_SYNC_MATCHES = 10
const DRMP3_MAX_L3_FRAME_PAYLOAD_BYTES = DRMP3_MAX_FREE_FORMAT_FRAME_SIZE
const DRMP3_MAX_BITRESERVOIR_BYTES = 511
const DRMP3_SHORT_BLOCK_TYPE = 2
const DRMP3_STOP_BLOCK_TYPE = 3
const DRMP3_MODE_MONO = 3
const DRMP3_MODE_JOINT_STEREO = 1
const DRMP3_HDR_SIZE = 4

const DRMP3_BITS_DEQUANTIZER_OUT = -1
const DRMP3_MAX_SCF = 255 + DRMP3_BITS_DEQUANTIZER_OUT*4 - 210
const DRMP3_MAX_SCFI = (DRMP3_MAX_SCF + 3) & ^3

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type Drmp3SeekOrigin int

const (
	drmp3_seek_origin_start   Drmp3SeekOrigin = 0
	drmp3_seek_origin_current Drmp3SeekOrigin = 1
)

// Drmp3decFrameInfo mirrors drmp3dec_frame_info.
type Drmp3decFrameInfo struct {
	FrameBytes  int
	Channels    int
	Hz          int
	Layer       int
	BitrateKbps int
}

// Drmp3dec mirrors the low-level drmp3dec struct, field for field.
type Drmp3dec struct {
	mdct_overlap      [2][9 * 32]float32
	qmf_state         [15 * 2 * 32]float32
	reserv            int
	free_format_bytes int
	header            [4]byte
	reserv_buf        [511]byte
}

// Drmp3ReadProc mirrors drmp3_read_proc: returns the number of bytes
// actually read (less than len(pBufferOut) indicates end of stream).
type Drmp3ReadProc func(pUserData any, pBufferOut []byte) int

// Drmp3SeekProc mirrors drmp3_seek_proc.
type Drmp3SeekProc func(pUserData any, offset int, origin Drmp3SeekOrigin) bool

// Drmp3Config mirrors drmp3_config.
type Drmp3Config struct {
	outputChannels   uint32
	outputSampleRate uint32
}

// File is the decoders-local stand-in for the SoLoud::File abstract class.
// Declared in drwav.go and shared by all decoder ports (Go structural
// typing makes *soloud.DiskFile / *soloud.MemoryFile assignable).

// drmp3Bs mirrors drmp3_bs.
type drmp3Bs struct {
	buf   []byte
	pos   int
	limit int
}

// drmp3L12ScaleInfo mirrors drmp3_L12_scale_info.
type drmp3L12ScaleInfo struct {
	scf          [3 * 64]float32
	total_bands  uint8
	stereo_bands uint8
	bitalloc     [64]uint8
	scfcod       [64]uint8
}

// drmp3L12SubbandAlloc mirrors drmp3_L12_subband_alloc.
type drmp3L12SubbandAlloc struct {
	tab_offset     uint8
	code_tab_width uint8
	band_count     uint8
}

// drmp3L3GrInfo mirrors drmp3_L3_gr_info. sfbtab points into one of the
// g_scf_* tables (the C is a const drmp3_uint8*).
type drmp3L3GrInfo struct {
	sfbtab            []uint8
	part_23_length    uint16
	big_values        uint16
	scalefac_compress uint16
	global_gain       uint8
	block_type        uint8
	mixed_block_flag  uint8
	n_long_sfb        uint8
	n_short_sfb       uint8
	table_select      [3]uint8
	region_count      [3]uint8
	subblock_gain     [3]uint8
	preflag           uint8
	scalefac_scale    uint8
	count1_table      uint8
	scfsi             uint8
}

// drmp3decScratch mirrors drmp3dec_scratch. grbuf and syn are flat views of
// the C's float grbuf[2][576] and float syn[18+15][2*32] (the C indexes
// grbuf[0]/syn[0] as pointers to the whole blocks, so the port keeps them
// flat).
type drmp3decScratch struct {
	bs       drmp3Bs
	maindata [DRMP3_MAX_BITRESERVOIR_BYTES + DRMP3_MAX_L3_FRAME_PAYLOAD_BYTES]byte
	gr_info  [4]drmp3L3GrInfo
	grbuf    [2 * 576]float32
	scf      [40]float32
	syn      [33 * 64]float32
	ist_pos  [2][39]uint8
}

type Drmp3SrcAlgorithm int

const (
	drmp3_src_algorithm_none   Drmp3SrcAlgorithm = 0
	drmp3_src_algorithm_linear Drmp3SrcAlgorithm = 1
)

// Drmp3SrcReadProc mirrors drmp3_src_read_proc. With DR_MP3_FLOAT_OUTPUT the
// C's void* pFramesOut is a float buffer.
type Drmp3SrcReadProc func(pSRC *Drmp3Src, frameCount uint64, pFramesOut []float32, pUserData any) uint64

// Drmp3SrcCache mirrors drmp3_src_cache.
type Drmp3SrcCache struct {
	pSRC             *Drmp3Src
	pCachedFrames    [2 * DRMP3_SRC_CACHE_SIZE_IN_FRAMES]float32
	cachedFrameCount uint32
	iNextFrame       uint32
}

// Drmp3SrcConfig mirrors drmp3_src_config.
type Drmp3SrcConfig struct {
	sampleRateIn      uint32
	sampleRateOut     uint32
	channels          uint32
	algorithm         Drmp3SrcAlgorithm
	cacheSizeInFrames uint32
}

// Drmp3Src mirrors drmp3_src. The C's algo union has a single linear member;
// the port flattens it.
type Drmp3Src struct {
	config    Drmp3SrcConfig
	onRead    Drmp3SrcReadProc
	pUserData any
	bin       [256]float32
	cache     Drmp3SrcCache
	// algo.linear:
	linearAlpha        float64
	isPrevFramesLoaded bool
	isNextFramesLoaded bool
}

// Drmp3SeekPoint mirrors drmp3_seek_point.
type Drmp3SeekPoint struct {
	seekPosInBytes     uint64
	pcmFrameIndex      uint64
	mp3FramesToDiscard uint16
	pcmFramesToDiscard uint16
}

// Drmp3 mirrors the drmp3 struct, field for field in the same order.
// allocationCallbacks is dropped (GC). pcmFrames is the DR_MP3_FLOAT_OUTPUT
// view of the C's uint8[sizeof(float)*DRMP3_MAX_SAMPLES_PER_FRAME].
type Drmp3 struct {
	decoder    Drmp3dec
	frameInfo  Drmp3decFrameInfo
	channels   uint32
	sampleRate uint32
	onRead     Drmp3ReadProc
	onSeek     Drmp3SeekProc
	pUserData  any

	mp3FrameChannels             uint32
	mp3FrameSampleRate           uint32
	pcmFramesConsumedInMP3Frame  uint32
	pcmFramesRemainingInMP3Frame uint32
	pcmFrames                    [DRMP3_MAX_SAMPLES_PER_FRAME]float32
	currentPCMFrame              uint64
	streamCursor                 uint64
	src                          Drmp3Src
	pSeekPoints                  []Drmp3SeekPoint
	seekPointCount               uint32
	dataSize                     int
	dataCapacity                 int
	pData                        []byte
	atEnd                        bool

	memory struct {
		pData          []byte
		dataSize       int
		currentReadPos int
	}

	// Go-only: the File owned by Drmp3InitFile (the C init_file fcloses the
	// FILE* in drmp3_uninit).
	fileOwner File
}

// ---------------------------------------------------------------------------
// g_deq_L12 (the C generates it through the DRMP3_DQ macro; the port computes
// it with float32 division, exactly the constant folding the C compiler does)
// ---------------------------------------------------------------------------

var drmp3_g_deq_L12 [18 * 3]float32

func init() {
	dq := [...]int{3, 7, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383, 32767, 65535, 3, 5, 9}
	i := 0
	for _, x := range dq {
		drmp3_g_deq_L12[i+0] = 9.53674316e-07 / float32(x)
		drmp3_g_deq_L12[i+1] = 7.56931807e-07 / float32(x)
		drmp3_g_deq_L12[i+2] = 6.00777173e-07 / float32(x)
		i += 3
	}
}

// ---------------------------------------------------------------------------
// L12 subband alloc tables (function-local statics in the C)
// ---------------------------------------------------------------------------

var drmp3_g_alloc_L1 = []drmp3L12SubbandAlloc{{76, 4, 32}}
var drmp3_g_alloc_L2M2 = []drmp3L12SubbandAlloc{{60, 4, 4}, {44, 3, 7}, {44, 2, 19}}
var drmp3_g_alloc_L2M1 = []drmp3L12SubbandAlloc{{0, 4, 3}, {16, 4, 8}, {32, 3, 12}, {40, 2, 7}}
var drmp3_g_alloc_L2M1_lowrate = []drmp3L12SubbandAlloc{{44, 4, 2}, {44, 3, 10}}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func drmp3__min(a, b int) int {
	if a > b {
		return b
	}
	return a
}

func drmp3__max(a, b int) int {
	if a < b {
		return b
	}
	return a
}

func drmp3__boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Header field accessors (the DRMP3_HDR_* macros)
// ---------------------------------------------------------------------------

func drmp3__hdr_is_mono(h []byte) bool         { return h[3]&0xC0 == 0xC0 }
func drmp3__hdr_is_ms_stereo(h []byte) bool    { return h[3]&0xE0 == 0x60 }
func drmp3__hdr_is_free_format(h []byte) bool  { return h[2]&0xF0 == 0 }
func drmp3__hdr_is_crc(h []byte) bool          { return h[1]&1 == 0 }
func drmp3__hdr_test_padding(h []byte) bool    { return h[2]&0x2 != 0 }
func drmp3__hdr_test_mpeg1(h []byte) bool      { return h[1]&0x8 != 0 }
func drmp3__hdr_test_not_mpeg25(h []byte) bool { return h[1]&0x10 != 0 }
func drmp3__hdr_test_i_stereo(h []byte) bool   { return h[3]&0x10 != 0 }
func drmp3__hdr_test_ms_stereo(h []byte) bool  { return h[3]&0x20 != 0 }

func drmp3__hdr_get_stereo_mode(h []byte) int     { return int(h[3]>>6) & 3 }
func drmp3__hdr_get_stereo_mode_ext(h []byte) int { return int(h[3]>>4) & 3 }
func drmp3__hdr_get_layer(h []byte) int           { return int(h[1]>>1) & 3 }
func drmp3__hdr_get_bitrate(h []byte) int         { return int(h[2] >> 4) }
func drmp3__hdr_get_sample_rate(h []byte) int     { return int(h[2]>>2) & 3 }

func drmp3__hdr_get_my_sample_rate(h []byte) int {
	return drmp3__hdr_get_sample_rate(h) + (((int(h[1])>>3)&1)+((int(h[1])>>4)&1))*3
}

func drmp3__hdr_is_frame_576(h []byte) bool { return h[1]&14 == 2 }
func drmp3__hdr_is_layer_1(h []byte) bool   { return h[1]&6 == 6 }

// ---------------------------------------------------------------------------
// Bitstream reader
// ---------------------------------------------------------------------------

func drmp3_bs_init(bs *drmp3Bs, data []byte, bytes int) {
	bs.buf = data
	bs.pos = 0
	bs.limit = bytes * 8
}

func drmp3_bs_get_bits(bs *drmp3Bs, n int) uint32 {
	var next, cache uint32
	s := uint32(bs.pos & 7)
	shl := n + int(s)
	p := bs.pos >> 3
	bs.pos += n
	if bs.pos > bs.limit {
		return 0
	}
	next = uint32(bs.buf[p] & (255 >> s))
	p++
	for {
		shl -= 8
		if shl <= 0 {
			break
		}
		cache |= next << uint(shl)
		// The C reads the next byte unconditionally; bytes past the buffer
		// are zero here (see the header deviation notes).
		if p < len(bs.buf) {
			next = uint32(bs.buf[p])
		} else {
			next = 0
		}
		p++
	}
	return cache | (next >> uint(-shl))
}

// ---------------------------------------------------------------------------
// Header validation helpers
// ---------------------------------------------------------------------------

func drmp3__hdr_valid(h []byte) bool {
	return h[0] == 0xff &&
		((h[1]&0xF0) == 0xf0 || (h[1]&0xFE) == 0xe2) &&
		drmp3__hdr_get_layer(h) != 0 &&
		drmp3__hdr_get_bitrate(h) != 15 &&
		drmp3__hdr_get_sample_rate(h) != 3
}

func drmp3__hdr_compare(h1 []byte, h2 []byte) bool {
	return drmp3__hdr_valid(h2) &&
		((h1[1]^h2[1])&0xFE) == 0 &&
		((h1[2]^h2[2])&0x0C) == 0 &&
		drmp3__hdr_is_free_format(h1) == drmp3__hdr_is_free_format(h2)
}

func drmp3__hdr_bitrate_kbps(h []byte) int {
	return 2 * int(drmp3_halfrate[drmp3__boolToInt(drmp3__hdr_test_mpeg1(h))][drmp3__hdr_get_layer(h)-1][drmp3__hdr_get_bitrate(h)])
}

func drmp3__hdr_sample_rate_hz(h []byte) int {
	shift := drmp3__boolToInt(!drmp3__hdr_test_mpeg1(h)) + drmp3__boolToInt(!drmp3__hdr_test_not_mpeg25(h))
	return int(drmp3_g_hz[drmp3__hdr_get_sample_rate(h)]) >> uint(shift)
}

func drmp3__hdr_frame_samples(h []byte) int {
	if drmp3__hdr_is_layer_1(h) {
		return 384
	}
	if drmp3__hdr_is_frame_576(h) {
		return 1152 >> 1
	}
	return 1152
}

func drmp3__hdr_frame_bytes(h []byte, freeFormatSize int) int {
	frameBytes := int(uint32(drmp3__hdr_frame_samples(h)) * uint32(drmp3__hdr_bitrate_kbps(h)) * 125 / uint32(drmp3__hdr_sample_rate_hz(h)))
	if drmp3__hdr_is_layer_1(h) {
		frameBytes &^= 3 /* slot align */
	}
	if frameBytes != 0 {
		return frameBytes
	}
	return freeFormatSize
}

func drmp3__hdr_padding(h []byte) int {
	if drmp3__hdr_test_padding(h) {
		if drmp3__hdr_is_layer_1(h) {
			return 4
		}
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// Layer I/II (drmp3_L12_*)
// ---------------------------------------------------------------------------

func drmp3_L12_subband_alloc_table(hdr []byte, sci *drmp3L12ScaleInfo) []drmp3L12SubbandAlloc {
	var alloc []drmp3L12SubbandAlloc
	mode := drmp3__hdr_get_stereo_mode(hdr)
	stereoBands := 0
	if mode == DRMP3_MODE_MONO {
		stereoBands = 0
	} else if mode == DRMP3_MODE_JOINT_STEREO {
		stereoBands = (drmp3__hdr_get_stereo_mode_ext(hdr) << 2) + 4
	} else {
		stereoBands = 32
	}

	var nbands int
	if drmp3__hdr_is_layer_1(hdr) {
		alloc = drmp3_g_alloc_L1
		nbands = 32
	} else if !drmp3__hdr_test_mpeg1(hdr) {
		alloc = drmp3_g_alloc_L2M2
		nbands = 30
	} else {
		sampleRateIdx := drmp3__hdr_get_sample_rate(hdr)
		kbps := uint32(drmp3__hdr_bitrate_kbps(hdr))
		if mode != DRMP3_MODE_MONO {
			kbps >>= 1
		}
		if kbps == 0 { /* free-format */
			kbps = 192
		}

		alloc = drmp3_g_alloc_L2M1
		nbands = 27
		if kbps < 56 {
			alloc = drmp3_g_alloc_L2M1_lowrate
			if sampleRateIdx == 2 {
				nbands = 12
			} else {
				nbands = 8
			}
		} else if kbps >= 96 && sampleRateIdx != 1 {
			nbands = 30
		}
	}

	sci.total_bands = uint8(nbands)
	sci.stereo_bands = uint8(drmp3__min(stereoBands, nbands))

	return alloc
}

func drmp3_L12_read_scalefactors(bs *drmp3Bs, pba []uint8, scfcod []uint8, bands int, scf []float32) {
	scfIdx := 0
	for i := 0; i < bands; i++ {
		s := float32(0)
		ba := int(pba[i])
		mask := 0
		if ba != 0 {
			mask = 4 + ((19 >> scfcod[i]) & 3)
		}
		for m := 4; m != 0; m >>= 1 {
			if mask&m != 0 {
				b := int(drmp3_bs_get_bits(bs, 6))
				s = drmp3_g_deq_L12[ba*3-6+b%3] * float32(int32(1<<21)>>uint(b/3))
			}
			scf[scfIdx] = s
			scfIdx++
		}
	}
}

func drmp3_L12_read_scale_info(hdr []byte, bs *drmp3Bs, sci *drmp3L12ScaleInfo) {
	subbandAlloc := drmp3_L12_subband_alloc_table(hdr, sci)
	subbandAllocIdx := 0

	k := 0
	baBits := 0
	baCodeTabOfs := 0

	for i := 0; i < int(sci.total_bands); i++ {
		var ba uint8
		if i == k {
			k += int(subbandAlloc[subbandAllocIdx].band_count)
			baBits = int(subbandAlloc[subbandAllocIdx].code_tab_width)
			baCodeTabOfs = int(subbandAlloc[subbandAllocIdx].tab_offset)
			subbandAllocIdx++
		}
		ba = drmp3_g_bitalloc_code_tab[baCodeTabOfs+int(drmp3_bs_get_bits(bs, baBits))]
		sci.bitalloc[2*i] = ba
		if i < int(sci.stereo_bands) {
			ba = drmp3_g_bitalloc_code_tab[baCodeTabOfs+int(drmp3_bs_get_bits(bs, baBits))]
		}
		if sci.stereo_bands != 0 {
			sci.bitalloc[2*i+1] = ba
		} else {
			sci.bitalloc[2*i+1] = 0
		}
	}

	for i := 0; i < 2*int(sci.total_bands); i++ {
		if sci.bitalloc[i] != 0 {
			if drmp3__hdr_is_layer_1(hdr) {
				sci.scfcod[i] = 2
			} else {
				sci.scfcod[i] = uint8(drmp3_bs_get_bits(bs, 2))
			}
		} else {
			sci.scfcod[i] = 6
		}
	}

	drmp3_L12_read_scalefactors(bs, sci.bitalloc[:], sci.scfcod[:], int(sci.total_bands)*2, sci.scf[:])

	for i := int(sci.stereo_bands); i < int(sci.total_bands); i++ {
		sci.bitalloc[2*i+1] = 0
	}
}

func drmp3_L12_dequantize_granule(grbuf []float32, bs *drmp3Bs, sci *drmp3L12ScaleInfo, groupSize int) int {
	choff := 576
	for j := 0; j < 4; j++ {
		dstOfs := groupSize * j
		for i := 0; i < 2*int(sci.total_bands); i++ {
			ba := int(sci.bitalloc[i])
			if ba != 0 {
				if ba < 17 {
					half := (1 << uint(ba-1)) - 1
					for k := 0; k < groupSize; k++ {
						grbuf[dstOfs+k] = float32(int32(drmp3_bs_get_bits(bs, ba)) - int32(half))
					}
				} else {
					mod := uint32((2 << uint(ba-17)) + 1)                 /* 3, 5, 9 */
					code := drmp3_bs_get_bits(bs, int(mod)+2-int(mod>>3)) /* 5, 7, 10 */
					for k := 0; k < groupSize; k++ {
						grbuf[dstOfs+k] = float32(int32(code%mod - mod/2))
						code /= mod
					}
				}
			}
			dstOfs += choff
			choff = 18 - choff
		}
	}
	return groupSize * 4
}

func drmp3_L12_apply_scf_384(sci *drmp3L12ScaleInfo, scf []float32, dst []float32) {
	n := (int(sci.total_bands) - int(sci.stereo_bands)) * 18
	copy(dst[576+int(sci.stereo_bands)*18:576+int(sci.stereo_bands)*18+n], dst[int(sci.stereo_bands)*18:int(sci.stereo_bands)*18+n])
	dstOfs := 0
	scfOfs := 0
	for i := 0; i < int(sci.total_bands); i++ {
		for k := 0; k < 12; k++ {
			dst[dstOfs+k+0] *= scf[scfOfs+0]
			dst[dstOfs+k+576] *= scf[scfOfs+3]
		}
		dstOfs += 18
		scfOfs += 6
	}
}

// ---------------------------------------------------------------------------
// Layer III (drmp3_L3_*)
// ---------------------------------------------------------------------------

func drmp3_L3_read_side_info(bs *drmp3Bs, gr []drmp3L3GrInfo, hdr []byte) int {
	var tables uint32
	var scfsi uint32
	mainDataBegin := 0
	part23Sum := 0
	grCount := 1
	if !drmp3__hdr_is_mono(hdr) {
		grCount = 2
	}
	srIdx := drmp3__hdr_get_my_sample_rate(hdr)
	if srIdx != 0 {
		srIdx--
	}

	if drmp3__hdr_test_mpeg1(hdr) {
		grCount *= 2
		mainDataBegin = int(drmp3_bs_get_bits(bs, 9))
		scfsi = drmp3_bs_get_bits(bs, 7+grCount)
	} else {
		mainDataBegin = int(drmp3_bs_get_bits(bs, 8+grCount) >> uint(grCount))
	}

	gi := 0
	for {
		if drmp3__hdr_is_mono(hdr) {
			scfsi <<= 4
		}
		gr[gi].part_23_length = uint16(drmp3_bs_get_bits(bs, 12))
		part23Sum += int(gr[gi].part_23_length)
		gr[gi].big_values = uint16(drmp3_bs_get_bits(bs, 9))
		if gr[gi].big_values > 288 {
			return -1
		}
		gr[gi].global_gain = uint8(drmp3_bs_get_bits(bs, 8))
		if drmp3__hdr_test_mpeg1(hdr) {
			gr[gi].scalefac_compress = uint16(drmp3_bs_get_bits(bs, 4))
		} else {
			gr[gi].scalefac_compress = uint16(drmp3_bs_get_bits(bs, 9))
		}
		gr[gi].sfbtab = drmp3_g_scf_long[srIdx][:]
		gr[gi].n_long_sfb = 22
		gr[gi].n_short_sfb = 0
		if drmp3_bs_get_bits(bs, 1) != 0 {
			gr[gi].block_type = uint8(drmp3_bs_get_bits(bs, 2))
			if gr[gi].block_type == 0 {
				return -1
			}
			gr[gi].mixed_block_flag = uint8(drmp3_bs_get_bits(bs, 1))
			gr[gi].region_count[0] = 7
			gr[gi].region_count[1] = 255
			if gr[gi].block_type == DRMP3_SHORT_BLOCK_TYPE {
				scfsi &= 0x0F0F
				if gr[gi].mixed_block_flag == 0 {
					gr[gi].region_count[0] = 8
					gr[gi].sfbtab = drmp3_g_scf_short[srIdx][:]
					gr[gi].n_long_sfb = 0
					gr[gi].n_short_sfb = 39
				} else {
					gr[gi].sfbtab = drmp3_g_scf_mixed[srIdx][:]
					if drmp3__hdr_test_mpeg1(hdr) {
						gr[gi].n_long_sfb = 8
					} else {
						gr[gi].n_long_sfb = 6
					}
					gr[gi].n_short_sfb = 30
				}
			}
			tables = drmp3_bs_get_bits(bs, 10)
			tables <<= 5
			gr[gi].subblock_gain[0] = uint8(drmp3_bs_get_bits(bs, 3))
			gr[gi].subblock_gain[1] = uint8(drmp3_bs_get_bits(bs, 3))
			gr[gi].subblock_gain[2] = uint8(drmp3_bs_get_bits(bs, 3))
		} else {
			gr[gi].block_type = 0
			gr[gi].mixed_block_flag = 0
			tables = drmp3_bs_get_bits(bs, 15)
			gr[gi].region_count[0] = uint8(drmp3_bs_get_bits(bs, 4))
			gr[gi].region_count[1] = uint8(drmp3_bs_get_bits(bs, 3))
			gr[gi].region_count[2] = 255
		}
		gr[gi].table_select[0] = uint8(tables >> 10)
		gr[gi].table_select[1] = uint8((tables >> 5) & 31)
		gr[gi].table_select[2] = uint8(tables & 31)
		if drmp3__hdr_test_mpeg1(hdr) {
			gr[gi].preflag = uint8(drmp3_bs_get_bits(bs, 1))
		} else {
			if gr[gi].scalefac_compress >= 500 {
				gr[gi].preflag = 1
			} else {
				gr[gi].preflag = 0
			}
		}
		gr[gi].scalefac_scale = uint8(drmp3_bs_get_bits(bs, 1))
		gr[gi].count1_table = uint8(drmp3_bs_get_bits(bs, 1))
		gr[gi].scfsi = uint8((scfsi >> 12) & 15)
		scfsi <<= 4
		gi++
		grCount--
		if grCount == 0 {
			break
		}
	}

	if part23Sum+bs.pos > bs.limit+mainDataBegin*8 {
		return -1
	}

	return mainDataBegin
}

func drmp3_L3_read_scalefactors(scf []uint8, istPos []uint8, scfSize []uint8, scfCount []uint8, bitbuf *drmp3Bs, scfsi int) {
	scfOfs := 0
	istOfs := 0
	for i := 0; i < 4 && scfCount[i] != 0; i++ {
		cnt := int(scfCount[i])
		if scfsi&8 != 0 {
			copy(scf[scfOfs:scfOfs+cnt], istPos[istOfs:istOfs+cnt])
		} else {
			bits := int(scfSize[i])
			if bits == 0 {
				for k := 0; k < cnt; k++ {
					scf[scfOfs+k] = 0
					istPos[istOfs+k] = 0
				}
			} else {
				maxScf := -1
				if scfsi < 0 {
					maxScf = (1 << uint(bits)) - 1
				}
				for k := 0; k < cnt; k++ {
					s := int(drmp3_bs_get_bits(bitbuf, bits))
					if s == maxScf {
						istPos[istOfs+k] = 0xFF // (uint8)-1
					} else {
						istPos[istOfs+k] = uint8(s)
					}
					scf[scfOfs+k] = uint8(s)
				}
			}
		}
		istOfs += cnt
		scfOfs += cnt
		scfsi *= 2
	}
	scf[scfOfs+0] = 0
	scf[scfOfs+1] = 0
	scf[scfOfs+2] = 0
}

func drmp3_L3_ldexp_q2(y float32, expQ2 int) float32 {
	for {
		e := expQ2
		if e > 30*4 {
			e = 30 * 4
		}
		y *= drmp3_g_expfrac[e&3] * float32(int32(1<<30)>>uint(e>>2))
		expQ2 -= e
		if expQ2 <= 0 {
			break
		}
	}
	return y
}

func drmp3_L3_decode_scalefactors(hdr []byte, istPos []uint8, bs *drmp3Bs, gr *drmp3L3GrInfo, scf []float32, ch int) {
	partIdx := drmp3__boolToInt(gr.n_short_sfb != 0) + drmp3__boolToInt(gr.n_long_sfb == 0)
	scfPartition := drmp3_g_scf_partitions[partIdx][:]
	var scfSize [4]uint8
	var iscf [40]uint8
	scfShift := int(gr.scalefac_scale) + 1
	scfsi := int(gr.scfsi)

	if drmp3__hdr_test_mpeg1(hdr) {
		part := int(drmp3_g_scfc_decode[gr.scalefac_compress])
		scfSize[1] = uint8(part >> 2)
		scfSize[0] = scfSize[1]
		scfSize[3] = uint8(part & 3)
		scfSize[2] = scfSize[3]
	} else {
		ist := 0
		if drmp3__hdr_test_i_stereo(hdr) && ch != 0 {
			ist = 1
		}
		sfc := int(gr.scalefac_compress >> uint(ist))
		k := ist * 3 * 4
		var modprod int
		for {
			if sfc < 0 {
				break
			}
			modprod = 1
			for i := 3; i >= 0; i-- {
				scfSize[i] = uint8(sfc / modprod % int(drmp3_g_mod[k+i]))
				modprod *= int(drmp3_g_mod[k+i])
			}
			sfc -= modprod
			k += 4
		}
		scfPartition = scfPartition[k:]
		scfsi = -16
	}
	drmp3_L3_read_scalefactors(iscf[:], istPos, scfSize[:], scfPartition, bs, scfsi)

	if gr.n_short_sfb != 0 {
		sh := uint(3 - scfShift)
		for i := 0; i < int(gr.n_short_sfb); i += 3 {
			iscf[int(gr.n_long_sfb)+i+0] += gr.subblock_gain[0] << sh
			iscf[int(gr.n_long_sfb)+i+1] += gr.subblock_gain[1] << sh
			iscf[int(gr.n_long_sfb)+i+2] += gr.subblock_gain[2] << sh
		}
	} else if gr.preflag != 0 {
		for i := 0; i < 10; i++ {
			iscf[11+i] += drmp3_g_preamp[i]
		}
	}

	gainExp := int(gr.global_gain) + DRMP3_BITS_DEQUANTIZER_OUT*4 - 210
	if drmp3__hdr_is_ms_stereo(hdr) {
		gainExp -= 2
	}
	gain := drmp3_L3_ldexp_q2(1<<(DRMP3_MAX_SCFI/4), DRMP3_MAX_SCFI-gainExp)
	for i := 0; i < int(gr.n_long_sfb)+int(gr.n_short_sfb); i++ {
		scf[i] = drmp3_L3_ldexp_q2(gain, int(iscf[i])<<uint(scfShift))
	}
}

func drmp3_L3_pow_43(x int) float32 {
	var frac float32
	sign := 0
	mult := 256

	if x < 129 {
		return drmp3_g_pow43[16+x]
	}

	if x < 1024 {
		mult = 16
		x <<= 3
	}

	sign = 2 * x & 64
	frac = float32((x&63)-sign) / float32((x&^63)+sign)
	poly := (4.0 / 3) + float32(frac*(2.0/9))
	return drmp3_g_pow43[16+((x+sign)>>6)] * (1 + float32(frac*poly)) * float32(mult)
}

func drmp3_L3_huffman(dst []float32, bs *drmp3Bs, grInfo *drmp3L3GrInfo, scf []float32, layer3grLimit int) {
	one := float32(0)
	ireg := 0
	bigValCnt := int(grInfo.big_values)
	sfb := grInfo.sfbtab
	sfbIdx := 0
	nextPtr := bs.pos / 8
	// Prefetch 4 bytes; bytes past the buffer read as zero (see header note).
	bsCache := (((drmp3__bs_byte(bs, nextPtr)*256+drmp3__bs_byte(bs, nextPtr+1))*256+drmp3__bs_byte(bs, nextPtr+2))*256 + drmp3__bs_byte(bs, nextPtr+3)) << uint(bs.pos&7)
	pairsToDecode := 0
	np := 0
	bsSh := (bs.pos & 7) - 8
	nextPtr += 4
	dstIdx := 0
	scfIdx := 0

	checkBits := func() {
		for bsSh >= 0 {
			bsCache |= drmp3__bs_byte(bs, nextPtr) << uint(bsSh)
			nextPtr++
			bsSh -= 8
		}
	}

	for bigValCnt > 0 {
		tabNum := int(grInfo.table_select[ireg])
		sfbCnt := int(grInfo.region_count[ireg])
		ireg++
		codebook := drmp3_tabs[int(drmp3_tabindex[tabNum]):]
		linbits := int(drmp3_g_linbits[tabNum])
		if linbits != 0 {
			for {
				np = int(sfb[sfbIdx]) / 2
				sfbIdx++
				pairsToDecode = drmp3__min(bigValCnt, np)
				one = scf[scfIdx]
				scfIdx++
				for {
					w := 5
					leaf := int(codebook[int(bsCache>>uint(32-w))])
					for leaf < 0 {
						bsCache <<= uint(w)
						bsSh += w
						w = leaf & 7
						leaf = int(codebook[int(bsCache>>uint(32-w))-(leaf>>3)])
					}
					bsCache <<= uint(leaf >> 8)
					bsSh += int(leaf >> 8)

					for j := 0; j < 2; j++ {
						lsb := leaf & 0x0F
						if lsb == 15 {
							lsb += int(bsCache >> uint(32-linbits))
							bsCache <<= uint(linbits)
							bsSh += linbits
							checkBits()
							sign := float32(1)
							if int32(bsCache) < 0 {
								sign = -1
							}
							dst[dstIdx] = one * drmp3_L3_pow_43(lsb) * sign
						} else {
							dst[dstIdx] = drmp3_g_pow43[16+lsb-16*int(bsCache>>31)] * one
						}
						if lsb != 0 {
							bsCache <<= 1
							bsSh++
						}
						dstIdx++
						leaf >>= 4
					}
					checkBits()
					pairsToDecode--
					if pairsToDecode == 0 {
						break
					}
				}
				bigValCnt -= np
				if bigValCnt <= 0 || sfbCnt <= 0 {
					break
				}
				sfbCnt--
			}
		} else {
			for {
				np = int(sfb[sfbIdx]) / 2
				sfbIdx++
				pairsToDecode = drmp3__min(bigValCnt, np)
				one = scf[scfIdx]
				scfIdx++
				for {
					w := 5
					leaf := int(codebook[int(bsCache>>uint(32-w))])
					for leaf < 0 {
						bsCache <<= uint(w)
						bsSh += w
						w = leaf & 7
						leaf = int(codebook[int(bsCache>>uint(32-w))-(leaf>>3)])
					}
					bsCache <<= uint(leaf >> 8)
					bsSh += int(leaf >> 8)

					for j := 0; j < 2; j++ {
						lsb := leaf & 0x0F
						dst[dstIdx] = drmp3_g_pow43[16+lsb-16*int(bsCache>>31)] * one
						if lsb != 0 {
							bsCache <<= 1
							bsSh++
						}
						dstIdx++
						leaf >>= 4
					}
					checkBits()
					pairsToDecode--
					if pairsToDecode == 0 {
						break
					}
				}
				bigValCnt -= np
				if bigValCnt <= 0 || sfbCnt <= 0 {
					break
				}
				sfbCnt--
			}
		}
	}

	reloadScalefactor := func() bool {
		np--
		if np == 0 {
			np = int(sfb[sfbIdx]) / 2
			sfbIdx++
			if np == 0 {
				return false
			}
			one = scf[scfIdx]
			scfIdx++
		}
		return true
	}

	np = 1 - bigValCnt
	for {
		var codebookCount1 []uint8
		if grInfo.count1_table != 0 {
			codebookCount1 = drmp3_tab33[:]
		} else {
			codebookCount1 = drmp3_tab32[:]
		}
		leaf := int(codebookCount1[int(bsCache>>uint(32-4))])
		if leaf&8 == 0 {
			// (leaf & 3) is never 0 for the shipped tables when this second
			// lookup runs, so the 32-(leaf&3) shift is never 32.
			leaf = int(codebookCount1[(leaf>>3)+int(bsCache<<4>>uint(32-(leaf&3)))])
		}
		bsCache <<= uint(leaf & 7)
		bsSh += int(leaf & 7)
		if nextPtr*8-24+bsSh > layer3grLimit {
			break
		}
		if !reloadScalefactor() {
			break
		}
		if leaf&(128>>0) != 0 {
			if int32(bsCache) < 0 {
				dst[dstIdx+0] = -one
			} else {
				dst[dstIdx+0] = one
			}
			bsCache <<= 1
			bsSh++
		}
		if leaf&(128>>1) != 0 {
			if int32(bsCache) < 0 {
				dst[dstIdx+1] = -one
			} else {
				dst[dstIdx+1] = one
			}
			bsCache <<= 1
			bsSh++
		}
		if !reloadScalefactor() {
			break
		}
		if leaf&(128>>2) != 0 {
			if int32(bsCache) < 0 {
				dst[dstIdx+2] = -one
			} else {
				dst[dstIdx+2] = one
			}
			bsCache <<= 1
			bsSh++
		}
		if leaf&(128>>3) != 0 {
			if int32(bsCache) < 0 {
				dst[dstIdx+3] = -one
			} else {
				dst[dstIdx+3] = one
			}
			bsCache <<= 1
			bsSh++
		}
		checkBits()
		dstIdx += 4
	}

	bs.pos = layer3grLimit
}

// drmp3__bs_byte reads a byte of the bitstream buffer, zero beyond the end
// (the C reads adjacent scratch memory; see the header deviation notes).
func drmp3__bs_byte(bs *drmp3Bs, i int) uint32 {
	if i >= 0 && i < len(bs.buf) {
		return uint32(bs.buf[i])
	}
	return 0
}

func drmp3_L3_midside_stereo(left []float32, n int) {
	right := left[576:]
	// C: if (drmp3_have_simd()) for (; i < n - 3; i += 4) { ... } — the
	// vector loop covers n & ^3 elements, the scalar loop the remainder.
	i := 0
	if drmp3HaveSIMD && !drmp3ForceScalarForTest {
		i = drmp3__simd_midside(left, right, n)
	}
	for ; i < n; i++ {
		a := left[i]
		b := right[i]
		left[i] = a + b
		right[i] = a - b
	}
}

func drmp3_L3_intensity_stereo_band(left []float32, n int, kl float32, kr float32) {
	for i := 0; i < n; i++ {
		left[i+576] = left[i] * kr
		left[i] = left[i] * kl
	}
}

func drmp3_L3_stereo_top_band(right []float32, sfb []uint8, nbands int, maxBand []int) {
	maxBand[0] = -1
	maxBand[1] = -1
	maxBand[2] = -1

	rightOfs := 0
	for i := 0; i < nbands; i++ {
		for k := 0; k < int(sfb[i]); k += 2 {
			if right[rightOfs+k] != 0 || right[rightOfs+k+1] != 0 {
				maxBand[i%3] = i
				break
			}
		}
		rightOfs += int(sfb[i])
	}
}

func drmp3_L3_stereo_process(left []float32, istPos []uint8, sfb []uint8, hdr []byte, maxBand []int, mpeg2Sh int) {
	maxPos := uint(64)
	if drmp3__hdr_test_mpeg1(hdr) {
		maxPos = 7
	}

	leftOfs := 0
	for i := 0; sfb[i] != 0; i++ {
		ipos := uint(istPos[i])
		if i > maxBand[i%3] && ipos < maxPos {
			var kl, kr float32
			s := float32(1)
			if drmp3__hdr_test_ms_stereo(hdr) {
				s = 1.41421356
			}
			if drmp3__hdr_test_mpeg1(hdr) {
				kl = drmp3_g_pan[2*ipos]
				kr = drmp3_g_pan[2*ipos+1]
			} else {
				kl = 1
				kr = drmp3_L3_ldexp_q2(1, (int(ipos)+1)>>1<<uint(mpeg2Sh))
				if ipos&1 != 0 {
					kl = kr
					kr = 1
				}
			}
			drmp3_L3_intensity_stereo_band(left[leftOfs:], int(sfb[i]), kl*s, kr*s)
		} else if drmp3__hdr_test_ms_stereo(hdr) {
			drmp3_L3_midside_stereo(left[leftOfs:], int(sfb[i]))
		}
		leftOfs += int(sfb[i])
	}
}

func drmp3_L3_intensity_stereo(left []float32, istPos []uint8, gr []drmp3L3GrInfo, hdr []byte) {
	var maxBand [3]int
	nSfb := int(gr[0].n_long_sfb) + int(gr[0].n_short_sfb)
	maxBlocks := 1
	if gr[0].n_short_sfb != 0 {
		maxBlocks = 3
	}

	drmp3_L3_stereo_top_band(left[576:], gr[0].sfbtab, nSfb, maxBand[:])
	if gr[0].n_long_sfb != 0 {
		m := drmp3__max(drmp3__max(maxBand[0], maxBand[1]), maxBand[2])
		maxBand[0] = m
		maxBand[1] = m
		maxBand[2] = m
	}
	for i := 0; i < maxBlocks; i++ {
		defaultPos := 0
		if drmp3__hdr_test_mpeg1(hdr) {
			defaultPos = 3
		}
		itop := nSfb - maxBlocks + i
		prev := itop - maxBlocks
		if maxBand[i] >= prev {
			istPos[itop] = uint8(defaultPos)
		} else {
			istPos[itop] = istPos[prev]
		}
	}
	drmp3_L3_stereo_process(left, istPos, gr[0].sfbtab, hdr, maxBand[:], int(gr[1].scalefac_scale)&1)
}

func drmp3_L3_reorder(grbuf []float32, scratch []float32, sfb []uint8) {
	srcOfs := 0
	dstOfs := 0
	for {
		length := int(sfb[0])
		if length == 0 {
			break
		}
		for i := 0; i < length; i++ {
			scratch[dstOfs+0] = grbuf[srcOfs+i+0*length]
			scratch[dstOfs+1] = grbuf[srcOfs+i+1*length]
			scratch[dstOfs+2] = grbuf[srcOfs+i+2*length]
			dstOfs += 3
		}
		sfb = sfb[3:]
		// The C advances src by len (the inner loop's src++) plus 2*len (the
		// outer for-post) = 3*len per group.
		srcOfs += 3 * length
	}
	copy(grbuf[:dstOfs], scratch[:dstOfs])
}

func drmp3_L3_antialias(grbuf []float32, nbands int) {
	grbufOfs := 0
	for ; nbands > 0; nbands-- {
		if drmp3HaveSIMD && !drmp3ForceScalarForTest {
			// C SIMD path: two 4-wide iterations cover i = 0..7 exactly,
			// so the scalar tail never runs.
			drmp3__simd_antialias_band(grbuf[grbufOfs:], &drmp3_g_aa)
		} else {
			for i := 0; i < 8; i++ {
				u := grbuf[grbufOfs+18+i]
				d := grbuf[grbufOfs+17-i]
				grbuf[grbufOfs+18+i] = float32(u*drmp3_g_aa[0][i]) - float32(d*drmp3_g_aa[1][i])
				grbuf[grbufOfs+17-i] = float32(u*drmp3_g_aa[1][i]) + float32(d*drmp3_g_aa[0][i])
			}
		}
		grbufOfs += 18
	}
}

func drmp3_L3_dct3_9(y []float32) {
	s0 := y[0]
	s2 := y[2]
	s4 := y[4]
	s6 := y[6]
	s8 := y[8]
	t0 := s0 + float32(s6*0.5)
	s0 -= s6
	t4 := float32((s4 + s2) * 0.93969262)
	t2 := float32((s8 + s2) * 0.76604444)
	s6 = float32((s4 - s8) * 0.17364818)
	s4 += s8 - s2

	s2 = s0 - float32(s4*0.5)
	y[4] = s4 + s0
	s8 = t0 - t2 + s6
	s0 = t0 - t4 + t2
	s4 = t0 + t4 - s6

	s1 := y[1]
	s3 := y[3]
	s5 := y[5]
	s7 := y[7]

	s3 = float32(s3 * 0.86602540)
	t0 = float32((s5 + s1) * 0.98480775)
	t4 = float32((s5 - s7) * 0.34202014)
	t2 = float32((s1 + s7) * 0.64278761)
	s1 = float32((s1 - s5 - s7) * 0.86602540)

	s5 = t0 - s3 - t2
	s7 = t4 - s3 - t0
	s3 = t4 + s3 - t2

	y[0] = s4 - s7
	y[1] = s2 + s1
	y[2] = s0 - s3
	y[3] = s8 + s5
	y[5] = s8 - s5
	y[6] = s0 + s3
	y[7] = s2 - s1
	y[8] = s4 + s7
}

func drmp3_L3_imdct36(grbuf []float32, overlap []float32, window []float32, nbands int) {
	grbufOfs := 0
	overlapOfs := 0
	for j := 0; j < nbands; j++ {
		var co, si [9]float32
		co[0] = -grbuf[grbufOfs+0]
		si[0] = grbuf[grbufOfs+17]
		for i := 0; i < 4; i++ {
			si[8-2*i] = grbuf[grbufOfs+4*i+1] - grbuf[grbufOfs+4*i+2]
			co[1+2*i] = grbuf[grbufOfs+4*i+1] + grbuf[grbufOfs+4*i+2]
			si[7-2*i] = grbuf[grbufOfs+4*i+4] - grbuf[grbufOfs+4*i+3]
			co[2+2*i] = -(grbuf[grbufOfs+4*i+3] + grbuf[grbufOfs+4*i+4])
		}
		drmp3_L3_dct3_9(co[:])
		drmp3_L3_dct3_9(si[:])

		si[1] = -si[1]
		si[3] = -si[3]
		si[5] = -si[5]
		si[7] = -si[7]

		// C: if (drmp3_have_simd()) for (; i < 8; i += 4) { ... } then the
		// scalar loop runs for the single remaining i = 8.
		i := 0
		if drmp3HaveSIMD && !drmp3ForceScalarForTest {
			drmp3__simd_imdct36_tail(grbuf[grbufOfs:], overlap[overlapOfs:], window, co[:], si[:], drmp3_g_twid9[:])
			i = 8
		}
		for ; i < 9; i++ {
			ovl := overlap[overlapOfs+i]
			sum := float32(co[i]*drmp3_g_twid9[9+i]) + float32(si[i]*drmp3_g_twid9[0+i])
			overlap[overlapOfs+i] = float32(co[i]*drmp3_g_twid9[0+i]) - float32(si[i]*drmp3_g_twid9[9+i])
			grbuf[grbufOfs+i] = float32(ovl*window[0+i]) - float32(sum*window[9+i])
			grbuf[grbufOfs+17-i] = float32(ovl*window[9+i]) + float32(sum*window[0+i])
		}
		grbufOfs += 18
		overlapOfs += 9
	}
}

func drmp3_L3_idct3(x0 float32, x1 float32, x2 float32, dst []float32) {
	m1 := float32(x1 * 0.86602540)
	a1 := x0 - float32(x2*0.5)
	dst[1] = x0 + x2
	dst[0] = a1 + m1
	dst[2] = a1 - m1
}

func drmp3_L3_imdct12(x []float32, dst []float32, overlap []float32) {
	var co, si [3]float32

	drmp3_L3_idct3(-x[0], x[6]+x[3], x[12]+x[9], co[:])
	drmp3_L3_idct3(x[15], x[12]-x[9], x[6]-x[3], si[:])
	si[1] = -si[1]

	for i := 0; i < 3; i++ {
		ovl := overlap[i]
		sum := float32(co[i]*drmp3_g_twid3[3+i]) + float32(si[i]*drmp3_g_twid3[0+i])
		overlap[i] = float32(co[i]*drmp3_g_twid3[0+i]) - float32(si[i]*drmp3_g_twid3[3+i])
		dst[i] = float32(ovl*drmp3_g_twid3[2-i]) - float32(sum*drmp3_g_twid3[5-i])
		dst[5-i] = float32(ovl*drmp3_g_twid3[5-i]) + float32(sum*drmp3_g_twid3[2-i])
	}
}

func drmp3_L3_imdct_short(grbuf []float32, overlap []float32, nbands int) {
	grbufOfs := 0
	overlapOfs := 0
	for ; nbands > 0; nbands-- {
		var tmp [18]float32
		copy(tmp[:], grbuf[grbufOfs:grbufOfs+18])
		copy(grbuf[grbufOfs:grbufOfs+6], overlap[overlapOfs:overlapOfs+6])
		drmp3_L3_imdct12(tmp[0:], grbuf[grbufOfs+6:], overlap[overlapOfs+6:])
		drmp3_L3_imdct12(tmp[1:], grbuf[grbufOfs+12:], overlap[overlapOfs+6:])
		drmp3_L3_imdct12(tmp[2:], overlap[overlapOfs:], overlap[overlapOfs+6:])
		overlapOfs += 9
		grbufOfs += 18
	}
}

func drmp3_L3_change_sign(grbuf []float32) {
	grbufOfs := 18
	for b := 0; b < 32; b += 2 {
		for i := 1; i < 18; i += 2 {
			grbuf[grbufOfs+i] = -grbuf[grbufOfs+i]
		}
		grbufOfs += 36
	}
}

func drmp3_L3_imdct_gr(grbuf []float32, overlap []float32, blockType uint, nLongBands uint) {
	grbufOfs := 0
	overlapOfs := 0
	if nLongBands != 0 {
		drmp3_L3_imdct36(grbuf[grbufOfs:], overlap[overlapOfs:], drmp3_g_mdct_window[0][:], int(nLongBands))
		grbufOfs += 18 * int(nLongBands)
		overlapOfs += 9 * int(nLongBands)
	}
	if blockType == DRMP3_SHORT_BLOCK_TYPE {
		drmp3_L3_imdct_short(grbuf[grbufOfs:], overlap[overlapOfs:], 32-int(nLongBands))
	} else {
		w := 0
		if blockType == DRMP3_STOP_BLOCK_TYPE {
			w = 1
		}
		drmp3_L3_imdct36(grbuf[grbufOfs:], overlap[overlapOfs:], drmp3_g_mdct_window[w][:], 32-int(nLongBands))
	}
}

func drmp3_L3_save_reservoir(h *Drmp3dec, s *drmp3decScratch) {
	pos := (s.bs.pos + 7) / 8
	remains := s.bs.limit/8 - pos
	if remains > DRMP3_MAX_BITRESERVOIR_BYTES {
		pos += remains - DRMP3_MAX_BITRESERVOIR_BYTES
		remains = DRMP3_MAX_BITRESERVOIR_BYTES
	}
	if remains > 0 {
		copy(h.reserv_buf[:remains], s.maindata[pos:pos+remains])
	}
	h.reserv = remains
}

func drmp3_L3_restore_reservoir(h *Drmp3dec, bs *drmp3Bs, s *drmp3decScratch, mainDataBegin int) bool {
	frameBytes := (bs.limit - bs.pos) / 8
	bytesHave := drmp3__min(h.reserv, mainDataBegin)
	srcOfs := drmp3__max(0, h.reserv-mainDataBegin)
	copy(s.maindata[:bytesHave], h.reserv_buf[srcOfs:srcOfs+bytesHave])
	copy(s.maindata[bytesHave:bytesHave+frameBytes], bs.buf[bs.pos/8:bs.pos/8+frameBytes])
	drmp3_bs_init(&s.bs, s.maindata[:], bytesHave+frameBytes)
	return h.reserv >= mainDataBegin
}

func drmp3_L3_decode(h *Drmp3dec, s *drmp3decScratch, grInfo []drmp3L3GrInfo, nch int) {
	for ch := 0; ch < nch; ch++ {
		layer3grLimit := s.bs.pos + int(grInfo[ch].part_23_length)
		drmp3_L3_decode_scalefactors(h.header[:], s.ist_pos[ch][:], &s.bs, &grInfo[ch], s.scf[:], ch)
		drmp3_L3_huffman(s.grbuf[ch*576:(ch+1)*576], &s.bs, &grInfo[ch], s.scf[:], layer3grLimit)
	}

	if drmp3__hdr_test_i_stereo(h.header[:]) {
		drmp3_L3_intensity_stereo(s.grbuf[:], s.ist_pos[1][:], grInfo, h.header[:])
	} else if drmp3__hdr_is_ms_stereo(h.header[:]) {
		drmp3_L3_midside_stereo(s.grbuf[:], 576)
	}

	for ch := 0; ch < nch; ch++ {
		gr := &grInfo[ch]
		aaBands := 31
		nLongBands := 0
		if gr.mixed_block_flag != 0 {
			nLongBands = 2
		}
		if drmp3__hdr_get_my_sample_rate(h.header[:]) == 2 {
			nLongBands <<= 1
		}

		chBuf := s.grbuf[ch*576 : (ch+1)*576]

		if gr.n_short_sfb != 0 {
			aaBands = nLongBands - 1
			drmp3_L3_reorder(chBuf[nLongBands*18:], s.syn[:], gr.sfbtab[int(gr.n_long_sfb):])
		}

		drmp3_L3_antialias(chBuf, aaBands)
		drmp3_L3_imdct_gr(chBuf, h.mdct_overlap[ch][:], uint(gr.block_type), uint(nLongBands))
		drmp3_L3_change_sign(chBuf)
	}
}

// ---------------------------------------------------------------------------
// drmp3d synthesis layer (DR_MP3_FLOAT_OUTPUT configuration)
// ---------------------------------------------------------------------------

// drmp3d_scale_pcm is the DR_MP3_FLOAT_OUTPUT variant: drmp3d_sample_t is
// float32 and the sample is scaled by 1/32768.
func drmp3d_scale_pcm(sample float32) float32 {
	return sample * (1.0 / 32768.0)
}

func drmp3d_synth_pair(pcm []float32, nch int, z []float32) {
	a := float32((z[14*64] - z[0]) * 29)
	a += float32((z[1*64] + z[13*64]) * 213)
	a += float32((z[12*64] - z[2*64]) * 459)
	a += float32((z[3*64] + z[11*64]) * 2037)
	a += float32((z[10*64] - z[4*64]) * 5153)
	a += float32((z[5*64] + z[9*64]) * 6574)
	a += float32((z[8*64] - z[6*64]) * 37489)
	a += float32(z[7*64] * 75038)
	pcm[0] = drmp3d_scale_pcm(a)

	z = z[2:]
	a = float32(z[14*64] * 104)
	a += float32(z[12*64] * 1567)
	a += float32(z[10*64] * 9727)
	a += float32(z[8*64] * 64019)
	a += float32(z[6*64] * -9975)
	a += float32(z[4*64] * -45)
	a += float32(z[2*64] * 146)
	a += float32(z[0*64] * -5)
	pcm[16*nch] = drmp3d_scale_pcm(a)
}

func drmp3d_synth(xl []float32, dstl []float32, nch int, lins []float32) {
	xr := xl[576*(nch-1):]
	dstr := dstl[nch-1:]

	zlinOfs := 15 * 64 // zlin = lins + 15*64
	w := 0             // index into drmp3_g_win

	lins[zlinOfs+4*15+0] = xl[18*16]
	lins[zlinOfs+4*15+1] = xr[18*16]
	lins[zlinOfs+4*15+2] = xl[0]
	lins[zlinOfs+4*15+3] = xr[0]

	lins[zlinOfs+4*31+0] = xl[1+18*16]
	lins[zlinOfs+4*31+1] = xr[1+18*16]
	lins[zlinOfs+4*31+2] = xl[1]
	lins[zlinOfs+4*31+3] = xr[1]

	drmp3d_synth_pair(dstr, nch, lins[4*15+1:])
	drmp3d_synth_pair(dstr[32*nch:], nch, lins[4*15+64+1:])
	drmp3d_synth_pair(dstl, nch, lins[4*15:])
	drmp3d_synth_pair(dstl[32*nch:], nch, lins[4*15+64:])

	// The scalar DRMP3_S0/S1/S2 macro sequence: S0(0) S2(1) S1(2) S2(3)
	// S1(4) S2(5) S1(6) S2(7). Each step consumes two window floats.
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

	for i := 14; i >= 0; i-- {
		// a and b share one array so the SIMD path can fill both with two
		// 4-lane vector stores (ab[0:4] = a lanes, ab[4:8] = b lanes).
		var ab [8]float32
		a := ab[0:4]
		b := ab[4:8]

		lins[zlinOfs+4*i+0] = xl[18*(31-i)]
		lins[zlinOfs+4*i+1] = xr[18*(31-i)]
		lins[zlinOfs+4*i+2] = xl[1+18*(31-i)]
		lins[zlinOfs+4*i+3] = xr[1+18*(31-i)]
		lins[zlinOfs+4*(i+16)+0] = xl[1+18*(1+i)]
		lins[zlinOfs+4*(i+16)+1] = xr[1+18*(1+i)]
		lins[zlinOfs+4*(i-16)+2] = xl[18*(1+i)]
		lins[zlinOfs+4*(i-16)+3] = xr[18*(1+i)]

		if drmp3HaveSIMD && !drmp3ForceScalarForTest {
			// C SIMD path: DRMP3_V0(0) V2(1) V1(2) V2(3) V1(4) V2(5)
			// V1(6) V2(7) across the 4 j-lanes, consuming the same 16
			// window floats per row as the scalar sequence. The float-
			// output lane stores below apply the same 1/32768 scale the
			// C's SIMD path applies via DRMP3_VMUL(a, g_scale).
			drmp3__simd_synth_row(lins, zlinOfs, i, drmp3_g_win[w:w+16], &ab)
			w += 16
		} else {
			s0(i, a, b)    // S0(0)
			s2(i, 1, a, b) // S2(1)
			s1(i, 2, a, b) // S1(2)
			s2(i, 3, a, b) // S2(3)
			s1(i, 4, a, b) // S1(4)
			s2(i, 5, a, b) // S2(5)
			s1(i, 6, a, b) // S1(6)
			s2(i, 7, a, b) // S2(7)
		}

		dstr[(15-i)*nch] = drmp3d_scale_pcm(a[1])
		dstr[(17+i)*nch] = drmp3d_scale_pcm(b[1])
		dstl[(15-i)*nch] = drmp3d_scale_pcm(a[0])
		dstl[(17+i)*nch] = drmp3d_scale_pcm(b[0])
		dstr[(47-i)*nch] = drmp3d_scale_pcm(a[3])
		dstr[(49+i)*nch] = drmp3d_scale_pcm(b[3])
		dstl[(47-i)*nch] = drmp3d_scale_pcm(a[2])
		dstl[(49+i)*nch] = drmp3d_scale_pcm(b[2])
	}
}

func drmp3d_synth_granule(qmfState []float32, grbuf []float32, nbands int, nch int, pcm []float32, lins []float32) {
	for i := 0; i < nch; i++ {
		drmp3d_DCT_II(grbuf[576*i:], nbands)
	}

	copy(lins[:15*64], qmfState[:15*64])

	for i := 0; i < nbands; i += 2 {
		drmp3d_synth(grbuf[i:], pcm[32*nch*i:], nch, lins[i*64:])
	}
	// DR_MP3_NONSTANDARD_BUT_LOGICAL is not defined: mono keeps the strided
	// qmf_state update.
	if nch == 1 {
		for i := 0; i < 15*64; i += 2 {
			qmfState[i] = lins[nbands*64+i]
		}
	} else {
		copy(qmfState[:15*64], lins[nbands*64:nbands*64+15*64])
	}
}

// drmp3ForceScalarForTest lets tests exercise the scalar configuration on
// SIMD targets (the C's DR_MP3_NO_SIMD build, which js/wasm and windows/386
// use). Only tests write it; production code never does.
var drmp3ForceScalarForTest = false

// drmp3d_DCT_II mirrors drmp3d_DCT_II: the SIMD (DRMP3_HAVE_SIMD) path on
// amd64/arm64, the scalar path elsewhere. The two configurations are NOT
// bit-identical (see drmp3_simd.go) — each is verified against its own
// committed oracle references.
func drmp3d_DCT_II(grbuf []float32, n int) {
	if drmp3HaveSIMD && !drmp3ForceScalarForTest {
		drmp3__simd_dct_ii(grbuf, n, drmp3_g_sec[:])
		return
	}
	drmp3d_DCT_II_scalar(grbuf, n)
}

func drmp3d_DCT_II_scalar(grbuf []float32, n int) {
	for k := 0; k < n; k++ {
		var t [4 * 8]float32 // the C's float t[4][8], flat
		yOfs := k

		for i := 0; i < 8; i++ {
			x0 := grbuf[yOfs+i*18]
			x1 := grbuf[yOfs+(15-i)*18]
			x2 := grbuf[yOfs+(16+i)*18]
			x3 := grbuf[yOfs+(31-i)*18]
			t0 := x0 + x3
			t1 := x1 + x2
			t2 := float32((x1 - x2) * drmp3_g_sec[3*i+0])
			t3 := float32((x0 - x3) * drmp3_g_sec[3*i+1])
			t[i+0] = t0 + t1
			t[i+8] = (t0 - t1) * drmp3_g_sec[3*i+2]
			t[i+16] = t3 + t2
			t[i+24] = (t3 - t2) * drmp3_g_sec[3*i+2]
		}
		for i := 0; i < 4; i++ {
			x0 := t[i*8+0]
			x1 := t[i*8+1]
			x2 := t[i*8+2]
			x3 := t[i*8+3]
			x4 := t[i*8+4]
			x5 := t[i*8+5]
			x6 := t[i*8+6]
			x7 := t[i*8+7]
			var xt float32
			xt = x0 - x7
			x0 += x7
			x7 = x1 - x6
			x1 += x6
			x6 = x2 - x5
			x2 += x5
			x5 = x3 - x4
			x3 += x4
			x4 = x0 - x3
			x0 += x3
			x3 = x1 - x2
			x1 += x2
			t[i*8+0] = x0 + x1
			t[i*8+4] = (x0 - x1) * 0.70710677
			x5 = x5 + x6
			x6 = float32((x6 + x7) * 0.70710677)
			x7 = x7 + xt
			x3 = float32((x3 + x4) * 0.70710677)
			x5 -= float32(x7 * 0.198912367) /* rotate by PI/8 */
			x7 += float32(x5 * 0.382683432)
			x5 -= float32(x7 * 0.198912367)
			x0 = xt - x6
			xt += x6
			t[i*8+1] = (xt + x7) * 0.50979561
			t[i*8+2] = (x4 + x3) * 0.54119611
			t[i*8+3] = (x0 - x5) * 0.60134488
			t[i*8+5] = (x0 + x5) * 0.89997619
			t[i*8+6] = (x4 - x3) * 1.30656302
			t[i*8+7] = (xt - x7) * 2.56291556
		}
		for i := 0; i < 7; i++ {
			grbuf[yOfs+0*18] = t[0*8+i]
			grbuf[yOfs+1*18] = t[2*8+i] + t[3*8+i] + t[3*8+i+1]
			grbuf[yOfs+2*18] = t[1*8+i] + t[1*8+i+1]
			grbuf[yOfs+3*18] = t[2*8+i+1] + t[3*8+i] + t[3*8+i+1]
			yOfs += 4 * 18
		}
		grbuf[yOfs+0*18] = t[0*8+7]
		grbuf[yOfs+1*18] = t[2*8+7] + t[3*8+7]
		grbuf[yOfs+2*18] = t[1*8+7]
		grbuf[yOfs+3*18] = t[3*8+7]
	}
}

// ---------------------------------------------------------------------------
// Frame matching (drmp3d_match_frame / drmp3d_find_frame)
// ---------------------------------------------------------------------------

func drmp3d_match_frame(hdr []byte, mp3Bytes int, frameBytes int) bool {
	i := 0
	for nmatch := 0; nmatch < DRMP3_MAX_FRAME_SYNC_MATCHES; nmatch++ {
		i += drmp3__hdr_frame_bytes(hdr[i:], frameBytes) + drmp3__hdr_padding(hdr[i:])
		if i+DRMP3_HDR_SIZE > mp3Bytes {
			return nmatch > 0
		}
		if !drmp3__hdr_compare(hdr, hdr[i:]) {
			return false
		}
	}
	return true
}

func drmp3d_find_frame(mp3 []byte, mp3Bytes int, freeFormatBytes *int, ptrFrameBytes *int) int {
	i := 0
	for i < mp3Bytes-DRMP3_HDR_SIZE {
		if drmp3__hdr_valid(mp3[i:]) {
			frameBytes := drmp3__hdr_frame_bytes(mp3[i:], *freeFormatBytes)
			frameAndPadding := frameBytes + drmp3__hdr_padding(mp3[i:])

			for k := DRMP3_HDR_SIZE; frameBytes == 0 && k < DRMP3_MAX_FREE_FORMAT_FRAME_SIZE && i+2*k < mp3Bytes-DRMP3_HDR_SIZE; k++ {
				if drmp3__hdr_compare(mp3[i:], mp3[i+k:]) {
					fb := k - drmp3__hdr_padding(mp3[i:])
					nextfb := fb + drmp3__hdr_padding(mp3[i+k:])
					if i+k+nextfb+DRMP3_HDR_SIZE > mp3Bytes || !drmp3__hdr_compare(mp3[i:], mp3[i+k+nextfb:]) {
						continue
					}
					frameAndPadding = k
					frameBytes = fb
					*freeFormatBytes = fb
				}
			}

			if (frameBytes != 0 && i+frameAndPadding <= mp3Bytes && drmp3d_match_frame(mp3[i:], mp3Bytes-i, frameBytes)) ||
				(i == 0 && frameAndPadding == mp3Bytes) {
				*ptrFrameBytes = frameAndPadding
				return i
			}
			*freeFormatBytes = 0
		}
		i++
	}
	*ptrFrameBytes = 0
	return i
}

// ---------------------------------------------------------------------------
// Low level decoder API (drmp3dec_*)
// ---------------------------------------------------------------------------

// Drmp3decInit mirrors drmp3dec_init.
func Drmp3decInit(dec *Drmp3dec) {
	dec.header[0] = 0
}

// Drmp3decDecodeFrame mirrors drmp3dec_decode_frame. mp3 is the stream
// buffer and mp3Bytes the valid length (the C passes a pointer + size; the
// buffer may be larger than mp3Bytes, which the bit reader relies on for
// its 4-byte prefetch). pcm is nil for the counting mode.
func Drmp3decDecodeFrame(dec *Drmp3dec, mp3 []byte, mp3Bytes int, pcm []float32, info *Drmp3decFrameInfo) int {
	i := 0
	igr := 0
	frameSize := 0
	success := true

	if mp3Bytes > 4 && dec.header[0] == 0xff && drmp3__hdr_compare(dec.header[:], mp3) {
		frameSize = drmp3__hdr_frame_bytes(mp3, dec.free_format_bytes) + drmp3__hdr_padding(mp3)
		if frameSize != mp3Bytes && (frameSize+DRMP3_HDR_SIZE > mp3Bytes || !drmp3__hdr_compare(mp3, mp3[frameSize:])) {
			frameSize = 0
		}
	}
	if frameSize == 0 {
		*dec = Drmp3dec{}
		i = drmp3d_find_frame(mp3, mp3Bytes, &dec.free_format_bytes, &frameSize)
		if frameSize == 0 || i+frameSize > mp3Bytes {
			info.FrameBytes = i
			return 0
		}
	}

	hdr := mp3[i:]
	copy(dec.header[:], hdr[:DRMP3_HDR_SIZE])
	info.FrameBytes = i + frameSize
	if drmp3__hdr_is_mono(hdr) {
		info.Channels = 1
	} else {
		info.Channels = 2
	}
	info.Hz = drmp3__hdr_sample_rate_hz(hdr)
	info.Layer = 4 - drmp3__hdr_get_layer(hdr)
	info.BitrateKbps = drmp3__hdr_bitrate_kbps(hdr)

	var bsFrame drmp3Bs
	drmp3_bs_init(&bsFrame, hdr[DRMP3_HDR_SIZE:], frameSize-DRMP3_HDR_SIZE)
	if drmp3__hdr_is_crc(hdr) {
		drmp3_bs_get_bits(&bsFrame, 16)
	}

	var scratch drmp3decScratch

	if info.Layer == 3 {
		mainDataBegin := drmp3_L3_read_side_info(&bsFrame, scratch.gr_info[:], hdr)
		if mainDataBegin < 0 || bsFrame.pos > bsFrame.limit {
			Drmp3decInit(dec)
			return 0
		}
		success = drmp3_L3_restore_reservoir(dec, &bsFrame, &scratch, mainDataBegin)
		if success && pcm != nil {
			granules := 1
			if drmp3__hdr_test_mpeg1(hdr) {
				granules = 2
			}
			pcmOfs := 0
			for igr = 0; igr < granules; igr++ {
				scratch.grbuf = [2 * 576]float32{}
				drmp3_L3_decode(dec, &scratch, scratch.gr_info[igr*info.Channels:], info.Channels)
				drmp3d_synth_granule(dec.qmf_state[:], scratch.grbuf[:], 18, info.Channels, pcm[pcmOfs:], scratch.syn[:])
				pcmOfs += 576 * info.Channels
			}
		}
		drmp3_L3_save_reservoir(dec, &scratch)
	} else {
		if pcm == nil {
			return drmp3__hdr_frame_samples(hdr)
		}

		var sci drmp3L12ScaleInfo

		drmp3_L12_read_scale_info(hdr, &bsFrame, &sci)

		scratch.grbuf = [2 * 576]float32{}
		ii := 0
		pcmOfs := 0
		for igr = 0; igr < 3; igr++ {
			ii += drmp3_L12_dequantize_granule(scratch.grbuf[ii:], &bsFrame, &sci, info.Layer|1)
			if ii == 12 {
				ii = 0
				drmp3_L12_apply_scf_384(&sci, sci.scf[igr:], scratch.grbuf[:])
				drmp3d_synth_granule(dec.qmf_state[:], scratch.grbuf[:], 12, info.Channels, pcm[pcmOfs:], scratch.syn[:])
				scratch.grbuf = [2 * 576]float32{}
				pcmOfs += 384 * info.Channels
			}
			if bsFrame.pos > bsFrame.limit {
				Drmp3decInit(dec)
				return 0
			}
		}
	}

	successInt := 0
	if success {
		successInt = 1
	}
	return successInt * drmp3__hdr_frame_samples(dec.header[:])
}

// Drmp3decF32ToS16 mirrors drmp3dec_f32_to_s16. On amd64/arm64 the C's SIMD
// path (cvtps round-half-even over 8-sample chunks) runs first and the scalar
// loop handles the remainder; the scalar path alone runs elsewhere. The two
// configurations round differently — each is verified against its own oracle.
func Drmp3decF32ToS16(in []float32, out []int16, numSamples int) {
	if numSamples > 0 {
		i := 0
		if drmp3HaveSIMD && !drmp3ForceScalarForTest {
			i = drmp3__simd_f32_to_s16(in, out, numSamples)
		}
		for ; i < numSamples; i++ {
			sample := float32(in[i] * 32768.0)
			if sample >= 32766.5 {
				out[i] = 32767
			} else if sample <= -32767.5 {
				out[i] = -32768
			} else {
				s := int16(sample + 0.5)
				if s < 0 {
					s-- /* away from zero, to be compliant */
				}
				out[i] = s
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Main public API
// ---------------------------------------------------------------------------

// drmp3_mix_f32 / drmp3_blend_f32 mirror the C helpers.
func drmp3_mix_f32(x float32, y float32, a float32) float32 {
	return float32(x*(1-a)) + float32(y*a)
}

func drmp3_blend_f32(pOut []float32, pInA []float32, pInB []float32, factor float32, channels uint32) {
	for i := uint32(0); i < channels; i++ {
		pOut[i] = drmp3_mix_f32(pInA[i], pInB[i], factor)
	}
}

// drmp3__realloc_from_callbacks grows the stream buffer (the C realloc keeps
// the old contents; capacity is not observable).
func drmp3__grow_buffer(pData []byte, newCap int) []byte {
	newData := make([]byte, newCap)
	copy(newData, pData)
	return newData
}

func drmp3__on_read(pMP3 *Drmp3, pBufferOut []byte) int {
	bytesRead := pMP3.onRead(pMP3.pUserData, pBufferOut)
	pMP3.streamCursor += uint64(bytesRead)
	return bytesRead
}

func drmp3__on_seek(pMP3 *Drmp3, offset int, origin Drmp3SeekOrigin) bool {
	if !pMP3.onSeek(pMP3.pUserData, offset, origin) {
		return false
	}

	if origin == drmp3_seek_origin_start {
		pMP3.streamCursor = uint64(offset)
	} else {
		pMP3.streamCursor += uint64(offset)
	}

	return true
}

func drmp3__on_seek_64(pMP3 *Drmp3, offset uint64, origin Drmp3SeekOrigin) bool {
	if offset <= 0x7FFFFFFF {
		return drmp3__on_seek(pMP3, int(offset), origin)
	}

	/* Getting here "offset" is too large for a 32-bit integer. We just keep
	seeking forward until we hit the offset. */
	if !drmp3__on_seek(pMP3, 0x7FFFFFFF, drmp3_seek_origin_start) {
		return false
	}

	offset -= 0x7FFFFFFF
	for offset > 0 {
		if offset <= 0x7FFFFFFF {
			if !drmp3__on_seek(pMP3, int(offset), drmp3_seek_origin_current) {
				return false
			}
			offset = 0
		} else {
			if !drmp3__on_seek(pMP3, 0x7FFFFFFF, drmp3_seek_origin_current) {
				return false
			}
			offset -= 0x7FFFFFFF
		}
	}

	return true
}

func drmp3_read_src(pSRC *Drmp3Src, frameCount uint64, pFramesOut []float32, pUserData any) uint64 {
	pMP3 := pUserData.(*Drmp3)
	totalFramesRead := uint64(0)
	outOfs := 0

	for frameCount > 0 {
		/* Read from the in-memory buffer first. */
		for pMP3.pcmFramesRemainingInMP3Frame > 0 && frameCount > 0 {
			frames := pMP3.pcmFrames[:]
			// DR_MP3_FLOAT_OUTPUT channel mapping.
			if pMP3.mp3FrameChannels == 1 {
				if pMP3.channels == 1 {
					/* Mono -> Mono. */
					pFramesOut[outOfs+0] = frames[pMP3.pcmFramesConsumedInMP3Frame]
				} else {
					/* Mono -> Stereo. */
					pFramesOut[outOfs+0] = frames[pMP3.pcmFramesConsumedInMP3Frame]
					pFramesOut[outOfs+1] = frames[pMP3.pcmFramesConsumedInMP3Frame]
				}
			} else {
				if pMP3.channels == 1 {
					/* Stereo -> Mono */
					sample := float32(0)
					sample += frames[pMP3.pcmFramesConsumedInMP3Frame*pMP3.mp3FrameChannels+0]
					sample += frames[pMP3.pcmFramesConsumedInMP3Frame*pMP3.mp3FrameChannels+1]
					pFramesOut[outOfs+0] = sample * 0.5
				} else {
					/* Stereo -> Stereo */
					pFramesOut[outOfs+0] = frames[pMP3.pcmFramesConsumedInMP3Frame*pMP3.mp3FrameChannels+0]
					pFramesOut[outOfs+1] = frames[pMP3.pcmFramesConsumedInMP3Frame*pMP3.mp3FrameChannels+1]
				}
			}

			pMP3.pcmFramesConsumedInMP3Frame++
			pMP3.pcmFramesRemainingInMP3Frame--
			totalFramesRead++
			frameCount--
			outOfs += int(pSRC.config.channels)
		}

		if frameCount == 0 {
			break
		}

		if drmp3_decode_next_frame(pMP3) == 0 {
			break
		}
	}

	return totalFramesRead
}

func drmp3_init_src(pMP3 *Drmp3) bool {
	var srcConfig Drmp3SrcConfig
	srcConfig.sampleRateIn = DR_MP3_DEFAULT_SAMPLE_RATE
	srcConfig.sampleRateOut = pMP3.sampleRate
	srcConfig.channels = pMP3.channels
	srcConfig.algorithm = drmp3_src_algorithm_linear
	if !drmp3_src_init(&srcConfig, drmp3_read_src, pMP3, &pMP3.src) {
		Drmp3Uninit(pMP3)
		return false
	}

	return true
}

func drmp3_decode_next_frame_ex(pMP3 *Drmp3, pPCMFrames []float32, discard bool) uint32 {
	pcmFramesRead := uint32(0)

	if pMP3.atEnd {
		return 0
	}

	for {
		var info Drmp3decFrameInfo

		/* minimp3 recommends doing data submission in 16K chunks. If we don't
		have at least 16K bytes available, get more. */
		if pMP3.dataSize < DRMP3_DATA_CHUNK_SIZE {
			if pMP3.dataCapacity < DRMP3_DATA_CHUNK_SIZE {
				pMP3.pData = drmp3__grow_buffer(pMP3.pData, DRMP3_DATA_CHUNK_SIZE)
				pMP3.dataCapacity = DRMP3_DATA_CHUNK_SIZE
			}

			bytesRead := drmp3__on_read(pMP3, pMP3.pData[pMP3.dataSize:pMP3.dataCapacity])
			if bytesRead == 0 {
				if pMP3.dataSize == 0 {
					pMP3.atEnd = true
					return 0 /* No data. */
				}
			}

			pMP3.dataSize += bytesRead
		}

		if pMP3.dataSize > math.MaxInt32 {
			pMP3.atEnd = true
			return 0 /* File too big. */
		}

		pcmFramesRead = uint32(Drmp3decDecodeFrame(&pMP3.decoder, pMP3.pData, pMP3.dataSize, pPCMFrames, &info))

		/* Consume the data. */
		leftoverDataSize := pMP3.dataSize - info.FrameBytes
		if info.FrameBytes > 0 {
			copy(pMP3.pData[:leftoverDataSize], pMP3.pData[info.FrameBytes:info.FrameBytes+leftoverDataSize])
			pMP3.dataSize = leftoverDataSize
		}

		/*
			pcmFramesRead will be equal to 0 if decoding failed. If it is zero and
			info.FrameBytes > 0 then we have successfully decoded the frame. A
			special case is if we are wanting to discard the frame, in which case
			we return successfully.
		*/
		if pcmFramesRead > 0 || (info.FrameBytes > 0 && discard) {
			pcmFramesRead = uint32(drmp3__hdr_frame_samples(pMP3.decoder.header[:]))
			pMP3.pcmFramesConsumedInMP3Frame = 0
			pMP3.pcmFramesRemainingInMP3Frame = pcmFramesRead
			pMP3.mp3FrameChannels = uint32(info.Channels)
			pMP3.mp3FrameSampleRate = uint32(info.Hz)

			/* We need to initialize the resampler if we don't yet have the
			channel count or sample rate. */
			if pMP3.channels == 0 || pMP3.sampleRate == 0 {
				if pMP3.channels == 0 {
					pMP3.channels = uint32(info.Channels)
				}
				if pMP3.sampleRate == 0 {
					pMP3.sampleRate = uint32(info.Hz)
				}
				drmp3_init_src(pMP3)
			}

			drmp3_src_set_input_sample_rate(&pMP3.src, pMP3.mp3FrameSampleRate)
			break
		} else if info.FrameBytes == 0 {
			/* Need more data. minimp3 recommends doing data submission in 16K
			chunks. */
			if pMP3.dataCapacity == pMP3.dataSize {
				/* No room. Expand. */
				pMP3.pData = drmp3__grow_buffer(pMP3.pData, pMP3.dataCapacity+DRMP3_DATA_CHUNK_SIZE)
				pMP3.dataCapacity += DRMP3_DATA_CHUNK_SIZE
			}

			/* Fill in a chunk. */
			bytesRead := drmp3__on_read(pMP3, pMP3.pData[pMP3.dataSize:pMP3.dataCapacity])
			if bytesRead == 0 {
				pMP3.atEnd = true
				return 0 /* Error reading more data. */
			}

			pMP3.dataSize += bytesRead
		}
	}

	return pcmFramesRead
}

func drmp3_decode_next_frame(pMP3 *Drmp3) uint32 {
	return drmp3_decode_next_frame_ex(pMP3, pMP3.pcmFrames[:], false)
}

func drmp3_init_internal(pMP3 *Drmp3, onRead Drmp3ReadProc, onSeek Drmp3SeekProc, pUserData any, pConfig *Drmp3Config) bool {
	var config Drmp3Config

	/* This function assumes the output object has already been reset to 0.
	Do not do that here, otherwise things will break. */
	Drmp3decInit(&pMP3.decoder)

	/* The config can be null in which case we use defaults. */
	if pConfig != nil {
		config = *pConfig
	}

	pMP3.channels = config.outputChannels

	/* Cannot have more than 2 channels. */
	if pMP3.channels > 2 {
		pMP3.channels = 2
	}

	pMP3.sampleRate = config.outputSampleRate

	pMP3.onRead = onRead
	pMP3.onSeek = onSeek
	pMP3.pUserData = pUserData

	/*
		We need a sample rate converter for converting the sample rate from the
		MP3 frames to the requested output sample rate. Note that if we don't yet
		know the channel count or sample rate we defer this until the first frame
		is read.
	*/
	if pMP3.channels != 0 && pMP3.sampleRate != 0 {
		drmp3_init_src(pMP3)
	}

	/* Decode the first frame to confirm that it is indeed a valid MP3
	stream. */
	if drmp3_decode_next_frame(pMP3) == 0 {
		Drmp3Uninit(pMP3)
		return false /* Not a valid MP3 stream. */
	}

	return true
}

// Drmp3Init mirrors drmp3_init (the allocation callbacks parameter is
// dropped; Go GC allocates).
func Drmp3Init(pMP3 *Drmp3, onRead Drmp3ReadProc, onSeek Drmp3SeekProc, pUserData any, pConfig *Drmp3Config) bool {
	if pMP3 == nil || onRead == nil {
		return false
	}

	*pMP3 = Drmp3{}
	return drmp3_init_internal(pMP3, onRead, onSeek, pUserData, pConfig)
}

func drmp3__on_read_memory(pUserData any, pBufferOut []byte) int {
	pMP3 := pUserData.(*Drmp3)

	bytesRemaining := pMP3.memory.dataSize - pMP3.memory.currentReadPos
	bytesToRead := len(pBufferOut)
	if bytesToRead > bytesRemaining {
		bytesToRead = bytesRemaining
	}

	if bytesToRead > 0 {
		copy(pBufferOut[:bytesToRead], pMP3.memory.pData[pMP3.memory.currentReadPos:pMP3.memory.currentReadPos+bytesToRead])
		pMP3.memory.currentReadPos += bytesToRead
	}

	return bytesToRead
}

func drmp3__on_seek_memory(pUserData any, byteOffset int, origin Drmp3SeekOrigin) bool {
	pMP3 := pUserData.(*Drmp3)

	if origin == drmp3_seek_origin_current {
		if byteOffset > 0 {
			if pMP3.memory.currentReadPos+byteOffset > pMP3.memory.dataSize {
				byteOffset = pMP3.memory.dataSize - pMP3.memory.currentReadPos /* Trying to seek too far forward. */
			}
		} else {
			if pMP3.memory.currentReadPos < -byteOffset {
				byteOffset = -pMP3.memory.currentReadPos /* Trying to seek too far backwards. */
			}
		}

		/* This will never underflow thanks to the clamps above. */
		pMP3.memory.currentReadPos += byteOffset
	} else {
		if byteOffset >= 0 && int64(byteOffset) <= int64(pMP3.memory.dataSize) {
			pMP3.memory.currentReadPos = byteOffset
		} else {
			pMP3.memory.currentReadPos = pMP3.memory.dataSize /* Trying to seek too far forward. */
		}
	}

	return true
}

// Drmp3InitMemory mirrors drmp3_init_memory. This does not create a copy of
// the data; the buffer must remain valid for the lifetime of the decoder.
func Drmp3InitMemory(pMP3 *Drmp3, pData []byte, pConfig *Drmp3Config) bool {
	if pMP3 == nil {
		return false
	}

	*pMP3 = Drmp3{}

	if pData == nil || len(pData) == 0 {
		return false
	}

	pMP3.memory.pData = pData
	pMP3.memory.dataSize = len(pData)
	pMP3.memory.currentReadPos = 0

	return drmp3_init_internal(pMP3, drmp3__on_read_memory, drmp3__on_seek_memory, pMP3, pConfig)
}

// drmp3__on_read_file adapts the SoLoud File interface to drmp3_read_proc.
// File::read has fread semantics (short reads only at EOF).
func drmp3__on_read_file(pUserData any, pBufferOut []byte) int {
	return int(pUserData.(File).Read(pBufferOut))
}

// drmp3__on_seek_file adapts the SoLoud File interface to drmp3_seek_proc.
// File::seek is absolute (SEEK_SET), so the current-position origin is
// composed from Pos().
func drmp3__on_seek_file(pUserData any, offset int, origin Drmp3SeekOrigin) bool {
	f := pUserData.(File)
	if origin == drmp3_seek_origin_current {
		f.Seek(int(f.Pos()) + offset)
	} else {
		f.Seek(offset)
	}
	return true
}

// Drmp3InitFile replaces drmp3_init_file with FILE* replaced by the File
// interface (plan §3.8). The File is owned: Drmp3Uninit closes it if it
// implements Close() (the C version fcloses the FILE*).
func Drmp3InitFile(pMP3 *Drmp3, file File, pConfig *Drmp3Config) bool {
	if pMP3 == nil || file == nil {
		return false
	}

	*pMP3 = Drmp3{}
	pMP3.fileOwner = file

	return drmp3_init_internal(pMP3, drmp3__on_read_file, drmp3__on_seek_file, file, pConfig)
}

// Drmp3Uninit mirrors drmp3_uninit. The stdio fclose is replaced by closing
// the File owned by Drmp3InitFile, if it has a Close method.
func Drmp3Uninit(pMP3 *Drmp3) {
	if pMP3 == nil {
		return
	}

	// If the file was opened with Drmp3InitFile, close the owned File (the
	// C version fcloses the FILE*).
	if pMP3.fileOwner != nil {
		if c, ok := pMP3.fileOwner.(interface{ Close() }); ok {
			c.Close()
		}
		pMP3.fileOwner = nil
	}

	// drmp3__free_from_callbacks(pMP3->pData, ...) — GC-managed in Go.
}

// Drmp3ReadPcmFramesF32 mirrors drmp3_read_pcm_frames_f32. A nil pBufferOut
// reads and discards.
func Drmp3ReadPcmFramesF32(pMP3 *Drmp3, framesToRead uint64, pBufferOut []float32) uint64 {
	totalFramesRead := uint64(0)

	if pMP3 == nil || pMP3.onRead == nil {
		return 0
	}

	if pBufferOut == nil {
		var temp [4096]float32
		for framesToRead > 0 {
			framesToReadRightNow := uint64(len(temp)) / uint64(pMP3.channels)
			if framesToReadRightNow > framesToRead {
				framesToReadRightNow = framesToRead
			}

			framesJustRead := Drmp3ReadPcmFramesF32(pMP3, framesToReadRightNow, temp[:])
			if framesJustRead == 0 {
				break
			}

			framesToRead -= framesJustRead
			totalFramesRead += framesJustRead
		}
	} else {
		totalFramesRead = drmp3_src_read_frames_ex(&pMP3.src, framesToRead, pBufferOut, true)
		pMP3.currentPCMFrame += totalFramesRead
	}

	return totalFramesRead
}

// Drmp3ReadPcmFramesS16 mirrors drmp3_read_pcm_frames_s16.
func Drmp3ReadPcmFramesS16(pMP3 *Drmp3, framesToRead uint64, pBufferOut []int16) uint64 {
	var tempF32 [4096]float32
	totalPCMFramesRead := uint64(0)

	if pMP3 == nil || pMP3.onRead == nil {
		return 0
	}

	/* Naive implementation: read into a temp f32 buffer, then convert. */
	for {
		pcmFramesToReadThisIteration := framesToRead - totalPCMFramesRead
		if pcmFramesToReadThisIteration > uint64(len(tempF32))/uint64(pMP3.channels) {
			pcmFramesToReadThisIteration = uint64(len(tempF32)) / uint64(pMP3.channels)
		}

		pcmFramesJustRead := Drmp3ReadPcmFramesF32(pMP3, pcmFramesToReadThisIteration, tempF32[:])
		if pcmFramesJustRead == 0 {
			break
		}

		Drmp3decF32ToS16(tempF32[:], pBufferOut[totalPCMFramesRead*uint64(pMP3.channels):], int(pcmFramesJustRead*uint64(pMP3.channels)))

		totalPCMFramesRead += pcmFramesJustRead

		if pcmFramesJustRead < pcmFramesToReadThisIteration {
			break
		}
	}

	return totalPCMFramesRead
}

// Drmp3Reset mirrors drmp3_reset.
func Drmp3Reset(pMP3 *Drmp3) {
	pMP3.pcmFramesConsumedInMP3Frame = 0
	pMP3.pcmFramesRemainingInMP3Frame = 0
	pMP3.currentPCMFrame = 0
	pMP3.dataSize = 0
	pMP3.atEnd = false
	pMP3.src.bin[0] = 0
	pMP3.src.bin[1] = 0
	pMP3.src.bin[2] = 0
	pMP3.src.bin[3] = 0
	pMP3.src.cache.cachedFrameCount = 0
	pMP3.src.cache.iNextFrame = 0
	pMP3.src.linearAlpha = 0
	pMP3.src.isNextFramesLoaded = false
	pMP3.src.isPrevFramesLoaded = false
	Drmp3decInit(&pMP3.decoder)
}

// Drmp3SeekToStartOfStream mirrors drmp3_seek_to_start_of_stream.
func Drmp3SeekToStartOfStream(pMP3 *Drmp3) bool {
	/* Seek to the start of the stream to begin with. */
	if !drmp3__on_seek(pMP3, 0, drmp3_seek_origin_start) {
		return false
	}

	/* Clear any cached data. */
	Drmp3Reset(pMP3)
	return true
}

func drmp3_get_cached_pcm_frame_count_from_src(pMP3 *Drmp3) float32 {
	// The C subtracts two uint32s (wrapping) before the float conversion.
	return float32(pMP3.src.cache.cachedFrameCount-pMP3.src.cache.iNextFrame) + float32(pMP3.src.linearAlpha)
}

// Drmp3GetPcmFramesRemainingInMp3Frame mirrors
// drmp3_get_pcm_frames_remaining_in_mp3_frame.
func Drmp3GetPcmFramesRemainingInMp3Frame(pMP3 *Drmp3) float32 {
	factor := float32(pMP3.src.config.sampleRateOut) / float32(pMP3.src.config.sampleRateIn)
	frameCountPreSRC := drmp3_get_cached_pcm_frame_count_from_src(pMP3) + float32(pMP3.pcmFramesRemainingInMP3Frame)
	return frameCountPreSRC * factor
}

/*
NOTE ON SEEKING
===============
The seeking code below is a complete mess and is broken for cases when the
sample rate changes (see the C source's comment). Whatever the C does is the
spec — the port is 1:1, including the brute-force read-and-discard seek.
*/
func drmp3_seek_forward_by_pcm_frames__brute_force(pMP3 *Drmp3, frameOffset uint64) bool {
	/* Just using a dumb read-and-discard for now pending updates to the
	resampler. */
	framesRead := Drmp3ReadPcmFramesF32(pMP3, frameOffset, nil)
	if framesRead != frameOffset {
		return false
	}

	return true
}

func drmp3_seek_to_pcm_frame__brute_force(pMP3 *Drmp3, frameIndex uint64) bool {
	if frameIndex == pMP3.currentPCMFrame {
		return true
	}

	/*
		If we're moving forward we just read from where we're at. Otherwise we
		need to move back to the start of the stream and read from the beginning.
	*/
	if frameIndex < pMP3.currentPCMFrame {
		/* Moving backward. Move to the start of the stream and then move
		forward. */
		if !Drmp3SeekToStartOfStream(pMP3) {
			return false
		}
	}

	return drmp3_seek_forward_by_pcm_frames__brute_force(pMP3, frameIndex-pMP3.currentPCMFrame)
}

func drmp3_find_closest_seek_point(pMP3 *Drmp3, frameIndex uint64, pSeekPointIndex *uint32) bool {
	*pSeekPointIndex = 0

	if frameIndex < pMP3.pSeekPoints[0].pcmFrameIndex {
		return false
	}

	/* Linear search for simplicity to begin with while I'm getting this thing
	working. Once it's all working change this to a binary search. */
	for iSeekPoint := uint32(0); iSeekPoint < pMP3.seekPointCount; iSeekPoint++ {
		if pMP3.pSeekPoints[iSeekPoint].pcmFrameIndex > frameIndex {
			break /* Found it. */
		}

		*pSeekPointIndex = iSeekPoint
	}

	return true
}

func drmp3_seek_to_pcm_frame__seek_table(pMP3 *Drmp3, frameIndex uint64) bool {
	var seekPoint Drmp3SeekPoint
	var priorSeekPointIndex uint32

	/* If there is no prior seekpoint it means the target PCM frame comes
	before the first seek point. Just assume a seekpoint at the start of the
	file in this case. */
	if drmp3_find_closest_seek_point(pMP3, frameIndex, &priorSeekPointIndex) {
		seekPoint = pMP3.pSeekPoints[priorSeekPointIndex]
	} else {
		seekPoint = Drmp3SeekPoint{}
	}

	/* First thing to do is seek to the first byte of the relevant MP3
	frame. */
	if !drmp3__on_seek_64(pMP3, seekPoint.seekPosInBytes, drmp3_seek_origin_start) {
		return false /* Failed to seek. */
	}

	/* Clear any cached data. */
	Drmp3Reset(pMP3)

	/* Whole MP3 frames need to be discarded first. */
	for iMP3Frame := uint16(0); iMP3Frame < seekPoint.mp3FramesToDiscard; iMP3Frame++ {
		var pPCMFrames []float32

		/* Pass in non-null for the last frame because we want to ensure the
		sample rate converter is preloaded correctly. */
		if iMP3Frame == seekPoint.mp3FramesToDiscard-1 {
			pPCMFrames = pMP3.pcmFrames[:]
		}

		/* We first need to decode the next frame, and then we need to flush
		the resampler. */
		pcmFramesReadPreSRC := drmp3_decode_next_frame_ex(pMP3, pPCMFrames, true)
		if pcmFramesReadPreSRC == 0 {
			return false
		}
	}

	/* We seeked to an MP3 frame in the raw stream so we need to make sure the
	current PCM frame is set correctly. */
	pMP3.currentPCMFrame = seekPoint.pcmFrameIndex - uint64(seekPoint.pcmFramesToDiscard)

	/*
		Update resampler. This is wrong (see the C comment): it needs to instead
		be updated on a per MP3 frame basis.
	*/
	pMP3.src.linearAlpha = float64(int64(pMP3.currentPCMFrame)) * (float64(pMP3.src.config.sampleRateIn) / float64(pMP3.src.config.sampleRateOut))
	pMP3.src.linearAlpha = pMP3.src.linearAlpha - float64(uint32(pMP3.src.linearAlpha))
	if pMP3.src.linearAlpha > 0 {
		pMP3.src.isPrevFramesLoaded = true
	}

	/*
		Now at this point we can follow the same process as the brute force
		technique where we just skip over unnecessary MP3 frames and then
		read-and-discard at least 2 whole MP3 frames.
	*/
	leftoverFrames := frameIndex - pMP3.currentPCMFrame
	return drmp3_seek_forward_by_pcm_frames__brute_force(pMP3, leftoverFrames)
}

// Drmp3SeekToPcmFrame mirrors drmp3_seek_to_pcm_frame.
func Drmp3SeekToPcmFrame(pMP3 *Drmp3, frameIndex uint64) bool {
	if pMP3 == nil || pMP3.onSeek == nil {
		return false
	}

	if frameIndex == 0 {
		return Drmp3SeekToStartOfStream(pMP3)
	}

	/* Use the seek table if we have one. */
	if pMP3.pSeekPoints != nil && pMP3.seekPointCount > 0 {
		return drmp3_seek_to_pcm_frame__seek_table(pMP3, frameIndex)
	}
	return drmp3_seek_to_pcm_frame__brute_force(pMP3, frameIndex)
}

// Drmp3GetMp3AndPcmFrameCount mirrors drmp3_get_mp3_and_pcm_frame_count.
func Drmp3GetMp3AndPcmFrameCount(pMP3 *Drmp3, pMP3FrameCount *uint64, pPCMFrameCount *uint64) bool {
	if pMP3 == nil {
		return false
	}

	/* The stream must support seeking for this to work. */
	if pMP3.onSeek == nil {
		return false
	}

	/* We'll need to seek back to where we were, so grab the PCM frame we're
	currently sitting on so we can restore later. */
	currentPCMFrame := pMP3.currentPCMFrame

	if !Drmp3SeekToStartOfStream(pMP3) {
		return false
	}

	totalPCMFrameCount := uint64(0)
	totalMP3FrameCount := uint64(0)

	totalPCMFrameCountFractionalPart := float32(0) /* With resampling there will be a fractional part to each MP3 frame that we need to accumulate. */
	for {
		pcmFramesInCurrentMP3FrameIn := drmp3_decode_next_frame_ex(pMP3, nil, false)
		if pcmFramesInCurrentMP3FrameIn == 0 {
			break
		}

		srcRatio := float32(pMP3.mp3FrameSampleRate) / float32(pMP3.sampleRate)

		pcmFramesInCurrentMP3FrameOutF := totalPCMFrameCountFractionalPart + float32(pcmFramesInCurrentMP3FrameIn)/srcRatio
		pcmFramesInCurrentMP3FrameOut := uint32(pcmFramesInCurrentMP3FrameOutF)
		totalPCMFrameCountFractionalPart = pcmFramesInCurrentMP3FrameOutF - float32(pcmFramesInCurrentMP3FrameOut)
		totalPCMFrameCount += uint64(pcmFramesInCurrentMP3FrameOut)
		totalMP3FrameCount++
	}

	/* Finally, we need to seek back to where we were. */
	if !Drmp3SeekToStartOfStream(pMP3) {
		return false
	}

	if !Drmp3SeekToPcmFrame(pMP3, currentPCMFrame) {
		return false
	}

	if pMP3FrameCount != nil {
		*pMP3FrameCount = totalMP3FrameCount
	}
	if pPCMFrameCount != nil {
		*pPCMFrameCount = totalPCMFrameCount
	}

	return true
}

// Drmp3GetPcmFrameCount mirrors drmp3_get_pcm_frame_count.
func Drmp3GetPcmFrameCount(pMP3 *Drmp3) uint64 {
	var totalPCMFrameCount uint64
	if !Drmp3GetMp3AndPcmFrameCount(pMP3, nil, &totalPCMFrameCount) {
		return 0
	}

	return totalPCMFrameCount
}

// Drmp3GetMp3FrameCount mirrors drmp3_get_mp3_frame_count.
func Drmp3GetMp3FrameCount(pMP3 *Drmp3) uint64 {
	var totalMP3FrameCount uint64
	if !Drmp3GetMp3AndPcmFrameCount(pMP3, &totalMP3FrameCount, nil) {
		return 0
	}

	return totalMP3FrameCount
}

func drmp3__accumulate_running_pcm_frame_count(pMP3 *Drmp3, pcmFrameCountIn uint32, pRunningPCMFrameCount *uint64, pRunningPCMFrameCountFractionalPart *float32) {
	srcRatio := float32(pMP3.mp3FrameSampleRate) / float32(pMP3.sampleRate)

	pcmFrameCountOutF := *pRunningPCMFrameCountFractionalPart + float32(pcmFrameCountIn)/srcRatio
	pcmFrameCountOut := uint32(pcmFrameCountOutF)
	*pRunningPCMFrameCountFractionalPart = pcmFrameCountOutF - float32(pcmFrameCountOut)
	*pRunningPCMFrameCount += uint64(pcmFrameCountOut)
}

// drmp3SeekingMp3FrameInfo mirrors drmp3__seeking_mp3_frame_info.
type drmp3SeekingMp3FrameInfo struct {
	bytePos       uint64
	pcmFrameIndex uint64 /* After sample rate conversion. */
}

// Drmp3CalculateSeekPoints mirrors drmp3_calculate_seek_points.
func Drmp3CalculateSeekPoints(pMP3 *Drmp3, pSeekPointCount *uint32, pSeekPoints []Drmp3SeekPoint) bool {
	if pMP3 == nil || pSeekPointCount == nil || pSeekPoints == nil {
		return false /* Invalid args. */
	}

	seekPointCount := *pSeekPointCount
	if seekPointCount == 0 {
		return false /* The client has requested no seek points. */
	}

	/* We'll need to seek back to the current sample after calculating the
	seekpoints so we need to go ahead and grab the current location at the
	top. */
	currentPCMFrame := pMP3.currentPCMFrame

	/* We never do more than the total number of MP3 frames and we limit it to
	32-bits. */
	var totalMP3FrameCount uint64
	var totalPCMFrameCount uint64
	if !Drmp3GetMp3AndPcmFrameCount(pMP3, &totalMP3FrameCount, &totalPCMFrameCount) {
		return false
	}

	/* If there's less than DRMP3_SEEK_LEADING_MP3_FRAMES+1 frames we just
	report 1 seek point which will be the very start of the stream. */
	if totalMP3FrameCount < DRMP3_SEEK_LEADING_MP3_FRAMES+1 {
		seekPointCount = 1
		pSeekPoints[0] = Drmp3SeekPoint{}
	} else {
		if seekPointCount > uint32(totalMP3FrameCount)-1 {
			seekPointCount = uint32(totalMP3FrameCount) - 1
		}

		pcmFramesBetweenSeekPoints := totalPCMFrameCount / (uint64(seekPointCount) + 1)

		/*
			Here is where we actually calculate the seek points. We need to start
			by moving the start of the stream. We then enumerate over each MP3
			frame.
		*/
		if !Drmp3SeekToStartOfStream(pMP3) {
			return false
		}

		/*
			We need to cache the byte positions of the previous MP3 frames. As a
			new MP3 frame is iterated, we cycle the byte positions in this array.
			The value in the first item in this array is the byte position that
			will be reported in the next seek point.
		*/
		var mp3FrameInfo [DRMP3_SEEK_LEADING_MP3_FRAMES + 1]drmp3SeekingMp3FrameInfo
		runningPCMFrameCount := uint64(0)
		runningPCMFrameCountFractionalPart := float32(0)

		/* We need to initialize the array of MP3 byte positions for the
		leading MP3 frames. */
		for iMP3Frame := uint32(0); iMP3Frame < DRMP3_SEEK_LEADING_MP3_FRAMES+1; iMP3Frame++ {
			/* The byte position of the next frame will be the stream's cursor
			position, minus whatever is sitting in the buffer. */
			mp3FrameInfo[iMP3Frame].bytePos = pMP3.streamCursor - uint64(pMP3.dataSize)
			mp3FrameInfo[iMP3Frame].pcmFrameIndex = runningPCMFrameCount

			/* We need to get information about this frame so we can know how
			many samples it contained. */
			pcmFramesInCurrentMP3FrameIn := drmp3_decode_next_frame_ex(pMP3, nil, false)
			if pcmFramesInCurrentMP3FrameIn == 0 {
				return false /* This should never happen. */
			}

			drmp3__accumulate_running_pcm_frame_count(pMP3, pcmFramesInCurrentMP3FrameIn, &runningPCMFrameCount, &runningPCMFrameCountFractionalPart)
		}

		/*
			At this point we will have extracted the byte positions of the leading
			MP3 frames. We can now start iterating over each seek point and
			calculate them.
		*/
		nextTargetPCMFrame := uint64(0)
		for iSeekPoint := uint32(0); iSeekPoint < seekPointCount; iSeekPoint++ {
			nextTargetPCMFrame += pcmFramesBetweenSeekPoints

			for {
				if nextTargetPCMFrame < runningPCMFrameCount {
					/* The next seek point is in the current MP3 frame. */
					pSeekPoints[iSeekPoint].seekPosInBytes = mp3FrameInfo[0].bytePos
					pSeekPoints[iSeekPoint].pcmFrameIndex = nextTargetPCMFrame
					pSeekPoints[iSeekPoint].mp3FramesToDiscard = DRMP3_SEEK_LEADING_MP3_FRAMES
					pSeekPoints[iSeekPoint].pcmFramesToDiscard = uint16(nextTargetPCMFrame - mp3FrameInfo[DRMP3_SEEK_LEADING_MP3_FRAMES-1].pcmFrameIndex)
					break
				}

				/*
					The next seek point is not in the current MP3 frame, so
					continue on to the next one. The first thing to do is cycle the
					cached MP3 frame info.
				*/
				for i := 0; i < len(mp3FrameInfo)-1; i++ {
					mp3FrameInfo[i] = mp3FrameInfo[i+1]
				}

				/* Cache previous MP3 frame info. */
				mp3FrameInfo[len(mp3FrameInfo)-1].bytePos = pMP3.streamCursor - uint64(pMP3.dataSize)
				mp3FrameInfo[len(mp3FrameInfo)-1].pcmFrameIndex = runningPCMFrameCount

				/*
					Go to the next MP3 frame. This shouldn't ever fail, but just in
					case it does we just set the seek point and break. If it
					happens, it should only ever do it for the last seek point.
				*/
				pcmFramesInCurrentMP3FrameIn := drmp3_decode_next_frame_ex(pMP3, nil, true)
				if pcmFramesInCurrentMP3FrameIn == 0 {
					pSeekPoints[iSeekPoint].seekPosInBytes = mp3FrameInfo[0].bytePos
					pSeekPoints[iSeekPoint].pcmFrameIndex = nextTargetPCMFrame
					pSeekPoints[iSeekPoint].mp3FramesToDiscard = DRMP3_SEEK_LEADING_MP3_FRAMES
					pSeekPoints[iSeekPoint].pcmFramesToDiscard = uint16(nextTargetPCMFrame - mp3FrameInfo[DRMP3_SEEK_LEADING_MP3_FRAMES-1].pcmFrameIndex)
					break
				}

				drmp3__accumulate_running_pcm_frame_count(pMP3, pcmFramesInCurrentMP3FrameIn, &runningPCMFrameCount, &runningPCMFrameCountFractionalPart)
			}
		}

		/* Finally, we need to seek back to where we were. */
		if !Drmp3SeekToStartOfStream(pMP3) {
			return false
		}
		if !Drmp3SeekToPcmFrame(pMP3, currentPCMFrame) {
			return false
		}
	}

	*pSeekPointCount = seekPointCount
	return true
}

// Drmp3BindSeekTable mirrors drmp3_bind_seek_table. This does not copy
// pSeekPoints — the caller owns it.
func Drmp3BindSeekTable(pMP3 *Drmp3, seekPointCount uint32, pSeekPoints []Drmp3SeekPoint) bool {
	if pMP3 == nil {
		return false
	}

	if seekPointCount == 0 || pSeekPoints == nil {
		/* Unbinding. */
		pMP3.seekPointCount = 0
		pMP3.pSeekPoints = nil
	} else {
		/* Binding. */
		pMP3.seekPointCount = seekPointCount
		pMP3.pSeekPoints = pSeekPoints
	}

	return true
}

func drmp3__full_read_and_close_f32(pMP3 *Drmp3, pConfig *Drmp3Config, pTotalFrameCount *uint64) []float32 {
	totalFramesRead := uint64(0)
	pFrames := []float32(nil)
	var temp [4096]float32

	for {
		framesToReadRightNow := uint64(len(temp)) / uint64(pMP3.channels)
		framesJustRead := Drmp3ReadPcmFramesF32(pMP3, framesToReadRightNow, temp[:])
		if framesJustRead == 0 {
			break
		}

		// The C reallocs a doubling buffer; append growth is equivalent and
		// the capacity is not observable.
		pFrames = append(pFrames, temp[:framesJustRead*uint64(pMP3.channels)]...)
		totalFramesRead += framesJustRead

		/* If the number of frames we asked for is less that what we actually
		read it means we've reached the end. */
		if framesJustRead != framesToReadRightNow {
			break
		}
	}

	if pConfig != nil {
		pConfig.outputChannels = pMP3.channels
		pConfig.outputSampleRate = pMP3.sampleRate
	}

	Drmp3Uninit(pMP3)

	if pTotalFrameCount != nil {
		*pTotalFrameCount = totalFramesRead
	}

	return pFrames
}

func drmp3__full_read_and_close_s16(pMP3 *Drmp3, pConfig *Drmp3Config, pTotalFrameCount *uint64) []int16 {
	totalFramesRead := uint64(0)
	pFrames := []int16(nil)
	var temp [4096]int16

	for {
		framesToReadRightNow := uint64(len(temp)) / uint64(pMP3.channels)
		framesJustRead := Drmp3ReadPcmFramesS16(pMP3, framesToReadRightNow, temp[:])
		if framesJustRead == 0 {
			break
		}

		pFrames = append(pFrames, temp[:framesJustRead*uint64(pMP3.channels)]...)
		totalFramesRead += framesJustRead

		if framesJustRead != framesToReadRightNow {
			break
		}
	}

	if pConfig != nil {
		pConfig.outputChannels = pMP3.channels
		pConfig.outputSampleRate = pMP3.sampleRate
	}

	Drmp3Uninit(pMP3)

	if pTotalFrameCount != nil {
		*pTotalFrameCount = totalFramesRead
	}

	return pFrames
}

// Drmp3OpenAndReadPcmFramesF32 mirrors drmp3_open_and_read_pcm_frames_f32.
func Drmp3OpenAndReadPcmFramesF32(onRead Drmp3ReadProc, onSeek Drmp3SeekProc, pUserData any, pConfig *Drmp3Config, pTotalFrameCount *uint64) []float32 {
	var mp3 Drmp3
	if !Drmp3Init(&mp3, onRead, onSeek, pUserData, pConfig) {
		return nil
	}

	return drmp3__full_read_and_close_f32(&mp3, pConfig, pTotalFrameCount)
}

// Drmp3OpenAndReadPcmFramesS16 mirrors drmp3_open_and_read_pcm_frames_s16.
func Drmp3OpenAndReadPcmFramesS16(onRead Drmp3ReadProc, onSeek Drmp3SeekProc, pUserData any, pConfig *Drmp3Config, pTotalFrameCount *uint64) []int16 {
	var mp3 Drmp3
	if !Drmp3Init(&mp3, onRead, onSeek, pUserData, pConfig) {
		return nil
	}

	return drmp3__full_read_and_close_s16(&mp3, pConfig, pTotalFrameCount)
}

// Drmp3OpenMemoryAndReadPcmFramesF32 mirrors
// drmp3_open_memory_and_read_pcm_frames_f32.
func Drmp3OpenMemoryAndReadPcmFramesF32(pData []byte, pConfig *Drmp3Config, pTotalFrameCount *uint64) []float32 {
	var mp3 Drmp3
	if !Drmp3InitMemory(&mp3, pData, pConfig) {
		return nil
	}

	return drmp3__full_read_and_close_f32(&mp3, pConfig, pTotalFrameCount)
}

// Drmp3OpenMemoryAndReadPcmFramesS16 mirrors
// drmp3_open_memory_and_read_pcm_frames_s16.
func Drmp3OpenMemoryAndReadPcmFramesS16(pData []byte, pConfig *Drmp3Config, pTotalFrameCount *uint64) []int16 {
	var mp3 Drmp3
	if !Drmp3InitMemory(&mp3, pData, pConfig) {
		return nil
	}

	return drmp3__full_read_and_close_s16(&mp3, pConfig, pTotalFrameCount)
}

// Drmp3Free mirrors drmp3_free. Memory is GC-managed in Go; this exists for
// call-site parity and does nothing.
func Drmp3Free(p any) {
	_ = p
}

// ---------------------------------------------------------------------------
// Source converter (drmp3_src_*) — shared by the pull API
// ---------------------------------------------------------------------------

func drmp3_src_cache_init(pSRC *Drmp3Src, pCache *Drmp3SrcCache) {
	pCache.pSRC = pSRC
	pCache.cachedFrameCount = 0
	pCache.iNextFrame = 0
}

func drmp3_src_cache_read_frames(pCache *Drmp3SrcCache, frameCount uint64, pFramesOut []float32) uint64 {
	totalFramesRead := uint64(0)
	outOfs := 0

	channels := pCache.pSRC.config.channels

	for frameCount > 0 {
		/* If there's anything in memory go ahead and copy that over first. */
		framesRemainingInMemory := uint64(pCache.cachedFrameCount - pCache.iNextFrame)
		framesToReadFromMemory := frameCount
		if framesToReadFromMemory > framesRemainingInMemory {
			framesToReadFromMemory = framesRemainingInMemory
		}

		copy(pFramesOut[outOfs:outOfs+int(framesToReadFromMemory)*int(channels)],
			pCache.pCachedFrames[int(pCache.iNextFrame)*int(channels):(int(pCache.iNextFrame)+int(framesToReadFromMemory))*int(channels)])
		pCache.iNextFrame += uint32(framesToReadFromMemory)

		totalFramesRead += framesToReadFromMemory
		frameCount -= framesToReadFromMemory
		if frameCount == 0 {
			break
		}

		/* At this point there are still more frames to read from the client,
		so we'll need to reload the cache with fresh data. */
		outOfs += int(framesToReadFromMemory) * int(channels)

		pCache.iNextFrame = 0
		pCache.cachedFrameCount = 0

		framesToReadFromClient := len(pCache.pCachedFrames) / int(channels)
		if uint32(framesToReadFromClient) > pCache.pSRC.config.cacheSizeInFrames {
			framesToReadFromClient = int(pCache.pSRC.config.cacheSizeInFrames)
		}

		pCache.cachedFrameCount = uint32(pCache.pSRC.onRead(pCache.pSRC, uint64(framesToReadFromClient), pCache.pCachedFrames[:], pCache.pSRC.pUserData))

		/* Get out of this loop if nothing was able to be retrieved. */
		if pCache.cachedFrameCount == 0 {
			break
		}
	}

	return totalFramesRead
}

func drmp3_src_init(pConfig *Drmp3SrcConfig, onRead Drmp3SrcReadProc, pUserData any, pSRC *Drmp3Src) bool {
	if pSRC == nil {
		return false
	}

	*pSRC = Drmp3Src{}

	if pConfig == nil || onRead == nil {
		return false
	}

	if pConfig.channels == 0 || pConfig.channels > 2 {
		return false
	}

	pSRC.config = *pConfig
	pSRC.onRead = onRead
	pSRC.pUserData = pUserData

	if pSRC.config.cacheSizeInFrames > DRMP3_SRC_CACHE_SIZE_IN_FRAMES || pSRC.config.cacheSizeInFrames == 0 {
		pSRC.config.cacheSizeInFrames = DRMP3_SRC_CACHE_SIZE_IN_FRAMES
	}

	drmp3_src_cache_init(pSRC, &pSRC.cache)
	return true
}

func drmp3_src_set_input_sample_rate(pSRC *Drmp3Src, sampleRateIn uint32) bool {
	if pSRC == nil {
		return false
	}

	/* Must have a sample rate of > 0. */
	if sampleRateIn == 0 {
		return false
	}

	pSRC.config.sampleRateIn = sampleRateIn
	return true
}

func drmp3_src_set_output_sample_rate(pSRC *Drmp3Src, sampleRateOut uint32) bool {
	if pSRC == nil {
		return false
	}

	/* Must have a sample rate of > 0. */
	if sampleRateOut == 0 {
		return false
	}

	pSRC.config.sampleRateOut = sampleRateOut
	return true
}

func drmp3_src_read_frames_ex(pSRC *Drmp3Src, frameCount uint64, pFramesOut []float32, flush bool) uint64 {
	if pSRC == nil || frameCount == 0 || pFramesOut == nil {
		return 0
	}

	algorithm := pSRC.config.algorithm

	/* Always use passthrough if the sample rates are the same. */
	if pSRC.config.sampleRateIn == pSRC.config.sampleRateOut {
		algorithm = drmp3_src_algorithm_none
	}

	switch algorithm {
	case drmp3_src_algorithm_none:
		return drmp3_src_read_frames_passthrough(pSRC, frameCount, pFramesOut, flush)
	case drmp3_src_algorithm_linear:
		return drmp3_src_read_frames_linear(pSRC, frameCount, pFramesOut, flush)
	default:
		return 0
	}
}

func drmp3_src_read_frames(pSRC *Drmp3Src, frameCount uint64, pFramesOut []float32) uint64 {
	return drmp3_src_read_frames_ex(pSRC, frameCount, pFramesOut, false)
}

func drmp3_src_read_frames_passthrough(pSRC *Drmp3Src, frameCount uint64, pFramesOut []float32, flush bool) uint64 {
	_ = flush /* Passthrough need not care about flushing. */
	return pSRC.onRead(pSRC, frameCount, pFramesOut, pSRC.pUserData)
}

func drmp3_src_read_frames_linear(pSRC *Drmp3Src, frameCount uint64, pFramesOut []float32, flush bool) uint64 {
	/* For linear SRC, the bin is only 2 frames: 1 prior, 1 future. */

	/* Load the bin if necessary. */
	if !pSRC.isPrevFramesLoaded {
		framesRead := drmp3_src_cache_read_frames(&pSRC.cache, 1, pSRC.bin[:])
		if framesRead == 0 {
			return 0
		}
		pSRC.isPrevFramesLoaded = true
	}
	if !pSRC.isNextFramesLoaded {
		framesRead := drmp3_src_cache_read_frames(&pSRC.cache, 1, pSRC.bin[pSRC.config.channels:])
		if framesRead == 0 {
			return 0
		}
		pSRC.isNextFramesLoaded = true
	}

	factor := float64(pSRC.config.sampleRateIn) / float64(pSRC.config.sampleRateOut)

	totalFramesRead := uint64(0)
	outOfs := 0
	for frameCount > 0 {
		/* The bin is where the previous and next frames are located. */
		pPrevFrame := pSRC.bin[:]
		pNextFrame := pSRC.bin[pSRC.config.channels:]

		drmp3_blend_f32(pFramesOut[outOfs:], pPrevFrame, pNextFrame, float32(pSRC.linearAlpha), pSRC.config.channels)

		pSRC.linearAlpha += factor

		/* The new alpha value is how we determine whether or not we need to
		read fresh frames. */
		framesToReadFromClient := uint32(pSRC.linearAlpha)
		pSRC.linearAlpha = pSRC.linearAlpha - float64(framesToReadFromClient)

		for i := uint32(0); i < framesToReadFromClient; i++ {
			for j := uint32(0); j < pSRC.config.channels; j++ {
				pPrevFrame[j] = pNextFrame[j]
			}

			framesRead := drmp3_src_cache_read_frames(&pSRC.cache, 1, pNextFrame)
			if framesRead == 0 {
				for k := uint32(0); k < pSRC.config.channels; k++ {
					pNextFrame[k] = 0
				}

				if pSRC.isNextFramesLoaded {
					pSRC.isNextFramesLoaded = false
				} else {
					if flush {
						pSRC.isPrevFramesLoaded = false
					}
				}

				break
			}
		}

		outOfs += int(pSRC.config.channels)
		frameCount--
		totalFramesRead++

		/* If there's no frames available we need to get out of this loop. */
		if !pSRC.isNextFramesLoaded && (!flush || !pSRC.isPrevFramesLoaded) {
			break
		}
	}

	return totalFramesRead
}
