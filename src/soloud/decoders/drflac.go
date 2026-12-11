package decoders

// drflac.go corresponds to src/audiosource/wav/dr_flac.h (dr_flac v0.12.5,
// 2020-01-30) from the SoLoud 20200207 snapshot, ported 1:1 per Phase 6 of
// the port plan (kaiju/publishing/steam_sdk/tools/goldmaster/disk_assets/
// resources/soloud_go_port_plan.md §3.8-3.9).
//
// Build configuration: dr_impl.cpp defines DR_FLAC_IMPLEMENTATION,
// DR_FLAC_NO_STDIO and DR_FLAC_NO_CRC (and nothing else). The NO_CRC
// configuration is therefore the ported one, exactly as the C oracle is
// built:
//   - drflac_crc8 is the NO_CRC stub (returns 0); the frame-header CRC-8
//     mismatch check in drflac__read_next_flac_frame_header is compiled out.
//   - drflac_crc16 / drflac__reset_crc16 / __update_crc16 / __flush_crc16 do
//     not exist under NO_CRC; the frame CRC-16 check in
//     drflac__decode_flac_frame / __seek_flac_frame is compiled out. The
//     crc16 fields of drflac_bs are kept for struct parity but never used.
//   - The whole binary-search seek family
//     (drflac__seek_to_pcm_frame__binary_search*) is inside
//     #if !defined(DR_FLAC_NO_CRC) and is therefore absent, as is the
//     binary-search acceleration inside drflac__seek_to_pcm_frame__seek_table.
//     Seeking is seek-table (slow path) + brute force (+ Ogg granule seek).
//   - The Ogg page CRC-32 is computed but never validated
//     (drflac_crc32_byte is the NO_CRC identity stub; the check in
//     drflac_oggbs__goto_next_page is compiled out).
//   - v0.12.5 has NO MD5 verification at all: the 16-byte MD5 is read into
//     drflac_streaminfo.md5 and never checked (verified against the source;
//     the handoff's "check what the C actually does with the MD5" trap).
//
// Deviations from the C source (all deliberate, per the locked plan):
//   - DR_FLAC_NO_STDIO: the stdio section (drflac_open_file and family) has
//     no FILE* to wrap. DrflacInitFile installs read/seek procs over the
//     File interface (plan §3.8) and owns the File: DrflacClose closes it if
//     it implements Close() (the C fcloses the FILE* it opened).
//   - drflac_allocation_callbacks / DRFLAC_MALLOC / REALLOC / FREE are
//     dropped: Go GC allocates. drflac_free is kept as a documented no-op.
//   - The single-allocation layout of drflac_open_with_metadata_private
//     (drflac struct + decoded samples + seektable + oggbs in one block) is
//     replaced by separate Go allocations; the decoded-sample buffer keeps
//     the C's SIMD-rounded size formula so indexing stays identical.
//   - DRFLAC_64BIT is the ported configuration (the x86-64 oracle build):
//     drflac_cache_t is uint64 and the 32-bit-cache code paths are not
//     ported. drflac__clz is math/bits.LeadingZeros64 (identical results to
//     both the software and lzcnt paths, including clz(0) == 64).
//   - The SSE2/SSE4.1/NEON pipelines are not ported (plan §3.7 scalar-only);
//     the scalar __scalar/__reference fallbacks are the ported behavior.
//   - size_t is Go int (64-bit assumption, same as the x86-64 oracle).
//   - C type-puns (onRead into typed buffers, 6-byte uint64 loads) are
//     replaced by explicit big-endian reassembly; see
//     drflac__read_streaminfo for the 6-byte case (the C reads 6 bytes into
//     a zeroed uint64 and be2host_64s it, which equals a big-endian 48-bit
//     load into the top 6 bytes).
//   - drflac__read_int32's `result |= (~signbit + 1) << bitCount` is UB for
//     bitCount == 32; the x86-64 oracle (-O0) masks the variable shift count
//     to 5 bits, making `<< 32` a no-op, so a negative 32-bit read ORs
//     0xFFFFFFFF into the result. The Go port reproduces the x86-64 behavior
//     with `<< (bitCount & 31)` (see the function comment).
//   - drflac_oggbs__get_current_segment_index / __seek_to_next_packet /
//     __seek_to_next_frame are inside #if 0 in the C and are not ported.
//   - DRFLAC_ASSERT is the Phase 6 convention: internal invariants are
//     comments; no runtime asserts.
//
// Naming: public C functions drflac_x_y map to exported DrflacXY; internal
// statics keep their verbatim drflac__underscore names (legal Go
// identifiers). All integer math keeps explicit C widths; bit-exactness with
// the C++ oracle depends on it.

import (
	"encoding/binary"
	"math/bits"
)

// ---------------------------------------------------------------------------
// Constants (dr_flac.h lines ~296-326, 1241-1259)
// ---------------------------------------------------------------------------

// The various metadata block types.
const (
	DRFLAC_METADATA_BLOCK_TYPE_STREAMINFO     = 0
	DRFLAC_METADATA_BLOCK_TYPE_PADDING        = 1
	DRFLAC_METADATA_BLOCK_TYPE_APPLICATION    = 2
	DRFLAC_METADATA_BLOCK_TYPE_SEEKTABLE      = 3
	DRFLAC_METADATA_BLOCK_TYPE_VORBIS_COMMENT = 4
	DRFLAC_METADATA_BLOCK_TYPE_CUESHEET       = 5
	DRFLAC_METADATA_BLOCK_TYPE_PICTURE        = 6
	DRFLAC_METADATA_BLOCK_TYPE_INVALID        = 127
)

// Result codes.
type DrflacResult = int32

const (
	DRFLAC_SUCCESS       DrflacResult = 0
	DRFLAC_ERROR         DrflacResult = -1
	DRFLAC_INVALID_ARGS  DrflacResult = -2
	DRFLAC_END_OF_STREAM DrflacResult = -128
	DRFLAC_CRC_MISMATCH  DrflacResult = -129
)

// Subframe types.
const (
	DRFLAC_SUBFRAME_CONSTANT = 0
	DRFLAC_SUBFRAME_VERBATIM = 1
	DRFLAC_SUBFRAME_FIXED    = 8
	DRFLAC_SUBFRAME_LPC      = 32
	DRFLAC_SUBFRAME_RESERVED = 255
)

// Residual coding methods.
const (
	DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE  = 0
	DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE2 = 1
)

// Channel assignments.
const (
	DRFLAC_CHANNEL_ASSIGNMENT_INDEPENDENT = 0
	DRFLAC_CHANNEL_ASSIGNMENT_LEFT_SIDE   = 8
	DRFLAC_CHANNEL_ASSIGNMENT_RIGHT_SIDE  = 9
	DRFLAC_CHANNEL_ASSIGNMENT_MID_SIDE    = 10
)

// DR_FLAC_BUFFER_SIZE: the L2 cache size in bytes. Must be a multiple of 8.
const drflacBufferSize = 4096

// DRFLAC_64BIT configuration: cache line is 64 bits.
const (
	drflacCacheL1SizeBytes  = 8
	drflacCacheL1SizeBits   = 64
	drflacCacheL2LineCount  = drflacBufferSize / drflacCacheL1SizeBytes
	drflacMaxSimdVectorSize = 64 // DRFLAC_MAX_SIMD_VECTOR_SIZE (allocation sizing only)
)

// drflacCacheL1BitsRemaining mirrors DRFLAC_CACHE_L1_BITS_REMAINING(bs).
func drflacCacheL1BitsRemaining(bs *DrflacBs) uint32 {
	return drflacCacheL1SizeBits - bs.consumedBits
}

// drflacCacheL1SelectionMask mirrors DRFLAC_CACHE_L1_SELECTION_MASK(n):
// ~((~0) >> n) over a 64-bit cache.
func drflacCacheL1SelectionMask(bitCount uint32) uint64 {
	return ^(uint64(0xFFFFFFFFFFFFFFFF) >> bitCount)
}

// drflacCacheL1SelectionShift mirrors DRFLAC_CACHE_L1_SELECTION_SHIFT(bs, n):
// 64 - n.
func drflacCacheL1SelectionShift(bitCount uint32) uint32 {
	return drflacCacheL1SizeBits - bitCount
}

// drflacCacheL1SelectAndShift mirrors DRFLAC_CACHE_L1_SELECT_AND_SHIFT.
func drflacCacheL1SelectAndShift(bs *DrflacBs, bitCount uint32) uint64 {
	return (bs.cache & drflacCacheL1SelectionMask(bitCount)) >> drflacCacheL1SelectionShift(bitCount)
}

type DrflacContainer int

const (
	drflac_container_native  DrflacContainer = 0
	drflac_container_ogg     DrflacContainer = 1
	drflac_container_unknown DrflacContainer = 2
)

type DrflacSeekOrigin int

const (
	drflac_seek_origin_start   DrflacSeekOrigin = 0
	drflac_seek_origin_current DrflacSeekOrigin = 1
)

// DrflacSeekpoint mirrors drflac_seekpoint (#pragma pack(2): 8+8+2 = 18
// bytes on the wire).
type DrflacSeekpoint struct {
	FirstPCMFrame   uint64
	FlacFrameOffset uint64 // The offset from the first byte of the header of the first frame.
	PcmFrameCount   uint16
}

// drflacSeekpointSize is sizeof(drflac_seekpoint) under #pragma pack(2).
const drflacSeekpointSize = 18

// DrflacStreaminfo mirrors drflac_streaminfo.
type DrflacStreaminfo struct {
	MinBlockSizeInPCMFrames uint16
	MaxBlockSizeInPCMFrames uint16
	MinFrameSizeInPCMFrames uint32
	MaxFrameSizeInPCMFrames uint32
	SampleRate              uint32
	Channels                uint8
	BitsPerSample           uint8
	TotalPCMFrameCount      uint64
	Md5                     [16]byte
}

// DrflacMetadata mirrors drflac_metadata. The C anonymous union becomes a
// flat struct of named variants; pointers into the raw block become
// sub-slices of PRawData.
type DrflacMetadata struct {
	// The metadata type. Use this to know how to interpret Data.
	Type uint32
	// The raw block (nil for STREAMINFO and when no block data was read).
	PRawData []byte
	// The size in bytes of the block and PRawData if non-nil.
	RawDataSize uint32

	Streaminfo    DrflacStreaminfo
	Application   DrflacMetadataApplication
	Seektable     DrflacMetadataSeektable
	VorbisComment DrflacMetadataVorbisComment
	Cuesheet      DrflacMetadataCuesheet
	Picture       DrflacMetadataPicture
}

type DrflacMetadataApplication struct {
	Id       uint32
	PData    []byte
	DataSize uint32
}

type DrflacMetadataSeektable struct {
	SeekpointCount uint32
	PSeekpoints    []DrflacSeekpoint
}

type DrflacMetadataVorbisComment struct {
	VendorLength uint32
	Vendor       []byte
	CommentCount uint32
	PComments    []byte
}

type DrflacMetadataCuesheet struct {
	Catalog           [128]byte
	LeadInSampleCount uint64
	IsCD              bool
	TrackCount        uint8
	PTrackData        []byte
}

type DrflacMetadataPicture struct {
	Type              uint32
	MimeLength        uint32
	Mime              []byte
	DescriptionLength uint32
	Description       []byte
	Width             uint32
	Height            uint32
	ColorDepth        uint32
	IndexColorCount   uint32
	PictureDataSize   uint32
	PPictureData      []byte
}

// DrflacReadProc mirrors drflac_read_proc: returns the number of bytes
// actually read (less than len(pBufferOut) indicates end of stream).
type DrflacReadProc func(pUserData any, pBufferOut []byte) int

// DrflacSeekProc mirrors drflac_seek_proc. The offset is never negative in
// practice but is signed exactly as in C.
type DrflacSeekProc func(pUserData any, offset int, origin DrflacSeekOrigin) bool

// DrflacMetaProc mirrors drflac_meta_proc.
type DrflacMetaProc func(pUserData any, pMetadata *DrflacMetadata)

// drflacMemoryStream mirrors drflac__memory_stream. size_t is int (64-bit).
type drflacMemoryStream struct {
	data           []byte
	dataSize       int
	currentReadPos int
}

// DrflacBs mirrors drflac_bs (64-bit cache configuration). The L2 cache is
// kept as raw bytes: the C reads client bytes directly into the cache-line
// array and big-endian-decodes each line on load, which is exactly a
// big-endian load per 8-byte line here.
type DrflacBs struct {
	onRead    DrflacReadProc
	onSeek    DrflacSeekProc
	pUserData any

	// The number of unaligned bytes in the L2 cache (0 until end of stream).
	unalignedByteCount int
	// The content of the unaligned bytes.
	unalignedCache uint64
	// The index of the next valid cache line in the L2 cache.
	nextL2Line uint32
	// The number of bits consumed by the cache.
	consumedBits uint32

	// The L2 cache: DRFLAC_CACHE_L2_LINE_COUNT lines of 8 bytes.
	cacheL2 [drflacBufferSize]byte
	// The L1 cache.
	cache uint64

	// CRC-16 state. Unused under DR_FLAC_NO_CRC (kept for struct parity).
	crc16                  uint16
	crc16Cache             uint64
	crc16CacheIgnoredBytes uint32
}

// l2Line returns cacheL2[i] as a big-endian 64-bit cache line
// (drflac__be2host__cache_line(bs->cacheL2[i])).
func (bs *DrflacBs) l2Line(i int) uint64 {
	return binary.BigEndian.Uint64(bs.cacheL2[i*8 : i*8+8])
}

// DrflacSubframe mirrors drflac_subframe.
type DrflacSubframe struct {
	// The type of the subframe: SUBFRAME_CONSTANT, SUBFRAME_VERBATIM,
	// SUBFRAME_FIXED or SUBFRAME_LPC.
	SubframeType uint8
	// The number of wasted bits per sample as specified by the sub-frame
	// header.
	WastedBitsPerSample uint8
	// The order to use for the prediction stage for SUBFRAME_FIXED and
	// SUBFRAME_LPC.
	LpcOrder uint8
	// The buffer containing the decoded samples in the subframe. In the C
	// this is a pointer into drflac::pDecodedSamples; here it is the
	// corresponding sub-slice.
	PSamplesS32 []int32
}

// DrflacFrameHeader mirrors drflac_frame_header.
type DrflacFrameHeader struct {
	// If the stream uses variable block sizes, this is the index of the first
	// PCM frame. If fixed block sizes are used, always 0.
	PcmFrameNumber uint64
	// If the stream uses fixed block sizes, this is the frame number. If
	// variable block sizes are used, always 0.
	FlacFrameNumber uint32
	// The sample rate of this frame.
	SampleRate uint32
	// The number of PCM frames in each sub-frame within this frame.
	BlockSizeInPCMFrames uint16
	// The channel assignment of this frame.
	ChannelAssignment uint8
	// The number of bits per sample within this frame.
	BitsPerSample uint8
	// The frame's CRC.
	Crc8 uint8
}

// DrflacFrame mirrors drflac_frame.
type DrflacFrame struct {
	// The header.
	Header DrflacFrameHeader
	// The number of PCM frames left to be read in this FLAC frame.
	PcmFramesRemaining uint32
	// The list of sub-frames within the frame (one per channel, max 8).
	Subframes [8]DrflacSubframe
}

// Drflac mirrors drflac.
type Drflac struct {
	// The function to call when a metadata block is read (may be nil).
	onMeta DrflacMetaProc
	// The user data posted to the metadata callback function.
	pUserDataMD any

	// The sample rate. Will be set to something like 44100.
	SampleRate uint32
	// The number of channels (1-8), from the STREAMINFO block.
	Channels uint8
	// The bits per sample. Will be set to something like 16, 24, etc.
	BitsPerSample uint8
	// The maximum block size, in samples per channel.
	MaxBlockSizeInPCMFrames uint16
	// The total number of PCM frames making up the stream (0 = unknown).
	TotalPCMFrameCount uint64

	// The container type (native or Ogg).
	Container DrflacContainer

	// The number of seekpoints in the seektable.
	SeekpointCount uint32

	// Information about the frame the decoder is currently sitting on.
	CurrentFLACFrame DrflacFrame

	// The index of the PCM frame the decoder is currently sitting on.
	CurrentPCMFrame uint64

	// The position of the first FLAC frame in the stream (seeking only).
	FirstFLACFramePosInBytes uint64

	// A hack to avoid a malloc() when opening with drflac_open_memory.
	memoryStream drflacMemoryStream

	// The decoded sample data (the C's pDecodedSamples).
	pDecodedSamples []int32

	// The seek table (nil if there is no seek table).
	pSeekpoints []DrflacSeekpoint

	// Internal use only. Only used with Ogg containers.
	_oggbs *drflacOggbs

	// Internal use only. Used for profiling and testing different seeking
	// modes (C bitfields, default false).
	_noSeekTableSeek    bool
	_noBinarySearchSeek bool
	_noBruteForceSeek   bool

	// The bit streamer. The raw FLAC data is fed through this object.
	bs DrflacBs

	// Go addition: the owned File when opened via DrflacInitFile (replaces
	// the C's fclose-on-close of the FILE* it opened).
	fileOwner File
}

// ---------------------------------------------------------------------------
// CRC (dr_flac.h lines ~1479-1620) — NO_CRC configuration
// ---------------------------------------------------------------------------

// drflac_crc8 mirrors drflac_crc8 under DR_FLAC_NO_CRC: the stub returns 0.
// (The table-driven implementation is compiled out by dr_impl.cpp's
// DR_FLAC_NO_CRC; the call sites are kept 1:1 and are all no-ops.)
func drflac_crc8(crc uint8, data uint32, count uint32) uint8 {
	return 0
}

// drflac_crc32_byte mirrors drflac_crc32_byte under DR_FLAC_NO_CRC: the
// identity (the table is not compiled in and the Ogg page CRC is never
// validated).
func drflac_crc32_byte(crc32 uint32, data uint8) uint32 {
	return crc32
}

// drflac_crc32_buffer mirrors drflac_crc32_buffer (a no-op loop under
// NO_CRC, kept for call-site parity).
func drflac_crc32_buffer(crc32 uint32, pData []byte) uint32 {
	for _, b := range pData {
		crc32 = drflac_crc32_byte(crc32, b)
	}
	return crc32
}

// ---------------------------------------------------------------------------
// Endianness helpers (dr_flac.h lines ~1345-1477)
// ---------------------------------------------------------------------------

// drflac__is_little_endian is the constant true: every GOOS the port targets
// is little-endian (same convention as drwav.go).
func drflac__is_little_endian() bool { return true }

// drflac__be2host_16/32/64 mirror the C byte-swaps (the C's
// drflac__swap_endian_* on a little-endian host). A value loaded from raw
// stream bytes as a little-endian integer is converted to its big-endian
// interpretation by these; equivalently, callers may load big-endian
// directly with encoding/binary and skip the call.
func drflac__be2host_16(n uint16) uint16 { return bits.ReverseBytes16(n) }
func drflac__be2host_32(n uint32) uint32 { return bits.ReverseBytes32(n) }
func drflac__be2host_64(n uint64) uint64 { return bits.ReverseBytes64(n) }
func drflac__le2host_32(n uint32) uint32 { return n }

// drflac__unsynchsafe_32 mirrors drflac__unsynchsafe_32.
func drflac__unsynchsafe_32(n uint32) uint32 {
	return (n & 0x7F) | ((n & 0x7F00) >> 1) | ((n & 0x7F0000) >> 2) | ((n & 0x7F000000) >> 3)
}

// ---------------------------------------------------------------------------
// Bit reader (dr_flac.h lines ~1754-2210) — 64-bit cache, NO_CRC
// ---------------------------------------------------------------------------

// drflac__reload_l1_cache_from_l2 mirrors drflac__reload_l1_cache_from_l2.
func drflac__reload_l1_cache_from_l2(bs *DrflacBs) bool {
	// Fast path. Try loading straight from L2.
	if bs.nextL2Line < drflacCacheL2LineCount {
		bs.cache = bs.l2Line(int(bs.nextL2Line))
		bs.nextL2Line++
		return true
	}

	// If we get here it means we've run out of data in the L2 cache. We'll
	// need to fetch more from the client, if there's any left.
	if bs.unalignedByteCount > 0 {
		return false // No more aligned bytes left in the client.
	}

	bytesRead := bs.onRead(bs.pUserData, bs.cacheL2[:])

	bs.nextL2Line = 0
	if bytesRead == drflacBufferSize {
		bs.cache = bs.l2Line(0)
		bs.nextL2Line = 1
		return true
	}

	// We were unable to fill the entire L2 cache (probably end of file).
	// Move the valid data down to the end of the buffer and adjust the index
	// of the next line accordingly.
	alignedL1LineCount := bytesRead / drflacCacheL1SizeBytes

	// Keep track of any unaligned bytes for later use.
	// (The C stores the raw cache line; the big-endian decode happens in
	// drflac__reload_cache.)
	bs.unalignedByteCount = bytesRead - (alignedL1LineCount * drflacCacheL1SizeBytes)
	if bs.unalignedByteCount > 0 {
		off := alignedL1LineCount * drflacCacheL1SizeBytes
		bs.unalignedCache = binary.LittleEndian.Uint64(bs.cacheL2[off : off+8])
	}

	if alignedL1LineCount > 0 {
		offset := drflacCacheL2LineCount - alignedL1LineCount
		for i := alignedL1LineCount; i > 0; i-- {
			copy(bs.cacheL2[(i-1+offset)*drflacCacheL1SizeBytes:(i-1+offset)*drflacCacheL1SizeBytes+drflacCacheL1SizeBytes],
				bs.cacheL2[(i-1)*drflacCacheL1SizeBytes:(i-1)*drflacCacheL1SizeBytes+drflacCacheL1SizeBytes])
		}
		bs.nextL2Line = uint32(offset)
		bs.cache = bs.l2Line(int(bs.nextL2Line))
		bs.nextL2Line++
		return true
	}
	// We weren't able to load any L1-aligned data.
	bs.nextL2Line = drflacCacheL2LineCount
	return false
}

// drflac__reload_cache mirrors drflac__reload_cache (NO_CRC: no CRC-16
// updates).
func drflac__reload_cache(bs *DrflacBs) bool {
	// Fast path. Try just moving the next value in the L2 cache to the L1
	// cache.
	if drflac__reload_l1_cache_from_l2(bs) {
		// bs.cache is already the big-endian-decoded line (l2Line).
		bs.consumedBits = 0
		return true
	}

	// Slow path: the last few bytes did not meet the alignment requirements
	// for the L2 cache. Read the data from the unaligned cache.
	bytesRead := bs.unalignedByteCount
	if bytesRead == 0 {
		bs.consumedBits = drflacCacheL1SizeBits // Stream exhausted.
		return false
	}

	bs.consumedBits = uint32(drflacCacheL1SizeBytes-bytesRead) * 8

	bs.cache = drflac__be2host_64(bs.unalignedCache)
	// Make sure the consumed bits are always set to zero; other parts of the
	// library depend on this property. (C: cache &= SELECTION_MASK(BITS_REMAINING).)
	bs.cache &= drflacCacheL1SelectionMask(drflacCacheL1SizeBits - bs.consumedBits)
	bs.unalignedByteCount = 0
	return true
}

// drflac__reset_cache mirrors drflac__reset_cache.
func drflac__reset_cache(bs *DrflacBs) {
	bs.nextL2Line = drflacCacheL2LineCount // Clears the L2 cache.
	bs.consumedBits = drflacCacheL1SizeBits
	bs.cache = 0
	bs.unalignedByteCount = 0 // Clears the trailing unaligned bytes.
	bs.unalignedCache = 0

	bs.crc16 = 0
	bs.crc16Cache = 0
	bs.crc16CacheIgnoredBytes = 0
}

// drflac__read_uint32 mirrors drflac__read_uint32 (64-bit cache path).
func drflac__read_uint32(bs *DrflacBs, bitCount uint32, pResultOut *uint32) bool {
	if bs.consumedBits == drflacCacheL1SizeBits {
		if !drflac__reload_cache(bs) {
			return false
		}
	}

	if bitCount <= drflacCacheL1BitsRemaining(bs) {
		*pResultOut = uint32(drflacCacheL1SelectAndShift(bs, bitCount))
		bs.consumedBits += bitCount
		bs.cache <<= bitCount
		return true
	}

	// It straddles the cached data. It will never cover more than the next
	// chunk. Read the number in two parts and combine them.
	bitCountHi := drflacCacheL1BitsRemaining(bs)
	bitCountLo := bitCount - bitCountHi
	resultHi := uint32(drflacCacheL1SelectAndShift(bs, bitCountHi))

	if !drflac__reload_cache(bs) {
		return false
	}

	*pResultOut = (resultHi << bitCountLo) | uint32(drflacCacheL1SelectAndShift(bs, bitCountLo))
	bs.consumedBits += bitCountLo
	bs.cache <<= bitCountLo
	return true
}

// drflac__read_int32 mirrors drflac__read_int32.
//
// C quirk preserved: `result |= (~signbit + 1) << bitCount` is UB for
// bitCount == 32. The x86-64 oracle (gcc -O0) emits a variable `shl` whose
// count is masked to 5 bits, so `<< 32` is a no-op and a negative 32-bit
// value ends up ORed with 0xFFFFFFFF (i.e. every negative 32-bit sample
// decodes to -1). `<< (bitCount & 31)` reproduces that exactly; for
// bitCount < 32 it is the intended sign extension.
func drflac__read_int32(bs *DrflacBs, bitCount uint32, pResult *int32) bool {
	var result uint32

	if !drflac__read_uint32(bs, bitCount, &result) {
		return false
	}

	signbit := (result >> (bitCount - 1)) & 0x01
	result |= (^signbit + 1) << (bitCount & 31)

	*pResult = int32(result)
	return true
}

