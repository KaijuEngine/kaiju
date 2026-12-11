package soloud

// This file corresponds to include/soloud_wav.h +
// src/audiosource/wav/soloud_wav.cpp (SoLoud 20200207).
//
// Port notes (plan §3.8-3.9):
//   - The four format loaders go through the Phase 6 decoder ports in
//     kaiju/src/soloud/decoders; the C's dr*_init_memory /
//     stb_vorbis_open_memory calls map 1:1.
//   - loadflac reads aReader->mDataPtr/mDataLength directly in C++ (public
//     members of MemoryFile in the snapshot); the Go MemoryFile keeps them
//     unexported, so the equivalent GetMemPtr()/Length() accessors are used.
//   - loadogg's decode loop writes mData + samples + mSampleCount*ch with
//     samples grown by the decoded frame count. If a stream's
//     stb_vorbis_stream_length_in_samples estimate were smaller than the
//     actual decode, the C++ would overflow the heap buffer (UB); Go panics
//     on the slice write instead. All reachable inputs (valid ogg files)
//     satisfy the estimate, exactly like the C++.
//   - new[]/delete[] on mData are GC no-ops; the structural resets
//     (testAndLoadFile's delete[] + zeroing) are kept 1:1.

import (
	"math"

	"kaijuengine.com/soloud/decoders"
)

// makedword mirrors #define MAKEDWORD(a,b,c,d) (((d) << 24) | ((c) << 16) |
// ((b) << 8) | (a)). File::read32 is little-endian, so the tag bytes
// 'O','g','g','S' in the file produce exactly MAKEDWORD('O','g','g','S').
func makedword(a, b, c, d uint32) uint32 {
	return d<<24 | c<<16 | b<<8 | a
}

// WavInstance mirrors class WavInstance: Wav audio source instance.
type WavInstance struct {
	AudioSourceInstance
	// mParent: the Wav this instance plays.
	mParent *Wav
	// mOffset: play offset in samples.
	mOffset uint
}

// NewWavInstance mirrors WavInstance::WavInstance(Wav *aParent).
func NewWavInstance(aParent *Wav) *WavInstance {
	i := NewAudioSourceInstance()
	w := &WavInstance{
		AudioSourceInstance: *i,
		mParent:             aParent,
		mOffset:             0,
	}
	w.vSeek = w.seek
	w.vGetAudio = w.getAudio
	w.vRewind = w.rewind
	w.vHasEnded = w.hasEnded
	return w
}

// asInstance returns the embedded AudioSourceInstance for storage in the
// mixer's voice array (the C++ upcast WavInstance* → AudioSourceInstance*).
// The wrapper stays reachable through the vtable closures.
func (w *WavInstance) asInstance() *AudioSourceInstance {
	return &w.AudioSourceInstance
}

// getAudio mirrors WavInstance::getAudio.
func (w *WavInstance) getAudio(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
	if w.mParent.mData == nil {
		return 0
	}

	dataleft := w.mParent.mSampleCount - w.mOffset
	copylen := dataleft
	if copylen > aSamplesToRead {
		copylen = aSamplesToRead
	}

	for i := uint(0); i < w.mChannels; i++ {
		// memcpy(aBuffer + i * aBufferSize, mData + mOffset + i *
		// mSampleCount, sizeof(float) * copylen)
		copy(aBuffer[i*aBufferSize:i*aBufferSize+copylen],
			w.mParent.mData[w.mOffset+uint(i)*w.mParent.mSampleCount:w.mOffset+uint(i)*w.mParent.mSampleCount+copylen])
	}

	w.mOffset += copylen
	return copylen
}

// A decoded clip can jump directly to its target frame.
func (w *WavInstance) seek(seconds float64, _ []float32, _ uint) Result {
	if !(seconds >= 0) {
		return INVALID_PARAMETER
	}
	seconds = min(seconds, w.mParent.GetLength())
	w.mOffset = min(uint(seconds*float64(w.mParent.mBaseSamplerate)), w.mParent.mSampleCount)
	w.mStreamPosition = seconds
	return SO_NO_ERROR
}

// rewind mirrors WavInstance::rewind.
func (w *WavInstance) rewind() Result {
	w.mOffset = 0
	w.mStreamPosition = 0.0
	return 0
}

// hasEnded mirrors WavInstance::hasEnded.
func (w *WavInstance) hasEnded() bool {
	if w.mFlags&LOOPING == 0 && w.mOffset >= w.mParent.mSampleCount {
		return true
	}
	return false
}

// Wav mirrors class Wav: The audio source class loads files fully into
// memory.
type Wav struct {
	AudioSource
	// mData: the deinterleaved sample data (mSampleCount frames per
	// channel, channel-major like the C++).
	mData []float32
	// mSampleCount: the number of samples per channel.
	mSampleCount uint
}

