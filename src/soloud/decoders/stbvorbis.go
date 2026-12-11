package decoders

// stbvorbis.go corresponds to src/audiosource/wav/stb_vorbis.c (stb_vorbis
// v1.19, 2020-02-05, from the SoLoud 20200207 snapshot) ported 1:1 per Phase 6
// of the port plan (kaiju/publishing/steam_sdk/tools/goldmaster/disk_assets/
// resources/soloud_go_port_plan.md §3.8-3.9). The snapshot compiles the file
// with soloud_file_hack_on.h (FILE* → SoLoud::File); SoLoud calls the pull
// API's stb_vorbis_get_frame_float plus open_memory/open_file, get_info,
// stream_length_in_samples, seek_start and close (soloud_wav.cpp loadogg /
// soloud_wavstream.cpp). The whole file is ported, including the pushdata API
// and the integer-conversion helpers, for upstream-diff parity.
//
// Deviations from the C source (all deliberate, per the locked plan):
//   - stdio is replaced by the File interface (plan §3.8) with the exact
//     soloud_file_hack semantics (src/core/soloud_file.cpp): fgetc = eof() ?
//     EOF : read8() (and File::read8 zeroes its byte, so a short read yields
//     0); fread(dst,n,1,f) = read(dst,n)/n; fseek ALWAYS returns 0 (success),
//     SEEK_CUR composes Pos()+idx and SEEK_END is Length()+idx; ftell = Pos().
//     stb_vorbis_open_filename has no counterpart (no filenames in Go).
//   - stb_vorbis_alloc / the alloc_buffer pool is dropped (GC). Every
//     `if (f->alloc.alloc_buffer)` branch is dead and omitted; temp_alloc is
//     a plain make(); setup_malloc/setup_temp_malloc only keep the
//     setup_memory_required / setup_temp_memory_required accounting (8-byte
//     rounded, exposed via stb_vorbis_info). setup_memory_required is
//     accounted with the C's element sizes (hard-coded from the x86-64
//     oracle); temp_memory_required / setup_temp_memory_required use only
//     scalar sizes and match the oracle exactly.
//   - error() is renamed stbError (the C name shadows Go's predeclared
//     `error` type for the whole package).
//   - The C's stream/stream_start/stream_end pointers become int indices into
//     streamBuf (the buffer the indices address; reassigned on each pushdata
//     call). All pointer arithmetic (including the negative-index window
//     walks in the IMDCT) is index arithmetic.
//   - c->sorted_values[-1] (the C allocates sorted_entries+1 slots and
//     increments the pointer) is kept as the sorted_values_sentinel field;
//     the DECODE macro's `sorted_values[var]` with var == -1 (EOP on a sparse
//     codebook) reads it.
//   - The L/C/R channel-position constants are inlined into channel_position
//     (single-letter package constants would be reckless); the mapping is in
//     the comment there.
//   - M_PI: the file's `#ifndef M_PI` float fallback is dead on the oracle
//     build (math.h defines the double); every M_PI use is double math →
//     math.Pi. The float32_unpack/lookup1_values/twiddle/window float/double
//     promotion points are preserved exactly.
//   - FAST_SCALED_FLOAT_TO_INT: the fast float bit-trick is ported exactly
//     (STB_VORBIS_NO_FAST_SCALED_FLOAT is not defined); MAGIC(15) rounds to
//     exactly 384.0f in float32 and the C's `temp.i` is a 32-bit int.
//   - ilog's parameter is Go int (the C's int32 width is unobservable for the
//     actual call range; the `n < 0` guard is kept).
//   - stb_vorbis_open_pushdata's failure path does not deinit in the C (a
//     leak); GC makes it moot. vorbis_alloc/*f = p collapse into using the
//     single heap struct directly.
//   - stb_vorbis_decode_filename is dropped (no filenames); the realloc-grown
//     buffer in stb_vorbis_decode_memory becomes a copy-and-double (same
//     growth schedule).
//
// Naming: public C functions stb_vorbis_x map to exported StbVorbisX;
// internal statics keep their verbatim names (get8, getn, skip, ilog, ...).
// The DECODE_RAW/DECODE/DECODE_VQ macros map to the decodeRaw/decode/
// decodeVQ helpers. Struct fields keep the C member names (lowercase).

import (
	"bytes"
	"math"
	"sort"
)

// ---------------------------------------------------------------------------
// Configuration (stb_vorbis.c defaults)
// ---------------------------------------------------------------------------

const STB_VORBIS_MAX_CHANNELS = 16

const STB_VORBIS_PUSHDATA_CRC_COUNT = 4

const STB_VORBIS_FAST_HUFFMAN_LENGTH = 10

// STB_VORBIS_FAST_HUFFMAN_SHORT is the default (not _INT): fast_huffman is
// int16. STB_VORBIS_CODEBOOK_SHORTS is an #error in the C (no longer
// supported); STB_VORBIS_DIVIDES_IN_RESIDUE / _IN_CODEBOOK /
// NO_HUFFMAN_BINARY_SEARCH / NO_DEFER_FLOOR / NO_INLINE_DECODE /
// DIVIDE_TABLE are all undefined in the default build and their #ifdef
// branches are omitted (the compiled configuration is the ported one).

const FAST_HUFFMAN_TABLE_SIZE = 1 << STB_VORBIS_FAST_HUFFMAN_LENGTH
const FAST_HUFFMAN_TABLE_MASK = FAST_HUFFMAN_TABLE_SIZE - 1

const MAX_BLOCKSIZE_LOG = 13 // from specification
const MAX_BLOCKSIZE = 1 << MAX_BLOCKSIZE_LOG

// code length assigned to a value with no huffman encoding
const NO_CODE = 255

const CRC32_POLY = 0x04c11db7 // from spec

const SAMPLE_unknown = 0xffffffff

// EOP / INVALID_BITS sentinels.
const EOP = -1
const INVALID_BITS = -1