// drflac__read_uint64 mirrors drflac__read_uint64 (DRFLAC_64BIT path).
func drflac__read_uint64(bs *DrflacBs, bitCount uint32, pResultOut *uint64) bool {
	var resultHi uint32
	var resultLo uint32

	if !drflac__read_uint32(bs, bitCount-32, &resultHi) {
		return false
	}
	if !drflac__read_uint32(bs, 32, &resultLo) {
		return false
	}

	*pResultOut = (uint64(resultHi) << 32) | uint64(resultLo)
	return true
}

// drflac__read_uint16 mirrors drflac__read_uint16.
func drflac__read_uint16(bs *DrflacBs, bitCount uint32, pResult *uint16) bool {
	var result uint32
	if !drflac__read_uint32(bs, bitCount, &result) {
		return false
	}
	*pResult = uint16(result)
	return true
}

// drflac__read_uint8 mirrors drflac__read_uint8.
func drflac__read_uint8(bs *DrflacBs, bitCount uint32, pResult *uint8) bool {
	var result uint32
	if !drflac__read_uint32(bs, bitCount, &result) {
		return false
	}
	*pResult = uint8(result)
	return true
}

// drflac__read_int8 mirrors drflac__read_int8.
func drflac__read_int8(bs *DrflacBs, bitCount uint32, pResult *int8) bool {
	var result int32
	if !drflac__read_int32(bs, bitCount, &result) {
		return false
	}
	*pResult = int8(result)
	return true
}

// drflac__seek_bits mirrors drflac__seek_bits (64-bit path).
func drflac__seek_bits(bs *DrflacBs, bitsToSeek int) bool {
	if bitsToSeek <= int(drflacCacheL1BitsRemaining(bs)) {
		bs.consumedBits += uint32(bitsToSeek)
		bs.cache <<= uint(bitsToSeek)
		return true
	}

	// It straddles the cached data. This function isn't called too
	// frequently so simplicity is favoured here.
	bitsToSeek -= int(drflacCacheL1BitsRemaining(bs))
	bs.consumedBits += drflacCacheL1BitsRemaining(bs)
	bs.cache = 0

	// Seek in groups of the same number as bits that fit within a cache
	// line.
	for bitsToSeek >= drflacCacheL1SizeBits {
		var bin uint64
		if !drflac__read_uint64(bs, drflacCacheL1SizeBits, &bin) {
			return false
		}
		bitsToSeek -= drflacCacheL1SizeBits
	}

	// Whole leftover bytes.
	for bitsToSeek >= 8 {
		var bin uint8
		if !drflac__read_uint8(bs, 8, &bin) {
			return false
		}
		bitsToSeek -= 8
	}

	// Leftover bits.
	if bitsToSeek > 0 {
		var bin uint8
		if !drflac__read_uint8(bs, uint32(bitsToSeek), &bin) {
			return false
		}
	}

	return true
}

// drflac__find_and_seek_to_next_sync_code mirrors
// drflac__find_and_seek_to_next_sync_code. Moves the bit streamer to the
// first bit after the sync code (bit 15 of the frame header).
func drflac__find_and_seek_to_next_sync_code(bs *DrflacBs) bool {
	// The sync code is always aligned to 8 bits, so we can do byte-aligned
	// movements. First align to the next byte.
	if !drflac__seek_bits(bs, int(drflacCacheL1BitsRemaining(bs)&7)) {
		return false
	}

	for {
		var hi uint8

		if !drflac__read_uint8(bs, 8, &hi) {
			return false
		}

		if hi == 0xFF {
			var lo uint8
			if !drflac__read_uint8(bs, 6, &lo) {
				return false
			}

			if lo == 0x3E {
				return true
			}
			if !drflac__seek_bits(bs, int(drflacCacheL1BitsRemaining(bs)&7)) {
				return false
			}
		}
	}
}

// drflac__clz mirrors drflac__clz. Both the software fallback and the
// lzcnt/MSVC intrinsics return 64 for 0 and the standard count-leading-zeros
// otherwise, which is exactly math/bits.LeadingZeros64.
func drflac__clz(x uint64) uint32 {
	return uint32(bits.LeadingZeros64(x))
}

// drflac__seek_past_next_set_bit mirrors drflac__seek_past_next_set_bit.
func drflac__seek_past_next_set_bit(bs *DrflacBs, pOffsetOut *uint32) bool {
	zeroCounter := uint32(0)

	for bs.cache == 0 {
		zeroCounter += drflacCacheL1BitsRemaining(bs)
		if !drflac__reload_cache(bs) {
			return false
		}
	}

	setBitOffsetPlus1 := drflac__clz(bs.cache)
	setBitOffsetPlus1++

	bs.consumedBits += setBitOffsetPlus1
	bs.cache <<= setBitOffsetPlus1

	*pOffsetOut = zeroCounter + setBitOffsetPlus1 - 1
	return true
}

// drflac__seek_to_byte mirrors drflac__seek_to_byte.
func drflac__seek_to_byte(bs *DrflacBs, offsetFromStart uint64) bool {
	// Seeking from the start is not quite as trivial as it sounds because
	// onSeek takes a signed 32-bit integer: do an initial seek from the
	// start and then a series of offset seeks for the remainder.
	if offsetFromStart > 0x7FFFFFFF {
		bytesRemaining := offsetFromStart
		if !bs.onSeek(bs.pUserData, 0x7FFFFFFF, drflac_seek_origin_start) {
			return false
		}
		bytesRemaining -= 0x7FFFFFFF

		for bytesRemaining > 0x7FFFFFFF {
			if !bs.onSeek(bs.pUserData, 0x7FFFFFFF, drflac_seek_origin_current) {
				return false
			}
			bytesRemaining -= 0x7FFFFFFF
		}

		if bytesRemaining > 0 {
			if !bs.onSeek(bs.pUserData, int(bytesRemaining), drflac_seek_origin_current) {
				return false
			}
		}
	} else {
		if !bs.onSeek(bs.pUserData, int(offsetFromStart), drflac_seek_origin_start) {
			return false
		}
	}

	// The cache should be reset to force a reload of fresh data from the
	// client.
	drflac__reset_cache(bs)
	return true
}

// drflac__read_utf8_coded_number mirrors drflac__read_utf8_coded_number.
func drflac__read_utf8_coded_number(bs *DrflacBs, pNumberOut *uint64, pCRCOut *uint8) DrflacResult {
	crc := *pCRCOut

	var utf8 [7]uint8
	if !drflac__read_uint8(bs, 8, &utf8[0]) {
		*pNumberOut = 0
		return DRFLAC_END_OF_STREAM
	}
	crc = drflac_crc8(crc, uint32(utf8[0]), 8)

	if utf8[0]&0x80 == 0 {
		*pNumberOut = uint64(utf8[0])
		*pCRCOut = crc
		return DRFLAC_SUCCESS
	}

	var byteCount int
	switch {
	case utf8[0]&0xE0 == 0xC0:
		byteCount = 2
	case utf8[0]&0xF0 == 0xE0:
		byteCount = 3
	case utf8[0]&0xF8 == 0xF0:
		byteCount = 4
	case utf8[0]&0xFC == 0xF8:
		byteCount = 5
	case utf8[0]&0xFE == 0xFC:
		byteCount = 6
	case utf8[0]&0xFF == 0xFE:
		byteCount = 7
	default:
		*pNumberOut = 0
		return DRFLAC_CRC_MISMATCH // Bad UTF-8 encoding.
	}

	// Read extra bytes.
	result := uint64(utf8[0] & (0xFF >> (byteCount + 1)))
	for i := 1; i < byteCount; i++ {
		if !drflac__read_uint8(bs, 8, &utf8[i]) {
			*pNumberOut = 0
			return DRFLAC_END_OF_STREAM
		}
		crc = drflac_crc8(crc, uint32(utf8[i]), 8)

		result = (result << 6) | uint64(utf8[i]&0x3F)
	}

	*pNumberOut = result
	*pCRCOut = crc
	return DRFLAC_SUCCESS
}

// ---------------------------------------------------------------------------
// Prediction (dr_flac.h lines ~2492-2725)
// ---------------------------------------------------------------------------

// drflac__calculate_prediction_32 mirrors drflac__calculate_prediction_32.
// The C is a fallthrough switch over `order`; the loop below accumulates the
// same integer terms (coefficients[order-1]*s[-order] ... coefficients[0]*s[-1])
// — integer addition is exact, so the two are bit-identical.
//
// pDecodedSamples is the buffer and pos the index of the sample being
// predicted (the C's pDecodedSamples pointer).
func drflac__calculate_prediction_32(order uint32, shift int32, coefficients []int32, pDecodedSamples []int32, pos int) int32 {
	var prediction int32

	for k := int(order) - 1; k >= 0; k-- {
		prediction += coefficients[k] * pDecodedSamples[pos-k-1]
	}

	// C quirk preserved: `prediction >> shift` with a negative shift is UB;
	// the x86-64 oracle masks the shift count to 5 bits.
	return prediction >> (uint32(shift) & 31)
}

// drflac__calculate_prediction_64 mirrors drflac__calculate_prediction_64
// (DRFLAC_64BIT path: the switch version, not the unrolled #ifndef one).
func drflac__calculate_prediction_64(order uint32, shift int32, coefficients []int32, pDecodedSamples []int32, pos int) int32 {
	var prediction int64

	for k := int(order) - 1; k >= 0; k-- {
		prediction += int64(coefficients[k]) * int64(pDecodedSamples[pos-k-1])
	}

	return int32(prediction >> (uint32(shift) & 31))
}

// ---------------------------------------------------------------------------
// Rice coded residuals (dr_flac.h lines ~2812-3264) — scalar paths
// ---------------------------------------------------------------------------

// drflac__read_rice_parts_x1 mirrors drflac__read_rice_parts_x1. The C's
// `goto extract_rice_param_part` from the all-zeros-cache branch is
// restructured as: the zero-counter loop runs first and then falls into the
// shared extraction block.
func drflac__read_rice_parts_x1(bs *DrflacBs, riceParam uint8, pZeroCounterOut *uint32, pRiceParamPartOut *uint32) bool {
	riceParamPlus1 := uint32(riceParam) + 1
	riceParamPlus1Shift := drflacCacheL1SelectionShift(riceParamPlus1)
	riceParamPlus1MaxConsumedBits := drflacCacheL1SizeBits - riceParamPlus1

	// Local variables for the cache in an attempt to encourage the compiler
	// to store them in registers (1:1 with the C).
	bsCache := bs.cache
	bsConsumedBits := bs.consumedBits

	// The first thing to do is find the first unset bit. Most likely a bit
	// will be set in the current cache line.
	lzcount := drflac__clz(bsCache)
	if lzcount < drflacCacheL1SizeBits {
		*pZeroCounterOut = lzcount
	} else {
		// There are no bits set on the cache line. Reload until we find one.
		zeroCounter := drflacCacheL1SizeBits - bsConsumedBits
		for {
			if bs.nextL2Line < drflacCacheL2LineCount {
				bsCache = bs.l2Line(int(bs.nextL2Line))
				bs.nextL2Line++
				bsConsumedBits = 0
			} else {
				// Slow path. We need to fetch more data from the client.
				if !drflac__reload_cache(bs) {
					return false
				}
				bsCache = bs.cache
				bsConsumedBits = bs.consumedBits
			}

			lzcount = drflac__clz(bsCache)
			zeroCounter += lzcount

			if lzcount < drflacCacheL1SizeBits {
				break
			}
		}

		*pZeroCounterOut = zeroCounter
	}

	// extract_rice_param_part:
	//
	// It is most likely that the riceParam part (which comes after the zero
	// counter) is also on this cache line. When extracting this, we include
	// the set bit from the unary coded part because it simplifies cache
	// management. This bit will be handled outside of this function at a
	// higher level.
	bsCache <<= lzcount
	bsConsumedBits += lzcount

	if bsConsumedBits <= riceParamPlus1MaxConsumedBits {
		// The rice parameter part is wholly contained within the current
		// cache line.
		*pRiceParamPartOut = uint32(bsCache >> riceParamPlus1Shift)
		bsCache <<= riceParamPlus1
		bsConsumedBits += riceParamPlus1
	} else {
		// The rice parameter part straddles the cache line. Read from the
		// tail of the current cache line, reload the cache, and then combine
		// it with the head of the next cache line.

		// Grab the high part of the rice parameter part.
		riceParamPartHi := uint32(bsCache >> riceParamPlus1Shift)

		// Before reloading the cache we need to grab the size in bits of the
		// low part.
		riceParamPartLoBitCount := bsConsumedBits - riceParamPlus1MaxConsumedBits

		// Now reload the cache.
		if bs.nextL2Line < drflacCacheL2LineCount {
			bsCache = bs.l2Line(int(bs.nextL2Line))
			bs.nextL2Line++
			bsConsumedBits = riceParamPartLoBitCount
		} else {
			// Slow path. We need to fetch more data from the client.
			if !drflac__reload_cache(bs) {
				return false
			}
			bsCache = bs.cache
			bsConsumedBits = bs.consumedBits + riceParamPartLoBitCount
		}

		// We should now have enough information to construct the rice
		// parameter part.
		riceParamPartLo := uint32(bsCache >> drflacCacheL1SelectionShift(riceParamPartLoBitCount))
		*pRiceParamPartOut = riceParamPartHi | riceParamPartLo

		bsCache <<= riceParamPartLoBitCount
	}

	// Make sure the cache is restored at the end of it all.
	bs.cache = bsCache
	bs.consumedBits = bsConsumedBits

	return true
}

// drflac__seek_rice_parts mirrors drflac__seek_rice_parts (the seek-past
// variant of drflac__read_rice_parts_x1).
func drflac__seek_rice_parts(bs *DrflacBs, riceParam uint8) bool {
	riceParamPlus1 := uint32(riceParam) + 1
	riceParamPlus1MaxConsumedBits := drflacCacheL1SizeBits - riceParamPlus1

	bsCache := bs.cache
	bsConsumedBits := bs.consumedBits

	lzcount := drflac__clz(bsCache)
	if lzcount < drflacCacheL1SizeBits {
		// extract_rice_param_part (no outputs).
		bsCache <<= lzcount
		bsConsumedBits += lzcount

		if bsConsumedBits <= riceParamPlus1MaxConsumedBits {
			bsCache <<= riceParamPlus1
			bsConsumedBits += riceParamPlus1
		} else {
			riceParamPartLoBitCount := bsConsumedBits - riceParamPlus1MaxConsumedBits

			if bs.nextL2Line < drflacCacheL2LineCount {
				bsCache = bs.l2Line(int(bs.nextL2Line))
				bs.nextL2Line++
				bsConsumedBits = riceParamPartLoBitCount
			} else {
				if !drflac__reload_cache(bs) {
					return false
				}
				bsCache = bs.cache
				bsConsumedBits = bs.consumedBits + riceParamPartLoBitCount
			}

			bsCache <<= riceParamPartLoBitCount
		}
	} else {
		for {
			if bs.nextL2Line < drflacCacheL2LineCount {
				bsCache = bs.l2Line(int(bs.nextL2Line))
				bs.nextL2Line++
				bsConsumedBits = 0
			} else {
				if !drflac__reload_cache(bs) {
					return false
				}
				bsCache = bs.cache
				bsConsumedBits = bs.consumedBits
			}

			lzcount = drflac__clz(bsCache)
			if lzcount < drflacCacheL1SizeBits {
				break
			}
		}

		// extract_rice_param_part (no outputs).
		bsCache <<= lzcount
		bsConsumedBits += lzcount

		if bsConsumedBits <= riceParamPlus1MaxConsumedBits {
			bsCache <<= riceParamPlus1
			bsConsumedBits += riceParamPlus1
		} else {
			riceParamPartLoBitCount := bsConsumedBits - riceParamPlus1MaxConsumedBits

			if bs.nextL2Line < drflacCacheL2LineCount {
				bsCache = bs.l2Line(int(bs.nextL2Line))
				bs.nextL2Line++
				bsConsumedBits = riceParamPartLoBitCount
			} else {
				if !drflac__reload_cache(bs) {
					return false
				}
				bsCache = bs.cache
				bsConsumedBits = bs.consumedBits + riceParamPartLoBitCount
			}

			bsCache <<= riceParamPartLoBitCount
		}
	}

	// Make sure the cache is restored at the end of it all.
	bs.cache = bsCache
	bs.consumedBits = bsConsumedBits

	return true
}

// drflac__decode_samples_with_residual__rice__scalar_zeroorder mirrors
// drflac__decode_samples_with_residual__rice__scalar_zeroorder. pSamplesOut
// is the subframe buffer and start the index of the first output sample
// (the C's advanced pSamplesOut pointer).
func drflac__decode_samples_with_residual__rice__scalar_zeroorder(bs *DrflacBs, bitsPerSample uint32, count uint32, riceParam uint8, order uint32, shift int32, coefficients []int32, pSamplesOut []int32, start int) bool {
	t := [2]uint32{0x00000000, 0xFFFFFFFF}

	// C: riceParamMask = (drflac_uint32)~((~0UL) << riceParam) — a 64-bit
	// shift truncated to 32 bits, i.e. (1 << riceParam) - 1 for riceParam
	// <= 32 (and 0 for riceParam == 0).
	riceParamMask := uint32((uint64(1) << riceParam) - 1)

	i := 0
	for i < int(count) {
		// Rice extraction.
		var zeroCountPart0 uint32
		var riceParamPart0 uint32
		if !drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart0, &riceParamPart0) {
			return false
		}

		// Rice reconstruction.
		riceParamPart0 &= riceParamMask
		riceParamPart0 |= zeroCountPart0 << riceParam
		riceParamPart0 = (riceParamPart0 >> 1) ^ t[riceParamPart0&0x01]

		pSamplesOut[start+i] = int32(riceParamPart0)

		i++
	}

	return true
}

// drflac__decode_samples_with_residual__rice__scalar mirrors
// drflac__decode_samples_with_residual__rice__scalar.
func drflac__decode_samples_with_residual__rice__scalar(bs *DrflacBs, bitsPerSample uint32, count uint32, riceParam uint8, order uint32, shift int32, coefficients []int32, pSamplesOut []int32, start int) bool {
	t := [2]uint32{0x00000000, 0xFFFFFFFF}

	if order == 0 {
		return drflac__decode_samples_with_residual__rice__scalar_zeroorder(bs, bitsPerSample, count, riceParam, order, shift, coefficients, pSamplesOut, start)
	}

	// C: riceParamMask = (drflac_uint32)~((~0UL) << riceParam).
	riceParamMask := uint32((uint64(1) << riceParam) - 1)

	// C: `bitsPerSample+shift > 32` promotes both operands to unsigned, so a
	// negative shift wraps and compares true. Keep the unsigned arithmetic.
	bitsPerSamplePlusShift := bitsPerSample + uint32(shift)

	end4 := start + int(count&^3)
	i := start

	if bitsPerSamplePlusShift > 32 {
		for i < end4 {
			var zeroCountPart0, zeroCountPart1, zeroCountPart2, zeroCountPart3 uint32
			var riceParamPart0, riceParamPart1, riceParamPart2, riceParamPart3 uint32
			if !drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart0, &riceParamPart0) ||
				!drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart1, &riceParamPart1) ||
				!drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart2, &riceParamPart2) ||
				!drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart3, &riceParamPart3) {
				return false
			}

			riceParamPart0 &= riceParamMask
			riceParamPart1 &= riceParamMask
			riceParamPart2 &= riceParamMask
			riceParamPart3 &= riceParamMask

			riceParamPart0 |= zeroCountPart0 << riceParam
			riceParamPart1 |= zeroCountPart1 << riceParam
			riceParamPart2 |= zeroCountPart2 << riceParam
			riceParamPart3 |= zeroCountPart3 << riceParam

			riceParamPart0 = (riceParamPart0 >> 1) ^ t[riceParamPart0&0x01]
			riceParamPart1 = (riceParamPart1 >> 1) ^ t[riceParamPart1&0x01]
			riceParamPart2 = (riceParamPart2 >> 1) ^ t[riceParamPart2&0x01]
			riceParamPart3 = (riceParamPart3 >> 1) ^ t[riceParamPart3&0x01]

			pSamplesOut[i+0] = int32(riceParamPart0) + drflac__calculate_prediction_64(order, shift, coefficients, pSamplesOut, i+0)
			pSamplesOut[i+1] = int32(riceParamPart1) + drflac__calculate_prediction_64(order, shift, coefficients, pSamplesOut, i+1)
			pSamplesOut[i+2] = int32(riceParamPart2) + drflac__calculate_prediction_64(order, shift, coefficients, pSamplesOut, i+2)
			pSamplesOut[i+3] = int32(riceParamPart3) + drflac__calculate_prediction_64(order, shift, coefficients, pSamplesOut, i+3)

			i += 4
		}
	} else {
		for i < end4 {
			var zeroCountPart0, zeroCountPart1, zeroCountPart2, zeroCountPart3 uint32
			var riceParamPart0, riceParamPart1, riceParamPart2, riceParamPart3 uint32
			if !drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart0, &riceParamPart0) ||
				!drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart1, &riceParamPart1) ||
				!drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart2, &riceParamPart2) ||
				!drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart3, &riceParamPart3) {
				return false
			}

			riceParamPart0 &= riceParamMask
			riceParamPart1 &= riceParamMask
			riceParamPart2 &= riceParamMask
			riceParamPart3 &= riceParamMask

			riceParamPart0 |= zeroCountPart0 << riceParam
			riceParamPart1 |= zeroCountPart1 << riceParam
			riceParamPart2 |= zeroCountPart2 << riceParam
			riceParamPart3 |= zeroCountPart3 << riceParam

			riceParamPart0 = (riceParamPart0 >> 1) ^ t[riceParamPart0&0x01]
			riceParamPart1 = (riceParamPart1 >> 1) ^ t[riceParamPart1&0x01]
			riceParamPart2 = (riceParamPart2 >> 1) ^ t[riceParamPart2&0x01]
			riceParamPart3 = (riceParamPart3 >> 1) ^ t[riceParamPart3&0x01]

			pSamplesOut[i+0] = int32(riceParamPart0) + drflac__calculate_prediction_32(order, shift, coefficients, pSamplesOut, i+0)
			pSamplesOut[i+1] = int32(riceParamPart1) + drflac__calculate_prediction_32(order, shift, coefficients, pSamplesOut, i+1)
			pSamplesOut[i+2] = int32(riceParamPart2) + drflac__calculate_prediction_32(order, shift, coefficients, pSamplesOut, i+2)
			pSamplesOut[i+3] = int32(riceParamPart3) + drflac__calculate_prediction_32(order, shift, coefficients, pSamplesOut, i+3)

			i += 4
		}
	}

	for i < start+int(count) {
		// Rice extraction.
		var zeroCountPart0 uint32
		var riceParamPart0 uint32
		if !drflac__read_rice_parts_x1(bs, riceParam, &zeroCountPart0, &riceParamPart0) {
			return false
		}

		// Rice reconstruction.
		riceParamPart0 &= riceParamMask
		riceParamPart0 |= zeroCountPart0 << riceParam
		riceParamPart0 = (riceParamPart0 >> 1) ^ t[riceParamPart0&0x01]

		// Sample reconstruction.
		if bitsPerSamplePlusShift > 32 {
			pSamplesOut[i] = int32(riceParamPart0) + drflac__calculate_prediction_64(order, shift, coefficients, pSamplesOut, i)
		} else {
			pSamplesOut[i] = int32(riceParamPart0) + drflac__calculate_prediction_32(order, shift, coefficients, pSamplesOut, i)
		}

		i++
	}

	return true
}

// drflac__decode_samples_with_residual__rice mirrors
// drflac__decode_samples_with_residual__rice (scalar fallback — the SSE4.1
// and NEON pipelines are not ported, plan §3.7).
func drflac__decode_samples_with_residual__rice(bs *DrflacBs, bitsPerSample uint32, count uint32, riceParam uint8, order uint32, shift int32, coefficients []int32, pSamplesOut []int32, start int) bool {
	return drflac__decode_samples_with_residual__rice__scalar(bs, bitsPerSample, count, riceParam, order, shift, coefficients, pSamplesOut, start)
}

// drflac__read_and_seek_residual__rice mirrors
// drflac__read_and_seek_residual__rice. Reads and seeks past a string of
// residual values as Rice codes. The decoder should be sitting on the first
// bit of the Rice codes.
func drflac__read_and_seek_residual__rice(bs *DrflacBs, count uint32, riceParam uint8) bool {
	for i := uint32(0); i < count; i++ {
		if !drflac__seek_rice_parts(bs, riceParam) {
			return false
		}
	}
	return true
}

// drflac__decode_samples_with_residual__unencoded mirrors
// drflac__decode_samples_with_residual__unencoded.
func drflac__decode_samples_with_residual__unencoded(bs *DrflacBs, bitsPerSample uint32, count uint32, unencodedBitsPerSample uint8, order uint32, shift int32, coefficients []int32, pSamplesOut []int32, start int) bool {
	for i := 0; i < int(count); i++ {
		if unencodedBitsPerSample > 0 {
			if !drflac__read_int32(bs, uint32(unencodedBitsPerSample), &pSamplesOut[start+i]) {
				return false
			}
		} else {
			pSamplesOut[start+i] = 0
		}

		if bitsPerSample >= 24 {
			pSamplesOut[start+i] += drflac__calculate_prediction_64(order, shift, coefficients, pSamplesOut, start+i)
		} else {
			pSamplesOut[start+i] += drflac__calculate_prediction_32(order, shift, coefficients, pSamplesOut, start+i)
		}
	}

	return true
}