// DecodedBytes counts the live float32 sample backing.
func (w *Wav) DecodedBytes() int64 { return int64(cap(w.mData)) * 4 }

// NewWav mirrors Wav::Wav().
func NewWav() *Wav {
	w := &Wav{
		AudioSource:  *NewAudioSource(),
		mData:        nil,
		mSampleCount: 0,
	}
	w.vCreateInstance = w.createInstance
	return w
}

// loadwav mirrors result Wav::loadwav(MemoryFile *aReader).
func (w *Wav) loadwav(aReader *MemoryFile) Result {
	var decoder decoders.DrWav

	if !decoders.DrwavInitMemory(&decoder, aReader.GetMemPtr()[:aReader.Length()]) {
		return FILE_LOAD_FAILED
	}

	samples := decoder.TotalPCMFrameCount()

	if samples == 0 {
		decoders.DrwavUninit(&decoder)
		return FILE_LOAD_FAILED
	}

	w.mData = make([]float32, uint(samples)*uint(decoder.Channels()))
	w.mBaseSamplerate = float32(decoder.SampleRate())
	w.mSampleCount = uint(samples)
	w.mChannels = uint(decoder.Channels())

	var tmp [512 * MAX_CHANNELS]float32
	for i := uint(0); i < w.mSampleCount; i += 512 {
		blockSize := w.mSampleCount - i
		if blockSize > 512 {
			blockSize = 512
		}
		decoders.DrwavReadPcmFramesF32(&decoder, uint64(blockSize), tmp[:])
		for j := uint(0); j < blockSize; j++ {
			for k := uint(0); k < uint(decoder.Channels()); k++ {
				w.mData[k*w.mSampleCount+i+j] = tmp[j*uint(decoder.Channels())+k]
			}
		}
	}
	decoders.DrwavUninit(&decoder)

	return SO_NO_ERROR
}

// loadogg mirrors result Wav::loadogg(MemoryFile *aReader).
func (w *Wav) loadogg(aReader *MemoryFile) Result {
	e := 0
	vorbis := decoders.StbVorbisOpenMemory(aReader.GetMemPtr()[:aReader.Length()], &e)

	if vorbis == nil {
		return FILE_LOAD_FAILED
	}

	info := decoders.StbVorbisGetInfo(vorbis)
	w.mBaseSamplerate = float32(info.SampleRate)
	samples := uint(decoders.StbVorbisStreamLengthInSamples(vorbis))

	if info.Channels > MAX_CHANNELS {
		w.mChannels = MAX_CHANNELS
	} else {
		w.mChannels = uint(info.Channels)
	}
	w.mData = make([]float32, samples*w.mChannels)
	w.mSampleCount = samples
	samples = 0
	for {
		var outputs [][]float32
		n := decoders.StbVorbisGetFrameFloat(vorbis, nil, &outputs)
		if n == 0 {
			break
		}

		for ch := uint(0); ch < w.mChannels; ch++ {
			copy(w.mData[samples+w.mSampleCount*ch:samples+w.mSampleCount*ch+uint(n)], outputs[ch])
		}

		samples += uint(n)
	}
	decoders.StbVorbisClose(vorbis)

	return 0
}

// loadmp3 mirrors result Wav::loadmp3(MemoryFile *aReader).
func (w *Wav) loadmp3(aReader *MemoryFile) Result {
	var decoder decoders.Drmp3

	if !decoders.Drmp3InitMemory(&decoder, aReader.GetMemPtr()[:aReader.Length()], nil) {
		return FILE_LOAD_FAILED
	}

	samples := decoders.Drmp3GetPcmFrameCount(&decoder)

	if samples == 0 {
		decoders.Drmp3Uninit(&decoder)
		return FILE_LOAD_FAILED
	}

	w.mData = make([]float32, uint(samples)*uint(decoder.Channels()))
	w.mBaseSamplerate = float32(decoder.SampleRate())
	w.mSampleCount = uint(samples)
	w.mChannels = uint(decoder.Channels())
	decoders.Drmp3SeekToPcmFrame(&decoder, 0)

	var tmp [512 * MAX_CHANNELS]float32
	for i := uint(0); i < w.mSampleCount; i += 512 {
		blockSize := w.mSampleCount - i
		if blockSize > 512 {
			blockSize = 512
		}
		decoders.Drmp3ReadPcmFramesF32(&decoder, uint64(blockSize), tmp[:])
		for j := uint(0); j < blockSize; j++ {
			for k := uint(0); k < uint(decoder.Channels()); k++ {
				w.mData[k*w.mSampleCount+i+j] = tmp[j*uint(decoder.Channels())+k]
			}
		}
	}
	decoders.Drmp3Uninit(&decoder)

	return SO_NO_ERROR
}

