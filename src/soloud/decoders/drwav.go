package decoders

// drwav.go corresponds to src/audiosource/wav/dr_wav.h (dr_wav v0.11.4,
// 2020-01-29) from the SoLoud 20200207 snapshot, ported 1:1 per Phase 6 of
// the port plan (kaiju/publishing/steam_sdk/tools/goldmaster/disk_assets/
// resources/soloud_go_port_plan.md §3.8-3.9).
//
// Deviations from the C source (all deliberate, per the locked plan):
//   - DR_WAV_NO_STDIO: the stdio section (drwav_fopen, drwav_init_file*,
//     drwav__on_read_stdio, ...) has no FILE* to wrap. Instead the decoders
//     take the File interface directly (plan §3.8), replacing the
//     soloud_file_hack shim; DrwavInitFile/DrwavInitFileEx install
//     read/seek procs over a File. The C init_file takes ownership of the
//     FILE* and fcloses it in drwav_uninit; the Go port keeps that rule via
//     an optional Close() on the owned File.
//   - DRWAV_MALLOC/REALLOC/FREE and drwav_allocation_callbacks are dropped:
//     Go GC allocates. drwav__malloc_from_callbacks and friends have no
//     counterpart; the open_and_read_* helpers use make(). DrwavFree is
//     kept as a documented no-op for call-site parity.
//   - drwav__is_little_endian() is the constant true: every GOOS the port
//     targets (windows/linux/darwin/js) is little-endian. The big-endian
//     code paths are still ported verbatim and reachable through the
//     explicit _be APIs.
//   - size_t is Go int (64-bit assumption, same as the x86-64 oracle);
//     DRWAV_SIZE_MAX is ^uint64(0) accordingly.
//   - DRWAV_ASSERT is the Phase 3 convention: internal invariants are
//     comments; the two "unsupported format" assert(DRWAV_FALSE) sites
//     panic with a clear message instead of corrupting memory as C release
//     builds would.
//   - The s16/f32 fast paths (raw PCM 16 / IEEE f32) read raw little-endian
//     bytes into a stack staging buffer and reassemble values explicitly
//     instead of type-punning through the onRead memcpy; values are
//     bit-identical, proven by the committed fixture replay.
//
// Naming: public C functions drwav_x_y map to exported DrwavXY; internal
// statics keep their verbatim drwav__underscore names (legal Go
// identifiers). All integer PCM math keeps explicit C widths; sample
// conversions keep float32/float64 exactly as written (bit-exactness with
// the C++ oracle depends on it).

import (
	"encoding/binary"
	"math"
	"os"
)

// ---------------------------------------------------------------------------
// Types and constants (dr_wav.h lines ~283-380)
// ---------------------------------------------------------------------------

type DrwavResult = int32

const (
	DRWAV_SUCCESS           DrwavResult = 0
	DRWAV_ERROR             DrwavResult = -1
	DRWAV_INVALID_ARGS      DrwavResult = -2
	DRWAV_INVALID_OPERATION DrwavResult = -3
	DRWAV_INVALID_FILE      DrwavResult = -100
	DRWAV_EOF               DrwavResult = -101
)

// Common data formats.
const (
	DR_WAVE_FORMAT_PCM        uint16 = 0x1
	DR_WAVE_FORMAT_ADPCM      uint16 = 0x2
	DR_WAVE_FORMAT_IEEE_FLOAT uint16 = 0x3
	DR_WAVE_FORMAT_ALAW       uint16 = 0x6
	DR_WAVE_FORMAT_MULAW      uint16 = 0x7
	DR_WAVE_FORMAT_DVI_ADPCM  uint16 = 0x11
	DR_WAVE_FORMAT_EXTENSIBLE uint16 = 0xFFFE
)

// Constants.
const DRWAV_MAX_SMPL_LOOPS = 1

// Flags to pass into DrwavInitEx, etc.
const DRWAV_SEQUENTIAL uint32 = 0x00000001

// Validation limits (dr_wav.h implementation section).
const (
	DRWAV_MAX_SAMPLE_RATE     = 384000
	DRWAV_MAX_CHANNELS        = 256
	DRWAV_MAX_BITS_PER_SAMPLE = 64
)

// DRWAV_SIZE_MAX is SIZE_MAX on the 64-bit oracle build.
const drwavSizeMax = uint64(^uint64(0))

type DrwavSeekOrigin int

const (
	drwav_seek_origin_start   DrwavSeekOrigin = 0
	drwav_seek_origin_current DrwavSeekOrigin = 1
)

type DrwavContainer int

const (
	drwav_container_riff DrwavContainer = 0
	drwav_container_w64  DrwavContainer = 1
)

// DrwavChunkHeader mirrors drwav_chunk_header. The C fourcc/guid union is a
// 16-byte array; RIFF users treat the first 4 bytes as the fourcc.
type DrwavChunkHeader struct {
	// Id holds id.fourcc[0..3] (RIFF) or id.guid[0..15] (W64).
	Id [16]byte
	// The size in bytes of the chunk.
	SizeInBytes uint64
	// RIFF = 2 byte alignment. W64 = 8 byte alignment.
	PaddingSize uint32
}

// DrwavReadProc mirrors drwav_read_proc: returns the number of bytes
// actually read (less than len(pBufferOut) indicates end of stream).
type DrwavReadProc func(pUserData any, pBufferOut []byte) int

// DrwavWriteProc mirrors drwav_write_proc: returns the number of bytes
// actually written.
type DrwavWriteProc func(pUserData any, pData []byte) int

// DrwavSeekProc mirrors drwav_seek_proc. The offset is never negative in
// practice but is signed exactly as in C.
type DrwavSeekProc func(pUserData any, offset int, origin DrwavSeekOrigin) bool

// DrwavChunkProc mirrors drwav_chunk_proc: returns the number of bytes read
// plus seeked (0 to skip the chunk).
type DrwavChunkProc func(pChunkUserData any, onRead DrwavReadProc, onSeek DrwavSeekProc, pReadSeekUserData any, pChunkHeader *DrwavChunkHeader) uint64

// File is the decoders-local stand-in for the SoLoud::File abstract class
// (soloud_file.h). Go interfaces are structural, so *soloud.DiskFile and
// *soloud.MemoryFile satisfy it without an import (which would cycle —
// package soloud imports this package from Phase 7).
type File interface {
	Eof() int
	Read(aDst []byte) uint32
	Length() uint32
	Seek(aOffset int)
	Pos() uint32
	GetFilePtr() *os.File
	GetMemPtr() []byte
}

// drwavMemoryStream mirrors drwav__memory_stream. size_t is int (64-bit).
type drwavMemoryStream struct {
	data           []byte
	dataSize       int
	currentReadPos int
}

// drwavMemoryStreamWrite mirrors drwav__memory_stream_write.
type drwavMemoryStreamWrite struct {
	ppData          *[]byte
	pDataSize       *int
	dataSize        int
	dataCapacity    int
	currentWritePos int
}

// DrwavDataFormat mirrors drwav_data_format.
type DrwavDataFormat struct {
	Container     DrwavContainer // drwav_container_riff or drwav_container_w64
	Format        uint32         // DR_WAVE_FORMAT_*
	Channels      uint32
	SampleRate    uint32
	BitsPerSample uint32
}

// DrwavFmt mirrors drwav_fmt.
type DrwavFmt struct {
	FormatTag          uint16
	Channels           uint16
	SampleRate         uint32
	AvgBytesPerSec     uint32
	BlockAlign         uint16
	BitsPerSample      uint16
	ExtendedSize       uint16
	ValidBitsPerSample uint16
	ChannelMask        uint32
	SubFormat          [16]byte
}

// DrwavSmplLoop mirrors drwav_smpl_loop.
type DrwavSmplLoop struct {
	CuePointId uint32
	Type       uint32
	Start      uint32
	End        uint32
	Fraction   uint32
	PlayCount  uint32
}

// DrwavSmpl mirrors drwav_smpl.
type DrwavSmpl struct {
	Manufacturer      uint32
	Product           uint32
	SamplePeriod      uint32
	MidiUnityNotes    uint32
	MidiPitchFraction uint32
	SmpteFormat       uint32
	SmpteOffset       uint32
	NumSampleLoops    uint32
	SamplerData       uint32
	Loops             [DRWAV_MAX_SMPL_LOOPS]DrwavSmplLoop
}

// drwavCompressed mirrors the anonymous "compressed" struct.
type drwavCompressed struct {
	// ICurrentPCMFrame is the index of the next PCM frame that will be read
	// by the drwav_read_* functions.
	iCurrentPCMFrame uint64
}

// drwavMsadpcm mirrors the anonymous "msadpcm" struct.
type drwavMsadpcm struct {
	bytesRemainingInBlock uint32
	predictor             [2]uint16
	delta                 [2]int32
	cachedFrames          [4]int32
	cachedFrameCount      uint32
	prevFrames            [2][2]int32
}

// drwavIma mirrors the anonymous "ima" struct.
type drwavIma struct {
	bytesRemainingInBlock uint32
	predictor             [2]int32
	stepIndex             [2]int32
	cachedFrames          [16]int32
	cachedFrameCount      uint32
}

// DrWav mirrors the drwav struct, field for field in the same order.
type DrWav struct {
	// A pointer to the function to call when more data is needed.
	onRead DrwavReadProc
	// A pointer to the function to call when data needs to be written. Only
	// used when the DrWav object is opened in write mode.
	onWrite DrwavWriteProc
	// A pointer to the function to call when the wav file needs to be seeked.
	onSeek DrwavSeekProc
	// The user data to pass to callbacks.
	pUserData any

	// Whether the WAV file is formatted as a standard RIFF file or W64.
	container DrwavContainer

	// Structure containing format information exactly as specified by the
	// wav file.
	fmt DrwavFmt

	// The sample rate. Will be set to something like 44100.
	sampleRate uint32
	// The number of channels. 1 for monaural streams, 2 for stereo, etc.
	channels uint16
	// The bits per sample. Something like 16, 24, etc.
	bitsPerSample uint16
	// Equal to fmt.formatTag, or the value specified by fmt.subFormat if
	// fmt.formatTag is equal to 65534 (WAVE_FORMAT_EXTENSIBLE).
	translatedFormatTag uint16
	// The total number of PCM frames making up the audio data.
	totalPCMFrameCount uint64

	// The size in bytes of the data chunk.
	dataChunkDataSize uint64
	// The position in the stream of the first byte of the data chunk (used
	// for seeking).
	dataChunkDataPos uint64
	// The number of bytes remaining in the data chunk.
	bytesRemaining uint64

	// Only used in sequential write mode: the desired size of the "data"
	// chunk at initialization time. Used for validation.
	dataChunkDataSizeTargetWrite uint64
	// Keeps track of whether or not the wav writer was initialized in
	// sequential mode.
	isSequentialWrite bool

	// smpl chunk.
	smpl DrwavSmpl

	// A hack to avoid a DRWAV_MALLOC() when opening a decoder with
	// drwav_init_memory() — kept 1:1.
	memoryStream drwavMemoryStream
	// Only used for writers opened with the memory write init.
	memoryStreamWrite drwavMemoryStreamWrite

	// Generic data for compressed formats, shared across all block-compressed
	// formats.
	compressed drwavCompressed
	// Microsoft ADPCM specific data.
	msadpcm drwavMsadpcm
	// IMA ADPCM specific data.
	ima drwavIma

	// Go-only: the File owned by DrwavInitFile (the C init_file takes
	// ownership of the FILE* and fcloses it in drwav_uninit).
	fileOwner File
}

// ---------------------------------------------------------------------------
// Small helpers (dr_wav.h implementation section)
// ---------------------------------------------------------------------------