// drflac__decode_samples_with_residual mirrors
// drflac__decode_samples_with_residual. Reads and decodes the residual for
// the sub-frame the decoder is currently sitting on. This function should be
// called when the decoder is sitting at the very start of the RESIDUAL
// block. The first <order> residuals will be ignored. The <blockSize> and
// <order> parameters are used to determine how many residual values need to
// be decoded.
func drflac__decode_samples_with_residual(bs *DrflacBs, bitsPerSample uint32, blockSize uint32, order uint32, shift int32, coefficients []int32, pDecodedSamples []int32) bool {
	var residualMethod uint8
	if !drflac__read_uint8(bs, 2, &residualMethod) {
		return false
	}

	if residualMethod != DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE && residualMethod != DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE2 {
		return false // Unknown or unsupported residual coding method.
	}

	// Ignore the first <order> values.
	pos := int(order)

	var partitionOrder uint8
	if !drflac__read_uint8(bs, 4, &partitionOrder) {
		return false
	}

	// From the FLAC spec:
	//   The Rice partition order in a Rice-coded residual section must be
	//   less than or equal to 8.
	if partitionOrder > 8 {
		return false
	}

	// Validation check.
	if (blockSize / (1 << partitionOrder)) <= order {
		return false
	}

	samplesInPartition := (blockSize / (1 << partitionOrder)) - order
	partitionsRemaining := uint32(1) << partitionOrder
	for {
		riceParam := uint8(0)
		if residualMethod == DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE {
			if !drflac__read_uint8(bs, 4, &riceParam) {
				return false
			}
			if riceParam == 15 {
				riceParam = 0xFF
			}
		} else if residualMethod == DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE2 {
			if !drflac__read_uint8(bs, 5, &riceParam) {
				return false
			}
			if riceParam == 31 {
				riceParam = 0xFF
			}
		}

		if riceParam != 0xFF {
			if !drflac__decode_samples_with_residual__rice(bs, bitsPerSample, samplesInPartition, riceParam, order, shift, coefficients, pDecodedSamples, pos) {
				return false
			}
		} else {
			var unencodedBitsPerSample uint8
			if !drflac__read_uint8(bs, 5, &unencodedBitsPerSample) {
				return false
			}

			if !drflac__decode_samples_with_residual__unencoded(bs, bitsPerSample, samplesInPartition, unencodedBitsPerSample, order, shift, coefficients, pDecodedSamples, pos) {
				return false
			}
		}

		pos += int(samplesInPartition)

		if partitionsRemaining == 1 {
			break
		}

		partitionsRemaining--

		if partitionOrder != 0 {
			samplesInPartition = blockSize / (1 << partitionOrder)
		}
	}

	return true
}

// drflac__read_and_seek_residual mirrors drflac__read_and_seek_residual.
// Reads and seeks past the residual for the sub-frame the decoder is
// currently sitting on. The first <order> residuals are set to 0 (i.e.
// skipped).
func drflac__read_and_seek_residual(bs *DrflacBs, blockSize uint32, order uint32) bool {
	var residualMethod uint8
	if !drflac__read_uint8(bs, 2, &residualMethod) {
		return false
	}

	if residualMethod != DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE && residualMethod != DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE2 {
		return false // Unknown or unsupported residual coding method.
	}

	var partitionOrder uint8
	if !drflac__read_uint8(bs, 4, &partitionOrder) {
		return false
	}

	// From the FLAC spec:
	//   The Rice partition order in a Rice-coded residual section must be
	//   less than or equal to 8.
	if partitionOrder > 8 {
		return false
	}

	// Validation check.
	if (blockSize / (1 << partitionOrder)) <= order {
		return false
	}

	samplesInPartition := (blockSize / (1 << partitionOrder)) - order
	partitionsRemaining := uint32(1) << partitionOrder
	for {
		riceParam := uint8(0)
		if residualMethod == DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE {
			if !drflac__read_uint8(bs, 4, &riceParam) {
				return false
			}
			if riceParam == 15 {
				riceParam = 0xFF
			}
		} else if residualMethod == DRFLAC_RESIDUAL_CODING_METHOD_PARTITIONED_RICE2 {
			if !drflac__read_uint8(bs, 5, &riceParam) {
				return false
			}
			if riceParam == 31 {
				riceParam = 0xFF
			}
		}

		if riceParam != 0xFF {
			if !drflac__read_and_seek_residual__rice(bs, samplesInPartition, riceParam) {
				return false
			}
		} else {
			var unencodedBitsPerSample uint8
			if !drflac__read_uint8(bs, 5, &unencodedBitsPerSample) {
				return false
			}

			if !drflac__seek_bits(bs, int(unencodedBitsPerSample)*int(samplesInPartition)) {
				return false
			}
		}

		if partitionsRemaining == 1 {
			break
		}

		partitionsRemaining--
		samplesInPartition = blockSize / (1 << partitionOrder)
	}

	return true
}

// ---------------------------------------------------------------------------
// Subframe decoding (dr_flac.h lines ~4469-4577)
// ---------------------------------------------------------------------------

// drflac__decode_samples__constant mirrors drflac__decode_samples__constant.
func drflac__decode_samples__constant(bs *DrflacBs, blockSize uint32, subframeBitsPerSample uint32, pDecodedSamples []int32) bool {
	// Only a single sample needs to be decoded here.
	var sample int32
	if !drflac__read_int32(bs, subframeBitsPerSample, &sample) {
		return false
	}

	for i := uint32(0); i < blockSize; i++ {
		pDecodedSamples[i] = sample
	}

	return true
}

// drflac__decode_samples__verbatim mirrors drflac__decode_samples__verbatim.
func drflac__decode_samples__verbatim(bs *DrflacBs, blockSize uint32, subframeBitsPerSample uint32, pDecodedSamples []int32) bool {
	for i := uint32(0); i < blockSize; i++ {
		var sample int32
		if !drflac__read_int32(bs, subframeBitsPerSample, &sample) {
			return false
		}
		pDecodedSamples[i] = sample
	}

	return true
}

// drflac__decode_samples__fixed mirrors drflac__decode_samples__fixed.
func drflac__decode_samples__fixed(bs *DrflacBs, blockSize uint32, subframeBitsPerSample uint32, lpcOrder uint8, pDecodedSamples []int32) bool {
	lpcCoefficientsTable := [5][4]int32{
		{0, 0, 0, 0},
		{1, 0, 0, 0},
		{2, -1, 0, 0},
		{3, -3, 1, 0},
		{4, -6, 4, -1},
	}

	// Warm up samples and coefficients.
	for i := uint8(0); i < lpcOrder; i++ {
		var sample int32
		if !drflac__read_int32(bs, subframeBitsPerSample, &sample) {
			return false
		}
		pDecodedSamples[i] = sample
	}

	if !drflac__decode_samples_with_residual(bs, subframeBitsPerSample, blockSize, uint32(lpcOrder), 0, lpcCoefficientsTable[lpcOrder][:], pDecodedSamples) {
		return false
	}

	return true
}

// drflac__decode_samples__lpc mirrors drflac__decode_samples__lpc.
func drflac__decode_samples__lpc(bs *DrflacBs, blockSize uint32, bitsPerSample uint32, lpcOrder uint8, pDecodedSamples []int32) bool {
	var lpcPrecision uint8
	var lpcShift int8
	var coefficients [32]int32

	// Warm up samples.
	for i := uint8(0); i < lpcOrder; i++ {
		var sample int32
		if !drflac__read_int32(bs, bitsPerSample, &sample) {
			return false
		}
		pDecodedSamples[i] = sample
	}

	if !drflac__read_uint8(bs, 4, &lpcPrecision) {
		return false
	}
	if lpcPrecision == 15 {
		return false // Invalid.
	}
	lpcPrecision += 1

	if !drflac__read_int8(bs, 5, &lpcShift) {
		return false
	}

	for i := range coefficients {
		coefficients[i] = 0 // DRFLAC_ZERO_MEMORY(coefficients, ...)
	}
	for i := uint8(0); i < lpcOrder; i++ {
		if !drflac__read_int32(bs, uint32(lpcPrecision), &coefficients[i]) {
			return false
		}
	}

	if !drflac__decode_samples_with_residual(bs, bitsPerSample, blockSize, uint32(lpcOrder), int32(lpcShift), coefficients[:], pDecodedSamples) {
		return false
	}

	return true
}

// ---------------------------------------------------------------------------
// Frame headers and frames (dr_flac.h lines ~4579-5110)
// ---------------------------------------------------------------------------

// drflac__read_next_flac_frame_header mirrors
// drflac__read_next_flac_frame_header. NO_CRC: the final CRC-8 mismatch
// check is compiled out (drflac_crc8 is the stub returning 0, so the
// accumulated crc8 is always 0 and never compared).
func drflac__read_next_flac_frame_header(bs *DrflacBs, streaminfoBitsPerSample uint8, header *DrflacFrameHeader) bool {
	sampleRateTable := [12]uint32{0, 88200, 176400, 192000, 8000, 16000, 22050, 24000, 32000, 44100, 48000, 96000}
	bitsPerSampleTable := [8]uint8{0, 8, 12, 255, 16, 20, 24, 255} // 255 = reserved ((drflac_uint8)-1).

	// Keep looping until we find a valid sync code.
	for {
		crc8 := uint8(0xCE) // 0xCE = drflac_crc8(0, 0x3FFE, 14);
		var reserved uint8
		var blockingStrategy uint8
		var blockSize uint8
		var sampleRate uint8
		var channelAssignment uint8
		var bitsPerSample uint8
		isVariableBlockSize := false

		if !drflac__find_and_seek_to_next_sync_code(bs) {
			return false
		}

		if !drflac__read_uint8(bs, 1, &reserved) {
			return false
		}
		if reserved == 1 {
			continue
		}
		crc8 = drflac_crc8(crc8, uint32(reserved), 1)

		if !drflac__read_uint8(bs, 1, &blockingStrategy) {
			return false
		}
		crc8 = drflac_crc8(crc8, uint32(blockingStrategy), 1)

		if !drflac__read_uint8(bs, 4, &blockSize) {
			return false
		}
		if blockSize == 0 {
			continue
		}
		crc8 = drflac_crc8(crc8, uint32(blockSize), 4)

		if !drflac__read_uint8(bs, 4, &sampleRate) {
			return false
		}
		crc8 = drflac_crc8(crc8, uint32(sampleRate), 4)

		if !drflac__read_uint8(bs, 4, &channelAssignment) {
			return false
		}
		if channelAssignment > 10 {
			continue
		}
		crc8 = drflac_crc8(crc8, uint32(channelAssignment), 4)

		if !drflac__read_uint8(bs, 3, &bitsPerSample) {
			return false
		}
		if bitsPerSample == 3 || bitsPerSample == 7 {
			continue
		}
		crc8 = drflac_crc8(crc8, uint32(bitsPerSample), 3)

		if !drflac__read_uint8(bs, 1, &reserved) {
			return false
		}
		if reserved == 1 {
			continue
		}
		crc8 = drflac_crc8(crc8, uint32(reserved), 1)

		isVariableBlockSize = blockingStrategy == 1
		if isVariableBlockSize {
			var pcmFrameNumber uint64
			result := drflac__read_utf8_coded_number(bs, &pcmFrameNumber, &crc8)
			if result != DRFLAC_SUCCESS {
				if result == DRFLAC_END_OF_STREAM {
					return false
				}
				continue
			}
			header.FlacFrameNumber = 0
			header.PcmFrameNumber = pcmFrameNumber
		} else {
			var flacFrameNumber uint64
			result := drflac__read_utf8_coded_number(bs, &flacFrameNumber, &crc8)
			if result != DRFLAC_SUCCESS {
				if result == DRFLAC_END_OF_STREAM {
					return false
				}
				continue
			}
			header.FlacFrameNumber = uint32(flacFrameNumber) // Safe cast.
			header.PcmFrameNumber = 0
		}

		if blockSize == 1 {
			header.BlockSizeInPCMFrames = 192
		} else if blockSize >= 2 && blockSize <= 5 {
			header.BlockSizeInPCMFrames = 576 * (1 << (blockSize - 2))
		} else if blockSize == 6 {
			if !drflac__read_uint16(bs, 8, &header.BlockSizeInPCMFrames) {
				return false
			}
			crc8 = drflac_crc8(crc8, uint32(header.BlockSizeInPCMFrames), 8)
			header.BlockSizeInPCMFrames += 1
		} else if blockSize == 7 {
			if !drflac__read_uint16(bs, 16, &header.BlockSizeInPCMFrames) {
				return false
			}
			crc8 = drflac_crc8(crc8, uint32(header.BlockSizeInPCMFrames), 16)
			header.BlockSizeInPCMFrames += 1
		} else {
			header.BlockSizeInPCMFrames = 256 * (1 << (blockSize - 8))
		}

		if sampleRate <= 11 {
			header.SampleRate = sampleRateTable[sampleRate]
		} else if sampleRate == 12 {
			if !drflac__read_uint32(bs, 8, &header.SampleRate) {
				return false
			}
			crc8 = drflac_crc8(crc8, header.SampleRate, 8)
			header.SampleRate *= 1000
		} else if sampleRate == 13 {
			if !drflac__read_uint32(bs, 16, &header.SampleRate) {
				return false
			}
			crc8 = drflac_crc8(crc8, header.SampleRate, 16)
		} else if sampleRate == 14 {
			if !drflac__read_uint32(bs, 16, &header.SampleRate) {
				return false
			}
			crc8 = drflac_crc8(crc8, header.SampleRate, 16)
			header.SampleRate *= 10
		} else {
			continue // Invalid. Assume an invalid block.
		}

		header.ChannelAssignment = channelAssignment

		header.BitsPerSample = bitsPerSampleTable[bitsPerSample]
		if header.BitsPerSample == 0 {
			header.BitsPerSample = streaminfoBitsPerSample
		}

		if !drflac__read_uint8(bs, 8, &header.Crc8) {
			return false
		}

		// NO_CRC: the `if (header->crc8 != crc8) continue;` check is
		// compiled out.
		return true
	}
}

// drflac__read_subframe_header mirrors drflac__read_subframe_header.
func drflac__read_subframe_header(bs *DrflacBs, pSubframe *DrflacSubframe) bool {
	var header uint8
	if !drflac__read_uint8(bs, 8, &header) {
		return false
	}

	// First bit should always be 0.
	if header&0x80 != 0 {
		return false
	}

	type_ := int(header&0x7E) >> 1
	if type_ == 0 {
		pSubframe.SubframeType = DRFLAC_SUBFRAME_CONSTANT
	} else if type_ == 1 {
		pSubframe.SubframeType = DRFLAC_SUBFRAME_VERBATIM
	} else {
		if type_&0x20 != 0 {
			pSubframe.SubframeType = DRFLAC_SUBFRAME_LPC
			pSubframe.LpcOrder = uint8(type_&0x1F) + 1
		} else if type_&0x08 != 0 {
			pSubframe.SubframeType = DRFLAC_SUBFRAME_FIXED
			pSubframe.LpcOrder = uint8(type_ & 0x07)
			if pSubframe.LpcOrder > 4 {
				pSubframe.SubframeType = DRFLAC_SUBFRAME_RESERVED
				pSubframe.LpcOrder = 0
			}
		} else {
			pSubframe.SubframeType = DRFLAC_SUBFRAME_RESERVED
		}
	}

	if pSubframe.SubframeType == DRFLAC_SUBFRAME_RESERVED {
		return false
	}

	// Wasted bits per sample.
	pSubframe.WastedBitsPerSample = 0
	if header&0x01 == 1 {
		var wastedBitsPerSample uint32
		if !drflac__seek_past_next_set_bit(bs, &wastedBitsPerSample) {
			return false
		}
		pSubframe.WastedBitsPerSample = uint8(wastedBitsPerSample) + 1
	}

	return true
}

// drflac__decode_subframe mirrors drflac__decode_subframe.
func drflac__decode_subframe(bs *DrflacBs, frame *DrflacFrame, subframeIndex int, pDecodedSamplesOut []int32) bool {
	pSubframe := &frame.Subframes[subframeIndex]
	if !drflac__read_subframe_header(bs, pSubframe) {
		return false
	}

	// Side channels require an extra bit per sample. Took a while to figure
	// that one out...
	subframeBitsPerSample := uint32(frame.Header.BitsPerSample)
	if (frame.Header.ChannelAssignment == DRFLAC_CHANNEL_ASSIGNMENT_LEFT_SIDE || frame.Header.ChannelAssignment == DRFLAC_CHANNEL_ASSIGNMENT_MID_SIDE) && subframeIndex == 1 {
		subframeBitsPerSample++
	} else if frame.Header.ChannelAssignment == DRFLAC_CHANNEL_ASSIGNMENT_RIGHT_SIDE && subframeIndex == 0 {
		subframeBitsPerSample++
	}

	// Need to handle wasted bits per sample.
	if pSubframe.WastedBitsPerSample >= uint8(subframeBitsPerSample) {
		return false
	}
	subframeBitsPerSample -= uint32(pSubframe.WastedBitsPerSample)

	pSubframe.PSamplesS32 = pDecodedSamplesOut

	switch pSubframe.SubframeType {
	case DRFLAC_SUBFRAME_CONSTANT:
		drflac__decode_samples__constant(bs, uint32(frame.Header.BlockSizeInPCMFrames), subframeBitsPerSample, pSubframe.PSamplesS32)

	case DRFLAC_SUBFRAME_VERBATIM:
		drflac__decode_samples__verbatim(bs, uint32(frame.Header.BlockSizeInPCMFrames), subframeBitsPerSample, pSubframe.PSamplesS32)

	case DRFLAC_SUBFRAME_FIXED:
		drflac__decode_samples__fixed(bs, uint32(frame.Header.BlockSizeInPCMFrames), subframeBitsPerSample, pSubframe.LpcOrder, pSubframe.PSamplesS32)

	case DRFLAC_SUBFRAME_LPC:
		drflac__decode_samples__lpc(bs, uint32(frame.Header.BlockSizeInPCMFrames), subframeBitsPerSample, pSubframe.LpcOrder, pSubframe.PSamplesS32)

	default:
		return false
	}

	return true
}

// drflac__seek_subframe mirrors drflac__seek_subframe.
func drflac__seek_subframe(bs *DrflacBs, frame *DrflacFrame, subframeIndex int) bool {
	pSubframe := &frame.Subframes[subframeIndex]
	if !drflac__read_subframe_header(bs, pSubframe) {
		return false
	}

	// Side channels require an extra bit per sample. Took a while to figure
	// that one out...
	subframeBitsPerSample := uint32(frame.Header.BitsPerSample)
	if (frame.Header.ChannelAssignment == DRFLAC_CHANNEL_ASSIGNMENT_LEFT_SIDE || frame.Header.ChannelAssignment == DRFLAC_CHANNEL_ASSIGNMENT_MID_SIDE) && subframeIndex == 1 {
		subframeBitsPerSample++
	} else if frame.Header.ChannelAssignment == DRFLAC_CHANNEL_ASSIGNMENT_RIGHT_SIDE && subframeIndex == 0 {
		subframeBitsPerSample++
	}

	// Need to handle wasted bits per sample.
	if pSubframe.WastedBitsPerSample >= uint8(subframeBitsPerSample) {
		return false
	}
	subframeBitsPerSample -= uint32(pSubframe.WastedBitsPerSample)

	pSubframe.PSamplesS32 = nil

	switch pSubframe.SubframeType {
	case DRFLAC_SUBFRAME_CONSTANT:
		if !drflac__seek_bits(bs, int(subframeBitsPerSample)) {
			return false
		}

	case DRFLAC_SUBFRAME_VERBATIM:
		bitsToSeek := uint32(frame.Header.BlockSizeInPCMFrames) * subframeBitsPerSample
		if !drflac__seek_bits(bs, int(bitsToSeek)) {
			return false
		}

	case DRFLAC_SUBFRAME_FIXED:
		bitsToSeek := uint32(pSubframe.LpcOrder) * subframeBitsPerSample
		if !drflac__seek_bits(bs, int(bitsToSeek)) {
			return false
		}

		if !drflac__read_and_seek_residual(bs, uint32(frame.Header.BlockSizeInPCMFrames), uint32(pSubframe.LpcOrder)) {
			return false
		}

	case DRFLAC_SUBFRAME_LPC:
		var lpcPrecision uint8

		bitsToSeek := uint32(pSubframe.LpcOrder) * subframeBitsPerSample
		if !drflac__seek_bits(bs, int(bitsToSeek)) {
			return false
		}

		if !drflac__read_uint8(bs, 4, &lpcPrecision) {
			return false
		}
		if lpcPrecision == 15 {
			return false // Invalid.
		}
		lpcPrecision += 1

		bitsToSeek = (uint32(pSubframe.LpcOrder) * uint32(lpcPrecision)) + 5 // +5 for shift.
		if !drflac__seek_bits(bs, int(bitsToSeek)) {
			return false
		}

		if !drflac__read_and_seek_residual(bs, uint32(frame.Header.BlockSizeInPCMFrames), uint32(pSubframe.LpcOrder)) {
			return false
		}

	default:
		return false
	}

	return true
}

// drflac__get_channel_count_from_channel_assignment mirrors
// drflac__get_channel_count_from_channel_assignment.
func drflac__get_channel_count_from_channel_assignment(channelAssignment uint8) uint8 {
	lookup := [11]uint8{1, 2, 3, 4, 5, 6, 7, 8, 2, 2, 2}

	return lookup[channelAssignment]
}

// drflac__decode_flac_frame mirrors drflac__decode_flac_frame. NO_CRC: no
// CRC-16 accumulation or check.
func drflac__decode_flac_frame(pFlac *Drflac) DrflacResult {
	// This function should be called while the stream is sitting on the
	// first byte after the frame header.
	for i := range pFlac.CurrentFLACFrame.Subframes {
		pFlac.CurrentFLACFrame.Subframes[i] = DrflacSubframe{}
	}

	// The frame block size must never be larger than the maximum block size
	// defined by the FLAC stream.
	if pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames > pFlac.MaxBlockSizeInPCMFrames {
		return DRFLAC_ERROR
	}

	// The number of channels in the frame must match the channel count from
	// the STREAMINFO block.
	channelCount := int(drflac__get_channel_count_from_channel_assignment(pFlac.CurrentFLACFrame.Header.ChannelAssignment))
	if channelCount != int(pFlac.Channels) {
		return DRFLAC_ERROR
	}

	for i := 0; i < channelCount; i++ {
		if !drflac__decode_subframe(&pFlac.bs, &pFlac.CurrentFLACFrame, i, pFlac.pDecodedSamples[int(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames)*i:]) {
			return DRFLAC_ERROR
		}
	}

	paddingSizeInBits := uint8(drflacCacheL1BitsRemaining(&pFlac.bs) & 7)
	if paddingSizeInBits > 0 {
		var padding uint8
		if !drflac__read_uint8(&pFlac.bs, uint32(paddingSizeInBits), &padding) {
			return DRFLAC_END_OF_STREAM
		}
	}

	// NO_CRC: actualCRC16 = drflac__flush_crc16(&pFlac->bs) is compiled out.
	var desiredCRC16 uint16
	if !drflac__read_uint16(&pFlac.bs, 16, &desiredCRC16) {
		return DRFLAC_END_OF_STREAM
	}

	// NO_CRC: the CRC-16 mismatch check is compiled out.

	pFlac.CurrentFLACFrame.PcmFramesRemaining = uint32(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames)

	return DRFLAC_SUCCESS
}

// drflac__seek_flac_frame mirrors drflac__seek_flac_frame. NO_CRC: no CRC-16
// accumulation or check.
func drflac__seek_flac_frame(pFlac *Drflac) DrflacResult {
	channelCount := int(drflac__get_channel_count_from_channel_assignment(pFlac.CurrentFLACFrame.Header.ChannelAssignment))
	for i := 0; i < channelCount; i++ {
		if !drflac__seek_subframe(&pFlac.bs, &pFlac.CurrentFLACFrame, i) {
			return DRFLAC_ERROR
		}
	}

	// Padding.
	if !drflac__seek_bits(&pFlac.bs, int(drflacCacheL1BitsRemaining(&pFlac.bs)&7)) {
		return DRFLAC_ERROR
	}

	// CRC. (NO_CRC: no accumulation.)
	var desiredCRC16 uint16
	if !drflac__read_uint16(&pFlac.bs, 16, &desiredCRC16) {
		return DRFLAC_END_OF_STREAM
	}

	// NO_CRC: the CRC-16 mismatch check is compiled out.

	return DRFLAC_SUCCESS
}

// drflac__read_and_decode_next_flac_frame mirrors
// drflac__read_and_decode_next_flac_frame.
func drflac__read_and_decode_next_flac_frame(pFlac *Drflac) bool {
	for {
		if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
			return false
		}

		result := drflac__decode_flac_frame(pFlac)
		if result != DRFLAC_SUCCESS {
			if result == DRFLAC_CRC_MISMATCH {
				continue // CRC mismatch. Skip to the next frame.
			}
			return false
		}

		return true
	}
}