// loadflac mirrors result Wav::loadflac(MemoryFile *aReader).
func (w *Wav) loadflac(aReader *MemoryFile) Result {
	decoder := decoders.DrflacOpenMemory(aReader.GetMemPtr()[:aReader.Length()])

	if decoder == nil {
		return FILE_LOAD_FAILED
	}

	samples := decoder.TotalPCMFrameCount

	if samples == 0 {
		decoders.DrflacClose(decoder)
		return FILE_LOAD_FAILED
	}

	w.mData = make([]float32, uint(samples)*uint(decoder.Channels))
	w.mBaseSamplerate = float32(decoder.SampleRate)
	w.mSampleCount = uint(samples)
	w.mChannels = uint(decoder.Channels)
	decoders.DrflacSeekToPcmFrame(decoder, 0)

	var tmp [512 * MAX_CHANNELS]float32
	for i := uint(0); i < w.mSampleCount; i += 512 {
		blockSize := w.mSampleCount - i
		if blockSize > 512 {
			blockSize = 512
		}
		decoders.DrflacReadPcmFramesF32(decoder, uint64(blockSize), tmp[:])
		for j := uint(0); j < blockSize; j++ {
			for k := uint(0); k < uint(decoder.Channels); k++ {
				w.mData[k*w.mSampleCount+i+j] = tmp[j*uint(decoder.Channels)+k]
			}
		}
	}
	decoders.DrflacClose(decoder)

	return SO_NO_ERROR
}

// testAndLoadFile mirrors result Wav::testAndLoadFile(MemoryFile *aReader).
func (w *Wav) testAndLoadFile(aReader *MemoryFile) Result {
	// delete[] mData — GC no-op; the 1:1 state reset is kept.
	w.mData = nil
	w.mSampleCount = 0
	w.mChannels = 1
	tag := Read32(aReader)
	if tag == makedword('O', 'g', 'g', 'S') {
		return w.loadogg(aReader)
	} else if tag == makedword('R', 'I', 'F', 'F') {
		return w.loadwav(aReader)
	} else if tag == makedword('f', 'L', 'a', 'C') {
		return w.loadflac(aReader)
	} else if w.loadmp3(aReader) == SO_NO_ERROR {
		return SO_NO_ERROR
	}

	return FILE_LOAD_FAILED
}

// Load mirrors result Wav::load(const char *aFilename): load a sample from
// a file.
func (w *Wav) Load(aFilename string) Result {
	if aFilename == "" {
		return INVALID_PARAMETER
	}
	w.Stop()
	dr := NewDiskFile()
	res := dr.Open(aFilename)
	if res == SO_NO_ERROR {
		defer dr.Close()
		return w.LoadFile(dr)
	}
	return res
}

// LoadMem mirrors result Wav::loadMem(const unsigned char *aMem, unsigned
// int aLength, bool aCopy, bool aTakeOwnership): load a sample from memory.
func (w *Wav) LoadMem(aMem []byte, aLength uint32, aCopy bool, aTakeOwnership bool) Result {
	if aMem == nil || aLength == 0 {
		return INVALID_PARAMETER
	}
	w.Stop()

	dr := NewMemoryFile()
	dr.OpenMem(aMem, aLength, aCopy, aTakeOwnership)
	return w.testAndLoadFile(dr)
}

// LoadFile mirrors result Wav::loadFile(File *aFile): load a sample from a
// file, reading it fully into memory first.
func (w *Wav) LoadFile(aFile File) Result {
	if aFile == nil {
		return INVALID_PARAMETER
	}
	w.Stop()

	mr := NewMemoryFile()
	res := mr.OpenFileToMem(aFile)

	if res != SO_NO_ERROR {
		return res
	}
	return w.testAndLoadFile(mr)
}

// createInstance mirrors AudioSourceInstance *Wav::createInstance().
func (w *Wav) createInstance() *AudioSourceInstance {
	return NewWavInstance(w).asInstance()
}

// GetLength mirrors time Wav::getLength().
func (w *Wav) GetLength() float64 {
	if w.mBaseSamplerate == 0 {
		return 0
	}
	return float64(w.mSampleCount) / float64(w.mBaseSamplerate)
}

