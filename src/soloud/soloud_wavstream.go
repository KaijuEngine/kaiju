package soloud

// This file corresponds to include/soloud_wavstream.h +
// src/audiosource/wav/soloud_wavstream.cpp (SoLoud 20200207).
//
// Port notes:
//   - The C++ dr*_read_func/dr*_seek_func shims adapt FILE* (via the
//     filehack) to the decoder callbacks; the Go port adapts the File
//     interface the same way. File::seek is absolute-only, so the
//     SEEK_CUR origin is composed from File::pos() exactly like the
//     decoder ports' own file shims.
//   - The codec union becomes four fields (mOgg/mFlac/mMp3/mWav); exactly
//     one is non-nil per the filetype, mirroring the C++ union.
//   - The ~WavStreamInstance dtor (codec close + delete mFile when not the
//     parent's stream file) has no Go counterpart: instances are dropped
//     by stopVoice_internal's GC no-op delete. os.File handles opened by
//     the instance are reclaimed by the runtime finalizer; codec state is
//     pure Go data. (Same policy as ~Wav / ~Soloud.)
//   - WavStreamInstance::hasEnded does NOT check the LOOPING flag (unlike
//     WavInstance::hasEnded) — an upstream quirk, kept 1:1.

import (
	"kaijuengine.com/soloud/decoders"
)

// WAVSTREAM_FILETYPE mirrors enum WAVSTREAM_FILETYPE.
const (
	WAVSTREAM_WAV  = 0
	WAVSTREAM_OGG  = 1
	WAVSTREAM_FLAC = 2
	WAVSTREAM_MP3  = 3
)

// drwavReadFunc mirrors drwav_read_func.
func drwavReadFunc(pUserData any, pBufferOut []byte) int {
	fp := pUserData.(decoders.File)
	return int(fp.Read(pBufferOut))
}

// drmp3ReadFunc mirrors drmp3_read_func.
func drmp3ReadFunc(pUserData any, pBufferOut []byte) int {
	fp := pUserData.(decoders.File)
	return int(fp.Read(pBufferOut))
}

// drflacReadFunc mirrors drflac_read_func.
func drflacReadFunc(pUserData any, pBufferOut []byte) int {
	fp := pUserData.(decoders.File)
	return int(fp.Read(pBufferOut))
}

// drflacSeekFunc mirrors drflac_seek_func.
func drflacSeekFunc(pUserData any, offset int, origin decoders.DrflacSeekOrigin) bool {
	fp := pUserData.(decoders.File)
	if origin != decoders.DrflacSeekOriginStart {
		offset += int(fp.Pos())
	}
	fp.Seek(offset)
	return true
}

// drmp3SeekFunc mirrors drmp3_seek_func.
func drmp3SeekFunc(pUserData any, offset int, origin decoders.Drmp3SeekOrigin) bool {
	fp := pUserData.(decoders.File)
	if origin != decoders.Drmp3SeekOriginStart {
		offset += int(fp.Pos())
	}
	fp.Seek(offset)
	return true
}

// drwavSeekFunc mirrors drwav_seek_func.
func drwavSeekFunc(pUserData any, offset int, origin decoders.DrwavSeekOrigin) bool {
	fp := pUserData.(decoders.File)
	if origin != decoders.DrwavSeekOriginStart {
		offset += int(fp.Pos())
	}
	fp.Seek(offset)
	return true
}

// WavStreamInstance mirrors class WavStreamInstance.
type WavStreamInstance struct {
	AudioSourceInstance
	// mParent: the WavStream this instance plays.
	mParent *WavStream
	// mOffset: play offset in samples.
	mOffset uint
	// mFile: the stream's file (owned unless it is the parent's
	// mStreamFile, mirroring the C++ delete rule).
	mFile File
	// The codec union: exactly one is non-nil.
	mOgg  *decoders.StbVorbis
	mFlac *decoders.Drflac
	mMp3  *decoders.Drmp3
	mWav  *decoders.DrWav
	// mOggFrameSize / mOggFrameOffset: ogg frame buffering.
	mOggFrameSize   uint
	mOggFrameOffset uint
	// mOggOutputs: the decoder's channel views (the C's float**).
	mOggOutputs [][]float32
}