// drflac__get_pcm_frame_range_of_current_flac_frame mirrors
// drflac__get_pcm_frame_range_of_current_flac_frame.
func drflac__get_pcm_frame_range_of_current_flac_frame(pFlac *Drflac, pFirstPCMFrame *uint64, pLastPCMFrame *uint64) {
	firstPCMFrame := pFlac.CurrentFLACFrame.Header.PcmFrameNumber
	if firstPCMFrame == 0 {
		firstPCMFrame = uint64(pFlac.CurrentFLACFrame.Header.FlacFrameNumber) * uint64(pFlac.MaxBlockSizeInPCMFrames)
	}

	lastPCMFrame := firstPCMFrame + uint64(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames)
	if lastPCMFrame > 0 {
		lastPCMFrame-- // Needs to be zero based.
	}

	if pFirstPCMFrame != nil {
		*pFirstPCMFrame = firstPCMFrame
	}
	if pLastPCMFrame != nil {
		*pLastPCMFrame = lastPCMFrame
	}
}

// drflac__seek_to_first_frame mirrors drflac__seek_to_first_frame.
func drflac__seek_to_first_frame(pFlac *Drflac) bool {
	result := drflac__seek_to_byte(&pFlac.bs, pFlac.FirstFLACFramePosInBytes)

	pFlac.CurrentFLACFrame = DrflacFrame{}
	pFlac.CurrentPCMFrame = 0

	return result
}

// ---------------------------------------------------------------------------
// Metadata and initialization (dr_flac.h lines ~5630-7420)
// ---------------------------------------------------------------------------

// drflac__decode_block_header mirrors drflac__decode_block_header.
func drflac__decode_block_header(blockHeader uint32, isLastBlock *uint8, blockType *uint8, blockSize *uint32) {
	blockHeader = drflac__be2host_32(blockHeader)
	*isLastBlock = uint8((blockHeader & 0x80000000) >> 31)
	*blockType = uint8((blockHeader & 0x7F000000) >> 24)
	*blockSize = blockHeader & 0x00FFFFFF
}

// drflac__read_and_decode_block_header mirrors
// drflac__read_and_decode_block_header.
func drflac__read_and_decode_block_header(onRead DrflacReadProc, pUserData any, isLastBlock *uint8, blockType *uint8, blockSize *uint32) bool {
	var blockHeaderBuf [4]byte

	*blockSize = 0
	if onRead(pUserData, blockHeaderBuf[:]) != 4 {
		return false
	}

	drflac__decode_block_header(binary.LittleEndian.Uint32(blockHeaderBuf[:]), isLastBlock, blockType, blockSize)
	return true
}

// drflac__read_streaminfo mirrors drflac__read_streaminfo. The C reads raw
// bytes into uint32/uint64 locals and be2hosts them; the 6-byte frameSizes
// load (6 bytes into a zeroed uint64, then be2host_64) equals a big-endian
// 48-bit load into the top 6 bytes.
func drflac__read_streaminfo(onRead DrflacReadProc, pUserData any, pStreamInfo *DrflacStreaminfo) bool {
	var blockSizesBuf [4]byte
	var frameSizesBuf [6]byte
	var importantPropsBuf [8]byte
	var md5 [16]byte

	// min/max block size.
	if onRead(pUserData, blockSizesBuf[:]) != 4 {
		return false
	}

	// min/max frame size.
	if onRead(pUserData, frameSizesBuf[:]) != 6 {
		return false
	}

	// Sample rate, channels, bits per sample and total sample count.
	if onRead(pUserData, importantPropsBuf[:]) != 8 {
		return false
	}

	// MD5
	if onRead(pUserData, md5[:]) != 16 {
		return false
	}

	blockSizes := binary.BigEndian.Uint32(blockSizesBuf[:])
	frameSizes := uint64(frameSizesBuf[0])<<56 | uint64(frameSizesBuf[1])<<48 | uint64(frameSizesBuf[2])<<40 |
		uint64(frameSizesBuf[3])<<32 | uint64(frameSizesBuf[4])<<24 | uint64(frameSizesBuf[5])<<16
	importantProps := binary.BigEndian.Uint64(importantPropsBuf[:])

	pStreamInfo.MinBlockSizeInPCMFrames = uint16((blockSizes & 0xFFFF0000) >> 16)
	pStreamInfo.MaxBlockSizeInPCMFrames = uint16(blockSizes & 0x0000FFFF)
	pStreamInfo.MinFrameSizeInPCMFrames = uint32((frameSizes & (0x00FFFFFF << 40)) >> 40)
	pStreamInfo.MaxFrameSizeInPCMFrames = uint32((frameSizes & (0x00FFFFFF << 16)) >> 16)
	pStreamInfo.SampleRate = uint32((importantProps & (0x000FFFFF << 44)) >> 44)
	pStreamInfo.Channels = uint8((importantProps&(0x0000000E<<40))>>41) + 1
	pStreamInfo.BitsPerSample = uint8((importantProps&(0x0000001F<<36))>>36) + 1
	pStreamInfo.TotalPCMFrameCount = importantProps & ((0x0000000F << 32) | 0xFFFFFFFF)
	copy(pStreamInfo.Md5[:], md5[:])

	return true
}

// drflacInitInfo mirrors drflac_init_info.
type drflacInitInfo struct {
	onRead      DrflacReadProc
	onSeek      DrflacSeekProc
	onMeta      DrflacMetaProc
	container   DrflacContainer
	pUserData   any
	pUserDataMD any

	sampleRate              uint32
	channels                uint8
	bitsPerSample           uint8
	totalPCMFrameCount      uint64
	maxBlockSizeInPCMFrames uint16

	runningFilePos     uint64
	hasStreamInfoBlock bool
	hasMetadataBlocks  bool

	bs DrflacBs // A bit streamer is required for loading data during initialization.

	firstFrameHeader DrflacFrameHeader // The header of the first frame read during relaxed initialization (no STREAMINFO).

	oggSerial       uint32
	oggFirstBytePos uint64
	oggBosHeader    drflacOggPageHeader
}

// drflac__read_and_decode_metadata mirrors drflac__read_and_decode_metadata.
// The allocation-callbacks parameter is dropped (GC).
func drflac__read_and_decode_metadata(onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, pUserData any, pUserDataMD any, pFirstFramePos *uint64, pSeektablePos *uint64, pSeektableSize *uint32) bool {
	// We want to keep track of the byte position in the stream of the
	// seektable. At the time of calling this function we know that we'll be
	// sitting on byte 42.
	runningFilePos := uint64(42)
	seektablePos := uint64(0)
	seektableSize := uint32(0)

	for {
		var metadata DrflacMetadata
		var isLastBlock uint8
		var blockType uint8
		var blockSize uint32
		if !drflac__read_and_decode_block_header(onRead, pUserData, &isLastBlock, &blockType, &blockSize) {
			return false
		}
		runningFilePos += 4

		metadata.Type = uint32(blockType)
		metadata.PRawData = nil
		metadata.RawDataSize = 0

		switch blockType {
		case DRFLAC_METADATA_BLOCK_TYPE_APPLICATION:
			if blockSize < 4 {
				return false
			}

			if onMeta != nil {
				pRawData := make([]byte, blockSize)
				if onRead(pUserData, pRawData) != int(blockSize) {
					return false
				}

				metadata.PRawData = pRawData
				metadata.RawDataSize = blockSize
				metadata.Application.Id = binary.BigEndian.Uint32(pRawData) // C: be2host_32 of the raw load == BE load.
				metadata.Application.PData = pRawData[4:]
				metadata.Application.DataSize = blockSize - 4
				onMeta(pUserDataMD, &metadata)
			}

		case DRFLAC_METADATA_BLOCK_TYPE_SEEKTABLE:
			seektablePos = runningFilePos
			seektableSize = blockSize

			if onMeta != nil {
				pRawData := make([]byte, blockSize)
				if onRead(pUserData, pRawData) != int(blockSize) {
					return false
				}

				metadata.PRawData = pRawData
				metadata.RawDataSize = blockSize
				seekpointCount := blockSize / drflacSeekpointSize
				metadata.Seektable.SeekpointCount = seekpointCount
				metadata.Seektable.PSeekpoints = make([]DrflacSeekpoint, seekpointCount)

				// Endian swap (the C swaps in place; here we parse into the
				// exported slice).
				for iSeekpoint := uint32(0); iSeekpoint < seekpointCount; iSeekpoint++ {
					off := int(iSeekpoint) * drflacSeekpointSize
					metadata.Seektable.PSeekpoints[iSeekpoint].FirstPCMFrame = binary.BigEndian.Uint64(pRawData[off:])
					metadata.Seektable.PSeekpoints[iSeekpoint].FlacFrameOffset = binary.BigEndian.Uint64(pRawData[off+8:])
					metadata.Seektable.PSeekpoints[iSeekpoint].PcmFrameCount = binary.BigEndian.Uint16(pRawData[off+16:])
				}

				onMeta(pUserDataMD, &metadata)
			}

		case DRFLAC_METADATA_BLOCK_TYPE_VORBIS_COMMENT:
			if blockSize < 8 {
				return false
			}

			if onMeta != nil {
				pRawData := make([]byte, blockSize)
				if onRead(pUserData, pRawData) != int(blockSize) {
					return false
				}

				metadata.PRawData = pRawData
				metadata.RawDataSize = blockSize

				off := 0
				metadata.VorbisComment.VendorLength = drflac__le2host_32(binary.LittleEndian.Uint32(pRawData[off:]))
				off += 4

				// Need space for the rest of the block.
				if int64(len(pRawData)-off)-4 < int64(metadata.VorbisComment.VendorLength) {
					return false
				}
				metadata.VorbisComment.Vendor = pRawData[off : off+int(metadata.VorbisComment.VendorLength)]
				off += int(metadata.VorbisComment.VendorLength)
				metadata.VorbisComment.CommentCount = drflac__le2host_32(binary.LittleEndian.Uint32(pRawData[off:]))
				off += 4

				// Need space for 'commentCount' comments after the block,
				// which at minimum is a drflac_uint32 per comment.
				if (len(pRawData)-off)/4 < int(metadata.VorbisComment.CommentCount) {
					return false
				}
				metadata.VorbisComment.PComments = pRawData[off:]

				// Check that the comments section is valid before passing it
				// to the callback.
				runningOff := off
				for i := uint32(0); i < metadata.VorbisComment.CommentCount; i++ {
					if len(pRawData)-runningOff < 4 {
						return false
					}

					commentLength := drflac__le2host_32(binary.LittleEndian.Uint32(pRawData[runningOff:]))
					runningOff += 4
					if len(pRawData)-runningOff < int(commentLength) {
						return false
					}
					runningOff += int(commentLength)
				}

				onMeta(pUserDataMD, &metadata)
			}

		case DRFLAC_METADATA_BLOCK_TYPE_CUESHEET:
			if blockSize < 396 {
				return false
			}

			if onMeta != nil {
				pRawData := make([]byte, blockSize)
				if onRead(pUserData, pRawData) != int(blockSize) {
					return false
				}

				metadata.PRawData = pRawData
				metadata.RawDataSize = blockSize

				off := 0
				copy(metadata.Cuesheet.Catalog[:], pRawData[off:off+128])
				off += 128
				metadata.Cuesheet.LeadInSampleCount = binary.BigEndian.Uint64(pRawData[off:])
				off += 8
				metadata.Cuesheet.IsCD = pRawData[off]&0x80 != 0
				off += 259
				metadata.Cuesheet.TrackCount = pRawData[off]
				off += 1
				metadata.Cuesheet.PTrackData = pRawData[off:]

				// Check that the cuesheet tracks are valid before passing it
				// to the callback. (The C endian-swaps the index offsets in
				// place; do the same so the iterator sees swapped values.)
				runningOff := off
				for iTrack := uint8(0); iTrack < metadata.Cuesheet.TrackCount; iTrack++ {
					if len(pRawData)-runningOff < 36 {
						return false
					}

					// Skip to the index point count.
					runningOff += 35
					indexCount := pRawData[runningOff]
					runningOff += 1
					indexPointSize := int(indexCount) * 12 // sizeof(drflac_cuesheet_track_index) under #pragma pack(4).

					if len(pRawData)-runningOff < indexPointSize {
						return false
					}

					// Endian swap.
					for iIndex := uint8(0); iIndex < indexCount; iIndex++ {
						idxOff := runningOff + int(iIndex)*12
						binary.BigEndian.PutUint64(pRawData[idxOff:], binary.BigEndian.Uint64(pRawData[idxOff:]))
					}
					runningOff += indexPointSize
				}

				onMeta(pUserDataMD, &metadata)
			}

		case DRFLAC_METADATA_BLOCK_TYPE_PICTURE:
			if blockSize < 32 {
				return false
			}

			if onMeta != nil {
				pRawData := make([]byte, blockSize)
				if onRead(pUserData, pRawData) != int(blockSize) {
					return false
				}

				metadata.PRawData = pRawData
				metadata.RawDataSize = blockSize

				off := 0
				metadata.Picture.Type = binary.BigEndian.Uint32(pRawData[off:])
				off += 4
				metadata.Picture.MimeLength = binary.BigEndian.Uint32(pRawData[off:])
				off += 4

				// Need space for the rest of the block.
				if int64(len(pRawData)-off)-24 < int64(metadata.Picture.MimeLength) {
					return false
				}
				metadata.Picture.Mime = pRawData[off : off+int(metadata.Picture.MimeLength)]
				off += int(metadata.Picture.MimeLength)
				metadata.Picture.DescriptionLength = binary.BigEndian.Uint32(pRawData[off:])
				off += 4

				// Need space for the rest of the block.
				if int64(len(pRawData)-off)-20 < int64(metadata.Picture.DescriptionLength) {
					return false
				}
				metadata.Picture.Description = pRawData[off : off+int(metadata.Picture.DescriptionLength)]
				off += int(metadata.Picture.DescriptionLength)
				metadata.Picture.Width = binary.BigEndian.Uint32(pRawData[off:])
				off += 4
				metadata.Picture.Height = binary.BigEndian.Uint32(pRawData[off:])
				off += 4
				metadata.Picture.ColorDepth = binary.BigEndian.Uint32(pRawData[off:])
				off += 4
				metadata.Picture.IndexColorCount = binary.BigEndian.Uint32(pRawData[off:])
				off += 4
				metadata.Picture.PictureDataSize = binary.BigEndian.Uint32(pRawData[off:])
				off += 4
				metadata.Picture.PPictureData = pRawData[off:]

				// Need space for the picture after the block.
				if len(pRawData)-off < int(metadata.Picture.PictureDataSize) {
					return false
				}

				onMeta(pUserDataMD, &metadata)
			}

		case DRFLAC_METADATA_BLOCK_TYPE_PADDING:
			if onMeta != nil {
				// Padding doesn't have anything meaningful in it, so just
				// skip over it, but make sure the caller is aware of it by
				// firing the callback.
				if !onSeek(pUserData, int(blockSize), drflac_seek_origin_current) {
					isLastBlock = 1 // An error occurred while seeking. Attempt to recover by treating this as the last block.
				} else {
					onMeta(pUserDataMD, &metadata)
				}
			}

		case DRFLAC_METADATA_BLOCK_TYPE_INVALID:
			// Invalid chunk. Just skip over this one.
			if onMeta != nil {
				if !onSeek(pUserData, int(blockSize), drflac_seek_origin_current) {
					isLastBlock = 1 // An error occurred while seeking. Attempt to recover.
				}
			}

		default:
			// It's an unknown chunk, but not necessarily invalid. There's a
			// chance more metadata blocks might be defined later on, so we
			// can at the very least report the chunk to the application and
			// let it look at the raw data.
			if onMeta != nil {
				pRawData := make([]byte, blockSize)
				if onRead(pUserData, pRawData) != int(blockSize) {
					return false
				}

				metadata.PRawData = pRawData
				metadata.RawDataSize = blockSize
				onMeta(pUserDataMD, &metadata)
			}
		}

		// If we're not handling metadata, just skip over the block. If we
		// are, it will have been handled earlier in the switch statement
		// above.
		if onMeta == nil && blockSize > 0 {
			if !onSeek(pUserData, int(blockSize), drflac_seek_origin_current) {
				isLastBlock = 1
			}
		}

		runningFilePos += uint64(blockSize)
		if isLastBlock != 0 {
			break
		}
	}

	*pSeektablePos = seektablePos
	*pSeektableSize = seektableSize
	*pFirstFramePos = runningFilePos

	return true
}

// drflac__init_private__native mirrors drflac__init_private__native.
// Pre-condition: the bit stream is sitting just past the 4-byte id header.
func drflac__init_private__native(pInit *drflacInitInfo, onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, pUserData any, pUserDataMD any, relaxed bool) bool {
	var isLastBlock uint8
	var blockType uint8
	var blockSize uint32

	pInit.container = drflac_container_native

	// The first metadata block should be the STREAMINFO block.
	if !drflac__read_and_decode_block_header(onRead, pUserData, &isLastBlock, &blockType, &blockSize) {
		return false
	}

	if blockType != DRFLAC_METADATA_BLOCK_TYPE_STREAMINFO || blockSize != 34 {
		if !relaxed {
			// We're opening in strict mode and the first block is not the
			// STREAMINFO block. Error.
			return false
		}

		// Relaxed mode. To open from here we need to just find the first
		// frame and set the sample rate, etc. to whatever is defined for
		// that frame.
		pInit.hasStreamInfoBlock = false
		pInit.hasMetadataBlocks = false

		if !drflac__read_next_flac_frame_header(&pInit.bs, 0, &pInit.firstFrameHeader) {
			return false // Couldn't find a frame.
		}

		if pInit.firstFrameHeader.BitsPerSample == 0 {
			return false // Failed to initialize because the first frame depends on the STREAMINFO block, which does not exist.
		}

		pInit.sampleRate = pInit.firstFrameHeader.SampleRate
		pInit.channels = drflac__get_channel_count_from_channel_assignment(pInit.firstFrameHeader.ChannelAssignment)
		pInit.bitsPerSample = pInit.firstFrameHeader.BitsPerSample
		pInit.maxBlockSizeInPCMFrames = 65535 // See notes: https://xiph.org/flac/format.html#metadata_block_streaminfo
		return true
	}

	var streaminfo DrflacStreaminfo
	if !drflac__read_streaminfo(onRead, pUserData, &streaminfo) {
		return false
	}

	pInit.hasStreamInfoBlock = true
	pInit.sampleRate = streaminfo.SampleRate
	pInit.channels = streaminfo.Channels
	pInit.bitsPerSample = streaminfo.BitsPerSample
	pInit.totalPCMFrameCount = streaminfo.TotalPCMFrameCount
	pInit.maxBlockSizeInPCMFrames = streaminfo.MaxBlockSizeInPCMFrames // Don't care about the min block size - only the max.
	pInit.hasMetadataBlocks = isLastBlock == 0

	if onMeta != nil {
		var metadata DrflacMetadata
		metadata.Type = DRFLAC_METADATA_BLOCK_TYPE_STREAMINFO
		metadata.PRawData = nil
		metadata.RawDataSize = 0
		metadata.Streaminfo = streaminfo
		onMeta(pUserDataMD, &metadata)
	}

	return true
}

// drflac__init_private__ogg mirrors drflac__init_private__ogg.
// Pre-condition: the bit stream is sitting just past the 4-byte OggS capture
// pattern.
func drflac__init_private__ogg(pInit *drflacInitInfo, onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, pUserData any, pUserDataMD any, relaxed bool) bool {
	var header drflacOggPageHeader
	crc32 := drflacOggCapturePatternCRC32
	var bytesRead uint32

	pInit.container = drflac_container_ogg
	pInit.oggFirstBytePos = 0

	// We'll get here if the first 4 bytes of the stream were the OggS
	// capture pattern, however it doesn't necessarily mean the stream
	// includes FLAC encoded audio. Scan the beginning-of-stream page markers
	// and check if any match the FLAC specification.
	if drflac_ogg__read_page_header_after_capture_pattern(onRead, pUserData, &header, &bytesRead, &crc32) != DRFLAC_SUCCESS {
		return false
	}
	pInit.runningFilePos += uint64(bytesRead)

	for {
		// Break if we're past the beginning of stream page.
		if header.headerType&0x02 == 0 {
			return false
		}

		// Check if it's a FLAC header.
		pageBodySize := int(drflac_ogg__get_page_body_size(&header))
		if pageBodySize == 51 { // 51 = the lacing value of the FLAC header packet.
			// It could be a FLAC page...
			bytesRemainingInPage := pageBodySize
			var packetBuf [1]byte

			if onRead(pUserData, packetBuf[:]) != 1 {
				return false
			}
			packetType := packetBuf[0]

			bytesRemainingInPage -= 1
			if packetType == 0x7F {
				// Increasingly more likely to be a FLAC page...
				var sig [4]byte
				if onRead(pUserData, sig[:]) != 4 {
					return false
				}

				bytesRemainingInPage -= 4
				if sig[0] == 'F' && sig[1] == 'L' && sig[2] == 'A' && sig[3] == 'C' {
					// Almost certainly a FLAC page...
					var mappingVersion [2]byte
					if onRead(pUserData, mappingVersion[:]) != 2 {
						return false
					}

					if mappingVersion[0] != 1 {
						return false // Only supporting version 1.x of the Ogg mapping.
					}

					// The next 2 bytes are the non-audio packets, not
					// including this one. We don't care about this because
					// we're going to be handling it in a generic way based on
					// the serial number and packet types.
					if !onSeek(pUserData, 2, drflac_seek_origin_current) {
						return false
					}

					// Expecting the native FLAC signature "fLaC".
					if onRead(pUserData, sig[:]) != 4 {
						return false
					}

					if sig[0] == 'f' && sig[1] == 'L' && sig[2] == 'a' && sig[3] == 'C' {
						// The remaining data in the page should be the
						// STREAMINFO block.
						var streaminfo DrflacStreaminfo
						var isLastBlock uint8
						var blockType uint8
						var blockSize uint32
						if !drflac__read_and_decode_block_header(onRead, pUserData, &isLastBlock, &blockType, &blockSize) {
							return false
						}

						if blockType != DRFLAC_METADATA_BLOCK_TYPE_STREAMINFO || blockSize != 34 {
							return false // Invalid block type. First block must be the STREAMINFO block.
						}

						if drflac__read_streaminfo(onRead, pUserData, &streaminfo) {
							// Success!
							pInit.hasStreamInfoBlock = true
							pInit.sampleRate = streaminfo.SampleRate
							pInit.channels = streaminfo.Channels
							pInit.bitsPerSample = streaminfo.BitsPerSample
							pInit.totalPCMFrameCount = streaminfo.TotalPCMFrameCount
							pInit.maxBlockSizeInPCMFrames = streaminfo.MaxBlockSizeInPCMFrames
							pInit.hasMetadataBlocks = isLastBlock == 0

							if onMeta != nil {
								var metadata DrflacMetadata
								metadata.Type = DRFLAC_METADATA_BLOCK_TYPE_STREAMINFO
								metadata.PRawData = nil
								metadata.RawDataSize = 0
								metadata.Streaminfo = streaminfo
								onMeta(pUserDataMD, &metadata)
							}

							pInit.runningFilePos += uint64(pageBodySize)
							pInit.oggFirstBytePos = pInit.runningFilePos - 79 // Placed right on top of the "OggS" identifier of the FLAC bos page.
							pInit.oggSerial = header.serialNumber
							pInit.oggBosHeader = header
							break
						}
						// Failed to read STREAMINFO block. Aww, so close...
						return false
					}
					// Invalid file.
					return false
				}
				// Not a FLAC header. Skip it.
				if !onSeek(pUserData, bytesRemainingInPage, drflac_seek_origin_current) {
					return false
				}
			} else {
				// Not a FLAC header. Seek past the entire page and move on
				// to the next.
				if !onSeek(pUserData, bytesRemainingInPage, drflac_seek_origin_current) {
					return false
				}
			}
		} else {
			if !onSeek(pUserData, pageBodySize, drflac_seek_origin_current) {
				return false
			}
		}

		pInit.runningFilePos += uint64(pageBodySize)

		// Read the header of the next page.
		if drflac_ogg__read_page_header(onRead, pUserData, &header, &bytesRead, &crc32) != DRFLAC_SUCCESS {
			return false
		}
		pInit.runningFilePos += uint64(bytesRead)
	}

	// If we get here it means we found a FLAC audio stream. We should be
	// sitting on the first byte of the header of the next page. The next
	// packets in the FLAC logical stream contain the metadata. The only
	// thing left to do in the initialization phase for Ogg is to create the
	// Ogg bitstream object.
	pInit.hasMetadataBlocks = true // Always have at least VORBIS_COMMENT metadata block.
	return true
}