// LoadRawWave8 mirrors result Wav::loadRawWave8(unsigned char *aMem,
// unsigned int aLength, float aSamplerate, unsigned int aChannels): load
// raw 8-bit signed PCM data. Note: the C++ treats the bytes as *signed*
// values offset by 128.
func (w *Wav) LoadRawWave8(aMem []byte, aLength uint, aSamplerate float32, aChannels uint) Result {
	if aMem == nil || aLength == 0 || aSamplerate <= 0 || aChannels < 1 {
		return INVALID_PARAMETER
	}
	w.Stop()
	w.mData = make([]float32, aLength)
	w.mSampleCount = aLength / aChannels
	w.mChannels = aChannels
	w.mBaseSamplerate = aSamplerate
	for i := uint(0); i < aLength; i++ {
		w.mData[i] = (float32(int8(aMem[i])) - 128) / float32(0x80)
	}
	return SO_NO_ERROR
}

// LoadRawWave16 mirrors result Wav::loadRawWave16(short *aMem, unsigned int
// aLength, float aSamplerate, unsigned int aChannels): load raw 16-bit
// signed PCM data. aLength is the number of int16 elements (like the C++
// short count), which may be smaller than len(aMem).
func (w *Wav) LoadRawWave16(aMem []int16, aLength uint, aSamplerate float32, aChannels uint) Result {
	if aMem == nil || aLength == 0 || aSamplerate <= 0 || aChannels < 1 {
		return INVALID_PARAMETER
	}
	w.Stop()
	w.mData = make([]float32, aLength)
	w.mSampleCount = aLength / aChannels
	w.mChannels = aChannels
	w.mBaseSamplerate = aSamplerate
	for i := uint(0); i < aLength; i++ {
		w.mData[i] = float32(aMem[i]) / float32(0x8000)
	}
	return SO_NO_ERROR
}

// LoadRawWave mirrors result Wav::loadRawWave(float *aMem, unsigned int
// aLength, float aSamplerate, unsigned int aChannels, bool aCopy, bool
// aTakeOwndership): load raw float PCM data. (The C++ parameter is really
// spelled "aTakeOwndership".) When aCopy is false and aTakeOwnership is
// true the slice is used directly, mirroring the pointer takeover.
func (w *Wav) LoadRawWave(aMem []float32, aLength uint, aSamplerate float32, aChannels uint, aCopy bool, aTakeOwnership bool) Result {
	if aMem == nil || aLength == 0 || aSamplerate <= 0 || aChannels < 1 {
		return INVALID_PARAMETER
	}
	w.Stop()
	if aCopy || !aTakeOwnership {
		w.mData = make([]float32, aLength)
		copy(w.mData, aMem[:aLength])
	} else {
		w.mData = aMem[:aLength]
	}
	w.mSampleCount = aLength / aChannels
	w.mChannels = aChannels
	w.mBaseSamplerate = aSamplerate
	return SO_NO_ERROR
}

// generateTestWave mirrors generateTestWave() from sanity.cpp: builds the
// 16044-byte test WAV (mono 8-bit 8000 Hz, 16000 samples of
// ((i&1)?1:-1)*(char)((sin(i*i * 0.000001) * 0x7f) + i)) and loads it into
// aWav. Lives next to the Wav port so both the suite and Phase 7 tests can
// use it; the byte generation must match the C++ bit-exactly (the golden
// lastknown.wav depends on it).
func generateTestWave(aWav *Wav) {
	buf := make([]byte, 16044)
	copy(buf, []byte{
		0x52, 0x49, 0x46, 0x46, // RIFF
		0xa4, 0x3e, 0x00, 0x00, // length of file - 8
		0x57, 0x41, 0x56, 0x45, // WAVE
		0x66, 0x6d, 0x74, 0x20, // fmt
		0x10, 0x00, 0x00, 0x00, // PCM block
		0x01, 0x00, // Uncompressed PCM
		0x01, 0x00, // Channels (mono)
		0x40, 0x1f, 0x00, 0x00, // 8000Hz
		0x40, 0x1f, 0x00, 0x00, // 8000 bytes per sec
		0x01, 0x00, // Number of bytes per sample for all channels
		0x08, 0x00, // Bits per channel
		0x64, 0x61, 0x74, 0x61, // data
		0x80, 0x3e, 0x00, 0x00, // bytes of data
		// 44 bytes up to this point
	})
	for i := 0; i < 16000; i++ {
		// C++: ((i&1)?1:-1)*(char)((sin(i*i * 0.000001) * 0x7f) + i)
		// The (char) cast truncates toward zero and wraps to int8; the
		// ±1 multiply then wraps again on the unsigned char store.
		v := int(math.Sin(float64(i*i)*0.000001)*0x7f + float64(i))
		c := int(int8(v))
		if i&1 == 0 {
			c = -c
		}
		buf[i+44] = byte(c)
	}
	aWav.LoadMem(buf, uint32(len(buf)), true, false)
}