// PAGEFLAG_*
const PAGEFLAG_continued_packet = 1
const PAGEFLAG_first_page = 2
const PAGEFLAG_last_page = 4

// packet types
const VORBIS_packet_id = 1
const VORBIS_packet_comment = 3
const VORBIS_packet_setup = 5

// STBVorbisError mirrors enum STBVorbisError.
type STBVorbisError int

const (
	VORBIS__no_error                        STBVorbisError = 0
	VORBIS_need_more_data                   STBVorbisError = 1  // not a real error
	VORBIS_invalid_api_mixing               STBVorbisError = 2  // can't mix API modes
	VORBIS_outofmem                         STBVorbisError = 3  // not enough memory
	VORBIS_feature_not_supported            STBVorbisError = 4  // uses floor 0
	VORBIS_too_many_channels                STBVorbisError = 5  // STB_VORBIS_MAX_CHANNELS is too small
	VORBIS_file_open_failure                STBVorbisError = 6  // fopen() failed
	VORBIS_seek_without_length              STBVorbisError = 7  // can't seek in unknown-length file
	VORBIS_unexpected_eof                   STBVorbisError = 10 // file is truncated?
	VORBIS_seek_invalid                     STBVorbisError = 11 // seek past EOF
	VORBIS_invalid_setup                    STBVorbisError = 20
	VORBIS_invalid_stream                   STBVorbisError = 21
	VORBIS_missing_capture_pattern          STBVorbisError = 30
	VORBIS_invalid_stream_structure_version STBVorbisError = 31
	VORBIS_continued_packet_flag_invalid    STBVorbisError = 32
	VORBIS_incorrect_stream_serial_number   STBVorbisError = 33
	VORBIS_invalid_first_page               STBVorbisError = 34
	VORBIS_bad_packet_type                  STBVorbisError = 35
	VORBIS_cant_find_last_page              STBVorbisError = 36
	VORBIS_seek_failed                      STBVorbisError = 37
	VORBIS_ogg_skeleton_not_supported       STBVorbisError = 38
)

// ---------------------------------------------------------------------------
// Types (stb_vorbis.c ~line 560-760)
// ---------------------------------------------------------------------------

// StbVorbisInfo mirrors stb_vorbis_info.
type StbVorbisInfo struct {
	SampleRate              uint32
	Channels                int
	SetupMemoryRequired     uint32
	SetupTempMemoryRequired uint32
	TempMemoryRequired      uint32
	MaxFrameSize            int
}

// StbVorbisComment mirrors stb_vorbis_comment.
type StbVorbisComment struct {
	Vendor            string
	CommentListLength int
	CommentList       []string
}

// Codebook mirrors the C Codebook struct. codetype is float.
type Codebook struct {
	dimensions       int
	entries          int
	codeword_lengths []uint8
	minimum_value    float32
	delta_value      float32
	value_bits       uint8
	lookup_type      uint8
	sequence_p       uint8
	sparse           uint8
	lookup_values    uint32
	multiplicands    []float32
	codewords        []uint32
	fast_huffman     [FAST_HUFFMAN_TABLE_SIZE]int16
	sorted_codewords []uint32
	sorted_values    []int // logical entries; index -1 lives in sorted_values_sentinel
	// sorted_values_sentinel is c->sorted_values[-1]: the C allocates an
	// extra front slot and increments the pointer so sorted_values[-1] is
	// defined (written to -1, read by DECODE when a sparse codebook hits
	// EOP). It is always -1, exactly as the C writes it.
	sorted_values_sentinel int
	sorted_entries         int
}

// sortedValuesAt mirrors `c->sorted_values[i]` including the -1 sentinel.
func (c *Codebook) sortedValuesAt(i int) int {
	if i < 0 {
		return c.sorted_values_sentinel
	}
	return c.sorted_values[i]
}

// Floor0 mirrors the C Floor0 struct.
type Floor0 struct {
	order            uint8
	rate             uint16
	bark_map_size    uint16
	amplitude_bits   uint8
	amplitude_offset uint8
	number_of_books  uint8
	book_list        [16]uint8 // varies
}

// Floor1 mirrors the C Floor1 struct.
type Floor1 struct {
	partitions           uint8
	partition_class_list [32]uint8        // varies
	class_dimensions     [16]uint8        // varies
	class_subclasses     [16]uint8        // varies
	class_masterbooks    [16]uint8        // varies
	subclass_books       [16][8]int16     // varies
	Xlist                [31*8 + 2]uint16 // varies
	sorted_order         [31*8 + 2]uint8
	neighbors            [31*8 + 2][2]uint8
	floor1_multiplier    uint8
	rangebits            uint8
	values               int
}

// Floor mirrors the C Floor union (both members kept; floor 0 is rejected at
// setup with VORBIS_feature_not_supported, exactly as the C does after
// reading its values).
type Floor struct {
	floor0 Floor0
	floor1 Floor1
}

// Residue mirrors the C Residue struct.
type Residue struct {
	begin, end      uint32
	part_size       uint32
	classifications uint8
	classbook       uint8
	classdata       [][]uint8
	residue_books   [][8]int16
}

// MappingChannel mirrors the C MappingChannel struct.
type MappingChannel struct {
	magnitude uint8
	angle     uint8
	mux       uint8
}

// Mapping mirrors the C Mapping struct. The C member `chan` is `chan_` in
// Go (`chan` is a keyword).
type Mapping struct {
	coupling_steps uint16
	chan_          []MappingChannel
	submaps        uint8
	submap_floor   [15]uint8 // varies
	submap_residue [15]uint8 // varies
}

// Mode mirrors the C Mode struct.
type Mode struct {
	blockflag     uint8
	mapping       uint8
	windowtype    uint16
	transformtype uint16
}

// CRCscan mirrors the C CRCscan struct (push mode page scanning).
type CRCscan struct {
	goal_crc   uint32 // expected crc if match
	bytes_left int    // bytes left in packet
	crc_so_far uint32 // running crc
	bytes_done int    // bytes processed in _current_ chunk
	sample_loc uint32 // granule pos encoded in page
}