// drflac__init_private mirrors drflac__init_private.
func drflac__init_private(pInit *drflacInitInfo, onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, container DrflacContainer, pUserData any, pUserDataMD any) bool {
	if pInit == nil || onRead == nil || onSeek == nil {
		return false
	}

	*pInit = drflacInitInfo{}
	pInit.onRead = onRead
	pInit.onSeek = onSeek
	pInit.onMeta = onMeta
	pInit.container = container
	pInit.pUserData = pUserData
	pInit.pUserDataMD = pUserDataMD

	pInit.bs.onRead = onRead
	pInit.bs.onSeek = onSeek
	pInit.bs.pUserData = pUserData
	drflac__reset_cache(&pInit.bs)

	// If the container is explicitly defined then we can try opening in
	// relaxed mode.
	relaxed := container != drflac_container_unknown

	// Skip over any ID3 tags.
	var id [4]byte
	for {
		if onRead(pUserData, id[:]) != 4 {
			return false // Ran out of data.
		}
		pInit.runningFilePos += 4

		if id[0] == 'I' && id[1] == 'D' && id[2] == '3' {
			var header [6]byte
			if onRead(pUserData, header[:]) != 6 {
				return false // Ran out of data.
			}
			pInit.runningFilePos += 6

			flags := header[1]

			headerSize := drflac__unsynchsafe_32(binary.BigEndian.Uint32(header[2:6]))
			if flags&0x10 != 0 {
				headerSize += 10
			}

			if !onSeek(pUserData, int(headerSize), drflac_seek_origin_current) {
				return false // Failed to seek past the tag.
			}
			pInit.runningFilePos += uint64(headerSize)
		} else {
			break
		}
	}

	if id[0] == 'f' && id[1] == 'L' && id[2] == 'a' && id[3] == 'C' {
		return drflac__init_private__native(pInit, onRead, onSeek, onMeta, pUserData, pUserDataMD, relaxed)
	}
	if id[0] == 'O' && id[1] == 'g' && id[2] == 'g' && id[3] == 'S' {
		return drflac__init_private__ogg(pInit, onRead, onSeek, onMeta, pUserData, pUserDataMD, relaxed)
	}

	// If we get here it means we likely don't have a header. Try opening in
	// relaxed mode, if applicable.
	if relaxed {
		if container == drflac_container_native {
			return drflac__init_private__native(pInit, onRead, onSeek, onMeta, pUserData, pUserDataMD, relaxed)
		}
		if container == drflac_container_ogg {
			return drflac__init_private__ogg(pInit, onRead, onSeek, onMeta, pUserData, pUserDataMD, relaxed)
		}
	}

	// Unsupported container.
	return false
}

// drflac__init_from_info mirrors drflac__init_from_info.
func drflac__init_from_info(pFlac *Drflac, pInit *drflacInitInfo) {
	*pFlac = Drflac{}
	pFlac.bs = pInit.bs
	pFlac.onMeta = pInit.onMeta
	pFlac.pUserDataMD = pInit.pUserDataMD
	pFlac.MaxBlockSizeInPCMFrames = pInit.maxBlockSizeInPCMFrames
	pFlac.SampleRate = pInit.sampleRate
	pFlac.Channels = pInit.channels
	pFlac.BitsPerSample = pInit.bitsPerSample
	pFlac.TotalPCMFrameCount = pInit.totalPCMFrameCount
	pFlac.Container = pInit.container
}

// drflac__open_with_metadata_private mirrors
// drflac_open_with_metadata_private. The C's single-allocation layout
// (drflac + decoded samples + seektable + oggbs in one block) becomes
// separate Go allocations; the decoded-sample buffer keeps the C's
// SIMD-rounded size formula so subframe indexing stays identical.
// drflac__init_cpu_caps() is dropped (scalar-only port).
func drflac__open_with_metadata_private(onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, container DrflacContainer, pUserData any, pUserDataMD any) *Drflac {
	var init drflacInitInfo

	if !drflac__init_private(&init, onRead, onSeek, onMeta, container, pUserData, pUserDataMD) {
		return nil
	}

	// The size of the allocation for the decoded samples depends on the
	// number of 32-bit integers that fit inside the largest SIMD vector we
	// are supporting (DRFLAC_MAX_SIMD_VECTOR_SIZE / sizeof(drflac_int32)).
	var wholeSIMDVectorCountPerChannel uint32
	if init.maxBlockSizeInPCMFrames%(drflacMaxSimdVectorSize/4) == 0 {
		wholeSIMDVectorCountPerChannel = uint32(init.maxBlockSizeInPCMFrames) / (drflacMaxSimdVectorSize / 4)
	} else {
		wholeSIMDVectorCountPerChannel = uint32(init.maxBlockSizeInPCMFrames)/(drflacMaxSimdVectorSize/4) + 1
	}

	decodedSamplesAllocationSize := wholeSIMDVectorCountPerChannel * (drflacMaxSimdVectorSize / 4) * uint32(init.channels)

	var oggbs drflacOggbs
	if init.container == drflac_container_ogg {
		oggbs.onRead = onRead
		oggbs.onSeek = onSeek
		oggbs.pUserData = pUserData
		oggbs.currentBytePos = init.oggFirstBytePos
		oggbs.firstBytePos = init.oggFirstBytePos
		oggbs.serialNumber = init.oggSerial
		oggbs.bosPageHeader = init.oggBosHeader
		oggbs.bytesRemainingInPage = 0
	}

	// Load the seektable so that it can be referenced in-memory.
	firstFramePos := uint64(42) // We know we are at byte 42 at this point.
	seektablePos := uint64(0)
	seektableSize := uint32(0)
	if init.hasMetadataBlocks {
		onReadOverride := onRead
		onSeekOverride := onSeek
		pUserDataOverride := pUserData

		if init.container == drflac_container_ogg {
			onReadOverride = drflac__on_read_ogg
			onSeekOverride = drflac__on_seek_ogg
			pUserDataOverride = &oggbs
		}

		if !drflac__read_and_decode_metadata(onReadOverride, onSeekOverride, onMeta, pUserDataOverride, pUserDataMD, &firstFramePos, &seektablePos, &seektableSize) {
			return nil
		}
	}

	pFlac := &Drflac{}
	drflac__init_from_info(pFlac, &init)
	pFlac.pDecodedSamples = make([]int32, decodedSamplesAllocationSize)

	if init.container == drflac_container_ogg {
		pInternalOggbs := oggbs
		pFlac._oggbs = &pInternalOggbs

		// The Ogg bitstream needs to be layered on top of the original
		// bitstream.
		pFlac.bs.onRead = drflac__on_read_ogg
		pFlac.bs.onSeek = drflac__on_seek_ogg
		pFlac.bs.pUserData = pFlac._oggbs
	}

	pFlac.FirstFLACFramePosInBytes = firstFramePos

	// NOTE: Seektables are not currently compatible with Ogg encapsulation
	// (Ogg has its own accelerated seeking system).
	if init.container != drflac_container_ogg {
		// If we have a seektable we need to load it now, making sure we move
		// back to where we were previously.
		if seektablePos != 0 {
			pFlac.SeekpointCount = seektableSize / drflacSeekpointSize

			// Seek to the seektable, then just read directly into our
			// seektable buffer.
			if pFlac.bs.onSeek(pFlac.bs.pUserData, int(seektablePos), drflac_seek_origin_start) {
				raw := make([]byte, seektableSize)
				if pFlac.bs.onRead(pFlac.bs.pUserData, raw) == int(seektableSize) {
					// Endian swap (parsed into the exported slice here).
					pFlac.pSeekpoints = make([]DrflacSeekpoint, pFlac.SeekpointCount)
					for iSeekpoint := uint32(0); iSeekpoint < pFlac.SeekpointCount; iSeekpoint++ {
						off := int(iSeekpoint) * drflacSeekpointSize
						pFlac.pSeekpoints[iSeekpoint].FirstPCMFrame = binary.BigEndian.Uint64(raw[off:])
						pFlac.pSeekpoints[iSeekpoint].FlacFrameOffset = binary.BigEndian.Uint64(raw[off+8:])
						pFlac.pSeekpoints[iSeekpoint].PcmFrameCount = binary.BigEndian.Uint16(raw[off+16:])
					}
				} else {
					// Failed to read the seektable. Pretend we don't have
					// one.
					pFlac.pSeekpoints = nil
					pFlac.SeekpointCount = 0
				}

				// We need to seek back to where we were. If this fails it's
				// a critical error.
				if !pFlac.bs.onSeek(pFlac.bs.pUserData, int(pFlac.FirstFLACFramePosInBytes), drflac_seek_origin_start) {
					return nil
				}
			} else {
				// Failed to seek to the seektable. Ominous sign, but for now
				// we can just pretend we don't have one.
				pFlac.pSeekpoints = nil
				pFlac.SeekpointCount = 0
			}
		}
	}

	// If we get here, but don't have a STREAMINFO block, it means we've
	// opened the stream in relaxed mode and need to decode the first frame.
	if !init.hasStreamInfoBlock {
		pFlac.CurrentFLACFrame.Header = init.firstFrameHeader
		for {
			result := drflac__decode_flac_frame(pFlac)
			if result == DRFLAC_SUCCESS {
				break
			}
			if result == DRFLAC_CRC_MISMATCH {
				if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
					return nil
				}
				continue
			}
			return nil
		}
	}

	return pFlac
}

// ---------------------------------------------------------------------------
// Memory stream (dr_flac.h lines ~7480-7560)
// ---------------------------------------------------------------------------

// drflac__on_read_memory mirrors drflac__on_read_memory.
func drflac__on_read_memory(pUserData any, bufferOut []byte) int {
	memoryStream := pUserData.(*drflacMemoryStream)

	bytesRemaining := memoryStream.dataSize - memoryStream.currentReadPos
	bytesToRead := len(bufferOut)
	if bytesToRead > bytesRemaining {
		bytesToRead = bytesRemaining
	}

	if bytesToRead > 0 {
		copy(bufferOut[:bytesToRead], memoryStream.data[memoryStream.currentReadPos:])
		memoryStream.currentReadPos += bytesToRead
	}

	return bytesToRead
}

// drflac__on_seek_memory mirrors drflac__on_seek_memory.
func drflac__on_seek_memory(pUserData any, offset int, origin DrflacSeekOrigin) bool {
	memoryStream := pUserData.(*drflacMemoryStream)

	if offset > memoryStream.dataSize {
		return false
	}

	if origin == drflac_seek_origin_current {
		if memoryStream.currentReadPos+offset <= memoryStream.dataSize {
			memoryStream.currentReadPos += offset
		} else {
			return false // Trying to seek too far forward.
		}
	} else {
		if offset <= memoryStream.dataSize {
			memoryStream.currentReadPos = offset
		} else {
			return false // Trying to seek too far forward.
		}
	}

	return true
}

// ---------------------------------------------------------------------------
// Public open/close API (dr_flac.h lines ~7560-7640)
// ---------------------------------------------------------------------------

// DrflacOpen mirrors drflac_open (allocation callbacks dropped).
func DrflacOpen(onRead DrflacReadProc, onSeek DrflacSeekProc, pUserData any) *Drflac {
	return drflac__open_with_metadata_private(onRead, onSeek, nil, drflac_container_unknown, pUserData, pUserData)
}

// DrflacOpenRelaxed mirrors drflac_open_relaxed.
func DrflacOpenRelaxed(onRead DrflacReadProc, onSeek DrflacSeekProc, container DrflacContainer, pUserData any) *Drflac {
	return drflac__open_with_metadata_private(onRead, onSeek, nil, container, pUserData, pUserData)
}

// DrflacOpenWithMetadata mirrors drflac_open_with_metadata.
func DrflacOpenWithMetadata(onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, pUserData any) *Drflac {
	return drflac__open_with_metadata_private(onRead, onSeek, onMeta, drflac_container_unknown, pUserData, pUserData)
}

// DrflacOpenWithMetadataRelaxed mirrors drflac_open_with_metadata_relaxed.
func DrflacOpenWithMetadataRelaxed(onRead DrflacReadProc, onSeek DrflacSeekProc, onMeta DrflacMetaProc, container DrflacContainer, pUserData any) *Drflac {
	return drflac__open_with_metadata_private(onRead, onSeek, onMeta, container, pUserData, pUserData)
}

// drflac__on_read_file reads via the SoLoud File interface (fread semantics:
// a short read only at EOF).
func drflac__on_read_file(pUserData any, pBufferOut []byte) int {
	f := pUserData.(File)
	return int(f.Read(pBufferOut))
}

// drflac__on_seek_file seeks via the SoLoud File interface. The
// current-position origin is composed from Pos().
func drflac__on_seek_file(pUserData any, offset int, origin DrflacSeekOrigin) bool {
	f := pUserData.(File)
	if origin == drflac_seek_origin_current {
		f.Seek(int(f.Pos()) + offset)
	} else {
		f.Seek(offset)
	}
	return true
}

// DrflacInitFile replaces drflac_open_file: the stdio FILE* becomes the
// File interface (plan §3.8). The File is owned: DrflacClose closes it if it
// implements Close() (the C fcloses the FILE* it opened), and a failed open
// closes it immediately like drflac_open_file does.
func DrflacInitFile(pFlac *Drflac, file File) bool {
	if file == nil {
		return false
	}

	p := drflac__open_with_metadata_private(drflac__on_read_file, drflac__on_seek_file, nil, drflac_container_unknown, file, file)
	if p == nil {
		if c, ok := file.(interface{ Close() }); ok {
			c.Close()
		}
		return false
	}

	*pFlac = *p
	// The copy moved memoryStream to a new address; repoint the stream's
	// user data when it targets the embedded memory stream (it doesn't for
	// the File path, but keep the invariant for safety).
	if pFlac.Container != drflac_container_ogg && pFlac.bs.pUserData == nil {
		pFlac.bs.pUserData = &pFlac.memoryStream
	}
	pFlac.fileOwner = file
	return true
}

// DrflacOpenMemory mirrors drflac_open_memory.
func DrflacOpenMemory(data []byte) *Drflac {
	memoryStream := drflacMemoryStream{data: data, dataSize: len(data), currentReadPos: 0}
	pFlac := drflac__open_with_metadata_private(drflac__on_read_memory, drflac__on_seek_memory, nil, drflac_container_unknown, &memoryStream, &memoryStream)
	if pFlac == nil {
		return nil
	}

	pFlac.memoryStream = memoryStream

	// This is an awful hack... (1:1 with the C)
	if pFlac.Container == drflac_container_ogg {
		pFlac._oggbs.pUserData = &pFlac.memoryStream
	} else {
		pFlac.bs.pUserData = &pFlac.memoryStream
	}

	return pFlac
}

// DrflacOpenMemoryWithMetadata mirrors drflac_open_memory_with_metadata.
func DrflacOpenMemoryWithMetadata(data []byte, onMeta DrflacMetaProc, pUserData any) *Drflac {
	memoryStream := drflacMemoryStream{data: data, dataSize: len(data), currentReadPos: 0}
	pFlac := drflac__open_with_metadata_private(drflac__on_read_memory, drflac__on_seek_memory, onMeta, drflac_container_unknown, &memoryStream, pUserData)
	if pFlac == nil {
		return nil
	}

	pFlac.memoryStream = memoryStream

	if pFlac.Container == drflac_container_ogg {
		pFlac._oggbs.pUserData = &pFlac.memoryStream
	} else {
		pFlac.bs.pUserData = &pFlac.memoryStream
	}

	return pFlac
}

// DrflacClose mirrors drflac_close. The C closes the FILE* it opened in
// drflac_open_file; the Go port closes the owned File from DrflacInitFile.
func DrflacClose(pFlac *Drflac) {
	if pFlac == nil {
		return
	}

	if pFlac.fileOwner != nil {
		if c, ok := pFlac.fileOwner.(interface{ Close() }); ok {
			c.Close()
		}
		pFlac.fileOwner = nil
	}

	// drflac__free_from_callbacks(pFlac, ...): GC.
}

// DrflacFree mirrors drflac_free as a documented no-op (Go GC allocates).
func DrflacFree(p any) {
	_ = p
}

// ---------------------------------------------------------------------------
// drflac_read_pcm_frames_s32 (dr_flac.h lines ~8395-8480) — scalar paths
// ---------------------------------------------------------------------------

// drflac_read_pcm_frames_s32__decode_left_side mirrors
// drflac_read_pcm_frames_s32__decode_left_side__scalar.
func drflac_read_pcm_frames_s32__decode_left_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int32) {
	frameCount4 := frameCount >> 2

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	for i := uint64(0); i < frameCount4; i++ {
		left0 := pInputSamples0[i*4+0] << uint32(shift0)
		left1 := pInputSamples0[i*4+1] << uint32(shift0)
		left2 := pInputSamples0[i*4+2] << uint32(shift0)
		left3 := pInputSamples0[i*4+3] << uint32(shift0)

		side0 := pInputSamples1[i*4+0] << uint32(shift1)
		side1 := pInputSamples1[i*4+1] << uint32(shift1)
		side2 := pInputSamples1[i*4+2] << uint32(shift1)
		side3 := pInputSamples1[i*4+3] << uint32(shift1)

		right0 := left0 - side0
		right1 := left1 - side1
		right2 := left2 - side2
		right3 := left3 - side3

		pOutputSamples[i*8+0] = left0
		pOutputSamples[i*8+1] = right0
		pOutputSamples[i*8+2] = left1
		pOutputSamples[i*8+3] = right1
		pOutputSamples[i*8+4] = left2
		pOutputSamples[i*8+5] = right2
		pOutputSamples[i*8+6] = left3
		pOutputSamples[i*8+7] = right3
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		left := pInputSamples0[i] << uint32(shift0)
		side := pInputSamples1[i] << uint32(shift1)
		right := left - side

		pOutputSamples[i*2+0] = left
		pOutputSamples[i*2+1] = right
	}
}

// drflac_read_pcm_frames_s32__decode_right_side mirrors
// drflac_read_pcm_frames_s32__decode_right_side__scalar.
func drflac_read_pcm_frames_s32__decode_right_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int32) {
	frameCount4 := frameCount >> 2

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	for i := uint64(0); i < frameCount4; i++ {
		side0 := pInputSamples0[i*4+0] << uint32(shift0)
		side1 := pInputSamples0[i*4+1] << uint32(shift0)
		side2 := pInputSamples0[i*4+2] << uint32(shift0)
		side3 := pInputSamples0[i*4+3] << uint32(shift0)

		right0 := pInputSamples1[i*4+0] << uint32(shift1)
		right1 := pInputSamples1[i*4+1] << uint32(shift1)
		right2 := pInputSamples1[i*4+2] << uint32(shift1)
		right3 := pInputSamples1[i*4+3] << uint32(shift1)

		left0 := right0 + side0
		left1 := right1 + side1
		left2 := right2 + side2
		left3 := right3 + side3

		pOutputSamples[i*8+0] = left0
		pOutputSamples[i*8+1] = right0
		pOutputSamples[i*8+2] = left1
		pOutputSamples[i*8+3] = right1
		pOutputSamples[i*8+4] = left2
		pOutputSamples[i*8+5] = right2
		pOutputSamples[i*8+6] = left3
		pOutputSamples[i*8+7] = right3
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		side := pInputSamples0[i] << uint32(shift0)
		right := pInputSamples1[i] << uint32(shift1)
		left := right + side

		pOutputSamples[i*2+0] = left
		pOutputSamples[i*2+1] = right
	}
}

// drflac_read_pcm_frames_s32__decode_mid_side mirrors
// drflac_read_pcm_frames_s32__decode_mid_side__scalar.
func drflac_read_pcm_frames_s32__decode_mid_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int32) {
	frameCount4 := frameCount >> 2

	shift := unusedBitsPerSample
	wbps0 := uint32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	wbps1 := uint32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	if shift > 0 {
		shift -= 1
		for i := uint64(0); i < frameCount4; i++ {
			mid0 := pInputSamples0[i*4+0] << wbps0
			mid1 := pInputSamples0[i*4+1] << wbps0
			mid2 := pInputSamples0[i*4+2] << wbps0
			mid3 := pInputSamples0[i*4+3] << wbps0

			side0 := pInputSamples1[i*4+0] << wbps1
			side1 := pInputSamples1[i*4+1] << wbps1
			side2 := pInputSamples1[i*4+2] << wbps1
			side3 := pInputSamples1[i*4+3] << wbps1

			mid0 = int32(uint32(mid0)<<1 | (uint32(side0) & 0x01))
			mid1 = int32(uint32(mid1)<<1 | (uint32(side1) & 0x01))
			mid2 = int32(uint32(mid2)<<1 | (uint32(side2) & 0x01))
			mid3 = int32(uint32(mid3)<<1 | (uint32(side3) & 0x01))

			temp0L := (mid0 + side0) << uint32(shift)
			temp1L := (mid1 + side1) << uint32(shift)
			temp2L := (mid2 + side2) << uint32(shift)
			temp3L := (mid3 + side3) << uint32(shift)

			temp0R := (mid0 - side0) << uint32(shift)
			temp1R := (mid1 - side1) << uint32(shift)
			temp2R := (mid2 - side2) << uint32(shift)
			temp3R := (mid3 - side3) << uint32(shift)

			pOutputSamples[i*8+0] = temp0L
			pOutputSamples[i*8+1] = temp0R
			pOutputSamples[i*8+2] = temp1L
			pOutputSamples[i*8+3] = temp1R
			pOutputSamples[i*8+4] = temp2L
			pOutputSamples[i*8+5] = temp2R
			pOutputSamples[i*8+6] = temp3L
			pOutputSamples[i*8+7] = temp3R
		}
	} else {
		for i := uint64(0); i < frameCount4; i++ {
			mid0 := pInputSamples0[i*4+0] << wbps0
			mid1 := pInputSamples0[i*4+1] << wbps0
			mid2 := pInputSamples0[i*4+2] << wbps0
			mid3 := pInputSamples0[i*4+3] << wbps0

			side0 := pInputSamples1[i*4+0] << wbps1
			side1 := pInputSamples1[i*4+1] << wbps1
			side2 := pInputSamples1[i*4+2] << wbps1
			side3 := pInputSamples1[i*4+3] << wbps1

			mid0 = int32(uint32(mid0)<<1 | (uint32(side0) & 0x01))
			mid1 = int32(uint32(mid1)<<1 | (uint32(side1) & 0x01))
			mid2 = int32(uint32(mid2)<<1 | (uint32(side2) & 0x01))
			mid3 = int32(uint32(mid3)<<1 | (uint32(side3) & 0x01))

			temp0L := (mid0 + side0) >> 1
			temp1L := (mid1 + side1) >> 1
			temp2L := (mid2 + side2) >> 1
			temp3L := (mid3 + side3) >> 1

			temp0R := (mid0 - side0) >> 1
			temp1R := (mid1 - side1) >> 1
			temp2R := (mid2 - side2) >> 1
			temp3R := (mid3 - side3) >> 1

			pOutputSamples[i*8+0] = temp0L
			pOutputSamples[i*8+1] = temp0R
			pOutputSamples[i*8+2] = temp1L
			pOutputSamples[i*8+3] = temp1R
			pOutputSamples[i*8+4] = temp2L
			pOutputSamples[i*8+5] = temp2R
			pOutputSamples[i*8+6] = temp3L
			pOutputSamples[i*8+7] = temp3R
		}
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		mid := pInputSamples0[i] << wbps0
		side := pInputSamples1[i] << wbps1

		mid = int32(uint32(mid)<<1 | (uint32(side) & 0x01))

		pOutputSamples[i*2+0] = ((mid + side) >> 1) << uint32(unusedBitsPerSample)
		pOutputSamples[i*2+1] = ((mid - side) >> 1) << uint32(unusedBitsPerSample)
	}
}

// drflac_read_pcm_frames_s32__decode_independent_stereo mirrors
// drflac_read_pcm_frames_s32__decode_independent_stereo__scalar.
func drflac_read_pcm_frames_s32__decode_independent_stereo(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int32) {
	frameCount4 := frameCount >> 2

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)

	for i := uint64(0); i < frameCount4; i++ {
		tempL0 := pInputSamples0[i*4+0] << uint32(shift0)
		tempL1 := pInputSamples0[i*4+1] << uint32(shift0)
		tempL2 := pInputSamples0[i*4+2] << uint32(shift0)
		tempL3 := pInputSamples0[i*4+3] << uint32(shift0)

		tempR0 := pInputSamples1[i*4+0] << uint32(shift1)
		tempR1 := pInputSamples1[i*4+1] << uint32(shift1)
		tempR2 := pInputSamples1[i*4+2] << uint32(shift1)
		tempR3 := pInputSamples1[i*4+3] << uint32(shift1)

		pOutputSamples[i*8+0] = tempL0
		pOutputSamples[i*8+1] = tempR0
		pOutputSamples[i*8+2] = tempL1
		pOutputSamples[i*8+3] = tempR1
		pOutputSamples[i*8+4] = tempL2
		pOutputSamples[i*8+5] = tempR2
		pOutputSamples[i*8+6] = tempL3
		pOutputSamples[i*8+7] = tempR3
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		pOutputSamples[i*2+0] = pInputSamples0[i] << uint32(shift0)
		pOutputSamples[i*2+1] = pInputSamples1[i] << uint32(shift1)
	}
}