// NewWavStreamInstance mirrors WavStreamInstance::WavStreamInstance(WavStream *aParent).
func NewWavStreamInstance(aParent *WavStream) *WavStreamInstance {
	i := *NewAudioSourceInstance()
	w := &WavStreamInstance{
		AudioSourceInstance: i,
		mParent:             aParent,
		mOffset:             0,
		mFile:               nil,
	}
	w.vGetAudio = w.getAudio
	w.vRewind = w.rewind
	w.vHasEnded = w.hasEnded

	if aParent.mMemFile != nil {
		mf := NewMemoryFile()
		w.mFile = mf
		mf.OpenMem(aParent.mMemFile.GetMemPtr(), aParent.mMemFile.Length(), false, false)
	} else if aParent.mFilename != "" {
		df := NewDiskFile()
		w.mFile = df
		df.Open(aParent.mFilename)
	} else if aParent.mStreamFile != nil {
		w.mFile = aParent.mStreamFile
		w.mFile.Seek(0) // stb_vorbis assumes file offset to be at start of ogg
	} else {
		return w
	}

	if w.mFile != nil {
		switch aParent.mFiletype {
		case WAVSTREAM_WAV:
			w.mWav = &decoders.DrWav{}
			if !decoders.DrwavInit(w.mWav, drwavReadFunc, drwavSeekFunc, decoders.File(w.mFile)) {
				w.mWav = nil
				if w.mFile != File(aParent.mStreamFile) {
					// delete mFile — GC no-op.
				}
				w.mFile = nil
			}
		case WAVSTREAM_OGG:
			w.mOgg = decoders.StbVorbisOpenFile(decoders.File(w.mFile), false, nil)
			if w.mOgg == nil {
				if w.mFile != File(aParent.mStreamFile) {
					// delete mFile — GC no-op.
				}
				w.mFile = nil
			}
			w.mOggFrameSize = 0
			w.mOggFrameOffset = 0
			w.mOggOutputs = nil
		case WAVSTREAM_FLAC:
			w.mFlac = decoders.DrflacOpen(drflacReadFunc, drflacSeekFunc, decoders.File(w.mFile))
			if w.mFlac == nil {
				if w.mFile != File(aParent.mStreamFile) {
					// delete mFile — GC no-op.
				}
				w.mFile = nil
			}
		case WAVSTREAM_MP3:
			w.mMp3 = &decoders.Drmp3{}
			if !decoders.Drmp3Init(w.mMp3, drmp3ReadFunc, drmp3SeekFunc, decoders.File(w.mFile), nil) {
				w.mMp3 = nil
				if w.mFile != File(aParent.mStreamFile) {
					// delete mFile — GC no-op.
				}
				w.mFile = nil
			}
		default:
			if w.mFile != File(aParent.mStreamFile) {
				// delete mFile — GC no-op.
			}
			w.mFile = nil
			return w
		}
	}
	return w
}

// asInstance returns the embedded AudioSourceInstance for storage in the
// mixer's voice array (the C++ upcast).
func (w *WavStreamInstance) asInstance() *AudioSourceInstance {
	return &w.AudioSourceInstance
}

// getOggData mirrors static getOggData.
func getOggData(aOggOutputs [][]float32, aBuffer []float32, aSamples int, aPitch int, aFrameSize int, aFrameOffset int, aChannels int) int {
	if aFrameSize <= 0 {
		return 0
	}

	samples := aSamples
	if aFrameSize-aFrameOffset < samples {
		samples = aFrameSize - aFrameOffset
	}

	for i := 0; i < aChannels; i++ {
		// memcpy(aBuffer + aPitch * i, aOggOutputs[i] + aFrameOffset,
		//        sizeof(float) * samples)
		copy(aBuffer[aPitch*i:aPitch*i+samples], aOggOutputs[i][aFrameOffset:aFrameOffset+samples])
	}
	return samples
}

