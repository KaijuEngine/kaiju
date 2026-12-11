package soloud

// This file corresponds to include/soloud_tedsid.h +
// src/audiosource/tedsid/soloud_tedsid.cpp (SoLoud 20200207).
//
// The SIDsound and TED emulators live in soloud_sid.go / soloud_ted.go.

// TedSid mirrors class SoLoud::TedSid.
type TedSid struct {
	AudioSource
	// mFile: the dump file (owned when loaded via Load/LoadToMem/
	// LoadFileToMem or copied into a MemoryFile).
	mFile File
	// mModel: the SID model byte from the dump header.
	mModel int
	// mFileOwned: whether mFile must be released with the source.
	mFileOwned bool
}

// TedSidInstance mirrors class SoLoud::TedSidInstance.
type TedSidInstance struct {
	AudioSourceInstance
	mParent      *TedSid
	mSID         *SIDsound
	mTED         *TED
	mSampleCount uint
	mNextReg     int
	mNextVal     int
	mRegValues   [128]int
}

// NewTedSidInstance mirrors TedSidInstance::TedSidInstance(TedSid *aParent).
func NewTedSidInstance(aParent *TedSid) *TedSidInstance {
	i := NewAudioSourceInstance()
	t := &TedSidInstance{
		AudioSourceInstance: *i,
		mParent:             aParent,
	}
	t.mSID = NewSIDsound(uint32(aParent.mModel), 0)
	t.mSID.SetFrequency(0)
	t.mSID.SetSampleRate(TED_SOUND_CLOCK)
	t.mSID.SetFrequency(1)

	t.mTED = NewTED()
	t.mTED.OscillatorInit()

	t.mNextReg = 100 // NOP
	t.mNextVal = 0
	for j := 0; j < 128; j++ {
		t.mRegValues[j] = 0
	}
	t.vGetAudio = t.getAudio
	t.vHasEnded = t.hasEnded
	t.vGetInfo = t.getInfo
	return t
}

// getAudio mirrors TedSidInstance::getAudio.
func (t *TedSidInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	for i := uint(0); i < aSamplesToRead; i++ {
		t.tick()
		var sample [1]int16
		t.mSID.CalcSamples(sample[:], 1)
		var tedsample [1]int16
		t.mTED.RenderSound(1, tedsample[:])
		aBuffer[i] = float32(int32(sample[0])+int32(tedsample[0])) / 8192.0
		t.mSampleCount--
	}
	return aSamplesToRead
}

// tick mirrors void TedSidInstance::tick().
func (t *TedSidInstance) tick() {
	if t.mParent.mFile == nil {
		return
	}

	for t.mSampleCount == 0 {
		t.mRegValues[t.mNextReg] = t.mNextVal
		if t.mNextReg < 64 {
			t.mSID.Write(uint32(t.mNextReg), uint8(t.mNextVal))
		} else if t.mNextReg < 64+5 {
			t.mTED.WriteSoundReg(uint32(t.mNextReg-64), uint8(t.mNextVal))
		}
		//		mSampleCount = mParent->mFile->read16();
		t.mNextVal = int(Read8(t.mParent.mFile))
		t.mNextReg = int(Read8(t.mParent.mFile))
		if t.mNextReg&0x80 != 0 {
			// timestamp!
			t.mSampleCount = uint((int(t.mNextReg&0x7f) << 8) | t.mNextVal)
			t.mNextVal = int(Read8(t.mParent.mFile))
			t.mNextReg = int(Read8(t.mParent.mFile))
		}
		if t.mParent.mFile.Eof() != 0 {
			t.mParent.mFile.Seek(8)
		}
	}
}

// getInfo mirrors float TedSidInstance::getInfo(unsigned int aInfoKey).
func (t *TedSidInstance) getInfo(aInfoKey uint) float32 {
	return float32(t.mRegValues[aInfoKey&127])
}