// DrflacReadPcmFramesS32 mirrors drflac_read_pcm_frames_s32. Reads sample
// data as interleaved signed 32-bit PCM. pBufferOut may be nil, in which
// case the call acts as a seek.
func DrflacReadPcmFramesS32(pFlac *Drflac, framesToRead uint64, pBufferOut []int32) uint64 {
	if pFlac == nil || framesToRead == 0 {
		return 0
	}

	if pBufferOut == nil {
		return drflac__seek_forward_by_pcm_frames(pFlac, framesToRead)
	}

	unusedBitsPerSample := int32(32 - pFlac.BitsPerSample)

	framesRead := uint64(0)
	pOut := pBufferOut
	for framesToRead > 0 {
		// If we've run out of samples in this frame, go to the next.
		if pFlac.CurrentFLACFrame.PcmFramesRemaining == 0 {
			if !drflac__read_and_decode_next_flac_frame(pFlac) {
				break // Couldn't read the next frame; break and return.
			}
		} else {
			channelCount := drflac__get_channel_count_from_channel_assignment(pFlac.CurrentFLACFrame.Header.ChannelAssignment)
			iFirstPCMFrame := uint64(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames) - uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
			frameCountThisIteration := framesToRead

			if frameCountThisIteration > uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining) {
				frameCountThisIteration = uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
			}

			if channelCount == 2 {
				pDecodedSamples0 := pFlac.CurrentFLACFrame.Subframes[0].PSamplesS32[iFirstPCMFrame:]
				pDecodedSamples1 := pFlac.CurrentFLACFrame.Subframes[1].PSamplesS32[iFirstPCMFrame:]

				switch pFlac.CurrentFLACFrame.Header.ChannelAssignment {
				case DRFLAC_CHANNEL_ASSIGNMENT_LEFT_SIDE:
					drflac_read_pcm_frames_s32__decode_left_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_RIGHT_SIDE:
					drflac_read_pcm_frames_s32__decode_right_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_MID_SIDE:
					drflac_read_pcm_frames_s32__decode_mid_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_INDEPENDENT:
					fallthrough
				default:
					drflac_read_pcm_frames_s32__decode_independent_stereo(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)
				}
			} else {
				// Generic interleaving.
				for i := uint64(0); i < frameCountThisIteration; i++ {
					for j := 0; j < int(channelCount); j++ {
						pOut[(i*uint64(channelCount))+uint64(j)] = int32(uint32(pFlac.CurrentFLACFrame.Subframes[j].PSamplesS32[iFirstPCMFrame+i]) << uint32(unusedBitsPerSample+int32(pFlac.CurrentFLACFrame.Subframes[j].WastedBitsPerSample)))
					}
				}
			}

			framesRead += frameCountThisIteration
			pOut = pOut[frameCountThisIteration*uint64(channelCount):]
			framesToRead -= frameCountThisIteration
			pFlac.CurrentPCMFrame += frameCountThisIteration
			pFlac.CurrentFLACFrame.PcmFramesRemaining -= uint32(frameCountThisIteration)
		}
	}

	return framesRead
}

// ---------------------------------------------------------------------------
// drflac_read_pcm_frames_s16 (dr_flac.h lines ~9290-9390) — scalar paths
// ---------------------------------------------------------------------------

// drflac_read_pcm_frames_s16__decode_left_side mirrors
// drflac_read_pcm_frames_s16__decode_left_side__scalar.
func drflac_read_pcm_frames_s16__decode_left_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int16) {
	frameCount4 := frameCount >> 2

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	for i := uint64(0); i < frameCount4; i++ {
		left0 := pInputSamples0[i*4+0] << uint32(shift0)
		left1 := pInputSamples0[i*4+1] << uint32(shift0)
		left2 := pInputSamples0[i*4+2] << uint32(shift0)
		left3 := pInputSamples0[i*4+3] << uint32(shift0)

		side0 := pInputSamples1[i*4+0] << uint32(shift1)
		side1 := pInputSamples1[i*4+1] << uint32(shift1)
		side2 := pInputSamples1[i*4+2] << uint32(shift1)
		side3 := pInputSamples1[i*4+3] << uint32(shift1)

		right0 := left0 - side0
		right1 := left1 - side1
		right2 := left2 - side2
		right3 := left3 - side3

		left0 >>= 16
		left1 >>= 16
		left2 >>= 16
		left3 >>= 16

		right0 >>= 16
		right1 >>= 16
		right2 >>= 16
		right3 >>= 16

		pOutputSamples[i*8+0] = int16(left0)
		pOutputSamples[i*8+1] = int16(right0)
		pOutputSamples[i*8+2] = int16(left1)
		pOutputSamples[i*8+3] = int16(right1)
		pOutputSamples[i*8+4] = int16(left2)
		pOutputSamples[i*8+5] = int16(right2)
		pOutputSamples[i*8+6] = int16(left3)
		pOutputSamples[i*8+7] = int16(right3)
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		left := pInputSamples0[i] << uint32(shift0)
		side := pInputSamples1[i] << uint32(shift1)
		right := left - side

		left >>= 16
		right >>= 16

		pOutputSamples[i*2+0] = int16(left)
		pOutputSamples[i*2+1] = int16(right)
	}
}

// drflac_read_pcm_frames_s16__decode_right_side mirrors
// drflac_read_pcm_frames_s16__decode_right_side__scalar.
func drflac_read_pcm_frames_s16__decode_right_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int16) {
	frameCount4 := frameCount >> 2

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	for i := uint64(0); i < frameCount4; i++ {
		side0 := pInputSamples0[i*4+0] << uint32(shift0)
		side1 := pInputSamples0[i*4+1] << uint32(shift0)
		side2 := pInputSamples0[i*4+2] << uint32(shift0)
		side3 := pInputSamples0[i*4+3] << uint32(shift0)

		right0 := pInputSamples1[i*4+0] << uint32(shift1)
		right1 := pInputSamples1[i*4+1] << uint32(shift1)
		right2 := pInputSamples1[i*4+2] << uint32(shift1)
		right3 := pInputSamples1[i*4+3] << uint32(shift1)

		left0 := right0 + side0
		left1 := right1 + side1
		left2 := right2 + side2
		left3 := right3 + side3

		left0 >>= 16
		left1 >>= 16
		left2 >>= 16
		left3 >>= 16

		right0 >>= 16
		right1 >>= 16
		right2 >>= 16
		right3 >>= 16

		pOutputSamples[i*8+0] = int16(left0)
		pOutputSamples[i*8+1] = int16(right0)
		pOutputSamples[i*8+2] = int16(left1)
		pOutputSamples[i*8+3] = int16(right1)
		pOutputSamples[i*8+4] = int16(left2)
		pOutputSamples[i*8+5] = int16(right2)
		pOutputSamples[i*8+6] = int16(left3)
		pOutputSamples[i*8+7] = int16(right3)
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		side := pInputSamples0[i] << uint32(shift0)
		right := pInputSamples1[i] << uint32(shift1)
		left := right + side

		left >>= 16
		right >>= 16

		pOutputSamples[i*2+0] = int16(left)
		pOutputSamples[i*2+1] = int16(right)
	}
}

// drflac_read_pcm_frames_s16__decode_mid_side mirrors
// drflac_read_pcm_frames_s16__decode_mid_side__scalar.
func drflac_read_pcm_frames_s16__decode_mid_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int16) {
	frameCount4 := frameCount >> 2

	shift := unusedBitsPerSample
	wbps0 := uint32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	wbps1 := uint32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	if shift > 0 {
		shift -= 1
		for i := uint64(0); i < frameCount4; i++ {
			mid0 := pInputSamples0[i*4+0] << wbps0
			mid1 := pInputSamples0[i*4+1] << wbps0
			mid2 := pInputSamples0[i*4+2] << wbps0
			mid3 := pInputSamples0[i*4+3] << wbps0

			side0 := pInputSamples1[i*4+0] << wbps1
			side1 := pInputSamples1[i*4+1] << wbps1
			side2 := pInputSamples1[i*4+2] << wbps1
			side3 := pInputSamples1[i*4+3] << wbps1

			mid0 = int32(uint32(mid0)<<1 | (uint32(side0) & 0x01))
			mid1 = int32(uint32(mid1)<<1 | (uint32(side1) & 0x01))
			mid2 = int32(uint32(mid2)<<1 | (uint32(side2) & 0x01))
			mid3 = int32(uint32(mid3)<<1 | (uint32(side3) & 0x01))

			temp0L := (mid0 + side0) << uint32(shift)
			temp1L := (mid1 + side1) << uint32(shift)
			temp2L := (mid2 + side2) << uint32(shift)
			temp3L := (mid3 + side3) << uint32(shift)

			temp0R := (mid0 - side0) << uint32(shift)
			temp1R := (mid1 - side1) << uint32(shift)
			temp2R := (mid2 - side2) << uint32(shift)
			temp3R := (mid3 - side3) << uint32(shift)

			temp0L >>= 16
			temp1L >>= 16
			temp2L >>= 16
			temp3L >>= 16

			temp0R >>= 16
			temp1R >>= 16
			temp2R >>= 16
			temp3R >>= 16

			pOutputSamples[i*8+0] = int16(temp0L)
			pOutputSamples[i*8+1] = int16(temp0R)
			pOutputSamples[i*8+2] = int16(temp1L)
			pOutputSamples[i*8+3] = int16(temp1R)
			pOutputSamples[i*8+4] = int16(temp2L)
			pOutputSamples[i*8+5] = int16(temp2R)
			pOutputSamples[i*8+6] = int16(temp3L)
			pOutputSamples[i*8+7] = int16(temp3R)
		}
	} else {
		for i := uint64(0); i < frameCount4; i++ {
			mid0 := pInputSamples0[i*4+0] << wbps0
			mid1 := pInputSamples0[i*4+1] << wbps0
			mid2 := pInputSamples0[i*4+2] << wbps0
			mid3 := pInputSamples0[i*4+3] << wbps0

			side0 := pInputSamples1[i*4+0] << wbps1
			side1 := pInputSamples1[i*4+1] << wbps1
			side2 := pInputSamples1[i*4+2] << wbps1
			side3 := pInputSamples1[i*4+3] << wbps1

			mid0 = int32(uint32(mid0)<<1 | (uint32(side0) & 0x01))
			mid1 = int32(uint32(mid1)<<1 | (uint32(side1) & 0x01))
			mid2 = int32(uint32(mid2)<<1 | (uint32(side2) & 0x01))
			mid3 = int32(uint32(mid3)<<1 | (uint32(side3) & 0x01))

			temp0L := (mid0 + side0) >> 1
			temp1L := (mid1 + side1) >> 1
			temp2L := (mid2 + side2) >> 1
			temp3L := (mid3 + side3) >> 1

			temp0R := (mid0 - side0) >> 1
			temp1R := (mid1 - side1) >> 1
			temp2R := (mid2 - side2) >> 1
			temp3R := (mid3 - side3) >> 1

			temp0L >>= 16
			temp1L >>= 16
			temp2L >>= 16
			temp3L >>= 16

			temp0R >>= 16
			temp1R >>= 16
			temp2R >>= 16
			temp3R >>= 16

			pOutputSamples[i*8+0] = int16(temp0L)
			pOutputSamples[i*8+1] = int16(temp0R)
			pOutputSamples[i*8+2] = int16(temp1L)
			pOutputSamples[i*8+3] = int16(temp1R)
			pOutputSamples[i*8+4] = int16(temp2L)
			pOutputSamples[i*8+5] = int16(temp2R)
			pOutputSamples[i*8+6] = int16(temp3L)
			pOutputSamples[i*8+7] = int16(temp3R)
		}
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		mid := pInputSamples0[i] << wbps0
		side := pInputSamples1[i] << wbps1

		mid = int32(uint32(mid)<<1 | (uint32(side) & 0x01))

		pOutputSamples[i*2+0] = int16((((mid + side) >> 1) << uint32(unusedBitsPerSample)) >> 16)
		pOutputSamples[i*2+1] = int16((((mid - side) >> 1) << uint32(unusedBitsPerSample)) >> 16)
	}
}

// drflac_read_pcm_frames_s16__decode_independent_stereo mirrors
// drflac_read_pcm_frames_s16__decode_independent_stereo__scalar.
func drflac_read_pcm_frames_s16__decode_independent_stereo(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []int16) {
	frameCount4 := frameCount >> 2

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)

	for i := uint64(0); i < frameCount4; i++ {
		tempL0 := pInputSamples0[i*4+0] << uint32(shift0)
		tempL1 := pInputSamples0[i*4+1] << uint32(shift0)
		tempL2 := pInputSamples0[i*4+2] << uint32(shift0)
		tempL3 := pInputSamples0[i*4+3] << uint32(shift0)

		tempR0 := pInputSamples1[i*4+0] << uint32(shift1)
		tempR1 := pInputSamples1[i*4+1] << uint32(shift1)
		tempR2 := pInputSamples1[i*4+2] << uint32(shift1)
		tempR3 := pInputSamples1[i*4+3] << uint32(shift1)

		tempL0 >>= 16
		tempL1 >>= 16
		tempL2 >>= 16
		tempL3 >>= 16

		tempR0 >>= 16
		tempR1 >>= 16
		tempR2 >>= 16
		tempR3 >>= 16

		pOutputSamples[i*8+0] = int16(tempL0)
		pOutputSamples[i*8+1] = int16(tempR0)
		pOutputSamples[i*8+2] = int16(tempL1)
		pOutputSamples[i*8+3] = int16(tempR1)
		pOutputSamples[i*8+4] = int16(tempL2)
		pOutputSamples[i*8+5] = int16(tempR2)
		pOutputSamples[i*8+6] = int16(tempL3)
		pOutputSamples[i*8+7] = int16(tempR3)
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		pOutputSamples[i*2+0] = int16((pInputSamples0[i] << uint32(shift0)) >> 16)
		pOutputSamples[i*2+1] = int16((pInputSamples1[i] << uint32(shift1)) >> 16)
	}
}

// DrflacReadPcmFramesS16 mirrors drflac_read_pcm_frames_s16. Note that this
// is lossy for streams where the bits per sample is larger than 16.
func DrflacReadPcmFramesS16(pFlac *Drflac, framesToRead uint64, pBufferOut []int16) uint64 {
	if pFlac == nil || framesToRead == 0 {
		return 0
	}

	if pBufferOut == nil {
		return drflac__seek_forward_by_pcm_frames(pFlac, framesToRead)
	}

	unusedBitsPerSample := int32(32 - pFlac.BitsPerSample)

	framesRead := uint64(0)
	pOut := pBufferOut
	for framesToRead > 0 {
		// If we've run out of samples in this frame, go to the next.
		if pFlac.CurrentFLACFrame.PcmFramesRemaining == 0 {
			if !drflac__read_and_decode_next_flac_frame(pFlac) {
				break // Couldn't read the next frame; break and return.
			}
		} else {
			channelCount := drflac__get_channel_count_from_channel_assignment(pFlac.CurrentFLACFrame.Header.ChannelAssignment)
			iFirstPCMFrame := uint64(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames) - uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
			frameCountThisIteration := framesToRead

			if frameCountThisIteration > uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining) {
				frameCountThisIteration = uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
			}

			if channelCount == 2 {
				pDecodedSamples0 := pFlac.CurrentFLACFrame.Subframes[0].PSamplesS32[iFirstPCMFrame:]
				pDecodedSamples1 := pFlac.CurrentFLACFrame.Subframes[1].PSamplesS32[iFirstPCMFrame:]

				switch pFlac.CurrentFLACFrame.Header.ChannelAssignment {
				case DRFLAC_CHANNEL_ASSIGNMENT_LEFT_SIDE:
					drflac_read_pcm_frames_s16__decode_left_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_RIGHT_SIDE:
					drflac_read_pcm_frames_s16__decode_right_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_MID_SIDE:
					drflac_read_pcm_frames_s16__decode_mid_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_INDEPENDENT:
					fallthrough
				default:
					drflac_read_pcm_frames_s16__decode_independent_stereo(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)
				}
			} else {
				// Generic interleaving.
				for i := uint64(0); i < frameCountThisIteration; i++ {
					for j := 0; j < int(channelCount); j++ {
						sampleS32 := int32(uint32(pFlac.CurrentFLACFrame.Subframes[j].PSamplesS32[iFirstPCMFrame+i]) << uint32(unusedBitsPerSample+int32(pFlac.CurrentFLACFrame.Subframes[j].WastedBitsPerSample)))
						pOut[(i*uint64(channelCount))+uint64(j)] = int16(sampleS32 >> 16)
					}
				}
			}

			framesRead += frameCountThisIteration
			pOut = pOut[frameCountThisIteration*uint64(channelCount):]
			framesToRead -= frameCountThisIteration
			pFlac.CurrentPCMFrame += frameCountThisIteration
			pFlac.CurrentFLACFrame.PcmFramesRemaining -= uint32(frameCountThisIteration)
		}
	}

	return framesRead
}

// ---------------------------------------------------------------------------
// drflac_read_pcm_frames_f32 (dr_flac.h lines ~10180-10290) — scalar paths
// ---------------------------------------------------------------------------

// drflac_read_pcm_frames_f32__decode_left_side mirrors
// drflac_read_pcm_frames_f32__decode_left_side__scalar.
func drflac_read_pcm_frames_f32__decode_left_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []float32) {
	frameCount4 := frameCount >> 2

	factor := float32(1 / 2147483648.0)

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	for i := uint64(0); i < frameCount4; i++ {
		left0 := pInputSamples0[i*4+0] << uint32(shift0)
		left1 := pInputSamples0[i*4+1] << uint32(shift0)
		left2 := pInputSamples0[i*4+2] << uint32(shift0)
		left3 := pInputSamples0[i*4+3] << uint32(shift0)

		side0 := pInputSamples1[i*4+0] << uint32(shift1)
		side1 := pInputSamples1[i*4+1] << uint32(shift1)
		side2 := pInputSamples1[i*4+2] << uint32(shift1)
		side3 := pInputSamples1[i*4+3] << uint32(shift1)

		right0 := left0 - side0
		right1 := left1 - side1
		right2 := left2 - side2
		right3 := left3 - side3

		pOutputSamples[i*8+0] = float32(left0) * factor
		pOutputSamples[i*8+1] = float32(right0) * factor
		pOutputSamples[i*8+2] = float32(left1) * factor
		pOutputSamples[i*8+3] = float32(right1) * factor
		pOutputSamples[i*8+4] = float32(left2) * factor
		pOutputSamples[i*8+5] = float32(right2) * factor
		pOutputSamples[i*8+6] = float32(left3) * factor
		pOutputSamples[i*8+7] = float32(right3) * factor
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		left := pInputSamples0[i] << uint32(shift0)
		side := pInputSamples1[i] << uint32(shift1)
		right := left - side

		pOutputSamples[i*2+0] = float32(left) * factor
		pOutputSamples[i*2+1] = float32(right) * factor
	}
}

// drflac_read_pcm_frames_f32__decode_right_side mirrors
// drflac_read_pcm_frames_f32__decode_right_side__scalar.
func drflac_read_pcm_frames_f32__decode_right_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []float32) {
	frameCount4 := frameCount >> 2

	factor := float32(1 / 2147483648.0)

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	for i := uint64(0); i < frameCount4; i++ {
		side0 := pInputSamples0[i*4+0] << uint32(shift0)
		side1 := pInputSamples0[i*4+1] << uint32(shift0)
		side2 := pInputSamples0[i*4+2] << uint32(shift0)
		side3 := pInputSamples0[i*4+3] << uint32(shift0)

		right0 := pInputSamples1[i*4+0] << uint32(shift1)
		right1 := pInputSamples1[i*4+1] << uint32(shift1)
		right2 := pInputSamples1[i*4+2] << uint32(shift1)
		right3 := pInputSamples1[i*4+3] << uint32(shift1)

		left0 := right0 + side0
		left1 := right1 + side1
		left2 := right2 + side2
		left3 := right3 + side3

		pOutputSamples[i*8+0] = float32(left0) * factor
		pOutputSamples[i*8+1] = float32(right0) * factor
		pOutputSamples[i*8+2] = float32(left1) * factor
		pOutputSamples[i*8+3] = float32(right1) * factor
		pOutputSamples[i*8+4] = float32(left2) * factor
		pOutputSamples[i*8+5] = float32(right2) * factor
		pOutputSamples[i*8+6] = float32(left3) * factor
		pOutputSamples[i*8+7] = float32(right3) * factor
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		side := pInputSamples0[i] << uint32(shift0)
		right := pInputSamples1[i] << uint32(shift1)
		left := right + side

		pOutputSamples[i*2+0] = float32(left) * factor
		pOutputSamples[i*2+1] = float32(right) * factor
	}
}

// drflac_read_pcm_frames_f32__decode_mid_side mirrors
// drflac_read_pcm_frames_f32__decode_mid_side__scalar.
func drflac_read_pcm_frames_f32__decode_mid_side(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []float32) {
	frameCount4 := frameCount >> 2

	factor := float32(1 / 2147483648.0)

	shift := unusedBitsPerSample
	wbps0 := uint32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	wbps1 := uint32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)
	if shift > 0 {
		shift -= 1
		for i := uint64(0); i < frameCount4; i++ {
			mid0 := pInputSamples0[i*4+0] << wbps0
			mid1 := pInputSamples0[i*4+1] << wbps0
			mid2 := pInputSamples0[i*4+2] << wbps0
			mid3 := pInputSamples0[i*4+3] << wbps0

			side0 := pInputSamples1[i*4+0] << wbps1
			side1 := pInputSamples1[i*4+1] << wbps1
			side2 := pInputSamples1[i*4+2] << wbps1
			side3 := pInputSamples1[i*4+3] << wbps1

			mid0 = int32(uint32(mid0)<<1 | (uint32(side0) & 0x01))
			mid1 = int32(uint32(mid1)<<1 | (uint32(side1) & 0x01))
			mid2 = int32(uint32(mid2)<<1 | (uint32(side2) & 0x01))
			mid3 = int32(uint32(mid3)<<1 | (uint32(side3) & 0x01))

			temp0L := (mid0 + side0) << uint32(shift)
			temp1L := (mid1 + side1) << uint32(shift)
			temp2L := (mid2 + side2) << uint32(shift)
			temp3L := (mid3 + side3) << uint32(shift)

			temp0R := (mid0 - side0) << uint32(shift)
			temp1R := (mid1 - side1) << uint32(shift)
			temp2R := (mid2 - side2) << uint32(shift)
			temp3R := (mid3 - side3) << uint32(shift)

			pOutputSamples[i*8+0] = float32(temp0L) * factor
			pOutputSamples[i*8+1] = float32(temp0R) * factor
			pOutputSamples[i*8+2] = float32(temp1L) * factor
			pOutputSamples[i*8+3] = float32(temp1R) * factor
			pOutputSamples[i*8+4] = float32(temp2L) * factor
			pOutputSamples[i*8+5] = float32(temp2R) * factor
			pOutputSamples[i*8+6] = float32(temp3L) * factor
			pOutputSamples[i*8+7] = float32(temp3R) * factor
		}
	} else {
		for i := uint64(0); i < frameCount4; i++ {
			mid0 := pInputSamples0[i*4+0] << wbps0
			mid1 := pInputSamples0[i*4+1] << wbps0
			mid2 := pInputSamples0[i*4+2] << wbps0
			mid3 := pInputSamples0[i*4+3] << wbps0

			side0 := pInputSamples1[i*4+0] << wbps1
			side1 := pInputSamples1[i*4+1] << wbps1
			side2 := pInputSamples1[i*4+2] << wbps1
			side3 := pInputSamples1[i*4+3] << wbps1

			mid0 = int32(uint32(mid0)<<1 | (uint32(side0) & 0x01))
			mid1 = int32(uint32(mid1)<<1 | (uint32(side1) & 0x01))
			mid2 = int32(uint32(mid2)<<1 | (uint32(side2) & 0x01))
			mid3 = int32(uint32(mid3)<<1 | (uint32(side3) & 0x01))

			temp0L := (mid0 + side0) >> 1
			temp1L := (mid1 + side1) >> 1
			temp2L := (mid2 + side2) >> 1
			temp3L := (mid3 + side3) >> 1

			temp0R := (mid0 - side0) >> 1
			temp1R := (mid1 - side1) >> 1
			temp2R := (mid2 - side2) >> 1
			temp3R := (mid3 - side3) >> 1

			pOutputSamples[i*8+0] = float32(temp0L) * factor
			pOutputSamples[i*8+1] = float32(temp0R) * factor
			pOutputSamples[i*8+2] = float32(temp1L) * factor
			pOutputSamples[i*8+3] = float32(temp1R) * factor
			pOutputSamples[i*8+4] = float32(temp2L) * factor
			pOutputSamples[i*8+5] = float32(temp2R) * factor
			pOutputSamples[i*8+6] = float32(temp3L) * factor
			pOutputSamples[i*8+7] = float32(temp3R) * factor
		}
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		mid := pInputSamples0[i] << wbps0
		side := pInputSamples1[i] << wbps1

		mid = int32(uint32(mid)<<1 | (uint32(side) & 0x01))

		pOutputSamples[i*2+0] = float32((((mid + side) >> 1) << uint32(unusedBitsPerSample))) * factor
		pOutputSamples[i*2+1] = float32((((mid - side) >> 1) << uint32(unusedBitsPerSample))) * factor
	}
}

// drflac_read_pcm_frames_f32__decode_independent_stereo mirrors
// drflac_read_pcm_frames_f32__decode_independent_stereo__scalar.
func drflac_read_pcm_frames_f32__decode_independent_stereo(pFlac *Drflac, frameCount uint64, unusedBitsPerSample int32, pInputSamples0 []int32, pInputSamples1 []int32, pOutputSamples []float32) {
	frameCount4 := frameCount >> 2

	factor := float32(1 / 2147483648.0)

	shift0 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[0].WastedBitsPerSample)
	shift1 := unusedBitsPerSample + int32(pFlac.CurrentFLACFrame.Subframes[1].WastedBitsPerSample)

	for i := uint64(0); i < frameCount4; i++ {
		tempL0 := pInputSamples0[i*4+0] << uint32(shift0)
		tempL1 := pInputSamples0[i*4+1] << uint32(shift0)
		tempL2 := pInputSamples0[i*4+2] << uint32(shift0)
		tempL3 := pInputSamples0[i*4+3] << uint32(shift0)

		tempR0 := pInputSamples1[i*4+0] << uint32(shift1)
		tempR1 := pInputSamples1[i*4+1] << uint32(shift1)
		tempR2 := pInputSamples1[i*4+2] << uint32(shift1)
		tempR3 := pInputSamples1[i*4+3] << uint32(shift1)

		pOutputSamples[i*8+0] = float32(tempL0) * factor
		pOutputSamples[i*8+1] = float32(tempR0) * factor
		pOutputSamples[i*8+2] = float32(tempL1) * factor
		pOutputSamples[i*8+3] = float32(tempR1) * factor
		pOutputSamples[i*8+4] = float32(tempL2) * factor
		pOutputSamples[i*8+5] = float32(tempR2) * factor
		pOutputSamples[i*8+6] = float32(tempL3) * factor
		pOutputSamples[i*8+7] = float32(tempR3) * factor
	}

	for i := frameCount4 << 2; i < frameCount; i++ {
		pOutputSamples[i*2+0] = float32(pInputSamples0[i]<<uint32(shift0)) * factor
		pOutputSamples[i*2+1] = float32(pInputSamples1[i]<<uint32(shift1)) * factor
	}
}