// getAudio mirrors WavStreamInstance::getAudio.
func (w *WavStreamInstance) getAudio(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
	offset := uint(0)
	if w.mFile == nil {
		return 0
	}
	switch w.mParent.mFiletype {
	case WAVSTREAM_FLAC:
		for i := uint(0); i < aSamplesToRead; i += 512 {
			var tmp [512 * MAX_CHANNELS]float32
			blockSize := aSamplesToRead - i
			if blockSize > 512 {
				blockSize = 512
			}
			offset += uint(decoders.DrflacReadPcmFramesF32(w.mFlac, uint64(blockSize), tmp[:]))

			for j := uint(0); j < blockSize; j++ {
				for k := uint(0); k < w.mChannels; k++ {
					aBuffer[k*aSamplesToRead+i+j] = tmp[j*uint(w.mFlac.Channels)+k]
				}
			}
		}
		w.mOffset += offset
		return offset
	case WAVSTREAM_MP3:
		for i := uint(0); i < aSamplesToRead; i += 512 {
			var tmp [512 * MAX_CHANNELS]float32
			blockSize := aSamplesToRead - i
			if blockSize > 512 {
				blockSize = 512
			}
			offset += uint(decoders.Drmp3ReadPcmFramesF32(w.mMp3, uint64(blockSize), tmp[:]))

			for j := uint(0); j < blockSize; j++ {
				for k := uint(0); k < w.mChannels; k++ {
					aBuffer[k*aSamplesToRead+i+j] = tmp[j*uint(w.mMp3.Channels())+k]
				}
			}
		}
		w.mOffset += offset
		return offset
	case WAVSTREAM_OGG:
		if w.mOggFrameOffset < w.mOggFrameSize {
			b := getOggData(w.mOggOutputs, aBuffer, int(aSamplesToRead), int(aBufferSize), int(w.mOggFrameSize), int(w.mOggFrameOffset), int(w.mChannels))
			w.mOffset += uint(b)
			offset += uint(b)
			w.mOggFrameOffset += uint(b)
		}

		for offset < aSamplesToRead {
			w.mOggFrameSize = uint(decoders.StbVorbisGetFrameFloat(w.mOgg, nil, &w.mOggOutputs))
			w.mOggFrameOffset = 0
			b := getOggData(w.mOggOutputs, aBuffer[offset:], int(aSamplesToRead-offset), int(aBufferSize), int(w.mOggFrameSize), int(w.mOggFrameOffset), int(w.mChannels))
			w.mOffset += uint(b)
			offset += uint(b)
			w.mOggFrameOffset += uint(b)

			if w.mOffset >= w.mParent.mSampleCount || b == 0 {
				w.mOffset += offset
				return offset
			}
		}
	case WAVSTREAM_WAV:
		for i := uint(0); i < aSamplesToRead; i += 512 {
			var tmp [512 * MAX_CHANNELS]float32
			blockSize := aSamplesToRead - i
			if blockSize > 512 {
				blockSize = 512
			}
			offset += uint(decoders.DrwavReadPcmFramesF32(w.mWav, uint64(blockSize), tmp[:]))

			for j := uint(0); j < blockSize; j++ {
				for k := uint(0); k < w.mChannels; k++ {
					aBuffer[k*aSamplesToRead+i+j] = tmp[j*uint(w.mWav.Channels())+k]
				}
			}
		}
		w.mOffset += offset
		return offset
	}
	return aSamplesToRead
}

// rewind mirrors WavStreamInstance::rewind.
func (w *WavStreamInstance) rewind() Result {
	switch w.mParent.mFiletype {
	case WAVSTREAM_OGG:
		if w.mOgg != nil {
			decoders.StbVorbisSeekStart(w.mOgg)
		}
	case WAVSTREAM_FLAC:
		if w.mFlac != nil {
			decoders.DrflacSeekToPcmFrame(w.mFlac, 0)
		}
	case WAVSTREAM_MP3:
		if w.mMp3 != nil {
			decoders.Drmp3SeekToPcmFrame(w.mMp3, 0)
		}
	case WAVSTREAM_WAV:
		if w.mWav != nil {
			decoders.DrwavSeekToPcmFrame(w.mWav, 0)
		}
	}
	w.mOffset = 0
	w.mStreamPosition = 0.0
	return 0
}