// hasEnded mirrors bool TedSidInstance::hasEnded().
func (t *TedSidInstance) hasEnded() bool {
	return false
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (t *TedSidInstance) asInstance() *AudioSourceInstance {
	return &t.AudioSourceInstance
}

// NewTedSid mirrors TedSid::TedSid().
func NewTedSid() *TedSid {
	t := &TedSid{AudioSource: *NewAudioSource()}
	t.mBaseSamplerate = TED_SOUND_CLOCK
	t.mChannels = 1
	t.mFile = nil
	t.mFileOwned = false
	t.mModel = 0
	t.vCreateInstance = t.createInstance
	return t
}

// LoadMem mirrors result TedSid::loadMem(const unsigned char *aMem,
// unsigned int aLength, bool aCopy = false, bool aTakeOwnership = true).
func (t *TedSid) LoadMem(aMem []byte, aLength uint32, aCopy bool, aTakeOwnership bool) Result {
	if aMem == nil || aLength == 0 {
		return INVALID_PARAMETER
	}
	mf := NewMemoryFile()
	res := mf.OpenMem(aMem, aLength, aCopy, aTakeOwnership)
	if res != SO_NO_ERROR {
		return res
	}
	res = t.LoadFile(mf)
	if res != SO_NO_ERROR {
		return res
	}
	t.mFileOwned = aCopy || aTakeOwnership

	return SO_NO_ERROR
}

// Load mirrors result TedSid::load(const char *aFilename).
func (t *TedSid) Load(aFilename string) Result {
	df := NewDiskFile()
	res := df.Open(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	res = t.LoadFile(df)
	if res != SO_NO_ERROR {
		return res
	}
	t.mFileOwned = true
	return SO_NO_ERROR
}

// LoadToMem mirrors result TedSid::loadToMem(const char *aFilename).
func (t *TedSid) LoadToMem(aFilename string) Result {
	mf := NewMemoryFile()
	res := mf.OpenToMem(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	res = t.LoadFile(mf)
	if res != SO_NO_ERROR {
		return res
	}
	t.mFileOwned = true
	return SO_NO_ERROR
}

// LoadFileToMem mirrors result TedSid::loadFileToMem(File *aFile).
func (t *TedSid) LoadFileToMem(aFile File) Result {
	if aFile == nil {
		return INVALID_PARAMETER
	}
	mf := NewMemoryFile()
	res := mf.OpenFileToMem(aFile)
	if res != SO_NO_ERROR {
		return res
	}
	res = t.LoadFile(mf)
	if res != SO_NO_ERROR {
		return res
	}
	t.mFileOwned = true
	return SO_NO_ERROR
}

// LoadFile mirrors result TedSid::loadFile(File *aFile).
func (t *TedSid) LoadFile(aFile File) Result {
	if aFile == nil {
		return INVALID_PARAMETER
	}
	// C++: if (mFileOwned) delete mFile; — GC no-op, ownership flag reset
	// below on success.
	// Expect a file wih header and at least one reg write
	if aFile.Length() < 4+4+2+2 {
		return FILE_LOAD_FAILED
	}

	aFile.Seek(0)
	if Read8(aFile) != 'D' {
		return FILE_LOAD_FAILED
	}
	if Read8(aFile) != 'u' {
		return FILE_LOAD_FAILED
	}
	if Read8(aFile) != 'm' {
		return FILE_LOAD_FAILED
	}
	if Read8(aFile) != 'p' {
		return FILE_LOAD_FAILED
	}
	if Read8(aFile) != 0 {
		return FILE_LOAD_FAILED
	}
	t.mModel = int(Read8(aFile))
	aFile.Seek(8)

	t.mFile = aFile
	t.mFileOwned = false

	return SO_NO_ERROR
}

// createInstance mirrors AudioSourceInstance *TedSid::createInstance().
func (t *TedSid) createInstance() *AudioSourceInstance {
	return NewTedSidInstance(t).asInstance()
}