// DrflacReadPcmFramesF32 mirrors drflac_read_pcm_frames_f32. Note that this
// should be considered lossy due to the nature of floating point numbers not
// being able to exactly represent every possible number.
func DrflacReadPcmFramesF32(pFlac *Drflac, framesToRead uint64, pBufferOut []float32) uint64 {
	if pFlac == nil || framesToRead == 0 {
		return 0
	}

	if pBufferOut == nil {
		return drflac__seek_forward_by_pcm_frames(pFlac, framesToRead)
	}

	unusedBitsPerSample := int32(32 - pFlac.BitsPerSample)

	framesRead := uint64(0)
	pOut := pBufferOut
	for framesToRead > 0 {
		// If we've run out of samples in this frame, go to the next.
		if pFlac.CurrentFLACFrame.PcmFramesRemaining == 0 {
			if !drflac__read_and_decode_next_flac_frame(pFlac) {
				break // Couldn't read the next frame; break and return.
			}
		} else {
			channelCount := drflac__get_channel_count_from_channel_assignment(pFlac.CurrentFLACFrame.Header.ChannelAssignment)
			iFirstPCMFrame := uint64(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames) - uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
			frameCountThisIteration := framesToRead

			if frameCountThisIteration > uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining) {
				frameCountThisIteration = uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
			}

			if channelCount == 2 {
				pDecodedSamples0 := pFlac.CurrentFLACFrame.Subframes[0].PSamplesS32[iFirstPCMFrame:]
				pDecodedSamples1 := pFlac.CurrentFLACFrame.Subframes[1].PSamplesS32[iFirstPCMFrame:]

				switch pFlac.CurrentFLACFrame.Header.ChannelAssignment {
				case DRFLAC_CHANNEL_ASSIGNMENT_LEFT_SIDE:
					drflac_read_pcm_frames_f32__decode_left_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_RIGHT_SIDE:
					drflac_read_pcm_frames_f32__decode_right_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_MID_SIDE:
					drflac_read_pcm_frames_f32__decode_mid_side(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)

				case DRFLAC_CHANNEL_ASSIGNMENT_INDEPENDENT:
					fallthrough
				default:
					drflac_read_pcm_frames_f32__decode_independent_stereo(pFlac, frameCountThisIteration, unusedBitsPerSample, pDecodedSamples0, pDecodedSamples1, pOut)
				}
			} else {
				// Generic interleaving.
				for i := uint64(0); i < frameCountThisIteration; i++ {
					for j := 0; j < int(channelCount); j++ {
						shifted := pFlac.CurrentFLACFrame.Subframes[j].PSamplesS32[iFirstPCMFrame+i] << uint32(unusedBitsPerSample+int32(pFlac.CurrentFLACFrame.Subframes[j].WastedBitsPerSample))
						pOut[(i*uint64(channelCount))+uint64(j)] = float32(float64(uint64(int64(shifted))) / 2147483648.0)
					}
				}
			}

			framesRead += frameCountThisIteration
			pOut = pOut[frameCountThisIteration*uint64(channelCount):]
			framesToRead -= frameCountThisIteration
			pFlac.CurrentPCMFrame += frameCountThisIteration
			pFlac.CurrentFLACFrame.PcmFramesRemaining -= uint32(frameCountThisIteration)
		}
	}

	return framesRead
}

// ---------------------------------------------------------------------------
// drflac_seek_to_pcm_frame (dr_flac.h lines ~10290-10360)
// ---------------------------------------------------------------------------

// DrflacSeekToPcmFrame mirrors drflac_seek_to_pcm_frame. NO_CRC: the binary
// search fallback is compiled out; seeking is seek-table, then brute force
// (or the Ogg granule seek for Ogg containers).
func DrflacSeekToPcmFrame(pFlac *Drflac, pcmFrameIndex uint64) bool {
	if pFlac == nil {
		return false
	}

	// Don't do anything if we're already on the seek point.
	if pFlac.CurrentPCMFrame == pcmFrameIndex {
		return true
	}

	// If we don't know where the first frame begins then we can't seek. This
	// will happen when the STREAMINFO block was not present when the decoder
	// was opened.
	if pFlac.FirstFLACFramePosInBytes == 0 {
		return false
	}

	if pcmFrameIndex == 0 {
		pFlac.CurrentPCMFrame = 0
		return drflac__seek_to_first_frame(pFlac)
	}

	wasSuccessful := false

	// Clamp the sample to the end.
	if pcmFrameIndex > pFlac.TotalPCMFrameCount {
		pcmFrameIndex = pFlac.TotalPCMFrameCount
	}

	// If the target sample and the current sample are in the same frame we
	// just move the position forward.
	if pcmFrameIndex > pFlac.CurrentPCMFrame {
		// Forward.
		offset := uint32(pcmFrameIndex - pFlac.CurrentPCMFrame)
		if pFlac.CurrentFLACFrame.PcmFramesRemaining > offset {
			pFlac.CurrentFLACFrame.PcmFramesRemaining -= offset
			pFlac.CurrentPCMFrame = pcmFrameIndex
			return true
		}
	} else {
		// Backward.
		offsetAbs := uint32(pFlac.CurrentPCMFrame - pcmFrameIndex)
		currentFLACFramePCMFrameCount := uint32(pFlac.CurrentFLACFrame.Header.BlockSizeInPCMFrames)
		currentFLACFramePCMFramesConsumed := currentFLACFramePCMFrameCount - pFlac.CurrentFLACFrame.PcmFramesRemaining
		if currentFLACFramePCMFramesConsumed > offsetAbs {
			pFlac.CurrentFLACFrame.PcmFramesRemaining += offsetAbs
			pFlac.CurrentPCMFrame = pcmFrameIndex
			return true
		}
	}

	if pFlac.Container == drflac_container_ogg {
		wasSuccessful = drflac_ogg__seek_to_pcm_frame(pFlac, pcmFrameIndex)
	} else {
		// First try seeking via the seek table. If this fails, fall back to a
		// brute force seek which is much slower.
		if !pFlac._noSeekTableSeek {
			wasSuccessful = drflac__seek_to_pcm_frame__seek_table(pFlac, pcmFrameIndex)
		}

		// NO_CRC: the binary search fallback (#if !defined(DR_FLAC_NO_CRC))
		// is compiled out.

		// Fall back to brute force if all else fails.
		if !wasSuccessful && !pFlac._noBruteForceSeek {
			wasSuccessful = drflac__seek_to_pcm_frame__brute_force(pFlac, pcmFrameIndex)
		}
	}

	pFlac.CurrentPCMFrame = pcmFrameIndex
	return wasSuccessful
}

// ---------------------------------------------------------------------------
// High level APIs (dr_flac.h lines ~10360-10640)
// ---------------------------------------------------------------------------