// hasEnded mirrors WavStreamInstance::hasEnded. Note: no LOOPING check —
// an upstream quirk kept 1:1 (see the file header).
func (w *WavStreamInstance) hasEnded() bool {
	if w.mOffset >= w.mParent.mSampleCount {
		return true
	}
	return false
}

// WavStream mirrors class WavStream: audio source that streams files from
// disk or memory.
type WavStream struct {
	AudioSource
	// mFiletype: one of the WAVSTREAM_* constants.
	mFiletype int
	// mFilename: the file to open in the instances ("" when unused).
	mFilename string
	// mMemFile: memory file to stream from (nil when unused).
	mMemFile *MemoryFile
	// mStreamFile: caller-provided file to stream from (nil when unused).
	mStreamFile File
	// mSampleCount: the number of samples per channel.
	mSampleCount uint
}

// NewWavStream mirrors WavStream::WavStream().
func NewWavStream() *WavStream {
	w := &WavStream{
		AudioSource:  *NewAudioSource(),
		mFilename:    "",
		mSampleCount: 0,
		mFiletype:    WAVSTREAM_WAV,
		mMemFile:     nil,
		mStreamFile:  nil,
	}
	w.vCreateInstance = w.createInstance
	return w
}

// loadwav mirrors result WavStream::loadwav(File *fp).
func (w *WavStream) loadwav(fp File) Result {
	fp.Seek(0)
	var decoder decoders.DrWav

	if !decoders.DrwavInit(&decoder, drwavReadFunc, drwavSeekFunc, decoders.File(fp)) {
		return FILE_LOAD_FAILED
	}

	w.mChannels = uint(decoder.Channels())
	if w.mChannels > MAX_CHANNELS {
		w.mChannels = MAX_CHANNELS
	}

	w.mBaseSamplerate = float32(decoder.SampleRate())
	w.mSampleCount = uint(decoder.TotalPCMFrameCount())
	w.mFiletype = WAVSTREAM_WAV
	decoders.DrwavUninit(&decoder)

	return SO_NO_ERROR
}

// loadogg mirrors result WavStream::loadogg(File *fp).
func (w *WavStream) loadogg(fp File) Result {
	fp.Seek(0)
	v := decoders.StbVorbisOpenFile(decoders.File(fp), false, nil)
	if v == nil {
		return FILE_LOAD_FAILED
	}
	info := decoders.StbVorbisGetInfo(v)
	w.mChannels = uint(info.Channels)
	if info.Channels > MAX_CHANNELS {
		w.mChannels = MAX_CHANNELS
	}
	w.mBaseSamplerate = float32(info.SampleRate)
	samples := decoders.StbVorbisStreamLengthInSamples(v)
	decoders.StbVorbisClose(v)
	w.mFiletype = WAVSTREAM_OGG

	w.mSampleCount = uint(samples)

	return 0
}

// loadflac mirrors result WavStream::loadflac(File *fp).
func (w *WavStream) loadflac(fp File) Result {
	fp.Seek(0)
	decoder := decoders.DrflacOpen(drflacReadFunc, drflacSeekFunc, decoders.File(fp))

	if decoder == nil {
		return FILE_LOAD_FAILED
	}

	w.mChannels = uint(decoder.Channels)
	if int(w.mChannels) > MAX_CHANNELS {
		w.mChannels = MAX_CHANNELS
	}

	w.mBaseSamplerate = float32(decoder.SampleRate)
	w.mSampleCount = uint(decoder.TotalPCMFrameCount)
	w.mFiletype = WAVSTREAM_FLAC
	decoders.DrflacClose(decoder)

	return SO_NO_ERROR
}

// loadmp3 mirrors result WavStream::loadmp3(File *fp).
func (w *WavStream) loadmp3(fp File) Result {
	fp.Seek(0)
	var decoder decoders.Drmp3
	if !decoders.Drmp3Init(&decoder, drmp3ReadFunc, drmp3SeekFunc, decoders.File(fp), nil) {
		return FILE_LOAD_FAILED
	}

	w.mChannels = uint(decoder.Channels())
	if w.mChannels > MAX_CHANNELS {
		w.mChannels = MAX_CHANNELS
	}

	samples := decoders.Drmp3GetPcmFrameCount(&decoder)

	w.mBaseSamplerate = float32(decoder.SampleRate())
	w.mSampleCount = uint(samples)
	w.mFiletype = WAVSTREAM_MP3
	decoders.Drmp3Uninit(&decoder)

	return SO_NO_ERROR
}