// drwav__guid_equal mirrors drwav__guid_equal.
func drwav__guid_equal(a []byte, b []byte) bool {
	for i := 0; i < 16; i += 1 {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// drwav__fourcc_equal mirrors drwav__fourcc_equal.
func drwav__fourcc_equal(a []byte, b string) bool {
	return a[0] == b[0] && a[1] == b[1] && a[2] == b[2] && a[3] == b[3]
}

// drwav__is_little_endian is the constant true: every GOOS the port targets
// is little-endian. The BE paths below remain reachable via the explicit
// _be APIs.
func drwav__is_little_endian() bool { return true }

func drwav__bytes_to_u16(data []byte) uint16 {
	return uint16(data[0])<<0 | uint16(data[1])<<8
}

func drwav__bytes_to_s16(data []byte) int16 {
	return int16(drwav__bytes_to_u16(data))
}

func drwav__bytes_to_u32(data []byte) uint32 {
	return uint32(data[0])<<0 | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24
}

func drwav__bytes_to_u64(data []byte) uint64 {
	return uint64(data[0])<<0 | uint64(data[1])<<8 | uint64(data[2])<<16 | uint64(data[3])<<24 |
		uint64(data[4])<<32 | uint64(data[5])<<40 | uint64(data[6])<<48 | uint64(data[7])<<56
}

func drwav__bytes_to_guid(data []byte, guid []byte) {
	copy(guid[:16], data[:16])
}

func drwav__bswap16(n uint16) uint16 {
	return n&0xFF00>>8 | n&0x00FF<<8
}

func drwav__bswap32(n uint32) uint32 {
	return n&0xFF000000>>24 | n&0x00FF0000>>8 | n&0x0000FF00<<8 | n&0x000000FF<<24
}

func drwav__bswap64(n uint64) uint64 {
	return n&0xFF00000000000000>>56 | n&0x00FF000000000000>>40 | n&0x0000FF0000000000>>24 |
		n&0x000000FF00000000>>8 | n&0x00000000FF000000<<8 | n&0x0000000000FF0000<<24 |
		n&0x000000000000FF00<<40 | n&0x00000000000000FF<<56
}

func drwav__bswap_s16(n int16) int16 { return int16(drwav__bswap16(uint16(n))) }

func drwav__bswap_samples_s16(pSamples []int16, sampleCount uint64) {
	var iSample uint64
	for iSample = 0; iSample < sampleCount; iSample += 1 {
		pSamples[iSample] = drwav__bswap_s16(pSamples[iSample])
	}
}

func drwav__bswap_s24(p []byte) {
	t := p[0]
	p[0] = p[2]
	p[2] = t
}

func drwav__bswap_samples_s24(pSamples []byte, sampleCount uint64) {
	var iSample uint64
	for iSample = 0; iSample < sampleCount; iSample += 1 {
		pSample := pSamples[iSample*3:]
		drwav__bswap_s24(pSample)
	}
}

func drwav__bswap_s32(n int32) int32 { return int32(drwav__bswap32(uint32(n))) }

func drwav__bswap_samples_s32(pSamples []int32, sampleCount uint64) {
	var iSample uint64
	for iSample = 0; iSample < sampleCount; iSample += 1 {
		pSamples[iSample] = drwav__bswap_s32(pSamples[iSample])
	}
}

func drwav__bswap_f32(n float32) float32 {
	return math.Float32frombits(drwav__bswap32(math.Float32bits(n)))
}

func drwav__bswap_samples_f32(pSamples []float32, sampleCount uint64) {
	var iSample uint64
	for iSample = 0; iSample < sampleCount; iSample += 1 {
		pSamples[iSample] = drwav__bswap_f32(pSamples[iSample])
	}
}

func drwav__bswap_f64(n float64) float64 {
	return math.Float64frombits(drwav__bswap64(math.Float64bits(n)))
}

func drwav__bswap_samples_f64(pSamples []float64, sampleCount uint64) {
	var iSample uint64
	for iSample = 0; iSample < sampleCount; iSample += 1 {
		pSamples[iSample] = drwav__bswap_f64(pSamples[iSample])
	}
}

// drwav__bswap_samples_pcm mirrors drwav__bswap_samples_pcm. Assumes integer
// PCM; floating point PCM is done in drwav__bswap_samples_ieee.
func drwav__bswap_samples_pcm(pSamples []byte, sampleCount uint64, bytesPerSample uint32) {
	switch bytesPerSample {
	case 2: // s16, s12 (loosely packed)
		// (drwav_int16*)pSamples
		drwav__bswap_samples_s16(byteSliceAsInt16(pSamples), sampleCount)
	case 3: // s24
		drwav__bswap_samples_s24(pSamples, sampleCount)
	case 4: // s32
		drwav__bswap_samples_s32(byteSliceAsInt32(pSamples), sampleCount)
	default:
		// Unsupported format.
		panic("dr_wav: unsupported integer PCM sample size for byte swapping")
	}
}

// drwav__bswap_samples_ieee mirrors drwav__bswap_samples_ieee. The f16 case
// is "#if 0" in C (contributions welcome) and stays absent.
func drwav__bswap_samples_ieee(pSamples []byte, sampleCount uint64, bytesPerSample uint32) {
	switch bytesPerSample {
	case 4: // f32
		drwav__bswap_samples_f32(byteSliceAsFloat32(pSamples), sampleCount)
	case 8: // f64
		drwav__bswap_samples_f64(byteSliceAsFloat64(pSamples), sampleCount)
	default:
		panic("dr_wav: unsupported IEEE PCM sample size for byte swapping")
	}
}

func drwav__bswap_samples(pSamples []byte, sampleCount uint64, bytesPerSample uint32, format uint16) {
	switch format {
	case DR_WAVE_FORMAT_PCM:
		drwav__bswap_samples_pcm(pSamples, sampleCount, bytesPerSample)
	case DR_WAVE_FORMAT_IEEE_FLOAT:
		drwav__bswap_samples_ieee(pSamples, sampleCount, bytesPerSample)
	case DR_WAVE_FORMAT_ALAW, DR_WAVE_FORMAT_MULAW:
		drwav__bswap_samples_s16(byteSliceAsInt16(pSamples), sampleCount)
	case DR_WAVE_FORMAT_ADPCM, DR_WAVE_FORMAT_DVI_ADPCM:
		fallthrough
	default:
		panic("dr_wav: unsupported format for byte swapping")
	}
}

// byteSliceAsInt16 and friends are the documented alignment-free buffer
// helpers: they reinterpret a byte slice as a wider sample slice without
// unsafe, at the cost of one allocation. They are only used by the
// big-endian code paths, which nothing in the port exercises on the
// little-endian targets (see drwav__is_little_endian above).
func byteSliceAsInt16(b []byte) []int16 {
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return out
}

func byteSliceAsInt32(b []byte) []int32 {
	out := make([]int32, len(b)/4)
	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

func byteSliceAsFloat32(b []byte) []float32 {
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

func byteSliceAsFloat64(b []byte) []float64 {
	out := make([]float64, len(b)/8)
	for i := range out {
		out[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[i*8:]))
	}
	return out
}

// DrwavFree mirrors drwav_free. Memory is GC-managed in Go; this exists for
// call-site parity and does nothing.
func DrwavFree(p any) {
	_ = p
}

func drwav__is_compressed_format_tag(formatTag uint16) bool {
	return formatTag == DR_WAVE_FORMAT_ADPCM || formatTag == DR_WAVE_FORMAT_DVI_ADPCM
}

func drwav__chunk_padding_size_riff(chunkSize uint64) uint32 {
	return uint32(chunkSize % 2)
}

func drwav__chunk_padding_size_w64(chunkSize uint64) uint32 {
	return uint32(chunkSize % 8)
}

// ---------------------------------------------------------------------------
// Chunk headers, seeking, fmt (dr_wav.h ~1524-1762)
// ---------------------------------------------------------------------------

func drwav__read_chunk_header(onRead DrwavReadProc, pUserData any, container DrwavContainer, pRunningBytesReadOut *uint64, pHeaderOut *DrwavChunkHeader) DrwavResult {
	if container == drwav_container_riff {
		var sizeInBytes [4]byte
		if onRead(pUserData, pHeaderOut.Id[:4]) != 4 {
			return DRWAV_EOF
		}
		if onRead(pUserData, sizeInBytes[:]) != 4 {
			return DRWAV_INVALID_FILE
		}
		pHeaderOut.SizeInBytes = uint64(drwav__bytes_to_u32(sizeInBytes[:]))
		pHeaderOut.PaddingSize = drwav__chunk_padding_size_riff(pHeaderOut.SizeInBytes)
		*pRunningBytesReadOut += 8
	} else {
		var sizeInBytes [8]byte
		if onRead(pUserData, pHeaderOut.Id[:16]) != 16 {
			return DRWAV_EOF
		}
		if onRead(pUserData, sizeInBytes[:]) != 8 {
			return DRWAV_INVALID_FILE
		}
		// Subtract 24 because w64 includes the size of the header.
		pHeaderOut.SizeInBytes = drwav__bytes_to_u64(sizeInBytes[:]) - 24
		pHeaderOut.PaddingSize = drwav__chunk_padding_size_w64(pHeaderOut.SizeInBytes)
		*pRunningBytesReadOut += 24
	}
	return DRWAV_SUCCESS
}

func drwav__seek_forward(onSeek DrwavSeekProc, offset uint64, pUserData any) bool {
	bytesRemainingToSeek := offset
	for bytesRemainingToSeek > 0 {
		if bytesRemainingToSeek > 0x7FFFFFFF {
			if !onSeek(pUserData, 0x7FFFFFFF, drwav_seek_origin_current) {
				return false
			}
			bytesRemainingToSeek -= 0x7FFFFFFF
		} else {
			if !onSeek(pUserData, int(bytesRemainingToSeek), drwav_seek_origin_current) {
				return false
			}
			bytesRemainingToSeek = 0
		}
	}
	return true
}

func drwav__seek_from_start(onSeek DrwavSeekProc, offset uint64, pUserData any) bool {
	if offset <= 0x7FFFFFFF {
		return onSeek(pUserData, int(offset), drwav_seek_origin_start)
	}

	// Larger than 32-bit seek.
	if !onSeek(pUserData, 0x7FFFFFFF, drwav_seek_origin_start) {
		return false
	}
	offset -= 0x7FFFFFFF

	for {
		if offset <= 0x7FFFFFFF {
			return onSeek(pUserData, int(offset), drwav_seek_origin_current)
		}
		if !onSeek(pUserData, 0x7FFFFFFF, drwav_seek_origin_current) {
			return false
		}
		offset -= 0x7FFFFFFF
	}
}

func drwav__read_fmt(onRead DrwavReadProc, onSeek DrwavSeekProc, pUserData any, container DrwavContainer, pRunningBytesReadOut *uint64, fmtOut *DrwavFmt) bool {
	var header DrwavChunkHeader
	var fmt [16]byte

	if drwav__read_chunk_header(onRead, pUserData, container, pRunningBytesReadOut, &header) != DRWAV_SUCCESS {
		return false
	}

	// Skip non-fmt chunks.
	for (container == drwav_container_riff && !drwav__fourcc_equal(header.Id[:], "fmt ")) ||
		(container == drwav_container_w64 && !drwav__guid_equal(header.Id[:], drwavGUID_W64_FMT[:])) {
		if !drwav__seek_forward(onSeek, header.SizeInBytes+uint64(header.PaddingSize), pUserData) {
			return false
		}
		*pRunningBytesReadOut += header.SizeInBytes + uint64(header.PaddingSize)

		// Try the next header.
		if drwav__read_chunk_header(onRead, pUserData, container, pRunningBytesReadOut, &header) != DRWAV_SUCCESS {
			return false
		}
	}

	// Validation.
	if container == drwav_container_riff {
		if !drwav__fourcc_equal(header.Id[:], "fmt ") {
			return false
		}
	} else {
		if !drwav__guid_equal(header.Id[:], drwavGUID_W64_FMT[:]) {
			return false
		}
	}

	if onRead(pUserData, fmt[:]) != len(fmt) {
		return false
	}
	*pRunningBytesReadOut += uint64(len(fmt))

	fmtOut.FormatTag = drwav__bytes_to_u16(fmt[0:])
	fmtOut.Channels = drwav__bytes_to_u16(fmt[2:])
	fmtOut.SampleRate = drwav__bytes_to_u32(fmt[4:])
	fmtOut.AvgBytesPerSec = drwav__bytes_to_u32(fmt[8:])
	fmtOut.BlockAlign = drwav__bytes_to_u16(fmt[12:])
	fmtOut.BitsPerSample = drwav__bytes_to_u16(fmt[14:])

	fmtOut.ExtendedSize = 0
	fmtOut.ValidBitsPerSample = 0
	fmtOut.ChannelMask = 0
	for i := range fmtOut.SubFormat {
		fmtOut.SubFormat[i] = 0
	}

	if header.SizeInBytes > 16 {
		var fmt_cbSize [2]byte
		bytesReadSoFar := 0

		if onRead(pUserData, fmt_cbSize[:]) != len(fmt_cbSize) {
			return false // Expecting more data.
		}
		*pRunningBytesReadOut += uint64(len(fmt_cbSize))

		bytesReadSoFar = 18

		fmtOut.ExtendedSize = drwav__bytes_to_u16(fmt_cbSize[:])
		if fmtOut.ExtendedSize > 0 {
			// Simple validation.
			if fmtOut.FormatTag == DR_WAVE_FORMAT_EXTENSIBLE {
				if fmtOut.ExtendedSize != 22 {
					return false
				}
			}

			if fmtOut.FormatTag == DR_WAVE_FORMAT_EXTENSIBLE {
				var fmtext [22]byte
				if onRead(pUserData, fmtext[:]) != int(fmtOut.ExtendedSize) {
					return false // Expecting more data.
				}

				fmtOut.ValidBitsPerSample = drwav__bytes_to_u16(fmtext[0:])
				fmtOut.ChannelMask = drwav__bytes_to_u32(fmtext[2:])
				drwav__bytes_to_guid(fmtext[6:], fmtOut.SubFormat[:])
			} else {
				if !onSeek(pUserData, int(fmtOut.ExtendedSize), drwav_seek_origin_current) {
					return false
				}
			}
			*pRunningBytesReadOut += uint64(fmtOut.ExtendedSize)

			bytesReadSoFar += int(fmtOut.ExtendedSize)
		}

		// Seek past any leftover bytes. For w64 the leftover will be defined
		// based on the chunk size.
		if !onSeek(pUserData, int(header.SizeInBytes)-bytesReadSoFar, drwav_seek_origin_current) {
			return false
		}
		*pRunningBytesReadOut += header.SizeInBytes - uint64(bytesReadSoFar)
	}

	if header.PaddingSize > 0 {
		if !onSeek(pUserData, int(header.PaddingSize), drwav_seek_origin_current) {
			return false
		}
		*pRunningBytesReadOut += uint64(header.PaddingSize)
	}

	return true
}

func drwav__on_read(onRead DrwavReadProc, pUserData any, pBufferOut []byte, bytesToRead int, pCursor *uint64) int {
	bytesRead := onRead(pUserData, pBufferOut[:bytesToRead])
	*pCursor += uint64(bytesRead)
	return bytesRead
}

func drwav__on_seek(onSeek DrwavSeekProc, pUserData any, offset int, origin DrwavSeekOrigin, pCursor *uint64) bool {
	if !onSeek(pUserData, offset, origin) {
		return false
	}
	if origin == drwav_seek_origin_start {
		*pCursor = uint64(offset)
	} else {
		*pCursor += uint64(offset)
	}
	return true
}

// ---------------------------------------------------------------------------
// W64 GUIDs
// ---------------------------------------------------------------------------

var drwavGUID_W64_RIFF = [16]byte{0x72, 0x69, 0x66, 0x66, 0x2E, 0x91, 0xCF, 0x11, 0xA5, 0xD6, 0x28, 0xDB, 0x04, 0xC1, 0x00, 0x00} /* 66666972-912E-11CF-A5D6-28DB04C10000 */
var drwavGUID_W64_WAVE = [16]byte{0x77, 0x61, 0x76, 0x65, 0xF3, 0xAC, 0xD3, 0x11, 0x8C, 0xD1, 0x00, 0xC0, 0x4F, 0x8E, 0xDB, 0x8A} /* 65766177-ACF3-11D3-8CD1-00C04F8EDB8A */
var drwavGUID_W64_JUNK = [16]byte{0x6A, 0x75, 0x6E, 0x6B, 0xF3, 0xAC, 0xD3, 0x11, 0x8C, 0xD1, 0x00, 0xC0, 0x4F, 0x8E, 0xDB, 0x8A} /* 6B6E756A-ACF3-11D3-8CD1-00C04F8EDB8A */
var drwavGUID_W64_FMT = [16]byte{0x66, 0x6D, 0x74, 0x20, 0xF3, 0xAC, 0xD3, 0x11, 0x8C, 0xD1, 0x00, 0xC0, 0x4F, 0x8E, 0xDB, 0x8A}  /* 20746D66-ACF3-11D3-8CD1-00C04F8EDB8A */
var drwavGUID_W64_FACT = [16]byte{0x66, 0x61, 0x63, 0x74, 0xF3, 0xAC, 0xD3, 0x11, 0x8C, 0xD1, 0x00, 0xC0, 0x4F, 0x8E, 0xDB, 0x8A} /* 74636166-ACF3-11D3-8CD1-00C04F8EDB8A */
var drwavGUID_W64_DATA = [16]byte{0x64, 0x61, 0x74, 0x61, 0xF3, 0xAC, 0xD3, 0x11, 0x8C, 0xD1, 0x00, 0xC0, 0x4F, 0x8E, 0xDB, 0x8A} /* 61746164-ACF3-11D3-8CD1-00C04F8EDB8A */
var drwavGUID_W64_SMPL = [16]byte{0x73, 0x6D, 0x70, 0x6C, 0xF3, 0xAC, 0xD3, 0x11, 0x8C, 0xD1, 0x00, 0xC0, 0x4F, 0x8E, 0xDB, 0x8A} /* 6C706D73-ACF3-11D3-8CD1-00C04F8EDB8A */

// ---------------------------------------------------------------------------
// Core init (dr_wav.h ~1764-2135)
// ---------------------------------------------------------------------------

func drwav_get_bytes_per_pcm_frame(pWav *DrWav) uint32 {
	// The bytes per frame is a bit ambiguous. It can be either be based on
	// the bits per sample, or the block align. The way it's done here is that
	// if the bits per sample is a multiple of 8, use
	// floor(bitsPerSample*channels/8), otherwise fall back to the block
	// align.
	if pWav.bitsPerSample&0x7 == 0 {
		// Bits per sample is a multiple of 8.
		return uint32(pWav.bitsPerSample) * uint32(pWav.fmt.Channels) >> 3
	}
	return uint32(pWav.fmt.BlockAlign)
}

// DrwavPreinit mirrors drwav_preinit.
func DrwavPreinit(pWav *DrWav, onRead DrwavReadProc, onSeek DrwavSeekProc, pReadSeekUserData any) bool {
	if pWav == nil || onRead == nil || onSeek == nil {
		return false
	}

	*pWav = DrWav{}
	pWav.onRead = onRead
	pWav.onSeek = onSeek
	pWav.pUserData = pReadSeekUserData
	return true
}

// drwav_init__internal mirrors drwav_init__internal. This function assumes
// DrwavPreinit has been called beforehand.
func drwav_init__internal(pWav *DrWav, onChunk DrwavChunkProc, pChunkUserData any, flags uint32) bool {
	// Keeps track of the byte position so we can seek to specific locations.
	var cursor uint64
	sequential := (flags & DRWAV_SEQUENTIAL) != 0

	var riff [4]byte
	var fmt DrwavFmt
	var translatedFormatTag uint16
	var sampleCountFromFactChunk uint64
	foundDataChunk := false
	var dataChunkSize uint64
	var chunkSize uint64

	// The first 4 bytes should be the RIFF identifier.
	if drwav__on_read(pWav.onRead, pWav.pUserData, riff[:], len(riff), &cursor) != len(riff) {
		return false
	}

	// The first 4 bytes can be used to identify the container. For RIFF
	// files it will start with "RIFF" and for w64 it will start with "riff".
	if drwav__fourcc_equal(riff[:], "RIFF") {
		pWav.container = drwav_container_riff
	} else if drwav__fourcc_equal(riff[:], "riff") {
		var riff2 [12]byte

		pWav.container = drwav_container_w64

		// Check the rest of the GUID for validity.
		if drwav__on_read(pWav.onRead, pWav.pUserData, riff2[:], len(riff2), &cursor) != len(riff2) {
			return false
		}

		for i := 0; i < 12; i++ {
			if riff2[i] != drwavGUID_W64_RIFF[i+4] {
				return false
			}
		}
	} else {
		return false // Unknown or unsupported container.
	}

	if pWav.container == drwav_container_riff {
		var chunkSizeBytes [4]byte
		var wave [4]byte

		// RIFF/WAVE
		if drwav__on_read(pWav.onRead, pWav.pUserData, chunkSizeBytes[:], len(chunkSizeBytes), &cursor) != len(chunkSizeBytes) {
			return false
		}

		// Chunk size should always be at least 36 bytes.
		if drwav__bytes_to_u32(chunkSizeBytes[:]) < 36 {
			return false
		}

		if drwav__on_read(pWav.onRead, pWav.pUserData, wave[:], len(wave), &cursor) != len(wave) {
			return false
		}

		if !drwav__fourcc_equal(wave[:], "WAVE") {
			return false // Expecting "WAVE".
		}
	} else {
		var chunkSizeBytes [8]byte
		var wave [16]byte

		// W64
		if drwav__on_read(pWav.onRead, pWav.pUserData, chunkSizeBytes[:], len(chunkSizeBytes), &cursor) != len(chunkSizeBytes) {
			return false
		}

		if drwav__bytes_to_u64(chunkSizeBytes[:]) < 80 {
			return false
		}

		if drwav__on_read(pWav.onRead, pWav.pUserData, wave[:], len(wave), &cursor) != len(wave) {
			return false
		}

		if !drwav__guid_equal(wave[:], drwavGUID_W64_WAVE[:]) {
			return false
		}
	}

	// The next bytes should be the "fmt " chunk.
	if !drwav__read_fmt(pWav.onRead, pWav.onSeek, pWav.pUserData, pWav.container, &cursor, &fmt) {
		return false // Failed to read the "fmt " chunk.
	}

	// Basic validation.
	if (fmt.SampleRate == 0 || fmt.SampleRate > DRWAV_MAX_SAMPLE_RATE) ||
		(fmt.Channels == 0 || fmt.Channels > DRWAV_MAX_CHANNELS) ||
		(fmt.BitsPerSample == 0 || fmt.BitsPerSample > DRWAV_MAX_BITS_PER_SAMPLE) ||
		fmt.BlockAlign == 0 {
		return false // Probably an invalid WAV file.
	}

	// Translate the internal format.
	translatedFormatTag = fmt.FormatTag
	if translatedFormatTag == DR_WAVE_FORMAT_EXTENSIBLE {
		translatedFormatTag = drwav__bytes_to_u16(fmt.SubFormat[0:])
	}

	sampleCountFromFactChunk = 0

	// We need to enumerate over each chunk for two reasons:
	//   1) The "data" chunk may not be the next one
	//   2) We may want to report each chunk back to the client
	//
	// In order to correctly report each chunk back to the client we will need
	// to keep looping until the end of the file.
	foundDataChunk = false
	dataChunkSize = 0

	// The next chunk we care about is the "data" chunk. This is not
	// necessarily the next chunk so we'll need to loop.
	for {
		var header DrwavChunkHeader
		result := drwav__read_chunk_header(pWav.onRead, pWav.pUserData, pWav.container, &cursor, &header)
		if result != DRWAV_SUCCESS {
			if !foundDataChunk {
				return false
			} else {
				break // Probably at the end of the file. Get out of the loop.
			}
		}

		// Tell the client about this chunk.
		if !sequential && onChunk != nil {
			callbackBytesRead := onChunk(pChunkUserData, pWav.onRead, pWav.onSeek, pWav.pUserData, &header)

			// dr_wav may need to read the contents of the chunk, so we now
			// need to seek back to the position before we called the
			// callback.
			if callbackBytesRead > 0 {
				if !drwav__seek_from_start(pWav.onSeek, cursor, pWav.pUserData) {
					return false
				}
			}
		}

		if !foundDataChunk {
			pWav.dataChunkDataPos = cursor
		}

		chunkSize = header.SizeInBytes
		if pWav.container == drwav_container_riff {
			if drwav__fourcc_equal(header.Id[:], "data") {
				foundDataChunk = true
				dataChunkSize = chunkSize
			}
		} else {
			if drwav__guid_equal(header.Id[:], drwavGUID_W64_DATA[:]) {
				foundDataChunk = true
				dataChunkSize = chunkSize
			}
		}

		// If at this point we have found the data chunk and we're running in
		// sequential mode, we need to break out of this loop. The reason for
		// this is that we would otherwise require a backwards seek which
		// sequential mode forbids.
		if foundDataChunk && sequential {
			break
		}

		// Optional. Get the total sample count from the FACT chunk. This is
		// useful for compressed formats.
		if pWav.container == drwav_container_riff {
			if drwav__fourcc_equal(header.Id[:], "fact") {
				var sampleCountBuf [4]byte
				if drwav__on_read(pWav.onRead, pWav.pUserData, sampleCountBuf[:], len(sampleCountBuf), &cursor) != len(sampleCountBuf) {
					return false
				}
				sampleCount := drwav__bytes_to_u32(sampleCountBuf[:])
				chunkSize -= 4

				if !foundDataChunk {
					pWav.dataChunkDataPos = cursor
				}

				// The sample count in the "fact" chunk is either unreliable,
				// or it's not being understood properly. For now it is only
				// enabled for Microsoft ADPCM formats.
				if pWav.translatedFormatTag == DR_WAVE_FORMAT_ADPCM {
					sampleCountFromFactChunk = uint64(sampleCount)
				} else {
					sampleCountFromFactChunk = 0
				}
			}
		} else {
			if drwav__guid_equal(header.Id[:], drwavGUID_W64_FACT[:]) {
				var sampleCountBuf [8]byte
				if drwav__on_read(pWav.onRead, pWav.pUserData, sampleCountBuf[:], len(sampleCountBuf), &cursor) != len(sampleCountBuf) {
					return false
				}
				sampleCountFromFactChunk = drwav__bytes_to_u64(sampleCountBuf[:])
				chunkSize -= 8

				if !foundDataChunk {
					pWav.dataChunkDataPos = cursor
				}
			}
		}

		// "smpl" chunk.
		if pWav.container == drwav_container_riff {
			if drwav__fourcc_equal(header.Id[:], "smpl") {
				var smplHeaderData [36]byte // 36 = size of the smpl header section, not including the loop data.
				if chunkSize >= uint64(len(smplHeaderData)) {
					bytesJustRead := drwav__on_read(pWav.onRead, pWav.pUserData, smplHeaderData[:], len(smplHeaderData), &cursor)
					chunkSize -= uint64(bytesJustRead)

					if bytesJustRead == len(smplHeaderData) {
						pWav.smpl.Manufacturer = drwav__bytes_to_u32(smplHeaderData[0:])
						pWav.smpl.Product = drwav__bytes_to_u32(smplHeaderData[4:])
						pWav.smpl.SamplePeriod = drwav__bytes_to_u32(smplHeaderData[8:])
						pWav.smpl.MidiUnityNotes = drwav__bytes_to_u32(smplHeaderData[12:])
						pWav.smpl.MidiPitchFraction = drwav__bytes_to_u32(smplHeaderData[16:])
						pWav.smpl.SmpteFormat = drwav__bytes_to_u32(smplHeaderData[20:])
						pWav.smpl.SmpteOffset = drwav__bytes_to_u32(smplHeaderData[24:])
						pWav.smpl.NumSampleLoops = drwav__bytes_to_u32(smplHeaderData[28:])
						pWav.smpl.SamplerData = drwav__bytes_to_u32(smplHeaderData[32:])

						for iLoop := uint32(0); iLoop < pWav.smpl.NumSampleLoops && int(iLoop) < len(pWav.smpl.Loops); iLoop++ {
							var smplLoopData [24]byte // 24 = size of a loop section in the smpl chunk.
							bytesJustRead = drwav__on_read(pWav.onRead, pWav.pUserData, smplLoopData[:], len(smplLoopData), &cursor)
							chunkSize -= uint64(bytesJustRead)

							if bytesJustRead == len(smplLoopData) {
								pWav.smpl.Loops[iLoop].CuePointId = drwav__bytes_to_u32(smplLoopData[0:])
								pWav.smpl.Loops[iLoop].Type = drwav__bytes_to_u32(smplLoopData[4:])
								pWav.smpl.Loops[iLoop].Start = drwav__bytes_to_u32(smplLoopData[8:])
								pWav.smpl.Loops[iLoop].End = drwav__bytes_to_u32(smplLoopData[12:])
								pWav.smpl.Loops[iLoop].Fraction = drwav__bytes_to_u32(smplLoopData[16:])
								pWav.smpl.Loops[iLoop].PlayCount = drwav__bytes_to_u32(smplLoopData[20:])
							} else {
								break // Break from the smpl loop for loop.
							}
						}
					}
				} else {
					// Looks like invalid data. Ignore the chunk.
				}
			}
		} else {
			if drwav__guid_equal(header.Id[:], drwavGUID_W64_SMPL[:]) {
				// This path will be hit when a W64 WAV file contains a smpl
				// chunk. A contribution is welcome to add support for this.
			}
		}

		// Make sure we seek past the padding.
		chunkSize += uint64(header.PaddingSize)
		if !drwav__seek_forward(pWav.onSeek, chunkSize, pWav.pUserData) {
			break
		}
		cursor += chunkSize

		if !foundDataChunk {
			pWav.dataChunkDataPos = cursor
		}
	}

	// If we haven't found a data chunk, return an error.
	if !foundDataChunk {
		return false
	}

	// We may have moved passed the data chunk. If so we need to move back. If
	// running in sequential mode we can assume we are already sitting on the
	// data chunk.
	if !sequential {
		if !drwav__seek_from_start(pWav.onSeek, pWav.dataChunkDataPos, pWav.pUserData) {
			return false
		}
		cursor = pWav.dataChunkDataPos
	}

	// At this point we should be sitting on the first byte of the raw audio
	// data.

	pWav.fmt = fmt
	pWav.sampleRate = fmt.SampleRate
	pWav.channels = fmt.Channels
	pWav.bitsPerSample = fmt.BitsPerSample
	pWav.bytesRemaining = dataChunkSize
	pWav.translatedFormatTag = translatedFormatTag
	pWav.dataChunkDataSize = dataChunkSize

	if sampleCountFromFactChunk != 0 {
		pWav.totalPCMFrameCount = sampleCountFromFactChunk
	} else {
		pWav.totalPCMFrameCount = dataChunkSize / uint64(drwav_get_bytes_per_pcm_frame(pWav))

		if pWav.translatedFormatTag == DR_WAVE_FORMAT_ADPCM {
			var totalBlockHeaderSizeInBytes uint64
			blockCount := dataChunkSize / uint64(fmt.BlockAlign)

			// Make sure any trailing partial block is accounted for.
			if blockCount*uint64(fmt.BlockAlign) < dataChunkSize {
				blockCount += 1
			}

			// We decode two samples per byte. There will be blockCount
			// headers in the data chunk. This is enough to know how to
			// calculate the total PCM frame count.
			totalBlockHeaderSizeInBytes = blockCount * (6 * uint64(fmt.Channels))
			pWav.totalPCMFrameCount = ((dataChunkSize - totalBlockHeaderSizeInBytes) * 2) / uint64(fmt.Channels)
		}
		if pWav.translatedFormatTag == DR_WAVE_FORMAT_DVI_ADPCM {
			var totalBlockHeaderSizeInBytes uint64
			blockCount := dataChunkSize / uint64(fmt.BlockAlign)

			// Make sure any trailing partial block is accounted for.
			if blockCount*uint64(fmt.BlockAlign) < dataChunkSize {
				blockCount += 1
			}

			// We decode two samples per byte. There will be blockCount
			// headers in the data chunk. This is enough to know how to
			// calculate the total PCM frame count.
			totalBlockHeaderSizeInBytes = blockCount * (4 * uint64(fmt.Channels))
			pWav.totalPCMFrameCount = ((dataChunkSize - totalBlockHeaderSizeInBytes) * 2) / uint64(fmt.Channels)

			// The header includes a decoded sample for each channel which
			// acts as the initial predictor sample.
			pWav.totalPCMFrameCount += blockCount
		}
	}

	// Some formats only support a certain number of channels.
	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ADPCM || pWav.translatedFormatTag == DR_WAVE_FORMAT_DVI_ADPCM {
		if pWav.channels > 2 {
			return false
		}
	}

	return true
}

// ---------------------------------------------------------------------------
// Init APIs
// ---------------------------------------------------------------------------

// DrwavInit mirrors drwav_init.
func DrwavInit(pWav *DrWav, onRead DrwavReadProc, onSeek DrwavSeekProc, pUserData any) bool {
	return DrwavInitEx(pWav, onRead, onSeek, nil, pUserData, nil, 0)
}

// DrwavInitEx mirrors drwav_init_ex.
func DrwavInitEx(pWav *DrWav, onRead DrwavReadProc, onSeek DrwavSeekProc, onChunk DrwavChunkProc, pReadSeekUserData any, pChunkUserData any, flags uint32) bool {
	if !DrwavPreinit(pWav, onRead, onSeek, pReadSeekUserData) {
		return false
	}
	return drwav_init__internal(pWav, onChunk, pChunkUserData, flags)
}

// ---------------------------------------------------------------------------
// Write path (dr_wav.h ~2136-2460, 2643-2790, 3048-3330)
// ---------------------------------------------------------------------------

func drwav__riff_chunk_size_riff(dataChunkSize uint64) uint32 {
	dataSubchunkPaddingSize := drwav__chunk_padding_size_riff(dataChunkSize)

	if dataChunkSize <= 0xFFFFFFFF-36-uint64(dataSubchunkPaddingSize) {
		return 36 + uint32(dataChunkSize+uint64(dataSubchunkPaddingSize))
	}
	return 0xFFFFFFFF
}

func drwav__data_chunk_size_riff(dataChunkSize uint64) uint32 {
	if dataChunkSize <= 0xFFFFFFFF {
		return uint32(dataChunkSize)
	}
	return 0xFFFFFFFF
}

func drwav__riff_chunk_size_w64(dataChunkSize uint64) uint64 {
	dataSubchunkPaddingSize := drwav__chunk_padding_size_w64(dataChunkSize)
	// +24 because W64 includes the size of the GUID and size fields.
	return 80 + 24 + dataChunkSize + uint64(dataSubchunkPaddingSize)
}

func drwav__data_chunk_size_w64(dataChunkSize uint64) uint64 {
	// +24 because W64 includes the size of the GUID and size fields.
	return 24 + dataChunkSize
}

// DrwavPreinitWrite mirrors drwav_preinit_write.
func DrwavPreinitWrite(pWav *DrWav, pFormat *DrwavDataFormat, isSequential bool, onWrite DrwavWriteProc, onSeek DrwavSeekProc, pUserData any) bool {
	if pWav == nil || onWrite == nil {
		return false
	}
	if !isSequential && onSeek == nil {
		return false // onSeek is required when in non-sequential mode.
	}

	// Not currently supporting compressed formats. Will need to add support
	// for the "fact" chunk before we enable this.
	if pFormat.Format == uint32(DR_WAVE_FORMAT_EXTENSIBLE) {
		return false
	}
	if pFormat.Format == uint32(DR_WAVE_FORMAT_ADPCM) || pFormat.Format == uint32(DR_WAVE_FORMAT_DVI_ADPCM) {
		return false
	}

	*pWav = DrWav{}
	pWav.onWrite = onWrite
	pWav.onSeek = onSeek
	pWav.pUserData = pUserData

	pWav.fmt.FormatTag = uint16(pFormat.Format)
	pWav.fmt.Channels = uint16(pFormat.Channels)
	pWav.fmt.SampleRate = pFormat.SampleRate
	pWav.fmt.AvgBytesPerSec = (pFormat.BitsPerSample * pFormat.SampleRate * pFormat.Channels) / 8
	pWav.fmt.BlockAlign = uint16((pFormat.Channels * pFormat.BitsPerSample) / 8)
	pWav.fmt.BitsPerSample = uint16(pFormat.BitsPerSample)
	pWav.fmt.ExtendedSize = 0
	pWav.isSequentialWrite = isSequential

	return true
}

// drwav_init_write__internal mirrors drwav_init_write__internal. The
// function assumes DrwavPreinitWrite was called beforehand. The C writes
// struct fields through onWrite in native (little-endian) memory order; the
// port writes explicit little-endian bytes.
func drwav_init_write__internal(pWav *DrWav, pFormat *DrwavDataFormat, totalSampleCount uint64) bool {
	runningPos := 0
	var initialDataChunkSize uint64
	var chunkSizeFMT uint64

	// The initial values for the "RIFF" and "data" chunks depends on whether
	// or not we are initializing in sequential mode or not. In sequential
	// mode we set this to its final values straight away since they can be
	// calculated from the total sample count. In non-sequential mode we
	// initialize it all to zero and fill it out in drwav_uninit() using a
	// backwards seek.
	if pWav.isSequentialWrite {
		initialDataChunkSize = (totalSampleCount * uint64(pWav.fmt.BitsPerSample)) / 8

		// The RIFF container has a limit on the number of samples. drwav is
		// not allowing this. There's no practical limits for Wave64 so for
		// the sake of simplicity no validation is done for that.
		if pFormat.Container == drwav_container_riff {
			if initialDataChunkSize > 0xFFFFFFFF-36 {
				return false // Not enough room to store every sample.
			}
		}
	}

	pWav.dataChunkDataSizeTargetWrite = initialDataChunkSize

	var scratch [8]byte

	// "RIFF" chunk.
	if pFormat.Container == drwav_container_riff {
		// +36 = "RIFF"+[RIFF Chunk Size]+"WAVE" + [sizeof "fmt " chunk]
		chunkSizeRIFF := uint32(36 + initialDataChunkSize)
		runningPos += pWav.onWrite(pWav.pUserData, []byte("RIFF"))
		binary.LittleEndian.PutUint32(scratch[:4], chunkSizeRIFF)
		runningPos += pWav.onWrite(pWav.pUserData, scratch[:4])
		runningPos += pWav.onWrite(pWav.pUserData, []byte("WAVE"))
	} else {
		// +24 because W64 includes the size of the GUID and size fields.
		chunkSizeRIFF := uint64(80 + 24 + initialDataChunkSize)
		runningPos += pWav.onWrite(pWav.pUserData, drwavGUID_W64_RIFF[:])
		binary.LittleEndian.PutUint64(scratch[:8], chunkSizeRIFF)
		runningPos += pWav.onWrite(pWav.pUserData, scratch[:8])
		runningPos += pWav.onWrite(pWav.pUserData, drwavGUID_W64_WAVE[:])
	}

	// "fmt " chunk.
	if pFormat.Container == drwav_container_riff {
		chunkSizeFMT = 16
		runningPos += pWav.onWrite(pWav.pUserData, []byte("fmt "))
		binary.LittleEndian.PutUint64(scratch[:8], chunkSizeFMT)
		runningPos += pWav.onWrite(pWav.pUserData, scratch[:4])
	} else {
		chunkSizeFMT = 40
		runningPos += pWav.onWrite(pWav.pUserData, drwavGUID_W64_FMT[:])
		binary.LittleEndian.PutUint64(scratch[:8], chunkSizeFMT)
		runningPos += pWav.onWrite(pWav.pUserData, scratch[:8])
	}

	binary.LittleEndian.PutUint16(scratch[:2], pWav.fmt.FormatTag)
	runningPos += pWav.onWrite(pWav.pUserData, scratch[:2])
	binary.LittleEndian.PutUint16(scratch[:2], pWav.fmt.Channels)
	runningPos += pWav.onWrite(pWav.pUserData, scratch[:2])
	binary.LittleEndian.PutUint32(scratch[:4], pWav.fmt.SampleRate)
	runningPos += pWav.onWrite(pWav.pUserData, scratch[:4])
	binary.LittleEndian.PutUint32(scratch[:4], pWav.fmt.AvgBytesPerSec)
	runningPos += pWav.onWrite(pWav.pUserData, scratch[:4])
	binary.LittleEndian.PutUint16(scratch[:2], pWav.fmt.BlockAlign)
	runningPos += pWav.onWrite(pWav.pUserData, scratch[:2])
	binary.LittleEndian.PutUint16(scratch[:2], pWav.fmt.BitsPerSample)
	runningPos += pWav.onWrite(pWav.pUserData, scratch[:2])

	pWav.dataChunkDataPos = uint64(runningPos)

	// "data" chunk.
	if pFormat.Container == drwav_container_riff {
		chunkSizeDATA := uint32(initialDataChunkSize)
		runningPos += pWav.onWrite(pWav.pUserData, []byte("data"))
		binary.LittleEndian.PutUint32(scratch[:4], chunkSizeDATA)
		runningPos += pWav.onWrite(pWav.pUserData, scratch[:4])
	} else {
		// +24 because W64 includes the size of the GUID and size fields.
		chunkSizeDATA := uint64(24 + initialDataChunkSize)
		runningPos += pWav.onWrite(pWav.pUserData, drwavGUID_W64_DATA[:])
		binary.LittleEndian.PutUint64(scratch[:8], chunkSizeDATA)
		runningPos += pWav.onWrite(pWav.pUserData, scratch[:8])
	}

	// Simple validation.
	if pFormat.Container == drwav_container_riff {
		if uint64(runningPos) != 20+chunkSizeFMT+8 {
			return false
		}
	} else {
		if uint64(runningPos) != 40+chunkSizeFMT+24 {
			return false
		}
	}

	// Set some properties for the client's convenience.
	pWav.container = pFormat.Container
	pWav.channels = uint16(pFormat.Channels)
	pWav.sampleRate = pFormat.SampleRate
	pWav.bitsPerSample = uint16(pFormat.BitsPerSample)
	pWav.translatedFormatTag = uint16(pFormat.Format)

	return true
}

// DrwavInitWrite mirrors drwav_init_write.
func DrwavInitWrite(pWav *DrWav, pFormat *DrwavDataFormat, onWrite DrwavWriteProc, onSeek DrwavSeekProc, pUserData any) bool {
	if !DrwavPreinitWrite(pWav, pFormat, false, onWrite, onSeek, pUserData) {
		return false
	}
	return drwav_init_write__internal(pWav, pFormat, 0) // false = Not Sequential
}

// DrwavInitWriteSequential mirrors drwav_init_write_sequential.
func DrwavInitWriteSequential(pWav *DrWav, pFormat *DrwavDataFormat, totalSampleCount uint64, onWrite DrwavWriteProc, pUserData any) bool {
	if !DrwavPreinitWrite(pWav, pFormat, true, onWrite, nil, pUserData) {
		return false
	}
	return drwav_init_write__internal(pWav, pFormat, totalSampleCount) // true = Sequential
}

// DrwavInitWriteSequentialPcmFrames mirrors
// drwav_init_write_sequential_pcm_frames.
func DrwavInitWriteSequentialPcmFrames(pWav *DrWav, pFormat *DrwavDataFormat, totalPCMFrameCount uint64, onWrite DrwavWriteProc, pUserData any) bool {
	if pFormat == nil {
		return false
	}
	return DrwavInitWriteSequential(pWav, pFormat, totalPCMFrameCount*uint64(pFormat.Channels), onWrite, pUserData)
}

// DrwavTargetWriteSizeBytes mirrors drwav_target_write_size_bytes.
func DrwavTargetWriteSizeBytes(format *DrwavDataFormat, totalSampleCount uint64) uint64 {
	targetDataSizeBytes := totalSampleCount * uint64(format.Channels) * uint64(format.BitsPerSample/8)
	var riffChunkSizeBytes uint64
	var fileSizeBytes uint64

	if format.Container == drwav_container_riff {
		riffChunkSizeBytes = uint64(drwav__riff_chunk_size_riff(targetDataSizeBytes))
		// +8 because WAV doesn't include the size of the ChunkID and
		// ChunkSize fields.
		fileSizeBytes = 8 + riffChunkSizeBytes
	} else {
		riffChunkSizeBytes = drwav__riff_chunk_size_w64(targetDataSizeBytes)
		fileSizeBytes = riffChunkSizeBytes
	}

	return fileSizeBytes
}

// drwav__on_write_memory mirrors drwav__on_write_memory. The realloc
// callback dance is replaced by Go slice growth with the same doubling
// schedule (capacity is not observable).
func drwav__on_write_memory(pUserData any, pDataIn []byte) int {
	pWav := pUserData.(*DrWav)

	bytesRemaining := pWav.memoryStreamWrite.dataCapacity - pWav.memoryStreamWrite.currentWritePos
	if bytesRemaining < len(pDataIn) {
		// Need to reallocate.
		newDataCapacity := 0
		if pWav.memoryStreamWrite.dataCapacity == 0 {
			newDataCapacity = 256
		} else {
			newDataCapacity = pWav.memoryStreamWrite.dataCapacity * 2
		}

		// If doubling wasn't enough, just make it the minimum required size
		// to write the data.
		if newDataCapacity-pWav.memoryStreamWrite.currentWritePos < len(pDataIn) {
			newDataCapacity = pWav.memoryStreamWrite.currentWritePos + len(pDataIn)
		}

		newData := make([]byte, newDataCapacity)
		copy(newData, (*pWav.memoryStreamWrite.ppData)[:pWav.memoryStreamWrite.dataCapacity])
		*pWav.memoryStreamWrite.ppData = newData
		pWav.memoryStreamWrite.dataCapacity = newDataCapacity
	}

	// The slice header the caller holds must have capacity headroom for the
	// copy even though its length tracks the committed data size (the C
	// buffer's capacity is invisible to the caller; *pDataSize carries the
	// size).
	copy((*pWav.memoryStreamWrite.ppData)[:pWav.memoryStreamWrite.dataCapacity][pWav.memoryStreamWrite.currentWritePos:], pDataIn)

	pWav.memoryStreamWrite.currentWritePos += len(pDataIn)
	if pWav.memoryStreamWrite.dataSize < pWav.memoryStreamWrite.currentWritePos {
		pWav.memoryStreamWrite.dataSize = pWav.memoryStreamWrite.currentWritePos
	}

	*pWav.memoryStreamWrite.pDataSize = pWav.memoryStreamWrite.dataSize
	// Keep the caller-visible slice length at the committed size so len()
	// matches *pDataSize (capacity is retained underneath).
	*pWav.memoryStreamWrite.ppData = (*pWav.memoryStreamWrite.ppData)[:pWav.memoryStreamWrite.dataSize]

	return len(pDataIn)
}

func drwav__on_seek_memory_write(pUserData any, offset int, origin DrwavSeekOrigin) bool {
	pWav := pUserData.(*DrWav)

	if origin == drwav_seek_origin_current {
		if offset > 0 {
			if pWav.memoryStreamWrite.currentWritePos+offset > pWav.memoryStreamWrite.dataSize {
				// Trying to seek too far forward.
				offset = pWav.memoryStreamWrite.dataSize - pWav.memoryStreamWrite.currentWritePos
			}
		} else {
			if pWav.memoryStreamWrite.currentWritePos < -offset {
				// Trying to seek too far backwards.
				offset = -pWav.memoryStreamWrite.currentWritePos
			}
		}

		// This will never underflow thanks to the clamps above.
		pWav.memoryStreamWrite.currentWritePos += offset
	} else {
		if offset <= pWav.memoryStreamWrite.dataSize {
			pWav.memoryStreamWrite.currentWritePos = offset
		} else {
			// Trying to seek too far forward.
			pWav.memoryStreamWrite.currentWritePos = pWav.memoryStreamWrite.dataSize
		}
	}

	return true
}

// DrwavInitMemoryWriteInternal mirrors drwav_init_memory_write__internal.
func DrwavInitMemoryWriteInternal(pWav *DrWav, ppData *[]byte, pDataSize *int, pFormat *DrwavDataFormat, totalSampleCount uint64, isSequential bool) bool {
	if ppData == nil || pDataSize == nil {
		return false
	}

	*ppData = nil // Important because the memory stream grows into it.
	*pDataSize = 0

	if !DrwavPreinitWrite(pWav, pFormat, isSequential, drwav__on_write_memory, drwav__on_seek_memory_write, pWav) {
		return false
	}

	pWav.memoryStreamWrite.ppData = ppData
	pWav.memoryStreamWrite.pDataSize = pDataSize
	pWav.memoryStreamWrite.dataSize = 0
	pWav.memoryStreamWrite.dataCapacity = 0
	pWav.memoryStreamWrite.currentWritePos = 0

	return drwav_init_write__internal(pWav, pFormat, totalSampleCount)
}

// DrwavInitMemoryWrite mirrors drwav_init_memory_write.
func DrwavInitMemoryWrite(pWav *DrWav, ppData *[]byte, pDataSize *int, pFormat *DrwavDataFormat) bool {
	return DrwavInitMemoryWriteInternal(pWav, ppData, pDataSize, pFormat, 0, false)
}

// DrwavInitMemoryWriteSequential mirrors drwav_init_memory_write_sequential.
func DrwavInitMemoryWriteSequential(pWav *DrWav, ppData *[]byte, pDataSize *int, pFormat *DrwavDataFormat, totalSampleCount uint64) bool {
	return DrwavInitMemoryWriteInternal(pWav, ppData, pDataSize, pFormat, totalSampleCount, true)
}

// DrwavInitMemoryWriteSequentialPcmFrames mirrors
// drwav_init_memory_write_sequential_pcm_frames.
func DrwavInitMemoryWriteSequentialPcmFrames(pWav *DrWav, ppData *[]byte, pDataSize *int, pFormat *DrwavDataFormat, totalPCMFrameCount uint64) bool {
	if pFormat == nil {
		return false
	}
	return DrwavInitMemoryWriteSequential(pWav, ppData, pDataSize, pFormat, totalPCMFrameCount*uint64(pFormat.Channels))
}

// ---------------------------------------------------------------------------
// Memory and File streams (dr_wav.h ~2593-2790)
// ---------------------------------------------------------------------------

func drwav__on_read_memory(pUserData any, pBufferOut []byte) int {
	pWav := pUserData.(*DrWav)

	bytesRemaining := pWav.memoryStream.dataSize - pWav.memoryStream.currentReadPos
	bytesToRead := len(pBufferOut)
	if bytesToRead > bytesRemaining {
		bytesToRead = bytesRemaining
	}

	if bytesToRead > 0 {
		copy(pBufferOut, pWav.memoryStream.data[pWav.memoryStream.currentReadPos:pWav.memoryStream.currentReadPos+bytesToRead])
		pWav.memoryStream.currentReadPos += bytesToRead
	}

	return bytesToRead
}

func drwav__on_seek_memory(pUserData any, offset int, origin DrwavSeekOrigin) bool {
	pWav := pUserData.(*DrWav)

	if origin == drwav_seek_origin_current {
		if offset > 0 {
			if pWav.memoryStream.currentReadPos+offset > pWav.memoryStream.dataSize {
				return false // Trying to seek too far forward.
			}
		} else {
			if pWav.memoryStream.currentReadPos < -offset {
				return false // Trying to seek too far backwards.
			}
		}

		// This will never underflow thanks to the clamps above.
		pWav.memoryStream.currentReadPos += offset
	} else {
		if offset <= pWav.memoryStream.dataSize {
			pWav.memoryStream.currentReadPos = offset
		} else {
			return false // Trying to seek too far forward.
		}
	}

	return true
}

// DrwavInitMemory mirrors drwav_init_memory.
func DrwavInitMemory(pWav *DrWav, data []byte) bool {
	return DrwavInitMemoryEx(pWav, data, nil, nil, 0)
}

// DrwavInitMemoryEx mirrors drwav_init_memory_ex.
func DrwavInitMemoryEx(pWav *DrWav, data []byte, onChunk DrwavChunkProc, pChunkUserData any, flags uint32) bool {
	if data == nil || len(data) == 0 {
		return false
	}

	if !DrwavPreinit(pWav, drwav__on_read_memory, drwav__on_seek_memory, pWav) {
		return false
	}

	pWav.memoryStream.data = data
	pWav.memoryStream.dataSize = len(data)
	pWav.memoryStream.currentReadPos = 0

	return drwav_init__internal(pWav, onChunk, pChunkUserData, flags)
}

// drwav__on_read_file adapts the SoLoud File interface to drwav_read_proc.
// File::read has fread semantics (short reads only at EOF), matching the
// C stdio path.
func drwav__on_read_file(pUserData any, pBufferOut []byte) int {
	return int(pUserData.(File).Read(pBufferOut))
}

// drwav__on_seek_file adapts the SoLoud File interface to drwav_seek_proc.
// File::seek is absolute (SEEK_SET) with no relative variant, so the
// current-position origin is composed from Pos().
func drwav__on_seek_file(pUserData any, offset int, origin DrwavSeekOrigin) bool {
	f := pUserData.(File)
	if origin == drwav_seek_origin_current {
		f.Seek(int(f.Pos()) + offset)
	} else {
		f.Seek(offset)
	}
	return true
}

// DrwavInitFile mirrors drwav_init_file with FILE* replaced by the File
// interface (plan §3.8). The File is owned: DrwavUninit closes it if it
// implements Close() (the C version fcloses the FILE*).
func DrwavInitFile(pWav *DrWav, file File) bool {
	return DrwavInitFileEx(pWav, file, nil, nil, 0)
}

// DrwavInitFileEx mirrors drwav_init_file_ex with FILE* replaced by File.
func DrwavInitFileEx(pWav *DrWav, file File, onChunk DrwavChunkProc, pChunkUserData any, flags uint32) bool {
	if file == nil {
		return false
	}
	if !DrwavPreinit(pWav, drwav__on_read_file, drwav__on_seek_file, file) {
		if c, ok := file.(interface{ Close() }); ok {
			c.Close()
		}
		return false
	}
	pWav.fileOwner = file
	return drwav_init__internal(pWav, onChunk, pChunkUserData, flags)
}

// ---------------------------------------------------------------------------
// Uninit, raw reads, seeking (dr_wav.h ~2777-3047)
// ---------------------------------------------------------------------------

// DrwavUninit mirrors drwav_uninit. The write-mode finalization is kept
// 1:1; the stdio fclose is replaced by closing the File owned by
// DrwavInitFile, if it has a Close method.
func DrwavUninit(pWav *DrWav) DrwavResult {
	result := DRWAV_SUCCESS

	if pWav == nil {
		return DRWAV_INVALID_ARGS
	}

	// If the DrWav object was opened in write mode we'll need to finalize a
	// few things:
	//   - Make sure the "data" chunk is aligned to 16-bits for RIFF
	//     containers, or 64 bits for W64 containers.
	//   - Set the size of the "data" chunk.
	if pWav.onWrite != nil {
		var paddingSize uint32

		// Padding. Do not adjust pWav.dataChunkDataSize — this should not
		// include the padding.
		if pWav.container == drwav_container_riff {
			paddingSize = drwav__chunk_padding_size_riff(pWav.dataChunkDataSize)
		} else {
			paddingSize = drwav__chunk_padding_size_w64(pWav.dataChunkDataSize)
		}

		if paddingSize > 0 {
			paddingData := make([]byte, paddingSize)
			pWav.onWrite(pWav.pUserData, paddingData)
		}

		// Chunk sizes. When using sequential mode, these will have been
		// filled in at initialization time. We only need to do this when
		// using non-sequential mode.
		if pWav.onSeek != nil && !pWav.isSequentialWrite {
			var scratch [8]byte
			if pWav.container == drwav_container_riff {
				// The "RIFF" chunk size.
				if pWav.onSeek(pWav.pUserData, 4, drwav_seek_origin_start) {
					riffChunkSize := drwav__riff_chunk_size_riff(pWav.dataChunkDataSize)
					binary.LittleEndian.PutUint32(scratch[:4], riffChunkSize)
					pWav.onWrite(pWav.pUserData, scratch[:4])
				}

				// The "data" chunk size.
				if pWav.onSeek(pWav.pUserData, int(pWav.dataChunkDataPos)+4, drwav_seek_origin_start) {
					dataChunkSize := drwav__data_chunk_size_riff(pWav.dataChunkDataSize)
					binary.LittleEndian.PutUint32(scratch[:4], dataChunkSize)
					pWav.onWrite(pWav.pUserData, scratch[:4])
				}
			} else {
				// The "RIFF" chunk size.
				if pWav.onSeek(pWav.pUserData, 16, drwav_seek_origin_start) {
					riffChunkSize := drwav__riff_chunk_size_w64(pWav.dataChunkDataSize)
					binary.LittleEndian.PutUint64(scratch[:8], riffChunkSize)
					pWav.onWrite(pWav.pUserData, scratch[:8])
				}

				// The "data" chunk size.
				if pWav.onSeek(pWav.pUserData, int(pWav.dataChunkDataPos)+16, drwav_seek_origin_start) {
					dataChunkSize := drwav__data_chunk_size_w64(pWav.dataChunkDataSize)
					binary.LittleEndian.PutUint64(scratch[:8], dataChunkSize)
					pWav.onWrite(pWav.pUserData, scratch[:8])
				}
			}
		}

		// Validation for sequential mode.
		if pWav.isSequentialWrite {
			if pWav.dataChunkDataSize != pWav.dataChunkDataSizeTargetWrite {
				result = DRWAV_INVALID_FILE
			}
		}
	}

	// If the file was opened with DrwavInitFile, close the owned File (the
	// C version fcloses the FILE*).
	if pWav.fileOwner != nil {
		if c, ok := pWav.fileOwner.(interface{ Close() }); ok {
			c.Close()
		}
		pWav.fileOwner = nil
	}

	return result
}

// DrwavReadRaw mirrors drwav_read_raw.
func DrwavReadRaw(pWav *DrWav, bytesToRead int, pBufferOut []byte) int {
	if pWav == nil || bytesToRead == 0 || pBufferOut == nil {
		return 0
	}

	if uint64(bytesToRead) > pWav.bytesRemaining {
		bytesToRead = int(pWav.bytesRemaining)
	}

	bytesRead := pWav.onRead(pWav.pUserData, pBufferOut[:bytesToRead])

	pWav.bytesRemaining -= uint64(bytesRead)
	return bytesRead
}

// DrwavReadPcmFramesLE mirrors drwav_read_pcm_frames_le.
func DrwavReadPcmFramesLE(pWav *DrWav, framesToRead uint64, pBufferOut []byte) uint64 {
	if pWav == nil || framesToRead == 0 || pBufferOut == nil {
		return 0
	}

	// Cannot use this function for compressed formats.
	if drwav__is_compressed_format_tag(pWav.translatedFormatTag) {
		return 0
	}

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	// Don't try to read more samples than can potentially fit in the output
	// buffer.
	if framesToRead*uint64(bytesPerFrame) > drwavSizeMax {
		framesToRead = drwavSizeMax / uint64(bytesPerFrame)
	}

	return uint64(DrwavReadRaw(pWav, int(framesToRead*uint64(bytesPerFrame)), pBufferOut) / int(bytesPerFrame))
}

// DrwavReadPcmFramesBE mirrors drwav_read_pcm_frames_be.
func DrwavReadPcmFramesBE(pWav *DrWav, framesToRead uint64, pBufferOut []byte) uint64 {
	framesRead := DrwavReadPcmFramesLE(pWav, framesToRead, pBufferOut)
	drwav__bswap_samples(pBufferOut, framesRead*uint64(pWav.channels), drwav_get_bytes_per_pcm_frame(pWav)/uint32(pWav.channels), pWav.translatedFormatTag)

	return framesRead
}

// DrwavReadPcmFrames mirrors drwav_read_pcm_frames (native-endian; the
// native endianness of every target is little-endian).
func DrwavReadPcmFrames(pWav *DrWav, framesToRead uint64, pBufferOut []byte) uint64 {
	if drwav__is_little_endian() {
		return DrwavReadPcmFramesLE(pWav, framesToRead, pBufferOut)
	}
	return DrwavReadPcmFramesBE(pWav, framesToRead, pBufferOut)
}

// DrwavSeekToFirstPcmFrame mirrors drwav_seek_to_first_pcm_frame.
func DrwavSeekToFirstPcmFrame(pWav *DrWav) bool {
	if pWav.onWrite != nil {
		return false // No seeking in write mode.
	}

	if !pWav.onSeek(pWav.pUserData, int(pWav.dataChunkDataPos), drwav_seek_origin_start) {
		return false
	}

	if drwav__is_compressed_format_tag(pWav.translatedFormatTag) {
		pWav.compressed.iCurrentPCMFrame = 0
	}

	pWav.bytesRemaining = pWav.dataChunkDataSize
	return true
}

// DrwavSeekToPcmFrame mirrors drwav_seek_to_pcm_frame. Seeking should be
// compatible with wave files > 2GB.
func DrwavSeekToPcmFrame(pWav *DrWav, targetFrameIndex uint64) bool {
	if pWav == nil || pWav.onSeek == nil {
		return false
	}

	// No seeking in write mode.
	if pWav.onWrite != nil {
		return false
	}

	// If there are no samples, just return true without doing anything.
	if pWav.totalPCMFrameCount == 0 {
		return true
	}

	// Make sure the sample is clamped.
	if targetFrameIndex >= pWav.totalPCMFrameCount {
		targetFrameIndex = pWav.totalPCMFrameCount - 1
	}

	// For compressed formats we just use a slow generic seek. If we are
	// seeking forward it's simple - just keep reading samples until we hit
	// the sample we're requesting. If we're seeking backwards, we first need
	// to seek back to the start and then just do the same thing as a forward
	// seek.
	if drwav__is_compressed_format_tag(pWav.translatedFormatTag) {
		if targetFrameIndex < pWav.compressed.iCurrentPCMFrame {
			if !DrwavSeekToFirstPcmFrame(pWav) {
				return false
			}
		}

		if targetFrameIndex > pWav.compressed.iCurrentPCMFrame {
			offsetInFrames := targetFrameIndex - pWav.compressed.iCurrentPCMFrame

			var devnull [2048]int16
			for offsetInFrames > 0 {
				framesToRead := offsetInFrames
				if framesToRead > uint64(len(devnull))/uint64(pWav.channels) {
					framesToRead = uint64(len(devnull)) / uint64(pWav.channels)
				}

				var framesRead uint64
				switch pWav.translatedFormatTag {
				case DR_WAVE_FORMAT_ADPCM:
					framesRead = drwav_read_pcm_frames_s16__msadpcm(pWav, framesToRead, devnull[:])
				case DR_WAVE_FORMAT_DVI_ADPCM:
					framesRead = drwav_read_pcm_frames_s16__ima(pWav, framesToRead, devnull[:])
				default:
					// If this is triggered it means a new compressed format
					// was implemented without adding a branch for it here.
					panic("dr_wav: unhandled compressed format in seek")
				}

				if framesRead != framesToRead {
					return false
				}

				offsetInFrames -= framesRead
			}
		}
	} else {
		totalSizeInBytes := pWav.totalPCMFrameCount * uint64(drwav_get_bytes_per_pcm_frame(pWav))
		// DRWAV_ASSERT(totalSizeInBytes >= pWav->bytesRemaining) — internal
		// invariant, per the Phase 3 assert convention.

		currentBytePos := totalSizeInBytes - pWav.bytesRemaining
		targetBytePos := targetFrameIndex * uint64(drwav_get_bytes_per_pcm_frame(pWav))

		var offset uint64
		if currentBytePos < targetBytePos {
			// Offset forwards.
			offset = targetBytePos - currentBytePos
		} else {
			// Offset backwards.
			if !DrwavSeekToFirstPcmFrame(pWav) {
				return false
			}
			offset = targetBytePos
		}

		for offset > 0 {
			offset32 := int(offset)
			if offset > 0x7FFFFFFF {
				offset32 = 0x7FFFFFFF
			}
			if !pWav.onSeek(pWav.pUserData, offset32, drwav_seek_origin_current) {
				return false
			}

			pWav.bytesRemaining -= uint64(offset32)
			offset -= uint64(offset32)
		}
	}

	return true
}

// DrwavWriteRaw mirrors drwav_write_raw.
func DrwavWriteRaw(pWav *DrWav, bytesToWrite int, pData []byte) int {
	if pWav == nil || bytesToWrite == 0 || pData == nil {
		return 0
	}

	bytesWritten := pWav.onWrite(pWav.pUserData, pData[:bytesToWrite])
	pWav.dataChunkDataSize += uint64(bytesWritten)

	return bytesWritten
}

// DrwavWritePcmFramesLE mirrors drwav_write_pcm_frames_le.
func DrwavWritePcmFramesLE(pWav *DrWav, framesToWrite uint64, pData []byte) uint64 {
	if pWav == nil || framesToWrite == 0 || pData == nil {
		return 0
	}

	bytesToWrite := (framesToWrite * uint64(pWav.channels) * uint64(pWav.bitsPerSample)) / 8
	if bytesToWrite > drwavSizeMax {
		return 0
	}

	bytesWritten := uint64(0)
	pRunningData := pData

	for bytesToWrite > 0 {
		bytesToWriteThisIteration := bytesToWrite

		bytesJustWritten := DrwavWriteRaw(pWav, int(bytesToWriteThisIteration), pRunningData)
		if bytesJustWritten == 0 {
			break
		}

		bytesToWrite -= uint64(bytesJustWritten)
		bytesWritten += uint64(bytesJustWritten)
		pRunningData = pRunningData[bytesJustWritten:]
	}

	return bytesWritten * 8 / uint64(pWav.bitsPerSample) / uint64(pWav.channels)
}

// DrwavWritePcmFramesBE mirrors drwav_write_pcm_frames_be. WAV files are
// always little-endian; on a big-endian architecture the input buffer is
// read-only, so an intermediary buffer is used for the conversion.
func DrwavWritePcmFramesBE(pWav *DrWav, framesToWrite uint64, pData []byte) uint64 {
	if pWav == nil || framesToWrite == 0 || pData == nil {
		return 0
	}

	bytesToWrite := (framesToWrite * uint64(pWav.channels) * uint64(pWav.bitsPerSample)) / 8
	if bytesToWrite > drwavSizeMax {
		return 0
	}

	bytesWritten := uint64(0)
	pRunningData := pData

	bytesPerSample := drwav_get_bytes_per_pcm_frame(pWav) / uint32(pWav.channels)

	for bytesToWrite > 0 {
		var temp [4096]byte

		bytesToWriteThisIteration := bytesToWrite
		sampleCount := uint32(len(temp)) / bytesPerSample

		if bytesToWriteThisIteration > uint64(sampleCount)*uint64(bytesPerSample) {
			bytesToWriteThisIteration = uint64(sampleCount) * uint64(bytesPerSample)
		}

		copy(temp[:], pRunningData[:bytesToWriteThisIteration])
		drwav__bswap_samples(temp[:], uint64(sampleCount), bytesPerSample, pWav.translatedFormatTag)

		bytesJustWritten := DrwavWriteRaw(pWav, int(bytesToWriteThisIteration), temp[:])
		if bytesJustWritten == 0 {
			break
		}

		bytesToWrite -= uint64(bytesJustWritten)
		bytesWritten += uint64(bytesJustWritten)
		pRunningData = pRunningData[bytesJustWritten:]
	}

	return bytesWritten * 8 / uint64(pWav.bitsPerSample) / uint64(pWav.channels)
}

// DrwavWritePcmFrames mirrors drwav_write_pcm_frames.
func DrwavWritePcmFrames(pWav *DrWav, framesToWrite uint64, pData []byte) uint64 {
	if drwav__is_little_endian() {
		return DrwavWritePcmFramesLE(pWav, framesToWrite, pData)
	}
	return DrwavWritePcmFramesBE(pWav, framesToWrite, pData)
}

// ---------------------------------------------------------------------------
// MS-ADPCM (dr_wav.h ~3320-3515)
// ---------------------------------------------------------------------------

func drwav_read_pcm_frames_s16__msadpcm(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	totalFramesRead := uint64(0)

	for framesToRead > 0 && pWav.compressed.iCurrentPCMFrame < pWav.totalPCMFrameCount {
		// If there are no cached frames we need to load a new block.
		if pWav.msadpcm.cachedFrameCount == 0 && pWav.msadpcm.bytesRemainingInBlock == 0 {
			if pWav.channels == 1 {
				// Mono.
				var header [7]byte
				if pWav.onRead(pWav.pUserData, header[:]) != len(header) {
					return totalFramesRead
				}
				pWav.msadpcm.bytesRemainingInBlock = uint32(pWav.fmt.BlockAlign) - uint32(len(header))

				pWav.msadpcm.predictor[0] = uint16(header[0])
				pWav.msadpcm.delta[0] = int32(drwav__bytes_to_s16(header[1:]))
				pWav.msadpcm.prevFrames[0][1] = int32(drwav__bytes_to_s16(header[3:]))
				pWav.msadpcm.prevFrames[0][0] = int32(drwav__bytes_to_s16(header[5:]))
				pWav.msadpcm.cachedFrames[2] = pWav.msadpcm.prevFrames[0][0]
				pWav.msadpcm.cachedFrames[3] = pWav.msadpcm.prevFrames[0][1]
				pWav.msadpcm.cachedFrameCount = 2
			} else {
				// Stereo.
				var header [14]byte
				if pWav.onRead(pWav.pUserData, header[:]) != len(header) {
					return totalFramesRead
				}
				pWav.msadpcm.bytesRemainingInBlock = uint32(pWav.fmt.BlockAlign) - uint32(len(header))

				pWav.msadpcm.predictor[0] = uint16(header[0])
				pWav.msadpcm.predictor[1] = uint16(header[1])
				pWav.msadpcm.delta[0] = int32(drwav__bytes_to_s16(header[2:]))
				pWav.msadpcm.delta[1] = int32(drwav__bytes_to_s16(header[4:]))
				pWav.msadpcm.prevFrames[0][1] = int32(drwav__bytes_to_s16(header[6:]))
				pWav.msadpcm.prevFrames[1][1] = int32(drwav__bytes_to_s16(header[8:]))
				pWav.msadpcm.prevFrames[0][0] = int32(drwav__bytes_to_s16(header[10:]))
				pWav.msadpcm.prevFrames[1][0] = int32(drwav__bytes_to_s16(header[12:]))

				pWav.msadpcm.cachedFrames[0] = pWav.msadpcm.prevFrames[0][0]
				pWav.msadpcm.cachedFrames[1] = pWav.msadpcm.prevFrames[1][0]
				pWav.msadpcm.cachedFrames[2] = pWav.msadpcm.prevFrames[0][1]
				pWav.msadpcm.cachedFrames[3] = pWav.msadpcm.prevFrames[1][1]
				pWav.msadpcm.cachedFrameCount = 2
			}
		}

		// Output anything that's cached.
		for framesToRead > 0 && pWav.msadpcm.cachedFrameCount > 0 && pWav.compressed.iCurrentPCMFrame < pWav.totalPCMFrameCount {
			for iSample := uint32(0); iSample < uint32(pWav.channels); iSample += 1 {
				pBufferOut[iSample] = int16(pWav.msadpcm.cachedFrames[(len(pWav.msadpcm.cachedFrames)-int(pWav.msadpcm.cachedFrameCount*uint32(pWav.channels)))+int(iSample)])
			}

			pBufferOut = pBufferOut[pWav.channels:]
			framesToRead -= 1
			totalFramesRead += 1
			pWav.compressed.iCurrentPCMFrame += 1
			pWav.msadpcm.cachedFrameCount -= 1
		}

		if framesToRead == 0 {
			return totalFramesRead
		}

		// If there's nothing left in the cache, just go ahead and load more.
		// If there's nothing left to load in the current block we just
		// continue to the next loop iteration which will trigger the loading
		// of a new block.
		if pWav.msadpcm.cachedFrameCount == 0 {
			if pWav.msadpcm.bytesRemainingInBlock == 0 {
				continue
			} else {
				var adaptationTable = [...]int32{
					230, 230, 230, 230, 307, 409, 512, 614,
					768, 614, 512, 409, 307, 230, 230, 230,
				}
				var coeff1Table = [...]int32{256, 512, 0, 192, 240, 460, 392}
				var coeff2Table = [...]int32{0, -256, 0, 64, 0, -208, -232}

				var nibbles byte
				var nibble0 int32
				var nibble1 int32

				var nibbleBuf [1]byte
				if pWav.onRead(pWav.pUserData, nibbleBuf[:]) != 1 {
					return totalFramesRead
				}
				nibbles = nibbleBuf[0]
				pWav.msadpcm.bytesRemainingInBlock -= 1

				nibble0 = int32((nibbles & 0xF0) >> 4)
				if nibbles&0x80 != 0 {
					nibble0 |= -16 // nibble0 |= 0xFFFFFFF0UL
				}
				nibble1 = int32(nibbles & 0x0F)
				if nibbles&0x08 != 0 {
					nibble1 |= -16 // nibble1 |= 0xFFFFFFF0UL (verbatim, incl. the copy-pasted mask)
				}

				if pWav.channels == 1 {
					// Mono.
					var newSample0 int32
					var newSample1 int32

					newSample0 = (pWav.msadpcm.prevFrames[0][1]*coeff1Table[pWav.msadpcm.predictor[0]] + pWav.msadpcm.prevFrames[0][0]*coeff2Table[pWav.msadpcm.predictor[0]]) >> 8
					newSample0 += nibble0 * pWav.msadpcm.delta[0]
					newSample0 = drwav_clamp(newSample0, -32768, 32767)

					pWav.msadpcm.delta[0] = (adaptationTable[(nibbles&0xF0)>>4] * pWav.msadpcm.delta[0]) >> 8
					if pWav.msadpcm.delta[0] < 16 {
						pWav.msadpcm.delta[0] = 16
					}

					pWav.msadpcm.prevFrames[0][0] = pWav.msadpcm.prevFrames[0][1]
					pWav.msadpcm.prevFrames[0][1] = newSample0

					newSample1 = (pWav.msadpcm.prevFrames[0][1]*coeff1Table[pWav.msadpcm.predictor[0]] + pWav.msadpcm.prevFrames[0][0]*coeff2Table[pWav.msadpcm.predictor[0]]) >> 8
					newSample1 += nibble1 * pWav.msadpcm.delta[0]
					newSample1 = drwav_clamp(newSample1, -32768, 32767)

					pWav.msadpcm.delta[0] = (adaptationTable[(nibbles&0x0F)>>0] * pWav.msadpcm.delta[0]) >> 8
					if pWav.msadpcm.delta[0] < 16 {
						pWav.msadpcm.delta[0] = 16
					}

					pWav.msadpcm.prevFrames[0][0] = pWav.msadpcm.prevFrames[0][1]
					pWav.msadpcm.prevFrames[0][1] = newSample1

					pWav.msadpcm.cachedFrames[2] = newSample0
					pWav.msadpcm.cachedFrames[3] = newSample1
					pWav.msadpcm.cachedFrameCount = 2
				} else {
					// Stereo.
					var newSample0 int32
					var newSample1 int32

					// Left.
					newSample0 = (pWav.msadpcm.prevFrames[0][1]*coeff1Table[pWav.msadpcm.predictor[0]] + pWav.msadpcm.prevFrames[0][0]*coeff2Table[pWav.msadpcm.predictor[0]]) >> 8
					newSample0 += nibble0 * pWav.msadpcm.delta[0]
					newSample0 = drwav_clamp(newSample0, -32768, 32767)

					pWav.msadpcm.delta[0] = (adaptationTable[(nibbles&0xF0)>>4] * pWav.msadpcm.delta[0]) >> 8
					if pWav.msadpcm.delta[0] < 16 {
						pWav.msadpcm.delta[0] = 16
					}

					pWav.msadpcm.prevFrames[0][0] = pWav.msadpcm.prevFrames[0][1]
					pWav.msadpcm.prevFrames[0][1] = newSample0

					// Right.
					newSample1 = (pWav.msadpcm.prevFrames[1][1]*coeff1Table[pWav.msadpcm.predictor[1]] + pWav.msadpcm.prevFrames[1][0]*coeff2Table[pWav.msadpcm.predictor[1]]) >> 8
					newSample1 += nibble1 * pWav.msadpcm.delta[1]
					newSample1 = drwav_clamp(newSample1, -32768, 32767)

					pWav.msadpcm.delta[1] = (adaptationTable[(nibbles&0x0F)>>0] * pWav.msadpcm.delta[1]) >> 8
					if pWav.msadpcm.delta[1] < 16 {
						pWav.msadpcm.delta[1] = 16
					}

					pWav.msadpcm.prevFrames[1][0] = pWav.msadpcm.prevFrames[1][1]
					pWav.msadpcm.prevFrames[1][1] = newSample1

					pWav.msadpcm.cachedFrames[2] = newSample0
					pWav.msadpcm.cachedFrames[3] = newSample1
					pWav.msadpcm.cachedFrameCount = 1
				}
			}
		}
	}

	return totalFramesRead
}

func drwav_clamp(x int32, lo int32, hi int32) int32 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// ---------------------------------------------------------------------------
// IMA ADPCM (dr_wav.h ~3517-3720)
// ---------------------------------------------------------------------------

func drwav_read_pcm_frames_s16__ima(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	totalFramesRead := uint64(0)

	for framesToRead > 0 && pWav.compressed.iCurrentPCMFrame < pWav.totalPCMFrameCount {
		// If there are no cached samples we need to load a new block.
		if pWav.ima.cachedFrameCount == 0 && pWav.ima.bytesRemainingInBlock == 0 {
			if pWav.channels == 1 {
				// Mono.
				var header [4]byte
				if pWav.onRead(pWav.pUserData, header[:]) != len(header) {
					return totalFramesRead
				}
				pWav.ima.bytesRemainingInBlock = uint32(pWav.fmt.BlockAlign) - uint32(len(header))

				pWav.ima.predictor[0] = int32(drwav__bytes_to_s16(header[0:]))
				pWav.ima.stepIndex[0] = int32(header[2])
				pWav.ima.cachedFrames[len(pWav.ima.cachedFrames)-1] = pWav.ima.predictor[0]
				pWav.ima.cachedFrameCount = 1
			} else {
				// Stereo.
				var header [8]byte
				if pWav.onRead(pWav.pUserData, header[:]) != len(header) {
					return totalFramesRead
				}
				pWav.ima.bytesRemainingInBlock = uint32(pWav.fmt.BlockAlign) - uint32(len(header))

				pWav.ima.predictor[0] = int32(drwav__bytes_to_s16(header[0:]))
				pWav.ima.stepIndex[0] = int32(header[2])
				pWav.ima.predictor[1] = int32(drwav__bytes_to_s16(header[4:]))
				pWav.ima.stepIndex[1] = int32(header[6])

				pWav.ima.cachedFrames[len(pWav.ima.cachedFrames)-2] = pWav.ima.predictor[0]
				pWav.ima.cachedFrames[len(pWav.ima.cachedFrames)-1] = pWav.ima.predictor[1]
				pWav.ima.cachedFrameCount = 1
			}
		}

		// Output anything that's cached.
		for framesToRead > 0 && pWav.ima.cachedFrameCount > 0 && pWav.compressed.iCurrentPCMFrame < pWav.totalPCMFrameCount {
			for iSample := uint32(0); iSample < uint32(pWav.channels); iSample += 1 {
				pBufferOut[iSample] = int16(pWav.ima.cachedFrames[(len(pWav.ima.cachedFrames)-int(pWav.ima.cachedFrameCount*uint32(pWav.channels)))+int(iSample)])
			}

			pBufferOut = pBufferOut[pWav.channels:]
			framesToRead -= 1
			totalFramesRead += 1
			pWav.compressed.iCurrentPCMFrame += 1
			pWav.ima.cachedFrameCount -= 1
		}

		if framesToRead == 0 {
			return totalFramesRead
		}

		// If there's nothing left in the cache, just go ahead and load more.
		// If there's nothing left to load in the current block we just
		// continue to the next loop iteration which will trigger the loading
		// of a new block.
		if pWav.ima.cachedFrameCount == 0 {
			if pWav.ima.bytesRemainingInBlock == 0 {
				continue
			} else {
				var indexTable = [...]int32{
					-1, -1, -1, -1, 2, 4, 6, 8,
					-1, -1, -1, -1, 2, 4, 6, 8,
				}

				var stepTable = [...]int32{
					7, 8, 9, 10, 11, 12, 13, 14, 16, 17,
					19, 21, 23, 25, 28, 31, 34, 37, 41, 45,
					50, 55, 60, 66, 73, 80, 88, 97, 107, 118,
					130, 143, 157, 173, 190, 209, 230, 253, 279, 307,
					337, 371, 408, 449, 494, 544, 598, 658, 724, 796,
					876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066,
					2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358,
					5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899,
					15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767,
				}

				// From what I can tell with stereo streams, it looks like
				// every 4 bytes (8 samples) is for one channel. So it goes 4
				// bytes for the left channel, 4 bytes for the right channel.
				pWav.ima.cachedFrameCount = 8
				for iChannel := uint32(0); iChannel < uint32(pWav.channels); iChannel++ {
					var nibbles [4]byte
					if pWav.onRead(pWav.pUserData, nibbles[:]) != 4 {
						pWav.ima.cachedFrameCount = 0
						return totalFramesRead
					}
					pWav.ima.bytesRemainingInBlock -= 4

					for iByte := uint32(0); iByte < 4; iByte++ {
						nibble0 := nibbles[iByte] & 0x0F
						nibble1 := (nibbles[iByte] & 0xF0) >> 4

						step := stepTable[pWav.ima.stepIndex[iChannel]]
						predictor := pWav.ima.predictor[iChannel]

						diff := step >> 3
						if nibble0&1 != 0 {
							diff += step >> 2
						}
						if nibble0&2 != 0 {
							diff += step >> 1
						}
						if nibble0&4 != 0 {
							diff += step
						}
						if nibble0&8 != 0 {
							diff = -diff
						}

						predictor = drwav_clamp(predictor+diff, -32768, 32767)
						pWav.ima.predictor[iChannel] = predictor
						pWav.ima.stepIndex[iChannel] = drwav_clamp(pWav.ima.stepIndex[iChannel]+indexTable[nibble0], 0, int32(len(stepTable))-1)
						pWav.ima.cachedFrames[(len(pWav.ima.cachedFrames)-int(pWav.ima.cachedFrameCount*uint32(pWav.channels)))+int((iByte*2+0))*int(pWav.channels)+int(iChannel)] = predictor

						step = stepTable[pWav.ima.stepIndex[iChannel]]
						predictor = pWav.ima.predictor[iChannel]

						diff = step >> 3
						if nibble1&1 != 0 {
							diff += step >> 2
						}
						if nibble1&2 != 0 {
							diff += step >> 1
						}
						if nibble1&4 != 0 {
							diff += step
						}
						if nibble1&8 != 0 {
							diff = -diff
						}

						predictor = drwav_clamp(predictor+diff, -32768, 32767)
						pWav.ima.predictor[iChannel] = predictor
						pWav.ima.stepIndex[iChannel] = drwav_clamp(pWav.ima.stepIndex[iChannel]+indexTable[nibble1], 0, int32(len(stepTable))-1)
						pWav.ima.cachedFrames[(len(pWav.ima.cachedFrames)-int(pWav.ima.cachedFrameCount*uint32(pWav.channels)))+int((iByte*2+1))*int(pWav.channels)+int(iChannel)] = predictor
					}
				}
			}
		}
	}

	return totalFramesRead
}

// ---------------------------------------------------------------------------
// Conversion API (dr_wav.h ~3720-4790)
// ---------------------------------------------------------------------------

var g_drwavAlawTable = [256]uint16{
	0xEA80, 0xEB80, 0xE880, 0xE980, 0xEE80, 0xEF80, 0xEC80, 0xED80, 0xE280, 0xE380, 0xE080, 0xE180, 0xE680, 0xE780, 0xE480, 0xE580,
	0xF540, 0xF5C0, 0xF440, 0xF4C0, 0xF740, 0xF7C0, 0xF640, 0xF6C0, 0xF140, 0xF1C0, 0xF040, 0xF0C0, 0xF340, 0xF3C0, 0xF240, 0xF2C0,
	0xAA00, 0xAE00, 0xA200, 0xA600, 0xBA00, 0xBE00, 0xB200, 0xB600, 0x8A00, 0x8E00, 0x8200, 0x8600, 0x9A00, 0x9E00, 0x9200, 0x9600,
	0xD500, 0xD700, 0xD100, 0xD300, 0xDD00, 0xDF00, 0xD900, 0xDB00, 0xC500, 0xC700, 0xC100, 0xC300, 0xCD00, 0xCF00, 0xC900, 0xCB00,
	0xFEA8, 0xFEB8, 0xFE88, 0xFE98, 0xFEE8, 0xFEF8, 0xFEC8, 0xFED8, 0xFE28, 0xFE38, 0xFE08, 0xFE18, 0xFE68, 0xFE78, 0xFE48, 0xFE58,
	0xFFA8, 0xFFB8, 0xFF88, 0xFF98, 0xFFE8, 0xFFF8, 0xFFC8, 0xFFD8, 0xFF28, 0xFF38, 0xFF08, 0xFF18, 0xFF68, 0xFF78, 0xFF48, 0xFF58,
	0xFAA0, 0xFAE0, 0xFA20, 0xFA60, 0xFBA0, 0xFBE0, 0xFB20, 0xFB60, 0xF8A0, 0xF8E0, 0xF820, 0xF860, 0xF9A0, 0xF9E0, 0xF920, 0xF960,
	0xFD50, 0xFD70, 0xFD10, 0xFD30, 0xFDD0, 0xFDF0, 0xFD90, 0xFDB0, 0xFC50, 0xFC70, 0xFC10, 0xFC30, 0xFCD0, 0xFCF0, 0xFC90, 0xFCB0,
	0x1580, 0x1480, 0x1780, 0x1680, 0x1180, 0x1080, 0x1380, 0x1280, 0x1D80, 0x1C80, 0x1F80, 0x1E80, 0x1980, 0x1880, 0x1B80, 0x1A80,
	0x0AC0, 0x0A40, 0x0BC0, 0x0B40, 0x08C0, 0x0840, 0x09C0, 0x0940, 0x0EC0, 0x0E40, 0x0FC0, 0x0F40, 0x0CC0, 0x0C40, 0x0DC0, 0x0D40,
	0x5600, 0x5200, 0x5E00, 0x5A00, 0x4600, 0x4200, 0x4E00, 0x4A00, 0x7600, 0x7200, 0x7E00, 0x7A00, 0x6600, 0x6200, 0x6E00, 0x6A00,
	0x2B00, 0x2900, 0x2F00, 0x2D00, 0x2300, 0x2100, 0x2700, 0x2500, 0x3B00, 0x3900, 0x3F00, 0x3D00, 0x3300, 0x3100, 0x3700, 0x3500,
	0x0158, 0x0148, 0x0178, 0x0168, 0x0118, 0x0108, 0x0138, 0x0128, 0x01D8, 0x01C8, 0x01F8, 0x01E8, 0x0198, 0x0188, 0x01B8, 0x01A8,
	0x0058, 0x0048, 0x0078, 0x0068, 0x0018, 0x0008, 0x0038, 0x0028, 0x00D8, 0x00C8, 0x00F8, 0x00E8, 0x0098, 0x0088, 0x00B8, 0x00A8,
	0x0560, 0x0520, 0x05E0, 0x05A0, 0x0460, 0x0420, 0x04E0, 0x04A0, 0x0760, 0x0720, 0x07E0, 0x07A0, 0x0660, 0x0620, 0x06E0, 0x06A0,
	0x02B0, 0x0290, 0x02F0, 0x02D0, 0x0230, 0x0210, 0x0270, 0x0250, 0x03B0, 0x0390, 0x03F0, 0x03D0, 0x0330, 0x0310, 0x0370, 0x0350,
}

var g_drwavMulawTable = [256]uint16{
	0x8284, 0x8684, 0x8A84, 0x8E84, 0x9284, 0x9684, 0x9A84, 0x9E84, 0xA284, 0xA684, 0xAA84, 0xAE84, 0xB284, 0xB684, 0xBA84, 0xBE84,
	0xC184, 0xC384, 0xC584, 0xC784, 0xC984, 0xCB84, 0xCD84, 0xCF84, 0xD184, 0xD384, 0xD584, 0xD784, 0xD984, 0xDB84, 0xDD84, 0xDF84,
	0xE104, 0xE204, 0xE304, 0xE404, 0xE504, 0xE604, 0xE704, 0xE804, 0xE904, 0xEA04, 0xEB04, 0xEC04, 0xED04, 0xEE04, 0xEF04, 0xF004,
	0xF0C4, 0xF144, 0xF1C4, 0xF244, 0xF2C4, 0xF344, 0xF3C4, 0xF444, 0xF4C4, 0xF544, 0xF5C4, 0xF644, 0xF6C4, 0xF744, 0xF7C4, 0xF844,
	0xF8A4, 0xF8E4, 0xF924, 0xF964, 0xF9A4, 0xF9E4, 0xFA24, 0xFA64, 0xFAA4, 0xFAE4, 0xFB24, 0xFB64, 0xFBA4, 0xFBE4, 0xFC24, 0xFC64,
	0xFC94, 0xFCB4, 0xFCD4, 0xFCF4, 0xFD14, 0xFD34, 0xFD54, 0xFD74, 0xFD94, 0xFDB4, 0xFDD4, 0xFDF4, 0xFE14, 0xFE34, 0xFE54, 0xFE74,
	0xFE8C, 0xFE9C, 0xFEAC, 0xFEBC, 0xFECC, 0xFEDC, 0xFEEC, 0xFEFC, 0xFF0C, 0xFF1C, 0xFF2C, 0xFF3C, 0xFF4C, 0xFF5C, 0xFF6C, 0xFF7C,
	0xFF88, 0xFF90, 0xFF98, 0xFFA0, 0xFFA8, 0xFFB0, 0xFFB8, 0xFFC0, 0xFFC8, 0xFFD0, 0xFFD8, 0xFFE0, 0xFFE8, 0xFFF0, 0xFFF8, 0x0000,
	0x7D7C, 0x797C, 0x757C, 0x717C, 0x6D7C, 0x697C, 0x657C, 0x617C, 0x5D7C, 0x597C, 0x557C, 0x517C, 0x4D7C, 0x497C, 0x457C, 0x417C,
	0x3E7C, 0x3C7C, 0x3A7C, 0x387C, 0x367C, 0x347C, 0x327C, 0x307C, 0x2E7C, 0x2C7C, 0x2A7C, 0x287C, 0x267C, 0x247C, 0x227C, 0x207C,
	0x1EFC, 0x1DFC, 0x1CFC, 0x1BFC, 0x1AFC, 0x19FC, 0x18FC, 0x17FC, 0x16FC, 0x15FC, 0x14FC, 0x13FC, 0x12FC, 0x11FC, 0x10FC, 0x0FFC,
	0x0F3C, 0x0EBC, 0x0E3C, 0x0DBC, 0x0D3C, 0x0CBC, 0x0C3C, 0x0BBC, 0x0B3C, 0x0ABC, 0x0A3C, 0x09BC, 0x093C, 0x08BC, 0x083C, 0x07BC,
	0x075C, 0x071C, 0x06DC, 0x069C, 0x065C, 0x061C, 0x05DC, 0x059C, 0x055C, 0x051C, 0x04DC, 0x049C, 0x045C, 0x041C, 0x03DC, 0x039C,
	0x036C, 0x034C, 0x032C, 0x030C, 0x02EC, 0x02CC, 0x02AC, 0x028C, 0x026C, 0x024C, 0x022C, 0x020C, 0x01EC, 0x01CC, 0x01AC, 0x018C,
	0x0174, 0x0164, 0x0154, 0x0144, 0x0134, 0x0124, 0x0114, 0x0104, 0x00F4, 0x00E4, 0x00D4, 0x00C4, 0x00B4, 0x00A4, 0x0094, 0x0084,
	0x0078, 0x0070, 0x0068, 0x0060, 0x0058, 0x0050, 0x0048, 0x0040, 0x0038, 0x0030, 0x0028, 0x0020, 0x0018, 0x0010, 0x0008, 0x0000,
}

func drwav__alaw_to_s16(sampleIn byte) int16 {
	return int16(g_drwavAlawTable[sampleIn])
}

func drwav__mulaw_to_s16(sampleIn byte) int16 {
	return int16(g_drwavMulawTable[sampleIn])
}

func drwav__pcm_to_s16(pOut []int16, pIn []byte, totalSampleCount int, bytesPerSample uint32) {
	outIdx := 0

	// Special case for 8-bit sample data because it's treated as unsigned.
	if bytesPerSample == 1 {
		drwav_u8_to_s16(pOut, pIn, totalSampleCount)
		return
	}

	// Slightly more optimal implementation for common formats.
	if bytesPerSample == 2 {
		for i := 0; i < totalSampleCount; i++ {
			pOut[outIdx] = int16(binary.LittleEndian.Uint16(pIn[i*2:]))
			outIdx++
		}
		return
	}
	if bytesPerSample == 3 {
		drwav_s24_to_s16(pOut, pIn, totalSampleCount)
		return
	}
	if bytesPerSample == 4 {
		drwav_s32_to_s16(pOut, byteSliceAsInt32(pIn), totalSampleCount)
		return
	}

	// Anything more than 64 bits per sample is not supported.
	if bytesPerSample > 8 {
		for i := 0; i < totalSampleCount; i++ {
			pOut[i] = 0
		}
		return
	}

	// Generic, slow converter.
	for i := 0; i < totalSampleCount; i++ {
		var sample uint64
		shift := uint((8 - int(bytesPerSample)) * 8)

		j := 0
		for j = 0; j < int(bytesPerSample); j += 1 {
			sample |= uint64(pIn[j]) << shift
			shift += 8
		}

		pIn = pIn[j:]
		pOut[outIdx] = int16(int64(sample) >> 48)
		outIdx++
	}
}

func drwav__ieee_to_s16(pOut []int16, pIn []byte, totalSampleCount int, bytesPerSample uint32) {
	if bytesPerSample == 4 {
		drwav_f32_to_s16(pOut, byteSliceAsFloat32(pIn), totalSampleCount)
		return
	} else if bytesPerSample == 8 {
		drwav_f64_to_s16(pOut, byteSliceAsFloat64(pIn), totalSampleCount)
		return
	} else {
		// Only supporting 32- and 64-bit float. Output silence in all other
		// cases. Contributions welcome for 16-bit float.
		for i := 0; i < totalSampleCount; i++ {
			pOut[i] = 0
		}
		return
	}
}

func drwav_read_pcm_frames_s16__pcm(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	// Fast path.
	if pWav.translatedFormatTag == DR_WAVE_FORMAT_PCM && pWav.bitsPerSample == 16 {
		// The C version reads raw little-endian bytes straight into the
		// int16 buffer; the port reassembles them explicitly (bit-identical,
		// no unsafe).
		return drwavReadPcmFramesIntoS16LE(pWav, framesToRead, pBufferOut)
	}

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	totalFramesRead := uint64(0)

	var sampleData [4096]byte
	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav__pcm_to_s16(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels), bytesPerFrame/uint32(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

// drwavReadPcmFramesIntoS16LE is the documented replacement for the C
// fast-path type-pun: it reads raw little-endian bytes and reassembles
// int16 samples. Value-identical to the memcpy through onRead.
func drwavReadPcmFramesIntoS16LE(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	var staging [4096]byte
	bytesPerFrame := uint64(drwav_get_bytes_per_pcm_frame(pWav))
	totalFramesRead := uint64(0)
	outIdx := 0

	for framesToRead > 0 {
		frames := framesToRead
		if frames > uint64(len(staging))/bytesPerFrame {
			frames = uint64(len(staging)) / bytesPerFrame
		}
		bytesRead := DrwavReadRaw(pWav, int(frames*bytesPerFrame), staging[:])
		if bytesRead == 0 {
			break
		}
		framesRead := uint64(bytesRead) / bytesPerFrame
		for i := uint64(0); i < framesRead*uint64(pWav.channels); i++ {
			pBufferOut[outIdx] = int16(binary.LittleEndian.Uint16(staging[i*2:]))
			outIdx++
		}
		totalFramesRead += framesRead
		framesToRead -= framesRead
		if uint64(bytesRead) < frames*bytesPerFrame {
			break
		}
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s16__ieee(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	totalFramesRead := uint64(0)

	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav__ieee_to_s16(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels), bytesPerFrame/uint32(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s16__alaw(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	totalFramesRead := uint64(0)

	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav_alaw_to_s16(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s16__mulaw(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	totalFramesRead := uint64(0)

	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav_mulaw_to_s16(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

// DrwavReadPcmFramesS16 mirrors drwav_read_pcm_frames_s16.
func DrwavReadPcmFramesS16(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	if pWav == nil || framesToRead == 0 || pBufferOut == nil {
		return 0
	}

	// Don't try to read more samples than can potentially fit in the output
	// buffer.
	if framesToRead*uint64(pWav.channels)*2 > drwavSizeMax {
		framesToRead = drwavSizeMax / 2 / uint64(pWav.channels)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_PCM {
		return drwav_read_pcm_frames_s16__pcm(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_IEEE_FLOAT {
		return drwav_read_pcm_frames_s16__ieee(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ALAW {
		return drwav_read_pcm_frames_s16__alaw(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_MULAW {
		return drwav_read_pcm_frames_s16__mulaw(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ADPCM {
		return drwav_read_pcm_frames_s16__msadpcm(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_DVI_ADPCM {
		return drwav_read_pcm_frames_s16__ima(pWav, framesToRead, pBufferOut)
	}

	return 0
}

// DrwavReadPcmFramesS16LE mirrors drwav_read_pcm_frames_s16le.
func DrwavReadPcmFramesS16LE(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	framesRead := DrwavReadPcmFramesS16(pWav, framesToRead, pBufferOut)
	if !drwav__is_little_endian() {
		drwav__bswap_samples_s16(pBufferOut, framesRead*uint64(pWav.channels))
	}

	return framesRead
}

// DrwavReadPcmFramesS16BE mirrors drwav_read_pcm_frames_s16be.
func DrwavReadPcmFramesS16BE(pWav *DrWav, framesToRead uint64, pBufferOut []int16) uint64 {
	framesRead := DrwavReadPcmFramesS16(pWav, framesToRead, pBufferOut)
	if drwav__is_little_endian() {
		drwav__bswap_samples_s16(pBufferOut, framesRead*uint64(pWav.channels))
	}

	return framesRead
}

// ---------------------------------------------------------------------------
// Low-level sample converters (dr_wav.h ~3785-3950, 4170-4320, 4460-4560)
// ---------------------------------------------------------------------------

// DrwavU8ToS16 mirrors drwav_u8_to_s16.
func DrwavU8ToS16(pOut []int16, pIn []byte, sampleCount int) {
	var r int
	for i := 0; i < sampleCount; i++ {
		x := int(pIn[i])
		r = x << 8
		r = r - 32768
		pOut[i] = int16(r)
	}
}

// drwav_u8_to_s16 is the internal name used by call sites above.
func drwav_u8_to_s16(pOut []int16, pIn []byte, sampleCount int) { DrwavU8ToS16(pOut, pIn, sampleCount) }

// DrwavS24ToS16 mirrors drwav_s24_to_s16.
func DrwavS24ToS16(pOut []int16, pIn []byte, sampleCount int) {
	var r int32
	for i := 0; i < sampleCount; i++ {
		x := int32(uint32(pIn[i*3+0])<<8|uint32(pIn[i*3+1])<<16|uint32(pIn[i*3+2])<<24) >> 8
		r = x >> 8
		pOut[i] = int16(r)
	}
}

func drwav_s24_to_s16(pOut []int16, pIn []byte, sampleCount int) {
	DrwavS24ToS16(pOut, pIn, sampleCount)
}

// DrwavS32ToS16 mirrors drwav_s32_to_s16.
func DrwavS32ToS16(pOut []int16, pIn []int32, sampleCount int) {
	var r int32
	for i := 0; i < sampleCount; i++ {
		x := pIn[i]
		r = x >> 16
		pOut[i] = int16(r)
	}
}

func drwav_s32_to_s16(pOut []int16, pIn []int32, sampleCount int) {
	DrwavS32ToS16(pOut, pIn, sampleCount)
}

// DrwavF32ToS16 mirrors drwav_f32_to_s16.
func DrwavF32ToS16(pOut []int16, pIn []float32, sampleCount int) {
	var r int
	for i := 0; i < sampleCount; i++ {
		x := pIn[i]
		var c float32
		c = x
		if x < -1 {
			c = -1
		} else if x > 1 {
			c = 1
		}
		c = c + 1
		r = int(c * 32767.5)
		r = r - 32768
		pOut[i] = int16(r)
	}
}

func drwav_f32_to_s16(pOut []int16, pIn []float32, sampleCount int) {
	DrwavF32ToS16(pOut, pIn, sampleCount)
}

// DrwavF64ToS16 mirrors drwav_f64_to_s16.
func DrwavF64ToS16(pOut []int16, pIn []float64, sampleCount int) {
	var r int
	for i := 0; i < sampleCount; i++ {
		x := pIn[i]
		var c float64
		c = x
		if x < -1 {
			c = -1
		} else if x > 1 {
			c = 1
		}
		c = c + 1
		r = int(c * 32767.5)
		r = r - 32768
		pOut[i] = int16(r)
	}
}

func drwav_f64_to_s16(pOut []int16, pIn []float64, sampleCount int) {
	DrwavF64ToS16(pOut, pIn, sampleCount)
}

// DrwavAlawToS16 mirrors drwav_alaw_to_s16.
func DrwavAlawToS16(pOut []int16, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = drwav__alaw_to_s16(pIn[i])
	}
}

func drwav_alaw_to_s16(pOut []int16, pIn []byte, sampleCount int) {
	DrwavAlawToS16(pOut, pIn, sampleCount)
}

// DrwavMulawToS16 mirrors drwav_mulaw_to_s16.
func DrwavMulawToS16(pOut []int16, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = drwav__mulaw_to_s16(pIn[i])
	}
}

func drwav_mulaw_to_s16(pOut []int16, pIn []byte, sampleCount int) {
	DrwavMulawToS16(pOut, pIn, sampleCount)
}

func drwav__pcm_to_f32(pOut []float32, pIn []byte, sampleCount int, bytesPerSample uint32) {
	outIdx := 0

	// Special case for 8-bit sample data because it's treated as unsigned.
	if bytesPerSample == 1 {
		drwav_u8_to_f32(pOut, pIn, sampleCount)
		return
	}

	// Slightly more optimal implementation for common formats.
	if bytesPerSample == 2 {
		drwav_s16_to_f32(pOut, byteSliceAsInt16(pIn), sampleCount)
		return
	}
	if bytesPerSample == 3 {
		drwav_s24_to_f32(pOut, pIn, sampleCount)
		return
	}
	if bytesPerSample == 4 {
		drwav_s32_to_f32(pOut, byteSliceAsInt32(pIn), sampleCount)
		return
	}

	// Anything more than 64 bits per sample is not supported.
	if bytesPerSample > 8 {
		for i := 0; i < sampleCount; i++ {
			pOut[i] = 0
		}
		return
	}

	// Generic, slow converter.
	for i := 0; i < sampleCount; i++ {
		var sample uint64
		shift := uint((8 - int(bytesPerSample)) * 8)

		j := 0
		for j = 0; j < int(bytesPerSample); j += 1 {
			sample |= uint64(pIn[j]) << shift
			shift += 8
		}

		pIn = pIn[j:]
		pOut[outIdx] = float32(float64(int64(sample)) / 9223372036854775807.0)
		outIdx++
	}
}

func drwav__ieee_to_f32(pOut []float32, pIn []byte, sampleCount int, bytesPerSample uint32) {
	if bytesPerSample == 4 {
		for i := 0; i < sampleCount; i++ {
			pOut[i] = math.Float32frombits(binary.LittleEndian.Uint32(pIn[i*4:]))
		}
		return
	} else if bytesPerSample == 8 {
		drwav_f64_to_f32(pOut, byteSliceAsFloat64(pIn), sampleCount)
		return
	} else {
		// Only supporting 32- and 64-bit float. Output silence in all other
		// cases. Contributions welcome for 16-bit float.
		for i := 0; i < sampleCount; i++ {
			pOut[i] = 0
		}
		return
	}
}

func drwav_read_pcm_frames_f32__pcm(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	totalFramesRead := uint64(0)

	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav__pcm_to_f32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels), bytesPerFrame/uint32(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_f32__msadpcm(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	// We're just going to borrow the implementation from the
	// drwav_read_pcm_frames_s16() since ADPCM is a little bit more
	// complicated than other formats and duplicating that code is not
	// desirable.
	totalFramesRead := uint64(0)
	var samples16 [2048]int16
	for framesToRead > 0 {
		framesRead := DrwavReadPcmFramesS16(pWav, drwav_min_u64(framesToRead, uint64(len(samples16))/uint64(pWav.channels)), samples16[:])
		if framesRead == 0 {
			break
		}

		drwav_s16_to_f32(pBufferOut, samples16[:], int(framesRead)*int(pWav.channels)) // Safe cast because we're clamping to 2048.

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_f32__ima(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	// We're just going to borrow the implementation from the
	// drwav_read_pcm_frames_s16() since IMA-ADPCM is a little bit more
	// complicated than other formats and duplicating that code is not
	// desirable.
	totalFramesRead := uint64(0)
	var samples16 [2048]int16
	for framesToRead > 0 {
		framesRead := DrwavReadPcmFramesS16(pWav, drwav_min_u64(framesToRead, uint64(len(samples16))/uint64(pWav.channels)), samples16[:])
		if framesRead == 0 {
			break
		}

		drwav_s16_to_f32(pBufferOut, samples16[:], int(framesRead)*int(pWav.channels)) // Safe cast because we're clamping to 2048.

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_f32__ieee(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	totalFramesRead := uint64(0)
	var sampleData [4096]byte
	var bytesPerFrame uint32

	// Fast path.
	if pWav.translatedFormatTag == DR_WAVE_FORMAT_IEEE_FLOAT && pWav.bitsPerSample == 32 {
		// The C version reads raw little-endian bytes straight into the
		// float32 buffer; the port reassembles them explicitly
		// (bit-identical, no unsafe).
		return drwavReadPcmFramesIntoF32LE(pWav, framesToRead, pBufferOut)
	}

	bytesPerFrame = drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav__ieee_to_f32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels), bytesPerFrame/uint32(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

// drwavReadPcmFramesIntoF32LE is the documented replacement for the C
// fast-path type-pun (see drwavReadPcmFramesIntoS16LE).
func drwavReadPcmFramesIntoF32LE(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	var staging [4096]byte
	bytesPerFrame := uint64(drwav_get_bytes_per_pcm_frame(pWav))
	totalFramesRead := uint64(0)
	outIdx := 0

	for framesToRead > 0 {
		frames := framesToRead
		if frames > uint64(len(staging))/bytesPerFrame {
			frames = uint64(len(staging)) / bytesPerFrame
		}
		bytesRead := DrwavReadRaw(pWav, int(frames*bytesPerFrame), staging[:])
		if bytesRead == 0 {
			break
		}
		framesRead := uint64(bytesRead) / bytesPerFrame
		for i := uint64(0); i < framesRead*uint64(pWav.channels); i++ {
			pBufferOut[outIdx] = math.Float32frombits(binary.LittleEndian.Uint32(staging[i*4:]))
			outIdx++
		}
		totalFramesRead += framesRead
		framesToRead -= framesRead
		if uint64(bytesRead) < frames*bytesPerFrame {
			break
		}
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_f32__alaw(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	totalFramesRead := uint64(0)

	var sampleData [4096]byte
	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav_alaw_to_f32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_f32__mulaw(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	totalFramesRead := uint64(0)

	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav_mulaw_to_f32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

// DrwavReadPcmFramesF32 mirrors drwav_read_pcm_frames_f32.
func DrwavReadPcmFramesF32(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	if pWav == nil || framesToRead == 0 || pBufferOut == nil {
		return 0
	}

	// Don't try to read more samples than can potentially fit in the output
	// buffer.
	if framesToRead*uint64(pWav.channels)*4 > drwavSizeMax {
		framesToRead = drwavSizeMax / 4 / uint64(pWav.channels)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_PCM {
		return drwav_read_pcm_frames_f32__pcm(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ADPCM {
		return drwav_read_pcm_frames_f32__msadpcm(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_IEEE_FLOAT {
		return drwav_read_pcm_frames_f32__ieee(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ALAW {
		return drwav_read_pcm_frames_f32__alaw(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_MULAW {
		return drwav_read_pcm_frames_f32__mulaw(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_DVI_ADPCM {
		return drwav_read_pcm_frames_f32__ima(pWav, framesToRead, pBufferOut)
	}

	return 0
}

// DrwavReadPcmFramesF32LE mirrors drwav_read_pcm_frames_f32le.
func DrwavReadPcmFramesF32LE(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	framesRead := DrwavReadPcmFramesF32(pWav, framesToRead, pBufferOut)
	if !drwav__is_little_endian() {
		drwav__bswap_samples_f32(pBufferOut, framesRead*uint64(pWav.channels))
	}

	return framesRead
}

// DrwavReadPcmFramesF32BE mirrors drwav_read_pcm_frames_f32be.
func DrwavReadPcmFramesF32BE(pWav *DrWav, framesToRead uint64, pBufferOut []float32) uint64 {
	framesRead := DrwavReadPcmFramesF32(pWav, framesToRead, pBufferOut)
	if drwav__is_little_endian() {
		drwav__bswap_samples_f32(pBufferOut, framesRead*uint64(pWav.channels))
	}

	return framesRead
}

// DrwavU8ToF32 mirrors drwav_u8_to_f32. The DR_WAV_LIBSNDFILE_COMPAT block
// is disabled by default in C and stays absent here.
func DrwavU8ToF32(pOut []float32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		x := float32(pIn[i])
		x = x * 0.00784313725490196078 // 0..255 to 0..2
		x = x - 1                      // 0..2 to -1..1

		pOut[i] = x
	}
}

func drwav_u8_to_f32(pOut []float32, pIn []byte, sampleCount int) {
	DrwavU8ToF32(pOut, pIn, sampleCount)
}

// DrwavS16ToF32 mirrors drwav_s16_to_f32.
func DrwavS16ToF32(pOut []float32, pIn []int16, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = float32(pIn[i]) * 0.000030517578125
	}
}

func drwav_s16_to_f32(pOut []float32, pIn []int16, sampleCount int) {
	DrwavS16ToF32(pOut, pIn, sampleCount)
}

// DrwavS24ToF32 mirrors drwav_s24_to_f32.
func DrwavS24ToF32(pOut []float32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		x := float64(int32(uint32(pIn[i*3+0])<<8|uint32(pIn[i*3+1])<<16|uint32(pIn[i*3+2])<<24) >> 8)
		pOut[i] = float32(x * 0.00000011920928955078125)
	}
}

func drwav_s24_to_f32(pOut []float32, pIn []byte, sampleCount int) {
	DrwavS24ToF32(pOut, pIn, sampleCount)
}

// DrwavS32ToF32 mirrors drwav_s32_to_f32.
func DrwavS32ToF32(pOut []float32, pIn []int32, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = float32(float64(pIn[i]) / 2147483648.0)
	}
}

func drwav_s32_to_f32(pOut []float32, pIn []int32, sampleCount int) {
	DrwavS32ToF32(pOut, pIn, sampleCount)
}

// DrwavF64ToF32 mirrors drwav_f64_to_f32.
func DrwavF64ToF32(pOut []float32, pIn []float64, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = float32(pIn[i])
	}
}

func drwav_f64_to_f32(pOut []float32, pIn []float64, sampleCount int) {
	DrwavF64ToF32(pOut, pIn, sampleCount)
}

// DrwavAlawToF32 mirrors drwav_alaw_to_f32.
func DrwavAlawToF32(pOut []float32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = float32(drwav__alaw_to_s16(pIn[i])) / 32768.0
	}
}

func drwav_alaw_to_f32(pOut []float32, pIn []byte, sampleCount int) {
	DrwavAlawToF32(pOut, pIn, sampleCount)
}

// DrwavMulawToF32 mirrors drwav_mulaw_to_f32.
func DrwavMulawToF32(pOut []float32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = float32(drwav__mulaw_to_s16(pIn[i])) / 32768.0
	}
}

func drwav_mulaw_to_f32(pOut []float32, pIn []byte, sampleCount int) {
	DrwavMulawToF32(pOut, pIn, sampleCount)
}

func drwav__pcm_to_s32(pOut []int32, pIn []byte, totalSampleCount int, bytesPerSample uint32) {
	outIdx := 0

	// Special case for 8-bit sample data because it's treated as unsigned.
	if bytesPerSample == 1 {
		drwav_u8_to_s32(pOut, pIn, totalSampleCount)
		return
	}

	// Slightly more optimal implementation for common formats.
	if bytesPerSample == 2 {
		drwav_s16_to_s32(pOut, byteSliceAsInt16(pIn), totalSampleCount)
		return
	}
	if bytesPerSample == 3 {
		drwav_s24_to_s32(pOut, pIn, totalSampleCount)
		return
	}
	if bytesPerSample == 4 {
		for i := 0; i < totalSampleCount; i++ {
			pOut[outIdx] = int32(binary.LittleEndian.Uint32(pIn[i*4:]))
			outIdx++
		}
		return
	}

	// Anything more than 64 bits per sample is not supported.
	if bytesPerSample > 8 {
		for i := 0; i < totalSampleCount; i++ {
			pOut[i] = 0
		}
		return
	}

	// Generic, slow converter.
	for i := 0; i < totalSampleCount; i++ {
		var sample uint64
		shift := uint((8 - int(bytesPerSample)) * 8)

		j := 0
		for j = 0; j < int(bytesPerSample); j += 1 {
			sample |= uint64(pIn[j]) << shift
			shift += 8
		}

		pIn = pIn[j:]
		pOut[outIdx] = int32(int64(sample) >> 32)
		outIdx++
	}
}

func drwav__ieee_to_s32(pOut []int32, pIn []byte, totalSampleCount int, bytesPerSample uint32) {
	if bytesPerSample == 4 {
		drwav_f32_to_s32(pOut, byteSliceAsFloat32(pIn), totalSampleCount)
		return
	} else if bytesPerSample == 8 {
		drwav_f64_to_s32(pOut, byteSliceAsFloat64(pIn), totalSampleCount)
		return
	} else {
		// Only supporting 32- and 64-bit float. Output silence in all other
		// cases. Contributions welcome for 16-bit float.
		for i := 0; i < totalSampleCount; i++ {
			pOut[i] = 0
		}
		return
	}
}

func drwav_read_pcm_frames_s32__pcm(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	totalFramesRead := uint64(0)
	var sampleData [4096]byte
	var bytesPerFrame uint32

	// Fast path.
	if pWav.translatedFormatTag == DR_WAVE_FORMAT_PCM && pWav.bitsPerSample == 32 {
		// The C version reads raw little-endian bytes straight into the
		// int32 buffer; the port reassembles them explicitly
		// (bit-identical, no unsafe).
		return drwavReadPcmFramesIntoS32LE(pWav, framesToRead, pBufferOut)
	}

	bytesPerFrame = drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav__pcm_to_s32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels), bytesPerFrame/uint32(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

// drwavReadPcmFramesIntoS32LE is the documented replacement for the C
// fast-path type-pun (see drwavReadPcmFramesIntoS16LE).
func drwavReadPcmFramesIntoS32LE(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	var staging [4096]byte
	bytesPerFrame := uint64(drwav_get_bytes_per_pcm_frame(pWav))
	totalFramesRead := uint64(0)
	outIdx := 0

	for framesToRead > 0 {
		frames := framesToRead
		if frames > uint64(len(staging))/bytesPerFrame {
			frames = uint64(len(staging)) / bytesPerFrame
		}
		bytesRead := DrwavReadRaw(pWav, int(frames*bytesPerFrame), staging[:])
		if bytesRead == 0 {
			break
		}
		framesRead := uint64(bytesRead) / bytesPerFrame
		for i := uint64(0); i < framesRead*uint64(pWav.channels); i++ {
			pBufferOut[outIdx] = int32(binary.LittleEndian.Uint32(staging[i*4:]))
			outIdx++
		}
		totalFramesRead += framesRead
		framesToRead -= framesRead
		if uint64(bytesRead) < frames*bytesPerFrame {
			break
		}
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s32__msadpcm(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	// We're just going to borrow the implementation from the
	// drwav_read_pcm_frames_s16() since ADPCM is a little bit more
	// complicated than other formats and duplicating that code is not
	// desirable.
	totalFramesRead := uint64(0)
	var samples16 [2048]int16
	for framesToRead > 0 {
		framesRead := DrwavReadPcmFramesS16(pWav, drwav_min_u64(framesToRead, uint64(len(samples16))/uint64(pWav.channels)), samples16[:])
		if framesRead == 0 {
			break
		}

		drwav_s16_to_s32(pBufferOut, samples16[:], int(framesRead)*int(pWav.channels)) // Safe cast because we're clamping to 2048.

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s32__ima(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	// We're just going to borrow the implementation from the
	// drwav_read_pcm_frames_s16() since IMA-ADPCM is a little bit more
	// complicated than other formats and duplicating that code is not
	// desirable.
	totalFramesRead := uint64(0)
	var samples16 [2048]int16
	for framesToRead > 0 {
		framesRead := DrwavReadPcmFramesS16(pWav, drwav_min_u64(framesToRead, uint64(len(samples16))/uint64(pWav.channels)), samples16[:])
		if framesRead == 0 {
			break
		}

		drwav_s16_to_s32(pBufferOut, samples16[:], int(framesRead)*int(pWav.channels)) // Safe cast because we're clamping to 2048.

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s32__ieee(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	totalFramesRead := uint64(0)
	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav__ieee_to_s32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels), bytesPerFrame/uint32(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s32__alaw(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	totalFramesRead := uint64(0)
	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav_alaw_to_s32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

func drwav_read_pcm_frames_s32__mulaw(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	totalFramesRead := uint64(0)
	var sampleData [4096]byte

	bytesPerFrame := drwav_get_bytes_per_pcm_frame(pWav)
	if bytesPerFrame == 0 {
		return 0
	}

	for framesToRead > 0 {
		framesRead := DrwavReadPcmFrames(pWav, drwav_min_u64(framesToRead, uint64(len(sampleData))/uint64(bytesPerFrame)), sampleData[:])
		if framesRead == 0 {
			break
		}

		drwav_mulaw_to_s32(pBufferOut, sampleData[:], int(framesRead)*int(pWav.channels))

		pBufferOut = pBufferOut[framesRead*uint64(pWav.channels):]
		framesToRead -= framesRead
		totalFramesRead += framesRead
	}

	return totalFramesRead
}

// DrwavReadPcmFramesS32 mirrors drwav_read_pcm_frames_s32.
func DrwavReadPcmFramesS32(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	if pWav == nil || framesToRead == 0 || pBufferOut == nil {
		return 0
	}

	// Don't try to read more samples than can potentially fit in the output
	// buffer.
	if framesToRead*uint64(pWav.channels)*4 > drwavSizeMax {
		framesToRead = drwavSizeMax / 4 / uint64(pWav.channels)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_PCM {
		return drwav_read_pcm_frames_s32__pcm(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ADPCM {
		return drwav_read_pcm_frames_s32__msadpcm(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_IEEE_FLOAT {
		return drwav_read_pcm_frames_s32__ieee(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_ALAW {
		return drwav_read_pcm_frames_s32__alaw(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_MULAW {
		return drwav_read_pcm_frames_s32__mulaw(pWav, framesToRead, pBufferOut)
	}

	if pWav.translatedFormatTag == DR_WAVE_FORMAT_DVI_ADPCM {
		return drwav_read_pcm_frames_s32__ima(pWav, framesToRead, pBufferOut)
	}

	return 0
}

// DrwavReadPcmFramesS32LE mirrors drwav_read_pcm_frames_s32le.
func DrwavReadPcmFramesS32LE(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	framesRead := DrwavReadPcmFramesS32(pWav, framesToRead, pBufferOut)
	if !drwav__is_little_endian() {
		drwav__bswap_samples_s32(pBufferOut, framesRead*uint64(pWav.channels))
	}

	return framesRead
}

// DrwavReadPcmFramesS32BE mirrors drwav_read_pcm_frames_s32be.
func DrwavReadPcmFramesS32BE(pWav *DrWav, framesToRead uint64, pBufferOut []int32) uint64 {
	framesRead := DrwavReadPcmFramesS32(pWav, framesToRead, pBufferOut)
	if drwav__is_little_endian() {
		drwav__bswap_samples_s32(pBufferOut, framesRead*uint64(pWav.channels))
	}

	return framesRead
}

// DrwavU8ToS32 mirrors drwav_u8_to_s32.
func DrwavU8ToS32(pOut []int32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = (int32(pIn[i]) - 128) << 24
	}
}

func drwav_u8_to_s32(pOut []int32, pIn []byte, sampleCount int) { DrwavU8ToS32(pOut, pIn, sampleCount) }

// DrwavS16ToS32 mirrors drwav_s16_to_s32.
func DrwavS16ToS32(pOut []int32, pIn []int16, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = int32(pIn[i]) << 16
	}
}

func drwav_s16_to_s32(pOut []int32, pIn []int16, sampleCount int) {
	DrwavS16ToS32(pOut, pIn, sampleCount)
}

// DrwavS24ToS32 mirrors drwav_s24_to_s32. Note there is no >>8: the 24-bit
// sample lands in the top 24 bits of the 32-bit result, exactly as in C.
func DrwavS24ToS32(pOut []int32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		s0 := uint32(pIn[i*3+0])
		s1 := uint32(pIn[i*3+1])
		s2 := uint32(pIn[i*3+2])

		sample32 := int32(s0<<8 | s1<<16 | s2<<24)
		pOut[i] = sample32
	}
}

func drwav_s24_to_s32(pOut []int32, pIn []byte, sampleCount int) {
	DrwavS24ToS32(pOut, pIn, sampleCount)
}

// DrwavF32ToS32 mirrors drwav_f32_to_s32. The C cast is UB for inputs
// outside the int32 range; both sides rely on the hardware conversion
// (x86-64 CVTTSD2SI-style saturation to INT_MIN) for those inputs.
func DrwavF32ToS32(pOut []int32, pIn []float32, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = int32(2147483648.0 * float64(pIn[i]))
	}
}

func drwav_f32_to_s32(pOut []int32, pIn []float32, sampleCount int) {
	DrwavF32ToS32(pOut, pIn, sampleCount)
}

// DrwavF64ToS32 mirrors drwav_f64_to_s32 (same out-of-range note as
// DrwavF32ToS32).
func DrwavF64ToS32(pOut []int32, pIn []float64, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = int32(2147483648.0 * pIn[i])
	}
}

func drwav_f64_to_s32(pOut []int32, pIn []float64, sampleCount int) {
	DrwavF64ToS32(pOut, pIn, sampleCount)
}

// DrwavAlawToS32 mirrors drwav_alaw_to_s32.
func DrwavAlawToS32(pOut []int32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = int32(drwav__alaw_to_s16(pIn[i])) << 16
	}
}

func drwav_alaw_to_s32(pOut []int32, pIn []byte, sampleCount int) {
	DrwavAlawToS32(pOut, pIn, sampleCount)
}

// DrwavMulawToS32 mirrors drwav_mulaw_to_s32.
func DrwavMulawToS32(pOut []int32, pIn []byte, sampleCount int) {
	for i := 0; i < sampleCount; i++ {
		pOut[i] = int32(drwav__mulaw_to_s16(pIn[i])) << 16
	}
}

func drwav_mulaw_to_s32(pOut []int32, pIn []byte, sampleCount int) {
	DrwavMulawToS32(pOut, pIn, sampleCount)
}

// ---------------------------------------------------------------------------
// open_and_read helpers (dr_wav.h ~4560-4790)
// ---------------------------------------------------------------------------

func drwav__read_pcm_frames_and_close_s16(pWav *DrWav, channels *uint32, sampleRate *uint32, totalFrameCount *uint64) []int16 {
	sampleDataSize := pWav.totalPCMFrameCount * uint64(pWav.channels) * 2
	if sampleDataSize > drwavSizeMax {
		DrwavUninit(pWav)
		return nil // File's too big.
	}

	pSampleData := make([]int16, sampleDataSize/2)

	framesRead := DrwavReadPcmFramesS16(pWav, pWav.totalPCMFrameCount, pSampleData)
	if framesRead != pWav.totalPCMFrameCount {
		DrwavUninit(pWav)
		return nil // There was an error reading the samples.
	}

	DrwavUninit(pWav)

	if sampleRate != nil {
		*sampleRate = pWav.sampleRate
	}
	if channels != nil {
		*channels = uint32(pWav.channels)
	}
	if totalFrameCount != nil {
		*totalFrameCount = pWav.totalPCMFrameCount
	}

	return pSampleData
}

func drwav__read_pcm_frames_and_close_f32(pWav *DrWav, channels *uint32, sampleRate *uint32, totalFrameCount *uint64) []float32 {
	sampleDataSize := pWav.totalPCMFrameCount * uint64(pWav.channels) * 4
	if sampleDataSize > drwavSizeMax {
		DrwavUninit(pWav)
		return nil // File's too big.
	}

	pSampleData := make([]float32, sampleDataSize/4)

	framesRead := DrwavReadPcmFramesF32(pWav, pWav.totalPCMFrameCount, pSampleData)
	if framesRead != pWav.totalPCMFrameCount {
		DrwavUninit(pWav)
		return nil // There was an error reading the samples.
	}

	DrwavUninit(pWav)

	if sampleRate != nil {
		*sampleRate = pWav.sampleRate
	}
	if channels != nil {
		*channels = uint32(pWav.channels)
	}
	if totalFrameCount != nil {
		*totalFrameCount = pWav.totalPCMFrameCount
	}

	return pSampleData
}

func drwav__read_pcm_frames_and_close_s32(pWav *DrWav, channels *uint32, sampleRate *uint32, totalFrameCount *uint64) []int32 {
	sampleDataSize := pWav.totalPCMFrameCount * uint64(pWav.channels) * 4
	if sampleDataSize > drwavSizeMax {
		DrwavUninit(pWav)
		return nil // File's too big.
	}

	pSampleData := make([]int32, sampleDataSize/4)

	framesRead := DrwavReadPcmFramesS32(pWav, pWav.totalPCMFrameCount, pSampleData)
	if framesRead != pWav.totalPCMFrameCount {
		DrwavUninit(pWav)
		return nil // There was an error reading the samples.
	}

	DrwavUninit(pWav)

	if sampleRate != nil {
		*sampleRate = pWav.sampleRate
	}
	if channels != nil {
		*channels = uint32(pWav.channels)
	}
	if totalFrameCount != nil {
		*totalFrameCount = pWav.totalPCMFrameCount
	}

	return pSampleData
}

// DrwavOpenAndReadPcmFramesS16 mirrors drwav_open_and_read_pcm_frames_s16.
func DrwavOpenAndReadPcmFramesS16(onRead DrwavReadProc, onSeek DrwavSeekProc, pUserData any, channelsOut *uint32, sampleRateOut *uint32, totalFrameCountOut *uint64) []int16 {
	var wav DrWav

	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalFrameCountOut != nil {
		*totalFrameCountOut = 0
	}

	if !DrwavInit(&wav, onRead, onSeek, pUserData) {
		return nil
	}

	return drwav__read_pcm_frames_and_close_s16(&wav, channelsOut, sampleRateOut, totalFrameCountOut)
}

// DrwavOpenAndReadPcmFramesF32 mirrors drwav_open_and_read_pcm_frames_f32.
func DrwavOpenAndReadPcmFramesF32(onRead DrwavReadProc, onSeek DrwavSeekProc, pUserData any, channelsOut *uint32, sampleRateOut *uint32, totalFrameCountOut *uint64) []float32 {
	var wav DrWav

	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalFrameCountOut != nil {
		*totalFrameCountOut = 0
	}

	if !DrwavInit(&wav, onRead, onSeek, pUserData) {
		return nil
	}

	return drwav__read_pcm_frames_and_close_f32(&wav, channelsOut, sampleRateOut, totalFrameCountOut)
}

// DrwavOpenAndReadPcmFramesS32 mirrors drwav_open_and_read_pcm_frames_s32.
func DrwavOpenAndReadPcmFramesS32(onRead DrwavReadProc, onSeek DrwavSeekProc, pUserData any, channelsOut *uint32, sampleRateOut *uint32, totalFrameCountOut *uint64) []int32 {
	var wav DrWav

	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalFrameCountOut != nil {
		*totalFrameCountOut = 0
	}

	if !DrwavInit(&wav, onRead, onSeek, pUserData) {
		return nil
	}

	return drwav__read_pcm_frames_and_close_s32(&wav, channelsOut, sampleRateOut, totalFrameCountOut)
}

// DrwavOpenMemoryAndReadPcmFramesS16 mirrors
// drwav_open_memory_and_read_pcm_frames_s16.
func DrwavOpenMemoryAndReadPcmFramesS16(data []byte, channelsOut *uint32, sampleRateOut *uint32, totalFrameCountOut *uint64) []int16 {
	var wav DrWav

	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalFrameCountOut != nil {
		*totalFrameCountOut = 0
	}

	if !DrwavInitMemory(&wav, data) {
		return nil
	}

	return drwav__read_pcm_frames_and_close_s16(&wav, channelsOut, sampleRateOut, totalFrameCountOut)
}

// DrwavOpenMemoryAndReadPcmFramesF32 mirrors
// drwav_open_memory_and_read_pcm_frames_f32.
func DrwavOpenMemoryAndReadPcmFramesF32(data []byte, channelsOut *uint32, sampleRateOut *uint32, totalFrameCountOut *uint64) []float32 {
	var wav DrWav

	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalFrameCountOut != nil {
		*totalFrameCountOut = 0
	}

	if !DrwavInitMemory(&wav, data) {
		return nil
	}

	return drwav__read_pcm_frames_and_close_f32(&wav, channelsOut, sampleRateOut, totalFrameCountOut)
}

// DrwavOpenMemoryAndReadPcmFramesS32 mirrors
// drwav_open_memory_and_read_pcm_frames_s32.
func DrwavOpenMemoryAndReadPcmFramesS32(data []byte, channelsOut *uint32, sampleRateOut *uint32, totalFrameCountOut *uint64) []int32 {
	var wav DrWav

	if channelsOut != nil {
		*channelsOut = 0
	}
	if sampleRateOut != nil {
		*sampleRateOut = 0
	}
	if totalFrameCountOut != nil {
		*totalFrameCountOut = 0
	}

	if !DrwavInitMemory(&wav, data) {
		return nil
	}

	return drwav__read_pcm_frames_and_close_s32(&wav, channelsOut, sampleRateOut, totalFrameCountOut)
}

// drwav_min_u64 mirrors the drwav_min macro for uint64 operands.
func drwav_min_u64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}
