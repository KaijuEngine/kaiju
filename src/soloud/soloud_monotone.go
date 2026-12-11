package soloud

// This file corresponds to include/soloud_monotone.h +
// src/audiosource/monotone/soloud_monotone.cpp (SoLoud 20200207).
//
// Port notes:
//   - mSong.mTitle/mComment are Go strings (the C++ char* ownership and
//     mystrdup disappear with GC).
//   - The C++ reads mParent->mNotesHz[note * 8] with note up to 127 (and
//     arp offsets up to +7) into an 800-entry table — an out-of-bounds read
//     for notes > 99 in C++ (UB). Go bounds-checks and would panic; valid
//     songs keep notes <= 99 so behavior matches.

import "math"

// MonotoneSong mirrors struct MonotoneSong.
type MonotoneSong struct {
	mTitle         string
	mComment       string
	mVersion       uint8 // must be 1
	mTotalPatterns uint8
	mTotalTracks   uint8
	mCellSize      uint8 // must be 2 for version 1
	mOrder         [256]uint8
	mPatternData   []uint32 // 64 rows * mTotalPatterns * mTotalTracks
}

// MonotoneChannel mirrors struct MonotoneChannel.
type MonotoneChannel struct {
	mEnabled          int
	mActive           int
	mFreq             [3]int
	mPortamento       int
	mArpCounter       int
	mArp              int
	mLastNote         int
	mPortamentoToNote int
	mVibrato          int
	mVibratoIndex     int
	mVibratoDepth     int
	mVibratoSpeed     int
}

// MonotoneHardwareChannel mirrors struct MonotoneHardwareChannel.
type MonotoneHardwareChannel struct {
	mEnabled      int
	mSamplePos    float32
	mSamplePosInc float32
}

// MonotoneInstance mirrors class SoLoud::MonotoneInstance.
type MonotoneInstance struct {
	AudioSourceInstance
	mParent *Monotone

	mChannel     [12]MonotoneChannel
	mOutput      [12]MonotoneHardwareChannel
	mNextChannel int
	mTempo       int // ticks / row. Tick = 60hz. Default 4.
	mOrder       int
	mRow         int
	mSampleCount int
	mRowTick     int
}

// NewMonotoneInstance mirrors MonotoneInstance::MonotoneInstance(Monotone *aParent).
func NewMonotoneInstance(aParent *Monotone) *MonotoneInstance {
	i := NewAudioSourceInstance()
	m := &MonotoneInstance{
		AudioSourceInstance: *i,
		mParent:             aParent,
	}
	m.mOrder = 0
	m.mRow = 0
	m.mTempo = 4
	m.mSampleCount = 0
	m.mNextChannel = 0
	m.mRowTick = 0
	for i := 0; i < 12; i++ {
		m.mOutput[i].mSamplePos = 0
		m.mOutput[i].mSamplePosInc = 0
		if i < aParent.mHardwareChannels && i < int(aParent.mSong.mTotalTracks) {
			m.mOutput[i].mEnabled = 1
		} else {
			m.mOutput[i].mEnabled = 0
		}
		if i < int(aParent.mSong.mTotalTracks) {
			m.mChannel[i].mEnabled = 1
		} else {
			m.mChannel[i].mEnabled = 0
		}
		m.mChannel[i].mActive = 0
		m.mChannel[i].mArpCounter = 0
		m.mChannel[i].mLastNote = 0
		m.mChannel[i].mPortamentoToNote = 0
		m.mChannel[i].mArp = 0
		m.mChannel[i].mVibrato = 0
		m.mChannel[i].mVibratoIndex = 0
		m.mChannel[i].mVibratoDepth = 1
		m.mChannel[i].mVibratoSpeed = 1
	}
	m.vGetAudio = m.getAudio
	m.vHasEnded = m.hasEnded
	return m
}