// Load mirrors result WavStream::load(const char *aFilename).
func (w *WavStream) Load(aFilename string) Result {
	// delete[] mFilename; delete mMemFile — GC no-ops; the 1:1 state reset
	// is kept.
	w.mMemFile = nil
	w.mFilename = ""
	w.mSampleCount = 0
	fp := NewDiskFile()
	res := fp.Open(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	defer fp.Close()

	w.mFilename = aFilename

	res = w.parse(fp)

	if res != SO_NO_ERROR {
		w.mFilename = ""
		return res
	}

	return 0
}

// LoadMem mirrors result WavStream::loadMem(const unsigned char *aData,
// unsigned int aDataLen, bool aCopy, bool aTakeOwnership).
func (w *WavStream) LoadMem(aData []byte, aDataLen uint32, aCopy bool, aTakeOwnership bool) Result {
	w.mStreamFile = nil
	w.mMemFile = nil
	w.mFilename = ""
	w.mSampleCount = 0

	if aData == nil || aDataLen == 0 {
		return INVALID_PARAMETER
	}

	mf := NewMemoryFile()
	res := mf.OpenMem(aData, aDataLen, aCopy, aTakeOwnership)
	if res != SO_NO_ERROR {
		return res
	}

	res = w.parse(mf)

	if res != SO_NO_ERROR {
		return res
	}

	w.mMemFile = mf

	return 0
}

// LoadToMem mirrors result WavStream::loadToMem(const char *aFilename).
func (w *WavStream) LoadToMem(aFilename string) Result {
	df := NewDiskFile()
	res := df.Open(aFilename)
	if res == SO_NO_ERROR {
		defer df.Close()
		res = w.LoadFileToMem(df)
	}
	return res
}

// LoadFile mirrors result WavStream::loadFile(File *aFile).
func (w *WavStream) LoadFile(aFile File) Result {
	w.mStreamFile = nil
	w.mMemFile = nil
	w.mFilename = ""
	w.mSampleCount = 0

	res := w.parse(aFile)

	if res != SO_NO_ERROR {
		return res
	}

	w.mStreamFile = aFile

	return 0
}

// LoadFileToMem mirrors result WavStream::loadFileToMem(File *aFile).
func (w *WavStream) LoadFileToMem(aFile File) Result {
	w.mStreamFile = nil
	w.mMemFile = nil
	w.mFilename = ""
	w.mSampleCount = 0

	mf := NewMemoryFile()
	res := mf.OpenFileToMem(aFile)
	if res != SO_NO_ERROR {
		return res
	}

	res = w.parse(mf)

	if res != SO_NO_ERROR {
		return res
	}

	w.mMemFile = mf

	return res
}

// parse mirrors result WavStream::parse(File *aFile). (Public in the C++
// header.)
func (w *WavStream) parse(aFile File) Result {
	tag := Read32(aFile)
	res := SO_NO_ERROR
	if tag == makedword('O', 'g', 'g', 'S') {
		res = w.loadogg(aFile)
	} else if tag == makedword('R', 'I', 'F', 'F') {
		res = w.loadwav(aFile)
	} else if tag == makedword('f', 'L', 'a', 'C') {
		res = w.loadflac(aFile)
	} else if w.loadmp3(aFile) == SO_NO_ERROR {
		res = SO_NO_ERROR
	} else {
		res = FILE_LOAD_FAILED
	}
	return res
}

// createInstance mirrors AudioSourceInstance *WavStream::createInstance().
func (w *WavStream) createInstance() *AudioSourceInstance {
	return NewWavStreamInstance(w).asInstance()
}

// GetLength mirrors time WavStream::getLength().
func (w *WavStream) GetLength() float64 {
	if w.mBaseSamplerate == 0 {
		return 0
	}
	return float64(w.mSampleCount) / float64(w.mBaseSamplerate)
}