// ProbedPage mirrors the C ProbedPage struct.
type ProbedPage struct {
	page_start, page_end uint32
	last_decoded_sample  uint32
}

// stbv__floor_ordering mirrors the C struct of the same name ("repurposed so
// y is now the original index instead of y").
type stbv__floor_ordering struct {
	x, id uint16
}

// StbVorbis mirrors struct stb_vorbis field-for-field. The C's
// stream/stream_start/stream_end pointers are int indices into streamBuf.
type StbVorbis struct {
	// user-accessible info
	sample_rate                uint32
	channels                   int
	setup_memory_required      uint32
	temp_memory_required       uint32
	setup_temp_memory_required uint32

	vendor              string
	comment_list_length int
	comment_list        []string

	// input config
	f             File
	f_start       uint32
	close_on_free bool

	streamBuf    []byte // buffer the stream indices address (nil for file mode)
	stream       int    // C `uint8 *stream`
	stream_start int    // C `uint8 *stream_start`
	stream_end   int    // C `uint8 *stream_end`

	stream_len uint32

	push_mode bool

	// the page to seek to when seeking to start, may be zero
	first_audio_page_offset uint32

	// p_first is the page on which the first audio packet ends
	// (but not necessarily the page on which it starts)
	p_first, p_last ProbedPage

	// memory management (the alloc-buffer pool is dropped; the offsets are
	// only used by the dropped alloc_buffer asserts)
	setup_offset int
	temp_offset  int

	// run-time results
	eof   bool
	error STBVorbisError

	// header info
	blocksize      [2]int
	blocksize_0    int
	blocksize_1    int
	codebook_count int
	codebooks      []Codebook
	floor_count    int
	floor_types    [64]uint16 // varies
	floor_config   []Floor
	residue_count  int
	residue_types  [64]uint16 // varies
	residue_config []Residue
	mapping_count  int
	mapping        []Mapping
	mode_count     int
	mode_config    [64]Mode // varies
	total_samples  uint32

	// decode buffer
	channel_buffers [STB_VORBIS_MAX_CHANNELS][]float32
	outputs         [STB_VORBIS_MAX_CHANNELS][]float32
	previous_window [STB_VORBIS_MAX_CHANNELS][]float32
	previous_length int

	finalY [STB_VORBIS_MAX_CHANNELS][]int16

	current_loc       uint32 // sample location of next frame to decode
	current_loc_valid bool

	// per-blocksize precomputed data (twiddle factors)
	A           [2][]float32
	B           [2][]float32
	C           [2][]float32
	window      [2][]float32
	bit_reverse [2][]uint16

	// current page/packet/segment streaming info
	serial                   uint32 // stream serial number for verification
	last_page                int
	segment_count            int
	segments                 [255]uint8
	page_flag                uint8
	bytes_in_seg             uint8
	first_decode             bool
	next_seg                 int
	last_seg                 bool // flag that we're on the last segment
	last_seg_which           int  // what was the segment number of the last seg?
	acc                      uint32
	valid_bits               int
	packet_bytes             int
	end_seg_with_known_loc   int
	known_loc_for_packet     uint32
	discard_samples_deferred int
	samples_output           uint32

	// push mode scanning (only in push_mode: number of tests active; -1 if
	// not searching)
	page_crc_tests int
	scan           [STB_VORBIS_PUSHDATA_CRC_COUNT]CRCscan

	// sample-access
	channel_buffer_start int
	channel_buffer_end   int
}

// stbError mirrors error() (renamed: `error` shadows the predeclared type).
func stbError(f *StbVorbis, e STBVorbisError) int {
	f.error = e
	if !f.eof && e != VORBIS_need_more_data {
		f.error = e // breakpoint for debugging
	}
	return 0
}

// ---------------------------------------------------------------------------
// Allocation accounting (setup_malloc/setup_temp_malloc with the allocation
// itself dropped — GC; only the info counters are kept)
// ---------------------------------------------------------------------------

// setup_malloc mirrors setup_malloc's accounting: sizes are rounded up to 8
// exactly as in C. The allocation itself is a make() at the call site.
func setup_malloc(f *StbVorbis, sz int) {
	sz = (sz + 7) & ^7 // round up to nearest 8 for alignment of future allocs.
	f.setup_memory_required += uint32(sz)
}

// setup_temp_malloc mirrors setup_temp_malloc's accounting (the C's
// temp_offset dance only applies to the dropped alloc-buffer pool).
func setup_temp_malloc(f *StbVorbis, sz int) {
	sz = (sz + 7) & ^7
	_ = sz
}

// iabs is the C abs() (integer).
func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// ---------------------------------------------------------------------------
// CRC32 (Ogg page CRC)
// ---------------------------------------------------------------------------

var crc_table [256]uint32

func crc32_init() {
	for i := 0; i < 256; i++ {
		var s uint32 = uint32(i) << 24
		for j := 0; j < 8; j++ {
			s = (s << 1) ^ b2u32(s >= (1<<31))*CRC32_POLY
		}
		crc_table[i] = s
	}
}