// getAudio mirrors MonotoneInstance::getAudio.
func (m *MonotoneInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	samplesPerTick := int(math.Floor(float64(m.mSamplerate) / 60))
	var i uint
	for i = 0; i < 12; i++ {
		if i < uint(m.mParent.mHardwareChannels) && i < uint(m.mParent.mSong.mTotalTracks) {
			m.mOutput[i].mEnabled = 1
		} else {
			m.mOutput[i].mEnabled = 0
		}
	}
	for i = 0; i < aSamplesToRead; i++ {
		if (m.mSampleCount % samplesPerTick) == 0 {
			// new tick
			m.mRowTick++
			if m.mRowTick >= m.mTempo {
				m.mRowTick = 0
				// Process row
				patternjump := m.mOrder + 1
				rowjump := 0
				dojump := 0
				pattern := int(m.mParent.mSong.mOrder[m.mOrder])
				var j int
				for j = 0; j < int(m.mParent.mSong.mTotalTracks); j++ {
					d := m.mParent.mSong.mPatternData[(pattern*64+m.mRow)*int(m.mParent.mSong.mTotalTracks)+j]
					note := (d >> 9) & 127
					effect := (d >> 6) & 7
					effectdata := d & 63
					effectdata1 := (d >> 3) & 7
					effectdata2 := (d >> 0) & 7

					// by default, effects are off, and have to be set on every row.
					m.mChannel[j].mPortamento = 0
					m.mChannel[j].mArp = 0
					m.mChannel[j].mVibrato = 0

					oldhz := m.mChannel[j].mFreq[0]

					if note == 127 {
						// noteEnd
						m.mChannel[j].mActive = 0
						m.mChannel[j].mFreq[0] = 0
						m.mChannel[j].mFreq[1] = 0
						m.mChannel[j].mFreq[2] = 0
						m.mChannel[j].mPortamento = 0
						m.mChannel[j].mLastNote = 0
					} else if note != 0 {
						m.mChannel[j].mActive = 1
						m.mChannel[j].mFreq[0] = m.mParent.mNotesHz[note*8]
						m.mChannel[j].mFreq[1] = m.mChannel[j].mFreq[0]
						m.mChannel[j].mFreq[2] = m.mChannel[j].mFreq[0]
						m.mChannel[j].mPortamento = 0
						m.mChannel[j].mLastNote = int(note)
						m.mChannel[j].mVibratoIndex = 0
					} else if note == 0 {
						note = uint32(m.mChannel[j].mLastNote)
					}

					switch effect {
					case 0x0:
						// arp
						m.mChannel[j].mFreq[1] = m.mParent.mNotesHz[(note+effectdata1)*8]
						m.mChannel[j].mFreq[2] = m.mParent.mNotesHz[(note+effectdata2)*8]
						if effectdata1 != 0 || effectdata2 != 0 {
							m.mChannel[j].mArp = 1
						}
					case 0x1:
						// portamento up
						m.mChannel[j].mPortamento = int(effectdata)
					case 0x2:
						// portamento down
						m.mChannel[j].mPortamento = -int(effectdata)
					case 0x3:
						// portamento to note
						m.mChannel[j].mPortamentoToNote = m.mParent.mNotesHz[note*8]
						if oldhz != m.mChannel[j].mPortamentoToNote {
							m.mChannel[j].mFreq[0] = oldhz
							m.mChannel[j].mPortamento = int(effectdata)
							if oldhz > m.mChannel[j].mPortamentoToNote {
								m.mChannel[j].mPortamento *= -1
							}
						} else {
							m.mChannel[j].mPortamentoToNote = 0
						}
					case 0x4:
						// vibrato
						m.mChannel[j].mVibrato = 1
						if effectdata2 != 0 {
							m.mChannel[j].mVibratoDepth = int(effectdata2)
						}
						if effectdata1 != 0 {
							m.mChannel[j].mVibratoSpeed = int(effectdata1)
						}
					case 0x5:
						// pattern jump
						patternjump = int(effectdata)
						dojump = 1
					case 0x6:
						// row jump
						rowjump = int(effectdata)
						dojump = 1
					case 0x7:
						// set speed
						m.mTempo = int(effectdata)
					}
				}

				m.mRow++

				if dojump != 0 {
					m.mRow = rowjump
					m.mOrder = patternjump
				}

				if m.mRow == 64 {
					m.mRow = 0
					m.mOrder++
					if m.mParent.mSong.mOrder[m.mOrder] == 0xff {
						m.mOrder = 0
					}
				}
			}

			var j int

			// per tick events
			for j = 0; j < int(m.mParent.mSong.mTotalTracks); j++ {
				if m.mChannel[j].mActive != 0 {
					if m.mChannel[j].mVibrato != 0 {
						m.mChannel[j].mFreq[0] = m.mParent.mNotesHz[m.mChannel[j].mLastNote*8+(m.mParent.mVibTable[m.mChannel[j].mVibratoIndex]*m.mChannel[j].mVibratoDepth)/64]
						m.mChannel[j].mVibratoIndex += m.mChannel[j].mVibratoSpeed
						m.mChannel[j].mVibratoIndex %= 32
					}
					if m.mChannel[j].mPortamento != 0 && m.mRowTick != 0 {
						m.mChannel[j].mFreq[0] += m.mChannel[j].mPortamento
						if m.mChannel[j].mPortamentoToNote != 0 {
							if (m.mChannel[j].mPortamento > 0 && m.mChannel[j].mFreq[0] >= m.mChannel[j].mPortamentoToNote) ||
								(m.mChannel[j].mPortamento < 0 && m.mChannel[j].mFreq[0] <= m.mChannel[j].mPortamentoToNote) {
								m.mChannel[j].mFreq[0] = m.mChannel[j].mPortamentoToNote
								m.mChannel[j].mPortamentoToNote = 0
							}
						}
					}
				}
			}

			// Channel fill

			gotit := 0
			tries := 0

			for j = 0; j < m.mParent.mHardwareChannels; j++ {
				m.mOutput[j].mSamplePosInc = 0
			}

			for gotit < m.mParent.mHardwareChannels && tries < int(m.mParent.mSong.mTotalTracks) {
				if m.mChannel[m.mNextChannel].mActive != 0 {
					if m.mChannel[m.mNextChannel].mArp != 0 {
						m.mOutput[gotit].mSamplePosInc = 1.0 / (m.mSamplerate / float32(m.mChannel[m.mNextChannel].mFreq[m.mChannel[m.mNextChannel].mArpCounter]))
						m.mChannel[m.mNextChannel].mArpCounter++
						m.mChannel[m.mNextChannel].mArpCounter %= 3
					} else {
						m.mOutput[gotit].mSamplePosInc = 1.0 / (m.mSamplerate / float32(m.mChannel[m.mNextChannel].mFreq[0]))
					}
					gotit++
				}
				m.mNextChannel++
				m.mNextChannel %= int(m.mParent.mSong.mTotalTracks)
				tries++
			}
		}

		aBuffer[i] = 0
		for j := 0; j < 12; j++ {
			if m.mOutput[j].mEnabled != 0 {
				bleh := m.mOutput[j].mSamplePos + m.mOutput[j].mSamplePosInc
				// C++: mOutput[j].mSamplePos = bleh - (long)bleh — the
				// (long) truncates toward zero; the value is a phase in
				// [0,1) so the width of long is irrelevant.
				m.mOutput[j].mSamplePos = bleh - float32(int64(bleh))
				aBuffer[i] += GenerateWaveform(m.mParent.mWaveform, m.mOutput[j].mSamplePos) * 0.5
			}
		}

		m.mSampleCount++
	}
	return aSamplesToRead
}