// drflac__full_read_and_close_s32 mirrors drflac__full_read_and_close_s32
// (from the DRFLAC_DEFINE_FULL_READ_AND_CLOSE(s32, drflac_int32) macro).
func drflac__full_read_and_close_s32(pFlac *Drflac, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int32 {
	var pSampleData []int32
	totalPCMFrameCount := pFlac.TotalPCMFrameCount

	if totalPCMFrameCount == 0 {
		// Unknown length: read in 4096-frame chunks into a growing buffer
		// (the C doubles the byte capacity; here the element capacity).
		const bufferFrames = 4096
		buffer := make([]int32, bufferFrames)
		pSampleData = make([]int32, 0, bufferFrames)

		for {
			pcmFramesRead := DrflacReadPcmFramesS32(pFlac, bufferFrames/uint64(pFlac.Channels), buffer)
			if pcmFramesRead == 0 {
				break
			}

			neededSamples := (totalPCMFrameCount + pcmFramesRead) * uint64(pFlac.Channels)
			if neededSamples > uint64(cap(pSampleData)) {
				pNewSampleData := make([]int32, len(pSampleData), cap(pSampleData)*2)
				copy(pNewSampleData, pSampleData)
				pSampleData = pNewSampleData
			}

			pSampleData = pSampleData[:neededSamples]
			copy(pSampleData[totalPCMFrameCount*uint64(pFlac.Channels):], buffer[:pcmFramesRead*uint64(pFlac.Channels)])
			totalPCMFrameCount += pcmFramesRead
		}
		// The C zeroes the unused tail of the final buffer; the Go slice is
		// truncated to the used length instead.
	} else {
		pSampleData = make([]int32, totalPCMFrameCount*uint64(pFlac.Channels))
		totalPCMFrameCount = DrflacReadPcmFramesS32(pFlac, pFlac.TotalPCMFrameCount, pSampleData)
	}

	if sampleRateOut != nil {
		*sampleRateOut = pFlac.SampleRate
	}
	if channelsOut != nil {
		*channelsOut = uint32(pFlac.Channels)
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = totalPCMFrameCount
	}

	DrflacClose(pFlac)
	return pSampleData
}

// drflac__full_read_and_close_s16 mirrors drflac__full_read_and_close_s16.
func drflac__full_read_and_close_s16(pFlac *Drflac, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int16 {
	var pSampleData []int16
	totalPCMFrameCount := pFlac.TotalPCMFrameCount

	if totalPCMFrameCount == 0 {
		const bufferFrames = 4096
		buffer := make([]int16, bufferFrames)
		pSampleData = make([]int16, 0, bufferFrames)

		for {
			pcmFramesRead := DrflacReadPcmFramesS16(pFlac, bufferFrames/uint64(pFlac.Channels), buffer)
			if pcmFramesRead == 0 {
				break
			}

			neededSamples := (totalPCMFrameCount + pcmFramesRead) * uint64(pFlac.Channels)
			if neededSamples > uint64(cap(pSampleData)) {
				pNewSampleData := make([]int16, len(pSampleData), cap(pSampleData)*2)
				copy(pNewSampleData, pSampleData)
				pSampleData = pNewSampleData
			}

			pSampleData = pSampleData[:neededSamples]
			copy(pSampleData[totalPCMFrameCount*uint64(pFlac.Channels):], buffer[:pcmFramesRead*uint64(pFlac.Channels)])
			totalPCMFrameCount += pcmFramesRead
		}
	} else {
		pSampleData = make([]int16, totalPCMFrameCount*uint64(pFlac.Channels))
		totalPCMFrameCount = DrflacReadPcmFramesS16(pFlac, pFlac.TotalPCMFrameCount, pSampleData)
	}

	if sampleRateOut != nil {
		*sampleRateOut = pFlac.SampleRate
	}
	if channelsOut != nil {
		*channelsOut = uint32(pFlac.Channels)
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = totalPCMFrameCount
	}

	DrflacClose(pFlac)
	return pSampleData
}

// drflac__full_read_and_close_f32 mirrors drflac__full_read_and_close_f32.
func drflac__full_read_and_close_f32(pFlac *Drflac, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []float32 {
	var pSampleData []float32
	totalPCMFrameCount := pFlac.TotalPCMFrameCount

	if totalPCMFrameCount == 0 {
		const bufferFrames = 4096
		buffer := make([]float32, bufferFrames)
		pSampleData = make([]float32, 0, bufferFrames)

		for {
			pcmFramesRead := DrflacReadPcmFramesF32(pFlac, bufferFrames/uint64(pFlac.Channels), buffer)
			if pcmFramesRead == 0 {
				break
			}

			neededSamples := (totalPCMFrameCount + pcmFramesRead) * uint64(pFlac.Channels)
			if neededSamples > uint64(cap(pSampleData)) {
				pNewSampleData := make([]float32, len(pSampleData), cap(pSampleData)*2)
				copy(pNewSampleData, pSampleData)
				pSampleData = pNewSampleData
			}

			pSampleData = pSampleData[:neededSamples]
			copy(pSampleData[totalPCMFrameCount*uint64(pFlac.Channels):], buffer[:pcmFramesRead*uint64(pFlac.Channels)])
			totalPCMFrameCount += pcmFramesRead
		}
	} else {
		pSampleData = make([]float32, totalPCMFrameCount*uint64(pFlac.Channels))
		totalPCMFrameCount = DrflacReadPcmFramesF32(pFlac, pFlac.TotalPCMFrameCount, pSampleData)
	}

	if sampleRateOut != nil {
		*sampleRateOut = pFlac.SampleRate
	}
	if channelsOut != nil {
		*channelsOut = uint32(pFlac.Channels)
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = totalPCMFrameCount
	}

	DrflacClose(pFlac)
	return pSampleData
}

// DrflacOpenAndReadPcmFramesS32 mirrors drflac_open_and_read_pcm_frames_s32.
func DrflacOpenAndReadPcmFramesS32(onRead DrflacReadProc, onSeek DrflacSeekProc, pUserData any, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int32 {
	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}

	pFlac := DrflacOpen(onRead, onSeek, pUserData)
	if pFlac == nil {
		return nil
	}

	return drflac__full_read_and_close_s32(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenAndReadPcmFramesS16 mirrors drflac_open_and_read_pcm_frames_s16.
func DrflacOpenAndReadPcmFramesS16(onRead DrflacReadProc, onSeek DrflacSeekProc, pUserData any, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int16 {
	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}

	pFlac := DrflacOpen(onRead, onSeek, pUserData)
	if pFlac == nil {
		return nil
	}

	return drflac__full_read_and_close_s16(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenAndReadPcmFramesF32 mirrors drflac_open_and_read_pcm_frames_f32.
func DrflacOpenAndReadPcmFramesF32(onRead DrflacReadProc, onSeek DrflacSeekProc, pUserData any, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []float32 {
	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}

	pFlac := DrflacOpen(onRead, onSeek, pUserData)
	if pFlac == nil {
		return nil
	}

	return drflac__full_read_and_close_f32(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenFileAndReadPcmFramesS32 replaces
// drflac_open_file_and_read_pcm_frames_s32 (FILE* → File).
func DrflacOpenFileAndReadPcmFramesS32(file File, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int32 {
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if channelsOut != nil {
		*channelsOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}
	if file == nil {
		return nil
	}

	pFlac := drflac__open_with_metadata_private(drflac__on_read_file, drflac__on_seek_file, nil, drflac_container_unknown, file, file)
	if pFlac == nil {
		if c, ok := file.(interface{ Close() }); ok {
			c.Close()
		}
		return nil
	}
	pFlac.fileOwner = file

	return drflac__full_read_and_close_s32(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenFileAndReadPcmFramesS16 replaces
// drflac_open_file_and_read_pcm_frames_s16 (FILE* → File).
func DrflacOpenFileAndReadPcmFramesS16(file File, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int16 {
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if channelsOut != nil {
		*channelsOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}
	if file == nil {
		return nil
	}

	pFlac := drflac__open_with_metadata_private(drflac__on_read_file, drflac__on_seek_file, nil, drflac_container_unknown, file, file)
	if pFlac == nil {
		if c, ok := file.(interface{ Close() }); ok {
			c.Close()
		}
		return nil
	}
	pFlac.fileOwner = file

	return drflac__full_read_and_close_s16(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenFileAndReadPcmFramesF32 replaces
// drflac_open_file_and_read_pcm_frames_f32 (FILE* → File).
func DrflacOpenFileAndReadPcmFramesF32(file File, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []float32 {
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if channelsOut != nil {
		*channelsOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}
	if file == nil {
		return nil
	}

	pFlac := drflac__open_with_metadata_private(drflac__on_read_file, drflac__on_seek_file, nil, drflac_container_unknown, file, file)
	if pFlac == nil {
		if c, ok := file.(interface{ Close() }); ok {
			c.Close()
		}
		return nil
	}
	pFlac.fileOwner = file

	return drflac__full_read_and_close_f32(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenMemoryAndReadPcmFramesS32 mirrors
// drflac_open_memory_and_read_pcm_frames_s32.
func DrflacOpenMemoryAndReadPcmFramesS32(data []byte, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int32 {
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if channelsOut != nil {
		*channelsOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}

	pFlac := DrflacOpenMemory(data)
	if pFlac == nil {
		return nil
	}

	return drflac__full_read_and_close_s32(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenMemoryAndReadPcmFramesS16 mirrors
// drflac_open_memory_and_read_pcm_frames_s16.
func DrflacOpenMemoryAndReadPcmFramesS16(data []byte, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []int16 {
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if channelsOut != nil {
		*channelsOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}

	pFlac := DrflacOpenMemory(data)
	if pFlac == nil {
		return nil
	}

	return drflac__full_read_and_close_s16(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// DrflacOpenMemoryAndReadPcmFramesF32 mirrors
// drflac_open_memory_and_read_pcm_frames_f32.
func DrflacOpenMemoryAndReadPcmFramesF32(data []byte, channelsOut *uint32, sampleRateOut *uint32, totalPCMFrameCountOut *uint64) []float32 {
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if channelsOut != nil {
		*channelsOut = 0
	}
	if totalPCMFrameCountOut != nil {
		*totalPCMFrameCountOut = 0
	}

	pFlac := DrflacOpenMemory(data)
	if pFlac == nil {
		return nil
	}

	return drflac__full_read_and_close_f32(pFlac, channelsOut, sampleRateOut, totalPCMFrameCountOut)
}

// ---------------------------------------------------------------------------
// Iterators (dr_flac.h lines ~10640-10740)
// ---------------------------------------------------------------------------

// DrflacVorbisCommentIterator mirrors drflac_vorbis_comment_iterator.
type DrflacVorbisCommentIterator struct {
	CountRemaining uint32
	pRunningData   []byte
}

// DrflacInitVorbisCommentIterator mirrors drflac_init_vorbis_comment_iterator.
func DrflacInitVorbisCommentIterator(pIter *DrflacVorbisCommentIterator, commentCount uint32, pComments []byte) {
	if pIter == nil {
		return
	}

	pIter.CountRemaining = commentCount
	pIter.pRunningData = pComments
}

// DrflacNextVorbisComment mirrors drflac_next_vorbis_comment. The returned
// slice is NOT null terminated (the C returns a non-terminated const char*).
func DrflacNextVorbisComment(pIter *DrflacVorbisCommentIterator, pCommentLengthOut *uint32) []byte {
	// Safety.
	if pCommentLengthOut != nil {
		*pCommentLengthOut = 0
	}

	if pIter == nil || pIter.CountRemaining == 0 || pIter.pRunningData == nil {
		return nil
	}

	length := drflac__le2host_32(binary.LittleEndian.Uint32(pIter.pRunningData))
	pIter.pRunningData = pIter.pRunningData[4:]

	pComment := pIter.pRunningData
	pIter.pRunningData = pIter.pRunningData[length:]
	pIter.CountRemaining--

	if pCommentLengthOut != nil {
		*pCommentLengthOut = length
	}

	return pComment
}

// DrflacCuesheetTrackIndex mirrors drflac_cuesheet_track_index
// (#pragma pack(4): 8 + 1 + 3 = 12 bytes on the wire).
type DrflacCuesheetTrackIndex struct {
	Offset uint64
	Index  uint8
}

// drflacCuesheetTrackIndexSize is sizeof(drflac_cuesheet_track_index).
const drflacCuesheetTrackIndexSize = 12

// DrflacCuesheetTrack mirrors drflac_cuesheet_track.
type DrflacCuesheetTrack struct {
	Offset       uint64
	TrackNumber  uint8
	ISRC         [12]byte
	IsAudio      bool
	PreEmphasis  bool
	IndexCount   uint8
	PIndexPoints []DrflacCuesheetTrackIndex
}

// DrflacCuesheetTrackIterator mirrors drflac_cuesheet_track_iterator.
type DrflacCuesheetTrackIterator struct {
	CountRemaining uint32
	pRunningData   []byte
}

// DrflacInitCuesheetTrackIterator mirrors drflac_init_cuesheet_track_iterator.
func DrflacInitCuesheetTrackIterator(pIter *DrflacCuesheetTrackIterator, trackCount uint32, pTrackData []byte) {
	if pIter == nil {
		return
	}

	pIter.CountRemaining = trackCount
	pIter.pRunningData = pTrackData
}

// DrflacNextCuesheetTrack mirrors drflac_next_cuesheet_track.
func DrflacNextCuesheetTrack(pIter *DrflacCuesheetTrackIterator, pCuesheetTrack *DrflacCuesheetTrack) bool {
	var cuesheetTrack DrflacCuesheetTrack

	if pIter == nil || pIter.CountRemaining == 0 || pIter.pRunningData == nil {
		return false
	}

	pRunningData := pIter.pRunningData

	offsetHi := binary.BigEndian.Uint32(pRunningData[0:4])
	pRunningData = pRunningData[4:]
	offsetLo := binary.BigEndian.Uint32(pRunningData[0:4])
	pRunningData = pRunningData[4:]
	cuesheetTrack.Offset = uint64(offsetLo) | (uint64(offsetHi) << 32)
	cuesheetTrack.TrackNumber = pRunningData[0]
	pRunningData = pRunningData[1:]
	copy(cuesheetTrack.ISRC[:], pRunningData[:12])
	pRunningData = pRunningData[12:]
	cuesheetTrack.IsAudio = pRunningData[0]&0x80 != 0
	cuesheetTrack.PreEmphasis = pRunningData[0]&0x40 != 0
	pRunningData = pRunningData[14:]
	cuesheetTrack.IndexCount = pRunningData[0]
	pRunningData = pRunningData[1:]
	cuesheetTrack.PIndexPoints = make([]DrflacCuesheetTrackIndex, cuesheetTrack.IndexCount)
	for i := uint8(0); i < cuesheetTrack.IndexCount; i++ {
		off := int(i) * drflacCuesheetTrackIndexSize
		cuesheetTrack.PIndexPoints[i].Offset = binary.BigEndian.Uint64(pRunningData[off:])
		cuesheetTrack.PIndexPoints[i].Index = pRunningData[off+8]
	}
	pRunningData = pRunningData[int(cuesheetTrack.IndexCount)*drflacCuesheetTrackIndexSize:]

	pIter.pRunningData = pRunningData
	pIter.CountRemaining--

	if pCuesheetTrack != nil {
		*pCuesheetTrack = cuesheetTrack
	}

	return true
}

// drflac__seek_to_next_flac_frame mirrors drflac__seek_to_next_flac_frame.
// This function should only ever be called while the decoder is sitting on
// the first byte past the FRAME_HEADER section.
func drflac__seek_to_next_flac_frame(pFlac *Drflac) DrflacResult {
	return drflac__seek_flac_frame(pFlac)
}

// drflac__seek_forward_by_pcm_frames mirrors
// drflac__seek_forward_by_pcm_frames.
func drflac__seek_forward_by_pcm_frames(pFlac *Drflac, pcmFramesToSeek uint64) uint64 {
	pcmFramesRead := uint64(0)
	for pcmFramesToSeek > 0 {
		if pFlac.CurrentFLACFrame.PcmFramesRemaining == 0 {
			if !drflac__read_and_decode_next_flac_frame(pFlac) {
				break // Couldn't read the next frame; break and return.
			}
		} else {
			if uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining) > pcmFramesToSeek {
				pcmFramesRead += pcmFramesToSeek
				pFlac.CurrentFLACFrame.PcmFramesRemaining -= uint32(pcmFramesToSeek) // Safe cast: < 65536.
				pcmFramesToSeek = 0
			} else {
				pcmFramesRead += uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
				pcmFramesToSeek -= uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
				pFlac.CurrentFLACFrame.PcmFramesRemaining = 0
			}
		}
	}

	pFlac.CurrentPCMFrame += pcmFramesRead
	return pcmFramesRead
}

// drflac__seek_to_pcm_frame__brute_force mirrors
// drflac__seek_to_pcm_frame__brute_force. The C's `goto next_iteration`
// jumps to the trailing header read, which is the loop tail here.
func drflac__seek_to_pcm_frame__brute_force(pFlac *Drflac, pcmFrameIndex uint64) bool {
	isMidFrame := false
	var runningPCMFrameCount uint64

	// If we are seeking forward we start from the current position.
	// Otherwise we need to start all the way from the start of the file.
	if pcmFrameIndex >= pFlac.CurrentPCMFrame {
		// Seeking forward. Need to seek from the current position.
		runningPCMFrameCount = pFlac.CurrentPCMFrame

		// The frame header for the first frame may not yet have been read.
		// We need to do that if necessary.
		if pFlac.CurrentPCMFrame == 0 && pFlac.CurrentFLACFrame.PcmFramesRemaining == 0 {
			if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
				return false
			}
		} else {
			isMidFrame = true
		}
	} else {
		// Seeking backwards. Need to seek from the start of the file.
		runningPCMFrameCount = 0

		// Move back to the start.
		if !drflac__seek_to_first_frame(pFlac) {
			return false
		}

		// Decode the first frame in preparation for sample-exact seeking
		// below.
		if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
			return false
		}
	}

	// Iterate over each frame and inspect its header. If based on the header
	// we can determine that the frame contains the sample, we do a full
	// decode of that frame.
	for {
		var firstPCMFrameInFLACFrame uint64
		var lastPCMFrameInFLACFrame uint64

		drflac__get_pcm_frame_range_of_current_flac_frame(pFlac, &firstPCMFrameInFLACFrame, &lastPCMFrameInFLACFrame)

		pcmFrameCountInThisFLACFrame := (lastPCMFrameInFLACFrame - firstPCMFrameInFLACFrame) + 1
		if pcmFrameIndex < (runningPCMFrameCount + pcmFrameCountInThisFLACFrame) {
			// The sample should be in this frame. We need to fully decode
			// it, however if it's an invalid frame (a CRC mismatch), we need
			// to pretend it never existed and keep iterating.
			pcmFramesToDecode := pcmFrameIndex - runningPCMFrameCount

			if !isMidFrame {
				result := drflac__decode_flac_frame(pFlac)
				if result == DRFLAC_SUCCESS {
					// The frame is valid. We just need to skip over some
					// samples to ensure it's sample-exact.
					return drflac__seek_forward_by_pcm_frames(pFlac, pcmFramesToDecode) == pcmFramesToDecode // If this fails, something bad has happened (it should never fail).
				}
				if result != DRFLAC_CRC_MISMATCH {
					return false
				}
				// CRC mismatch: pretend this frame never existed (falls
				// through to next_iteration).
			} else {
				// We started seeking mid-frame which means we need to skip
				// the frame decoding part.
				return drflac__seek_forward_by_pcm_frames(pFlac, pcmFramesToDecode) == pcmFramesToDecode
			}
		} else {
			// It's not in this frame. We need to seek past the frame, but
			// check if there was a CRC mismatch. If so, we pretend this frame
			// never existed and leave the running sample count untouched.
			if !isMidFrame {
				result := drflac__seek_to_next_flac_frame(pFlac)
				if result == DRFLAC_SUCCESS {
					runningPCMFrameCount += pcmFrameCountInThisFLACFrame
				} else if result != DRFLAC_CRC_MISMATCH {
					return false
				}
				// CRC mismatch: pretend this frame never existed (falls
				// through to next_iteration).
			} else {
				// We started seeking mid-frame which means we need to seek
				// by reading to the end of the frame instead of with
				// drflac__seek_to_next_flac_frame() which only works if the
				// decoder is sitting on the byte just after the frame
				// header.
				runningPCMFrameCount += uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
				pFlac.CurrentFLACFrame.PcmFramesRemaining = 0
				isMidFrame = false
			}

			// If we are seeking to the end of the file and we've just hit
			// it, we're done.
			if pcmFrameIndex == pFlac.TotalPCMFrameCount && runningPCMFrameCount == pFlac.TotalPCMFrameCount {
				return true
			}
		}

		// next_iteration: grab the next frame in preparation for the next
		// iteration.
		if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
			return false
		}
	}
}

// drflac__seek_to_pcm_frame__seek_table mirrors
// drflac__seek_to_pcm_frame__seek_table. NO_CRC: the binary-search
// acceleration block at the top is compiled out.
func drflac__seek_to_pcm_frame__seek_table(pFlac *Drflac, pcmFrameIndex uint64) bool {
	iClosestSeekpoint := uint32(0)
	isMidFrame := false
	var runningPCMFrameCount uint64

	if pFlac.pSeekpoints == nil || pFlac.SeekpointCount == 0 {
		return false
	}

	for iSeekpoint := uint32(0); iSeekpoint < pFlac.SeekpointCount; iSeekpoint++ {
		if pFlac.pSeekpoints[iSeekpoint].FirstPCMFrame >= pcmFrameIndex {
			break
		}

		iClosestSeekpoint = iSeekpoint
	}

	// NO_CRC: the `#if !defined(DR_FLAC_NO_CRC)` binary-search block is
	// compiled out. Getting here means we need to use the slower algorithm.

	// If we are seeking forward and the closest seekpoint is _before_ the
	// current sample, we just seek forward from where we are. Otherwise we
	// start seeking from the seekpoint's first sample.
	if pcmFrameIndex >= pFlac.CurrentPCMFrame && pFlac.pSeekpoints[iClosestSeekpoint].FirstPCMFrame <= pFlac.CurrentPCMFrame {
		// Optimized case. Just seek forward from where we are.
		runningPCMFrameCount = pFlac.CurrentPCMFrame

		// The frame header for the first frame may not yet have been read.
		// We need to do that if necessary.
		if pFlac.CurrentPCMFrame == 0 && pFlac.CurrentFLACFrame.PcmFramesRemaining == 0 {
			if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
				return false
			}
		} else {
			isMidFrame = true
		}
	} else {
		// Slower case. Seek to the start of the seekpoint and then seek
		// forward from there.
		runningPCMFrameCount = pFlac.pSeekpoints[iClosestSeekpoint].FirstPCMFrame

		if !drflac__seek_to_byte(&pFlac.bs, pFlac.FirstFLACFramePosInBytes+pFlac.pSeekpoints[iClosestSeekpoint].FlacFrameOffset) {
			return false
		}

		// Grab the frame the seekpoint is sitting on in preparation for the
		// sample-exact seeking below.
		if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
			return false
		}
	}

	for {
		var firstPCMFrameInFLACFrame uint64
		var lastPCMFrameInFLACFrame uint64

		drflac__get_pcm_frame_range_of_current_flac_frame(pFlac, &firstPCMFrameInFLACFrame, &lastPCMFrameInFLACFrame)

		pcmFrameCountInThisFLACFrame := (lastPCMFrameInFLACFrame - firstPCMFrameInFLACFrame) + 1
		if pcmFrameIndex < (runningPCMFrameCount + pcmFrameCountInThisFLACFrame) {
			// The sample should be in this frame. We need to fully decode
			// it, but if it's an invalid frame (a CRC mismatch) we need to
			// pretend it never existed and keep iterating.
			pcmFramesToDecode := pcmFrameIndex - runningPCMFrameCount

			if !isMidFrame {
				result := drflac__decode_flac_frame(pFlac)
				if result == DRFLAC_SUCCESS {
					// The frame is valid. We just need to skip over some
					// samples to ensure it's sample-exact.
					return drflac__seek_forward_by_pcm_frames(pFlac, pcmFramesToDecode) == pcmFramesToDecode // If this fails, something bad has happened (it should never fail).
				}
				if result != DRFLAC_CRC_MISMATCH {
					return false
				}
				// CRC mismatch: pretend this frame never existed (falls
				// through to next_iteration).
			} else {
				// We started seeking mid-frame which means we need to skip
				// the frame decoding part.
				return drflac__seek_forward_by_pcm_frames(pFlac, pcmFramesToDecode) == pcmFramesToDecode
			}
		} else {
			// It's not in this frame. We need to seek past the frame, but
			// check if there was a CRC mismatch. If so, we pretend this frame
			// never existed and leave the running sample count untouched.
			if !isMidFrame {
				result := drflac__seek_to_next_flac_frame(pFlac)
				if result == DRFLAC_SUCCESS {
					runningPCMFrameCount += pcmFrameCountInThisFLACFrame
				} else if result != DRFLAC_CRC_MISMATCH {
					return false
				}
				// CRC mismatch: pretend this frame never existed (falls
				// through to next_iteration).
			} else {
				// We started seeking mid-frame which means we need to seek
				// by reading to the end of the frame instead of with
				// drflac__seek_to_next_flac_frame() which only works if the
				// decoder is sitting on the byte just after the frame
				// header.
				runningPCMFrameCount += uint64(pFlac.CurrentFLACFrame.PcmFramesRemaining)
				pFlac.CurrentFLACFrame.PcmFramesRemaining = 0
				isMidFrame = false
			}

			// If we are seeking to the end of the file and we've just hit
			// it, we're done.
			if pcmFrameIndex == pFlac.TotalPCMFrameCount && runningPCMFrameCount == pFlac.TotalPCMFrameCount {
				return true
			}
		}

		// next_iteration: grab the next frame in preparation for the next
		// iteration.
		if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
			return false
		}
	}
}

// ---------------------------------------------------------------------------
// Ogg encapsulation (dr_flac.h lines ~5618-7010)
// ---------------------------------------------------------------------------

// drflacOggPageHeader mirrors drflac_ogg_page_header.
type drflacOggPageHeader struct {
	capturePattern   [4]byte // Should be "OggS"
	structureVersion uint8   // Always 0.
	headerType       uint8
	granulePosition  uint64
	serialNumber     uint32
	sequenceNumber   uint32
	checksum         uint32
	segmentCount     uint8
	segmentTable     [255]uint8
}

// drflacOggMaxPageSize mirrors DRFLAC_OGG_MAX_PAGE_SIZE.
const drflacOggMaxPageSize = 65307

// drflacOggCapturePatternCRC32 mirrors DRFLAC_OGG_CAPTURE_PATTERN_CRC32
// (CRC-32 of "OggS"). Under NO_CRC the CRC is never validated, but the value
// is still threaded through the page-header reads 1:1.
const drflacOggCapturePatternCRC32 = uint32(1605413199)

type drflacOggCrcMismatchRecovery int

const (
	drflac_ogg_recover_on_crc_mismatch drflacOggCrcMismatchRecovery = 0
	drflac_ogg_fail_on_crc_mismatch    drflacOggCrcMismatchRecovery = 1
)

// drflac_ogg__is_capture_pattern mirrors drflac_ogg__is_capture_pattern.
func drflac_ogg__is_capture_pattern(pattern []byte) bool {
	return pattern[0] == 'O' && pattern[1] == 'g' && pattern[2] == 'g' && pattern[3] == 'S'
}

// drflac_ogg__get_page_header_size mirrors drflac_ogg__get_page_header_size.
func drflac_ogg__get_page_header_size(pHeader *drflacOggPageHeader) uint32 {
	return 27 + uint32(pHeader.segmentCount)
}

// drflac_ogg__get_page_body_size mirrors drflac_ogg__get_page_body_size.
func drflac_ogg__get_page_body_size(pHeader *drflacOggPageHeader) uint32 {
	pageBodySize := uint32(0)
	for i := 0; i < int(pHeader.segmentCount); i++ {
		pageBodySize += uint32(pHeader.segmentTable[i])
	}
	return pageBodySize
}

// drflac_ogg__read_page_header_after_capture_pattern mirrors
// drflac_ogg__read_page_header_after_capture_pattern.
func drflac_ogg__read_page_header_after_capture_pattern(onRead DrflacReadProc, pUserData any, pHeader *drflacOggPageHeader, pBytesRead *uint32, pCRC32 *uint32) DrflacResult {
	var data [23]byte

	if onRead(pUserData, data[:]) != 23 {
		return DRFLAC_END_OF_STREAM
	}
	*pBytesRead += 23

	// It's not actually used, but set the capture pattern to 'OggS' for
	// completeness.
	pHeader.capturePattern[0] = 'O'
	pHeader.capturePattern[1] = 'g'
	pHeader.capturePattern[2] = 'g'
	pHeader.capturePattern[3] = 'S'

	pHeader.structureVersion = data[0]
	pHeader.headerType = data[1]
	pHeader.granulePosition = binary.LittleEndian.Uint64(data[2:10])
	pHeader.serialNumber = binary.LittleEndian.Uint32(data[10:14])
	pHeader.sequenceNumber = binary.LittleEndian.Uint32(data[14:18])
	pHeader.checksum = binary.LittleEndian.Uint32(data[18:22])
	pHeader.segmentCount = data[22]

	// Calculate the CRC. Note that for the calculation the checksum part of
	// the page needs to be set to 0.
	data[18] = 0
	data[19] = 0
	data[20] = 0
	data[21] = 0

	for i := 0; i < 23; i++ {
		*pCRC32 = drflac_crc32_byte(*pCRC32, data[i])
	}

	if onRead(pUserData, pHeader.segmentTable[:pHeader.segmentCount]) != int(pHeader.segmentCount) {
		return DRFLAC_END_OF_STREAM
	}
	*pBytesRead += uint32(pHeader.segmentCount)

	for i := 0; i < int(pHeader.segmentCount); i++ {
		*pCRC32 = drflac_crc32_byte(*pCRC32, pHeader.segmentTable[i])
	}

	return DRFLAC_SUCCESS
}

// drflac_ogg__read_page_header mirrors drflac_ogg__read_page_header.
func drflac_ogg__read_page_header(onRead DrflacReadProc, pUserData any, pHeader *drflacOggPageHeader, pBytesRead *uint32, pCRC32 *uint32) DrflacResult {
	var id [4]byte

	*pBytesRead = 0

	if onRead(pUserData, id[:]) != 4 {
		return DRFLAC_END_OF_STREAM
	}
	*pBytesRead += 4

	// We need to read byte-by-byte until we find the OggS capture pattern.
	for {
		if drflac_ogg__is_capture_pattern(id[:]) {
			*pCRC32 = drflacOggCapturePatternCRC32

			result := drflac_ogg__read_page_header_after_capture_pattern(onRead, pUserData, pHeader, pBytesRead, pCRC32)
			if result == DRFLAC_SUCCESS {
				return DRFLAC_SUCCESS
			}
			if result == DRFLAC_CRC_MISMATCH {
				continue
			}
			return result
		}

		// The first 4 bytes did not equal the capture pattern. Read the next
		// byte and try again.
		id[0] = id[1]
		id[1] = id[2]
		id[2] = id[3]
		if onRead(pUserData, id[3:4]) != 1 {
			return DRFLAC_END_OF_STREAM
		}
		*pBytesRead++
	}
}

// drflacOggbs mirrors drflac_oggbs (oggbs = Ogg Bitstream).
type drflacOggbs struct {
	onRead               DrflacReadProc // The original onRead callback.
	onSeek               DrflacSeekProc // The original onSeek callback.
	pUserData            any            // The user data passed to onRead and onSeek.
	currentBytePos       uint64         // The position of the byte we are sitting on in the physical byte stream.
	firstBytePos         uint64         // The position of the first byte in the physical bitstream.
	serialNumber         uint32         // The serial number of the FLAC audio pages.
	bosPageHeader        drflacOggPageHeader
	currentPageHeader    drflacOggPageHeader
	bytesRemainingInPage uint32
	pageDataSize         uint32
	pageData             [drflacOggMaxPageSize]byte
}

// drflac_oggbs__read_physical mirrors drflac_oggbs__read_physical.
func drflac_oggbs__read_physical(oggbs *drflacOggbs, bufferOut []byte, bytesToRead int) int {
	bytesActuallyRead := oggbs.onRead(oggbs.pUserData, bufferOut[:bytesToRead])
	oggbs.currentBytePos += uint64(bytesActuallyRead)

	return bytesActuallyRead
}

// drflac_oggbs__seek_physical mirrors drflac_oggbs__seek_physical.
func drflac_oggbs__seek_physical(oggbs *drflacOggbs, offset uint64, origin DrflacSeekOrigin) bool {
	if origin == drflac_seek_origin_start {
		if offset <= 0x7FFFFFFF {
			if !oggbs.onSeek(oggbs.pUserData, int(offset), drflac_seek_origin_start) {
				return false
			}
			oggbs.currentBytePos = offset

			return true
		}

		if !oggbs.onSeek(oggbs.pUserData, 0x7FFFFFFF, drflac_seek_origin_start) {
			return false
		}
		oggbs.currentBytePos = offset

		return drflac_oggbs__seek_physical(oggbs, offset-0x7FFFFFFF, drflac_seek_origin_current)
	}

	for offset > 0x7FFFFFFF {
		if !oggbs.onSeek(oggbs.pUserData, 0x7FFFFFFF, drflac_seek_origin_current) {
			return false
		}
		oggbs.currentBytePos += 0x7FFFFFFF
		offset -= 0x7FFFFFFF
	}

	if !oggbs.onSeek(oggbs.pUserData, int(offset), drflac_seek_origin_current) { // Safe cast thanks to the loop above.
		return false
	}
	oggbs.currentBytePos += offset

	return true
}

// drflac_oggbs__goto_next_page mirrors drflac_oggbs__goto_next_page.
// NO_CRC: the page CRC-32 is never validated (the check is compiled out).
func drflac_oggbs__goto_next_page(oggbs *drflacOggbs, recoveryMethod drflacOggCrcMismatchRecovery) bool {
	var header drflacOggPageHeader
	for {
		crc32 := uint32(0)
		var bytesRead uint32

		if drflac_ogg__read_page_header(oggbs.onRead, oggbs.pUserData, &header, &bytesRead, &crc32) != DRFLAC_SUCCESS {
			return false
		}
		oggbs.currentBytePos += uint64(bytesRead)

		pageBodySize := drflac_ogg__get_page_body_size(&header)
		if pageBodySize > drflacOggMaxPageSize {
			continue // Invalid page size. Assume it's corrupted and just move to the next page.
		}

		if header.serialNumber != oggbs.serialNumber {
			// It's not a FLAC page. Skip it.
			if pageBodySize > 0 && !drflac_oggbs__seek_physical(oggbs, uint64(pageBodySize), drflac_seek_origin_current) {
				return false
			}
			continue
		}

		// We need to read the entire page and then do a CRC check on it. If
		// there's a CRC mismatch we need to skip this page.
		if drflac_oggbs__read_physical(oggbs, oggbs.pageData[:], int(pageBodySize)) != int(pageBodySize) {
			return false
		}
		oggbs.pageDataSize = pageBodySize

		// NO_CRC: the actualCRC32 computation and mismatch check are
		// compiled out.

		oggbs.currentPageHeader = header
		oggbs.bytesRemainingInPage = pageBodySize
		return true
	}
}

// drflac__on_read_ogg mirrors drflac__on_read_ogg.
func drflac__on_read_ogg(pUserData any, bufferOut []byte) int {
	oggbs := pUserData.(*drflacOggbs)
	pRunningBufferOut := bufferOut
	bytesRead := 0
	bytesToRead := len(bufferOut)

	// Reading is done page-by-page. If we've run out of bytes in the page we
	// need to move to the next one.
	for bytesRead < bytesToRead {
		bytesRemainingToRead := bytesToRead - bytesRead

		if int(oggbs.bytesRemainingInPage) >= bytesRemainingToRead {
			copy(pRunningBufferOut, oggbs.pageData[int(oggbs.pageDataSize)-int(oggbs.bytesRemainingInPage):][:bytesRemainingToRead])
			bytesRead += bytesRemainingToRead
			oggbs.bytesRemainingInPage -= uint32(bytesRemainingToRead)
			break
		}

		// If we get here it means some of the requested data is contained in
		// the next pages.
		if oggbs.bytesRemainingInPage > 0 {
			copy(pRunningBufferOut, oggbs.pageData[int(oggbs.pageDataSize)-int(oggbs.bytesRemainingInPage):][:int(oggbs.bytesRemainingInPage)])
			bytesRead += int(oggbs.bytesRemainingInPage)
			pRunningBufferOut = pRunningBufferOut[oggbs.bytesRemainingInPage:]
			oggbs.bytesRemainingInPage = 0
		}

		if !drflac_oggbs__goto_next_page(oggbs, drflac_ogg_recover_on_crc_mismatch) {
			break // Failed to go to the next page. Might have simply hit the end of the stream.
		}
	}

	return bytesRead
}

// drflac__on_seek_ogg mirrors drflac__on_seek_ogg.
func drflac__on_seek_ogg(pUserData any, offset int, origin DrflacSeekOrigin) bool {
	oggbs := pUserData.(*drflacOggbs)
	bytesSeeked := 0

	// Seeking is always forward which makes things a lot simpler.
	if origin == drflac_seek_origin_start {
		if !drflac_oggbs__seek_physical(oggbs, oggbs.firstBytePos, drflac_seek_origin_start) {
			return false
		}

		if !drflac_oggbs__goto_next_page(oggbs, drflac_ogg_fail_on_crc_mismatch) {
			return false
		}

		return drflac__on_seek_ogg(pUserData, offset, drflac_seek_origin_current)
	}

	for bytesSeeked < offset {
		bytesRemainingToSeek := offset - bytesSeeked

		if int(oggbs.bytesRemainingInPage) >= bytesRemainingToSeek {
			oggbs.bytesRemainingInPage -= uint32(bytesRemainingToSeek)
			break
		}

		// If we get here it means some of the requested data is contained in
		// the next pages.
		if oggbs.bytesRemainingInPage > 0 {
			bytesSeeked += int(oggbs.bytesRemainingInPage)
			oggbs.bytesRemainingInPage = 0
		}

		if !drflac_oggbs__goto_next_page(oggbs, drflac_ogg_fail_on_crc_mismatch) {
			// Failed to go to the next page. We either hit the end of the
			// stream or had a CRC mismatch.
			return false
		}
	}

	return true
}

// drflac_ogg__seek_to_pcm_frame mirrors drflac_ogg__seek_to_pcm_frame.
func drflac_ogg__seek_to_pcm_frame(pFlac *Drflac, pcmFrameIndex uint64) bool {
	oggbs := pFlac._oggbs

	originalBytePos := oggbs.currentBytePos // For recovery. Points to the OggS identifier.

	// First seek to the first frame.
	if !drflac__seek_to_byte(&pFlac.bs, pFlac.FirstFLACFramePosInBytes) {
		return false
	}
	oggbs.bytesRemainingInPage = 0

	runningGranulePosition := uint64(0)
	runningFrameBytePos := uint64(0)
	for {
		if !drflac_oggbs__goto_next_page(oggbs, drflac_ogg_recover_on_crc_mismatch) {
			drflac_oggbs__seek_physical(oggbs, originalBytePos, drflac_seek_origin_start)
			return false // Never did find that sample...
		}

		runningFrameBytePos = oggbs.currentBytePos - uint64(drflac_ogg__get_page_header_size(&oggbs.currentPageHeader)) - uint64(oggbs.pageDataSize)
		if oggbs.currentPageHeader.granulePosition >= pcmFrameIndex {
			// The sample is somewhere in the previous page.
			break
		}

		// At this point we know the sample is not in the previous page. It
		// could possibly be in this page. For simplicity we disregard any
		// pages that do not begin a fresh packet.
		if oggbs.currentPageHeader.headerType&0x01 == 0 { // Is it a fresh page?
			if oggbs.currentPageHeader.segmentTable[0] >= 2 {
				firstBytesInPage0 := oggbs.pageData[0]
				firstBytesInPage1 := oggbs.pageData[1]

				if firstBytesInPage0 == 0xFF && (firstBytesInPage1&0xFC) == 0xF8 { // Does the page begin with a frame's sync code?
					runningGranulePosition = oggbs.currentPageHeader.granulePosition
				}

				continue
			}
		}
	}

	// We found the page that is closest to the sample, so now we need to
	// find it. The first thing to do is seek to the start of that page. In
	// the loop above we checked that it was a fresh page which means this
	// page is also the start of a new frame.
	if !drflac_oggbs__seek_physical(oggbs, runningFrameBytePos, drflac_seek_origin_start) {
		return false
	}
	if !drflac_oggbs__goto_next_page(oggbs, drflac_ogg_recover_on_crc_mismatch) {
		return false
	}

	// At this point we'll be sitting on the first byte of the frame header
	// of the first frame in the page. We just keep looping over these frames
	// until we find the one containing the sample we're after.
	runningPCMFrameCount := runningGranulePosition
	for {
		var firstPCMFrameInFLACFrame uint64
		var lastPCMFrameInFLACFrame uint64

		if !drflac__read_next_flac_frame_header(&pFlac.bs, pFlac.BitsPerSample, &pFlac.CurrentFLACFrame.Header) {
			return false
		}

		drflac__get_pcm_frame_range_of_current_flac_frame(pFlac, &firstPCMFrameInFLACFrame, &lastPCMFrameInFLACFrame)

		pcmFrameCountInThisFrame := (lastPCMFrameInFLACFrame - firstPCMFrameInFLACFrame) + 1

		// If we are seeking to the end of the file and we've just hit it,
		// we're done.
		if pcmFrameIndex == pFlac.TotalPCMFrameCount && (runningPCMFrameCount+pcmFrameCountInThisFrame) == pFlac.TotalPCMFrameCount {
			result := drflac__decode_flac_frame(pFlac)
			if result == DRFLAC_SUCCESS {
				pFlac.CurrentPCMFrame = pcmFrameIndex
				pFlac.CurrentFLACFrame.PcmFramesRemaining = 0
				return true
			}
			return false
		}

		if pcmFrameIndex < (runningPCMFrameCount + pcmFrameCountInThisFrame) {
			// The sample should be in this FLAC frame. We need to fully
			// decode it, however if it's an invalid frame (a CRC mismatch),
			// we need to pretend it never existed and keep iterating.
			result := drflac__decode_flac_frame(pFlac)
			if result == DRFLAC_SUCCESS {
				// The frame is valid. We just need to skip over some samples
				// to ensure it's sample-exact.
				pcmFramesToDecode := uint64(pcmFrameIndex - runningPCMFrameCount) // Safe cast: max 65535 samples per frame.
				if pcmFramesToDecode == 0 {
					return true
				}

				pFlac.CurrentPCMFrame = runningPCMFrameCount

				return drflac__seek_forward_by_pcm_frames(pFlac, pcmFramesToDecode) == pcmFramesToDecode
			}
			if result != DRFLAC_CRC_MISMATCH {
				return false
			}
			// CRC mismatch: pretend this frame never existed.
		} else {
			// It's not in this frame. We need to seek past the frame, but
			// check if there was a CRC mismatch. If so, we pretend this frame
			// never existed and leave the running sample count untouched.
			result := drflac__seek_to_next_flac_frame(pFlac)
			if result == DRFLAC_SUCCESS {
				runningPCMFrameCount += pcmFrameCountInThisFrame
			} else if result != DRFLAC_CRC_MISMATCH {
				return false
			}
			// CRC mismatch: pretend this frame never existed.
		}
	}
}