// b2u32 is a bool→uint32 helper for the C's `cond ? CRC32_POLY : 0`.
func b2u32(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func crc32_update(crc uint32, b uint8) uint32 {
	return (crc << 8) ^ crc_table[b^(uint8(crc>>24))]
}

// ---------------------------------------------------------------------------
// Leaf setup helpers
// ---------------------------------------------------------------------------

// bit_reverse mirrors the C bit_reverse (used in setup, and for huffman that
// doesn't go fast path).
func bit_reverse(n uint32) uint32 {
	n = ((n & 0xAAAAAAAA) >> 1) | ((n & 0x55555555) << 1)
	n = ((n & 0xCCCCCCCC) >> 2) | ((n & 0x33333333) << 2)
	n = ((n & 0xF0F0F0F0) >> 4) | ((n & 0x0F0F0F0F) << 4)
	n = ((n & 0xFF00FF00) >> 8) | ((n & 0x00FF00FF) << 8)
	return (n >> 16) | (n << 16)
}

// square mirrors the C square.
func square(x float32) float32 {
	return x * x
}

// log2_4 is ilog's function-local static table in the C.
var log2_4 = [16]int8{0, 1, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4}

// ilog is the spec's weird log2 (log2(1)=1, log2(2)=2, log2(4)=3). The C
// takes int32; the width is unobservable for the actual call range (all
// arguments are small positives), so the parameter is Go int with the `n < 0`
// guard kept.
func ilog(n int) int {
	if n < 0 {
		return 0 // signed n returns 0
	}
	// 2 compares if n < 16, 3 compares otherwise (4 if signed or n > 1<<29)
	if n < (1 << 14) {
		if n < (1 << 4) {
			return 0 + int(log2_4[n])
		} else if n < (1 << 9) {
			return 5 + int(log2_4[n>>5])
		}
		return 10 + int(log2_4[n>>10])
	} else if n < (1 << 24) {
		if n < (1 << 19) {
			return 15 + int(log2_4[n>>15])
		}
		return 20 + int(log2_4[n>>20])
	} else if n < (1 << 29) {
		return 25 + int(log2_4[n>>25])
	}
	return 30 + int(log2_4[n>>30])
}

// float32_unpack mirrors the C float32_unpack (from the specification). The
// C computes ldexp((float)res, exp-788): the mantissa is narrowed to float
// BEFORE the ldexp, and the ldexp result is narrowed back.
func float32_unpack(x uint32) float32 {
	mantissa := x & 0x1fffff
	sign := x & 0x80000000
	exp := (x & 0x7fe00000) >> 21
	res := float64(mantissa)
	if sign != 0 {
		res = -res
	}
	return float32(math.Ldexp(float64(float32(res)), int(exp)-788))
}

// add_entry mirrors the C add_entry.
func add_entry(c *Codebook, huff_code uint32, symbol int, count int, length int, values []uint32) {
	if c.sparse == 0 {
		c.codewords[symbol] = huff_code
	} else {
		c.codewords[count] = huff_code
		c.codeword_lengths[count] = uint8(length)
		values[count] = uint32(symbol)
	}
}

// compute_codewords mirrors the C compute_codewords.
func compute_codewords(c *Codebook, length []uint8, n int, values []uint32) int {
	var available [32]uint32

	// find the first entry
	k := 0
	for k = 0; k < n; k++ {
		if length[k] < NO_CODE {
			break
		}
	}
	if k == n {
		// assert(c->sorted_entries == 0)
		return 1
	}
	// add to the list
	m := 0
	add_entry(c, 0, k, m, int(length[k]), values)
	m++
	// add all available leaves
	// note that the above code treats the first case specially, but it's
	// really the same as the following code, so they could probably be
	// combined (except the initial code is 0, and 0 in available[] means
	// 'empty')
	for i := 1; i <= int(length[k]); i++ {
		available[i] = 1 << uint(32-i)
	}
	for i := k + 1; i < n; i++ {
		z := int(length[i])
		if z == NO_CODE {
			continue
		}
		// find lowest available leaf (should always be earliest, which is
		// what the specification calls for)
		for z > 0 && available[z] == 0 {
			z--
		}
		if z == 0 {
			return 0
		}
		res := available[z]
		available[z] = 0
		add_entry(c, bit_reverse(res), i, m, int(length[i]), values)
		m++
		// propagate availability up the tree
		if z != int(length[i]) {
			for y := int(length[i]); y > z; y-- {
				available[y] = res + (1 << uint(32-y))
			}
		}
	}
	return 1
}

// compute_accelerated_huffman mirrors the C compute_accelerated_huffman
// (fast O(1) match of all symbols of length <= STB_VORBIS_FAST_HUFFMAN_LENGTH).
func compute_accelerated_huffman(c *Codebook) {
	for i := 0; i < FAST_HUFFMAN_TABLE_SIZE; i++ {
		c.fast_huffman[i] = -1
	}

	length := c.entries
	if c.sparse != 0 {
		length = c.sorted_entries
	}
	// STB_VORBIS_FAST_HUFFMAN_SHORT: largest possible value we can encode!
	if length > 32767 {
		length = 32767
	}
	for i := 0; i < length; i++ {
		if c.codeword_lengths[i] <= STB_VORBIS_FAST_HUFFMAN_LENGTH {
			var z uint32
			if c.sparse != 0 {
				z = bit_reverse(c.sorted_codewords[i])
			} else {
				z = c.codewords[i]
			}
			// set table entries for all bit combinations in the higher bits
			for z < FAST_HUFFMAN_TABLE_SIZE {
				c.fast_huffman[z] = int16(i)
				z += 1 << uint(c.codeword_lengths[i])
			}
		}
	}
}

// include_in_sort mirrors the C include_in_sort.
func include_in_sort(c *Codebook, length uint8) int {
	if c.sparse != 0 {
		// assert(len != NO_CODE)
		return 1
	}
	if length == NO_CODE {
		return 0
	}
	if length > STB_VORBIS_FAST_HUFFMAN_LENGTH {
		return 1
	}
	return 0
}

// compute_sorted_huffman mirrors the C compute_sorted_huffman (the C's
// uint32_compare qsort becomes a sort.Slice with the same ordering; keys are
// distinct for valid codebooks).
func compute_sorted_huffman(c *Codebook, lengths []uint8, values []uint32) {
	// build a list of all the entries
	// OPTIMIZATION: don't include the short ones, since they'll be caught
	// by FAST_HUFFMAN.
	if c.sparse == 0 {
		k := 0
		for i := 0; i < c.entries; i++ {
			if include_in_sort(c, lengths[i]) != 0 {
				c.sorted_codewords[k] = bit_reverse(c.codewords[i])
				k++
			}
		}
		// assert(k == c->sorted_entries)
	} else {
		for i := 0; i < c.sorted_entries; i++ {
			c.sorted_codewords[i] = bit_reverse(c.codewords[i])
		}
	}

	sc := c.sorted_codewords[:c.sorted_entries]
	sort.Slice(sc, func(a, b int) bool { return sc[a] < sc[b] })
	c.sorted_codewords[c.sorted_entries] = 0xffffffff

	length := c.entries
	if c.sparse != 0 {
		length = c.sorted_entries
	}
	// now we need to indicate how they correspond; option #3 (for each
	// original entry, find the sorted entry via binary search)
	for i := 0; i < length; i++ {
		var huff_len uint8
		if c.sparse != 0 {
			huff_len = lengths[values[i]]
		} else {
			huff_len = lengths[i]
		}
		if include_in_sort(c, huff_len) != 0 {
			code := bit_reverse(c.codewords[i])
			x, n := 0, c.sorted_entries
			for n > 1 {
				// invariant: sc[x] <= code < sc[x+n]
				m := x + (n >> 1)
				if c.sorted_codewords[m] <= code {
					x = m
					n -= n >> 1
				} else {
					n >>= 1
				}
			}
			// assert(c->sorted_codewords[x] == code)
			if c.sparse != 0 {
				c.sorted_values[x] = int(values[i])
				c.codeword_lengths[x] = huff_len
			} else {
				c.sorted_values[x] = i
			}
		}
	}
}

var vorbisTag = [6]byte{'v', 'o', 'r', 'b', 'i', 's'}

// vorbis_validate mirrors the C vorbis_validate (only run while parsing the
// header, 3 times).
func vorbis_validate(data []byte) bool {
	return bytes.Equal(data[:6], vorbisTag[:])
}

// lookup1_values mirrors the C lookup1_values (called from setup only, once
// per codebook; formula implied by specification). The C's float/double
// promotion points are preserved: (float)entries → double log, (float)r+1 is
// a FLOAT addition before the double pow.
func lookup1_values(entries int, dim int) int {
	r := int(math.Floor(math.Exp(math.Log(float64(float32(entries))) / float64(dim))))
	if int(math.Floor(math.Pow(float64(float32(r)+1), float64(dim)))) <= entries { // (int) cast for MinGW warning
		r++
	}
	if math.Pow(float64(float32(r)+1), float64(dim)) <= float64(entries) {
		return -1
	}
	if int(math.Floor(math.Pow(float64(float32(r)), float64(dim)))) > entries {
		return -1
	}
	return r
}

// compute_twiddle_factors mirrors the C compute_twiddle_factors (called
// twice per file). M_PI is the math.h double on the oracle build.
func compute_twiddle_factors(n int, A []float32, B []float32, C []float32) {
	n4 := n >> 2
	n8 := n >> 3

	k2 := 0
	for k := 0; k < n4; k, k2 = k+1, k2+2 {
		A[k2+0] = float32(math.Cos(float64(4*k) * math.Pi / float64(n)))
		A[k2+1] = float32(-math.Sin(float64(4*k) * math.Pi / float64(n)))
		B[k2+0] = float32(math.Cos(float64(k2+1)*math.Pi/float64(n)/2) * 0.5)
		B[k2+1] = float32(math.Sin(float64(k2+1)*math.Pi/float64(n)/2) * 0.5)
	}
	k2 = 0
	for k := 0; k < n8; k, k2 = k+1, k2+2 {
		C[k2+0] = float32(math.Cos(float64(2*(k2+1)) * math.Pi / float64(n)))
		C[k2+1] = float32(-math.Sin(float64(2*(k2+1)) * math.Pi / float64(n)))
	}
}

func compute_window(n int, window []float32) {
	n2 := n >> 1
	for i := 0; i < n2; i++ {
		// window[i] = sin(0.5 * M_PI * square(sin((i+0.5)/n2 * 0.5 * M_PI)))
		inner := float32(math.Sin((float64(i) + 0.5) / float64(n2) * 0.5 * math.Pi))
		window[i] = float32(math.Sin(0.5 * math.Pi * float64(square(inner))))
	}
}

func compute_bitreverse(n int, rev []uint16) {
	ld := ilog(n) - 1 // ilog is off-by-one from normal definitions
	n8 := n >> 3
	for i := 0; i < n8; i++ {
		rev[i] = uint16((bit_reverse(uint32(i)) >> uint(32-ld+3)) << 2)
	}
}

func init_blocksize(f *StbVorbis, b int, n int) int {
	n2 := n >> 1
	n4 := n >> 2
	n8 := n >> 3
	f.A[b] = make([]float32, n2) // setup_malloc(sizeof(float) * n2)
	setup_malloc(f, 4*n2)
	f.B[b] = make([]float32, n2) // setup_malloc(sizeof(float) * n2)
	setup_malloc(f, 4*n2)
	f.C[b] = make([]float32, n4) // setup_malloc(sizeof(float) * n4)
	setup_malloc(f, 4*n4)
	compute_twiddle_factors(n, f.A[b], f.B[b], f.C[b])
	f.window[b] = make([]float32, n2) // setup_malloc(sizeof(float) * n2)
	setup_malloc(f, 4*n2)
	compute_window(n, f.window[b])
	f.bit_reverse[b] = make([]uint16, n8) // setup_malloc(sizeof(uint16) * n8)
	setup_malloc(f, 2*n8)
	compute_bitreverse(n, f.bit_reverse[b])
	return 1
}

// neighbors mirrors the C neighbors.
func neighbors(x []uint16, n int, plow *int, phigh *int) {
	low := -1
	high := 65536
	for i := 0; i < n; i++ {
		if int(x[i]) > low && int(x[i]) < int(x[n]) {
			*plow = i
			low = int(x[i])
		}
		if int(x[i]) < high && int(x[i]) > int(x[n]) {
			*phigh = i
			high = int(x[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Stream primitives (get8/get32/getn/skip/set_file_offset). USE_MEMORY(z) is
// `z->stream != NULL` in C, i.e. streamBuf != nil here (file mode keeps it
// nil); the file paths implement the soloud_file_hack semantics exactly.
// ---------------------------------------------------------------------------

func get8(z *StbVorbis) uint8 {
	if z.streamBuf != nil {
		if z.stream >= z.stream_end {
			z.eof = true
			return 0
		}
		b := z.streamBuf[z.stream]
		z.stream++
		return b
	}
	// filehack fgetc: if (fp->eof()) return EOF; return fp->read8();
	// (File::read8 zeroes its byte first, so a short read yields 0.)
	if z.f.Eof() != 0 {
		z.eof = true
		return 0
	}
	var b [1]byte
	z.f.Read(b[:])
	return b[0]
}

func get32(f *StbVorbis) uint32 {
	x := uint32(get8(f))
	x += uint32(get8(f)) << 8
	x += uint32(get8(f)) << 16
	x += uint32(get8(f)) << 24
	return x
}

func getn(z *StbVorbis, data []byte, n int) int {
	if z.streamBuf != nil {
		if z.stream+n > z.stream_end {
			z.eof = true
			return 0
		}
		copy(data[:n], z.streamBuf[z.stream:z.stream+n])
		z.stream += n
		return 1
	}
	// filehack fread(data, n, 1, f): read(dst, n)/n — 1 iff the full n bytes
	// were read.
	if z.f.Read(data[:n]) == uint32(n) {
		return 1
	}
	z.eof = true
	return 0
}

func skip(z *StbVorbis, n int) {
	if z.streamBuf != nil {
		z.stream += n
		if z.stream >= z.stream_end {
			z.eof = true
		}
		return
	}
	// filehack: long x = ftell(f); fseek(f, x+n, SEEK_SET);
	x := z.f.Pos()
	z.f.Seek(int(x) + n)
}

func set_file_offset(f *StbVorbis, loc uint32) int {
	if f.push_mode {
		return 0
	}
	f.eof = false
	if f.streamBuf != nil {
		if f.stream_start+int(loc) >= f.stream_end || f.stream_start+int(loc) < f.stream_start {
			f.stream = f.stream_end
			f.eof = true
			return 0
		}
		f.stream = f.stream_start + int(loc)
		return 1
	}
	// file mode. The C's `loc + f->f_start < loc` overflow guard and the
	// 0x80000000 cap are kept verbatim.
	if loc+f.f_start < loc || loc >= 0x80000000 {
		loc = 0x7fffffff
		f.eof = true
	} else {
		loc += f.f_start
	}
	// The filehack fseek ALWAYS returns 0 (success), so the C's failure path
	// (eof + fseek(f_start, SEEK_END)) is dead code there; kept as a comment.
	f.f.Seek(int(loc))
	return 1
}

// ---------------------------------------------------------------------------
// Ogg page / packet layer
// ---------------------------------------------------------------------------

var ogg_page_header = [4]byte{0x4f, 0x67, 0x67, 0x53}

func capture_pattern(f *StbVorbis) int {
	if 0x4f != get8(f) {
		return 0
	}
	if 0x67 != get8(f) {
		return 0
	}
	if 0x67 != get8(f) {
		return 0
	}
	if 0x53 != get8(f) {
		return 0
	}
	return 1
}

func start_page_no_capturepattern(f *StbVorbis) int {
	var loc0, loc1, n uint32
	if f.first_decode && !f.push_mode {
		f.p_first.page_start = StbVorbisGetFileOffset(f) - 4
	}
	// stream structure version
	if get8(f) != 0 {
		return stbError(f, VORBIS_invalid_stream_structure_version)
	}
	// header flag
	f.page_flag = get8(f)
	// absolute granule position
	loc0 = get32(f)
	loc1 = get32(f)
	// @TODO: validate loc0,loc1 as valid positions?
	// stream serial number -- vorbis doesn't interleave, so discard
	get32(f)
	// page sequence number
	n = get32(f)
	f.last_page = int(n)
	// CRC32
	get32(f)
	// page_segments
	f.segment_count = int(get8(f))
	if getn(f, f.segments[:], f.segment_count) == 0 {
		return stbError(f, VORBIS_unexpected_eof)
	}
	// assume we _don't_ know any the sample position of any segments
	f.end_seg_with_known_loc = -2
	if loc0 != ^uint32(0) || loc1 != ^uint32(0) {
		// determine which packet is the last one that will complete
		i := 0
		for i = f.segment_count - 1; i >= 0; i-- {
			if f.segments[i] < 255 {
				break
			}
		}
		// 'i' is now the index of the _last_ segment of a packet that ends
		if i >= 0 {
			f.end_seg_with_known_loc = i
			f.known_loc_for_packet = loc0
		}
	}
	if f.first_decode {
		length := 0
		for i := 0; i < f.segment_count; i++ {
			length += int(f.segments[i])
		}
		length += 27 + f.segment_count
		f.p_first.page_end = f.p_first.page_start + uint32(length)
		f.p_first.last_decoded_sample = loc0
	}
	f.next_seg = 0
	return 1
}

func start_page(f *StbVorbis) int {
	if capture_pattern(f) == 0 {
		return stbError(f, VORBIS_missing_capture_pattern)
	}
	return start_page_no_capturepattern(f)
}

func start_packet(f *StbVorbis) int {
	for f.next_seg == -1 {
		if start_page(f) == 0 {
			return 0
		}
		if f.page_flag&PAGEFLAG_continued_packet != 0 {
			return stbError(f, VORBIS_continued_packet_flag_invalid)
		}
	}
	f.last_seg = false
	f.valid_bits = 0
	f.packet_bytes = 0
	f.bytes_in_seg = 0
	// f->next_seg is now valid
	return 1
}

func maybe_start_packet(f *StbVorbis) int {
	if f.next_seg == -1 {
		x := get8(f)
		if f.eof {
			return 0 // EOF at page boundary is not an error!
		}
		if 0x4f != x {
			return stbError(f, VORBIS_missing_capture_pattern)
		}
		if 0x67 != get8(f) {
			return stbError(f, VORBIS_missing_capture_pattern)
		}
		if 0x67 != get8(f) {
			return stbError(f, VORBIS_missing_capture_pattern)
		}
		if 0x53 != get8(f) {
			return stbError(f, VORBIS_missing_capture_pattern)
		}
		if start_page_no_capturepattern(f) == 0 {
			return 0
		}
		if f.page_flag&PAGEFLAG_continued_packet != 0 {
			// set up enough state that we can read this packet if we want,
			// e.g. during recovery
			f.last_seg = false
			f.bytes_in_seg = 0
			return stbError(f, VORBIS_continued_packet_flag_invalid)
		}
	}
	return start_packet(f)
}

func next_segment(f *StbVorbis) int {
	if f.last_seg {
		return 0
	}
	if f.next_seg == -1 {
		f.last_seg_which = f.segment_count - 1 // in case start_page fails
		if start_page(f) == 0 {
			f.last_seg = true
			return 0
		}
		if f.page_flag&PAGEFLAG_continued_packet == 0 {
			return stbError(f, VORBIS_continued_packet_flag_invalid)
		}
	}
	length := int(f.segments[f.next_seg])
	f.next_seg++
	if length < 255 {
		f.last_seg = true
		f.last_seg_which = f.next_seg - 1
	}
	if f.next_seg >= f.segment_count {
		f.next_seg = -1
	}
	// assert(f->bytes_in_seg == 0)
	f.bytes_in_seg = uint8(length)
	return length
}

func get8_packet_raw(f *StbVorbis) int {
	if f.bytes_in_seg == 0 { // CLANG!
		if f.last_seg {
			return EOP
		} else if next_segment(f) == 0 {
			return EOP
		}
	}
	// assert(f->bytes_in_seg > 0)
	f.bytes_in_seg--
	f.packet_bytes++
	return int(get8(f))
}

func get8_packet(f *StbVorbis) int {
	x := get8_packet_raw(f)
	f.valid_bits = 0
	return x
}

func get32_packet(f *StbVorbis) uint32 {
	x := uint32(get8_packet(f))
	x += uint32(get8_packet(f)) << 8
	x += uint32(get8_packet(f)) << 16
	x += uint32(get8_packet(f)) << 24
	return x
}

func flush_packet(f *StbVorbis) {
	for get8_packet_raw(f) != EOP {
	}
}

// get_bits mirrors the C get_bits. n > 24 is served by the recursive
// accumulator split (so the `acc & ((1<<n)-1)` mask below only ever sees
// n <= 24, exactly as in C — the C's `1 << 32` UB is unreachable).
func get_bits(f *StbVorbis, n int) uint32 {
	var z uint32

	if f.valid_bits < 0 {
		return 0
	}
	if f.valid_bits < n {
		if n > 24 {
			// the accumulator technique below would not work correctly in
			// this case
			z = get_bits(f, 24)
			z += get_bits(f, n-24) << 24
			return z
		}
		if f.valid_bits == 0 {
			f.acc = 0
		}
		for f.valid_bits < n {
			z8 := get8_packet_raw(f)
			if z8 == EOP {
				f.valid_bits = INVALID_BITS
				return 0
			}
			f.acc += uint32(z8) << uint(f.valid_bits)
			f.valid_bits += 8
		}
	}
	if f.valid_bits < 0 {
		return 0
	}
	z = f.acc & ((1 << uint(n)) - 1)
	f.acc >>= uint(n)
	f.valid_bits -= n
	return z
}

// prep_huffman mirrors the C prep_huffman (primary accumulator for huffman:
// expand the buffer to as many bits as possible without reading off end of
// packet).
func prep_huffman(f *StbVorbis) {
	if f.valid_bits <= 24 {
		if f.valid_bits == 0 {
			f.acc = 0
		}
		for {
			if f.last_seg && f.bytes_in_seg == 0 {
				return
			}
			z := get8_packet_raw(f)
			if z == EOP {
				return
			}
			f.acc += uint32(z) << uint(f.valid_bits)
			f.valid_bits += 8
			if f.valid_bits > 24 {
				break
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Codebook decoding
// ---------------------------------------------------------------------------

// codebook_decode_scalar_raw mirrors the C codebook_decode_scalar_raw.
func codebook_decode_scalar_raw(f *StbVorbis, c *Codebook) int {
	prep_huffman(f)

	if c.codewords == nil && c.sorted_codewords == nil {
		return -1
	}

	// cases to use binary search: sorted_codewords && !c->codewords
	//                             sorted_codewords && c->entries > 8
	useBinary := false
	if c.entries > 8 {
		useBinary = c.sorted_codewords != nil
	} else {
		useBinary = c.codewords == nil
	}
	if useBinary {
		// binary search
		code := bit_reverse(f.acc)
		x, n := 0, c.sorted_entries

		for n > 1 {
			// invariant: sc[x] <= code < sc[x+n]
			m := x + (n >> 1)
			if c.sorted_codewords[m] <= code {
				x = m
				n -= n >> 1
			} else {
				n >>= 1
			}
		}
		// x is now the sorted index
		if c.sparse == 0 {
			x = c.sortedValuesAt(x)
		}
		// x is now sorted index if sparse, or symbol otherwise
		length := int(c.codeword_lengths[x])
		if f.valid_bits >= length {
			f.acc >>= uint(length)
			f.valid_bits -= length
			return x
		}

		f.valid_bits = 0
		return -1
	}

	// if small, linear search
	// assert(!c->sparse)
	for i := 0; i < c.entries; i++ {
		if c.codeword_lengths[i] == NO_CODE {
			continue
		}
		if c.codewords[i] == f.acc&((1<<uint(c.codeword_lengths[i]))-1) {
			if f.valid_bits >= int(c.codeword_lengths[i]) {
				f.acc >>= uint(c.codeword_lengths[i])
				f.valid_bits -= int(c.codeword_lengths[i])
				return i
			}
			f.valid_bits = 0
			return -1
		}
	}

	stbError(f, VORBIS_invalid_stream)
	f.valid_bits = 0
	return -1
}

// decodeRaw mirrors the DECODE_RAW macro (STB_VORBIS_NO_INLINE_DECODE is not
// defined, so the fast-huffman table path is the compiled one).
func decodeRaw(f *StbVorbis, c *Codebook) int {
	var z int
	if f.valid_bits < STB_VORBIS_FAST_HUFFMAN_LENGTH {
		prep_huffman(f)
	}
	z = int(f.acc & FAST_HUFFMAN_TABLE_MASK)
	z = int(c.fast_huffman[z])
	if z >= 0 {
		n := int(c.codeword_lengths[z])
		f.acc >>= uint(n)
		f.valid_bits -= n
		if f.valid_bits < 0 {
			f.valid_bits = 0
			z = -1
		}
	} else {
		z = codebook_decode_scalar_raw(f, c)
	}
	return z
}

// decode mirrors the DECODE macro.
func decode(f *StbVorbis, c *Codebook) int {
	z := decodeRaw(f, c)
	if c.sparse != 0 {
		z = c.sortedValuesAt(z)
	}
	return z
}

// decodeVQ mirrors the DECODE_VQ macro (STB_VORBIS_DIVIDES_IN_CODEBOOK is
// undefined, so DECODE_VQ == DECODE_RAW).
func decodeVQ(f *StbVorbis, c *Codebook) int {
	return decodeRaw(f, c)
}

// CODEBOOK_ELEMENT / _FAST / _BASE: the C's CODEBOOK_ELEMENT_FAST avoids one
// addition over CODEBOOK_ELEMENT only when CODEBOOK_ELEMENT_BASE is nonzero;
// with the default configuration the base is 0 and both index multiplicands
// directly.
func codebookElement(c *Codebook, off int) float32 {
	return c.multiplicands[off]
}

func codebookElementBase(c *Codebook) float32 {
	return 0
}

// codebook_decode_start mirrors the C codebook_decode_start.
func codebook_decode_start(f *StbVorbis, c *Codebook) int {
	z := -1

	// type 0 is only legal in a scalar context
	if c.lookup_type == 0 {
		stbError(f, VORBIS_invalid_stream)
	} else {
		z = decodeVQ(f, c)
		if z < 0 { // check for EOP
			if f.bytes_in_seg == 0 {
				if f.last_seg {
					return z
				}
			}
			stbError(f, VORBIS_invalid_stream)
		}
	}
	return z
}

// codebook_decode mirrors the C codebook_decode.
func codebook_decode(f *StbVorbis, c *Codebook, output []float32, length int) int {
	i := 0
	z := codebook_decode_start(f, c)
	if z < 0 {
		return 0
	}
	if length > c.dimensions {
		length = c.dimensions
	}

	// (STB_VORBIS_DIVIDES_IN_CODEBOOK is undefined: no lookup_type==1
	// divide path here)

	z *= c.dimensions
	if c.sequence_p != 0 {
		last := codebookElementBase(c)
		for i = 0; i < length; i++ {
			val := codebookElement(c, z+i) + last
			output[i] += val
			last = val + c.minimum_value
		}
	} else {
		last := codebookElementBase(c)
		for i = 0; i < length; i++ {
			output[i] += codebookElement(c, z+i) + last
		}
	}

	return 1
}

// codebook_decode_step mirrors the C codebook_decode_step.
func codebook_decode_step(f *StbVorbis, c *Codebook, output []float32, length int, step int) int {
	i := 0
	z := codebook_decode_start(f, c)
	last := codebookElementBase(c)
	if z < 0 {
		return 0
	}
	if length > c.dimensions {
		length = c.dimensions
	}

	// (STB_VORBIS_DIVIDES_IN_CODEBOOK is undefined)

	z *= c.dimensions
	for i = 0; i < length; i++ {
		val := codebookElement(c, z+i) + last
		output[i*step] += val
		if c.sequence_p != 0 {
			last = val
		}
	}

	return 1
}

// codebook_decode_deinterleave_repeat mirrors the C
// codebook_decode_deinterleave_repeat.
func codebook_decode_deinterleave_repeat(f *StbVorbis, c *Codebook, outputs [][]float32, ch int, c_inter_p *int, p_inter_p *int, length int, total_decode int) int {
	c_inter := *c_inter_p
	p_inter := *p_inter_p
	effective := c.dimensions

	// type 0 is only legal in a scalar context
	if c.lookup_type == 0 {
		return stbError(f, VORBIS_invalid_stream)
	}

	for total_decode > 0 {
		last := codebookElementBase(c)
		z := decodeVQ(f, c)
		if z < 0 {
			if f.bytes_in_seg == 0 {
				if f.last_seg {
					return 0
				}
			}
			return stbError(f, VORBIS_invalid_stream)
		}

		// if this will take us off the end of the buffers, stop short!
		// we check by computing the length of the virtual interleaved
		// buffer (len*ch), our current offset within it (p_inter*ch)+(c_inter),
		// and the length we'll be using (effective)
		if c_inter+p_inter*ch+effective > length*ch {
			effective = length*ch - (p_inter*ch - c_inter)
		}

		// (STB_VORBIS_DIVIDES_IN_CODEBOOK is undefined)

		z *= c.dimensions
		if c.sequence_p != 0 {
			for i := 0; i < effective; i++ {
				val := codebookElement(c, z+i) + last
				if outputs[c_inter] != nil {
					outputs[c_inter][p_inter] += val
				}
				c_inter++
				if c_inter == ch {
					c_inter = 0
					p_inter++
				}
				last = val
			}
		} else {
			for i := 0; i < effective; i++ {
				val := codebookElement(c, z+i) + last
				if outputs[c_inter] != nil {
					outputs[c_inter][p_inter] += val
				}
				c_inter++
				if c_inter == ch {
					c_inter = 0
					p_inter++
				}
			}
		}

		total_decode -= effective
	}
	*c_inter_p = c_inter
	*p_inter_p = p_inter
	return 1
}