// hasEnded mirrors MonotoneInstance::hasEnded.
func (m *MonotoneInstance) hasEnded() bool {
	return false
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (m *MonotoneInstance) asInstance() *AudioSourceInstance {
	return &m.AudioSourceInstance
}

// Monotone mirrors class SoLoud::Monotone.
type Monotone struct {
	AudioSource
	mNotesHz          [800]int
	mVibTable         [32]int
	mHardwareChannels int
	mWaveform         int
	mSong             MonotoneSong
}

// NewMonotone mirrors Monotone::Monotone().
func NewMonotone() *Monotone {
	m := &Monotone{AudioSource: *NewAudioSource()}
	temphz := float32(27.5)
	IBO := 12 // Intervals Between Octaves
	IBN := 8  // Intervals Between Notes
	// Fun fact: the resulting constant is pretty
	// close to Proton Mass consntant 1.00727646688
	interval := float32(1.00724641222) //exp(ln(2)/(IBO*IBN));
	maxnote := 3 + (8 * IBO) + 1

	m.mNotesHz[0] = 440
	m.mNotesHz[1*IBN] = int(math.Floor(float64(temphz + 0.5)))

	for i := (1 * IBN) - 1; i > 1; i-- {
		temphz = temphz / interval
		if temphz < 19 {
			temphz = 19 // orig limitation, we could go lower though
		}
		m.mNotesHz[i] = int(math.Floor(float64(temphz + 0.5)))
	}
	temphz = 27.5
	for i := (1 * IBN) + 1; i < maxnote*IBN; i++ {
		temphz = temphz * interval
		m.mNotesHz[i] = int(math.Floor(float64(temphz + 0.5)))
	}

	for i := 0; i < 32; i++ {
		m.mVibTable[i] = int(math.Floor(0.5 + 64*math.Sin(float64(i)*math.Pi/32*2)))
	}

	m.mSong.mTitle = ""
	m.mSong.mComment = ""
	m.mSong.mPatternData = nil

	m.mBaseSamplerate = 44100
	m.mChannels = 1

	m.mHardwareChannels = 1
	m.mWaveform = WAVE_SQUARE
	m.vCreateInstance = m.createInstance
	return m
}

// Clear mirrors void Monotone::clear(). The delete[] calls are GC no-ops;
// the state reset is kept 1:1.
func (m *Monotone) Clear() {
	m.Stop()

	m.mSong.mTitle = ""
	m.mSong.mComment = ""
	m.mSong.mPatternData = nil
}

// SetParams mirrors result Monotone::setParams(int aHardwareChannels, int
// aWaveform = SoLoud::Misc::WAVE_SQUARE).
func (m *Monotone) SetParams(aHardwareChannels int, aWaveform int) Result {
	if aHardwareChannels <= 0 || aWaveform < 0 {
		return INVALID_PARAMETER
	}
	m.mHardwareChannels = aHardwareChannels
	m.mWaveform = aWaveform
	return SO_NO_ERROR
}

// LoadMem mirrors result Monotone::loadMem(const unsigned char *aMem,
// unsigned int aLength, bool aCopy = false, bool aTakeOwnership = true).
func (m *Monotone) LoadMem(aMem []byte, aLength uint32, aCopy bool, aTakeOwnership bool) Result {
	mf := NewMemoryFile()
	res := mf.OpenMem(aMem, aLength, aCopy, aTakeOwnership)
	if res != SO_NO_ERROR {
		return res
	}
	return m.LoadFile(mf)
}

// Load mirrors result Monotone::load(const char *aFilename).
func (m *Monotone) Load(aFilename string) Result {
	df := NewDiskFile()
	res := df.Open(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	// The C++ DiskFile is a stack object whose destructor closes the
	// handle when load returns; mirror that observable behavior.
	defer df.Close()
	return m.LoadFile(df)
}

// monotonePascalString converts one of the song's Pascal-string records
// (length byte first) to a Go string, mirroring the C++ temp[temp[0]+1] = 0
// + mystrdup((char*)temp + 1). The length byte is clamped to the 41-byte
// record (the C++ would read past the record into the temp buffer).
func monotonePascalString(temp []byte) string {
	n := int(temp[0])
	if n > len(temp)-1 {
		n = len(temp) - 1
	}
	return string(temp[1 : 1+n])
}

// LoadFile mirrors result Monotone::loadFile(File *aFile).
func (m *Monotone) LoadFile(aFile File) Result {
	if aFile == nil {
		return INVALID_PARAMETER
	}
	m.Clear()
	var temp [200]byte
	aFile.Read(temp[:9])
	magic := []byte("\bMONOTONE")
	for i := 0; i < 9; i++ {
		if temp[i] != magic[i] {
			return FILE_LOAD_FAILED
		}
	}
	aFile.Read(temp[:41])
	m.mSong.mTitle = monotonePascalString(temp[:41])
	aFile.Read(temp[:41])
	m.mSong.mComment = monotonePascalString(temp[:41])
	aFile.Read(temp[:4])
	m.mSong.mVersion = temp[0]
	m.mSong.mTotalPatterns = temp[1]
	m.mSong.mTotalTracks = temp[2]
	m.mSong.mCellSize = temp[3]
	if m.mSong.mVersion != 1 || m.mSong.mCellSize != 2 {
		return FILE_LOAD_FAILED
	}
	aFile.Read(m.mSong.mOrder[:])
	totalnotes := 64 * int(m.mSong.mTotalPatterns) * int(m.mSong.mTotalTracks)
	m.mSong.mPatternData = make([]uint32, totalnotes)
	for i := 0; i < totalnotes; i++ {
		aFile.Read(temp[:2])
		datavalue := uint32(temp[0]) | uint32(temp[1])<<8
		m.mSong.mPatternData[i] = datavalue
		//unsigned int note = (datavalue >> 9) & 127;
		//unsigned int effect = (datavalue >> 6) & 7;
		//unsigned int effectdata = (datavalue)& 63;
		//unsigned int effectdata1 = (datavalue >> 3) & 7;
		//unsigned int effectdata2 = (datavalue >> 0) & 7;
	}

	return SO_NO_ERROR
}

// createInstance mirrors AudioSourceInstance *Monotone::createInstance().
func (m *Monotone) createInstance() *AudioSourceInstance {
	return NewMonotoneInstance(m).asInstance()
}
