package speech

// This file corresponds to src/audiosource/speech/klatt.cpp +
// klatt.h (SoLoud 20200207).
//
// Port notes:
//   - The file's static helpers (clip, DBtoLIN, set_trans, lerp,
//     interpolate) and the phoneme_to_elements table live here; the
//     gElement[] data table itself is the generated elements.go.
//   - The C++ code reads a couple of bytes past mElementCount in synth()'s
//     stress-scheduling loop (mElement[j++] without a bounds check). In C++
//     those reads land in the zeroed slack of the darray allocation; the Go
//     port routes them through elementAt() which returns 0 beyond the
//     buffer, the deterministic equivalent of reading the zeroed slack.
//   - klatt's own PRNG (mSeed) is a self-contained LCG, so synthesis is
//     deterministic with no libc dependency.

import "math"

// CASCADE_PARALLEL / ALL_PARALLEL mirror the klatt.h #defines (unused by the
// 20200207 code paths but kept for parity).
const (
	CASCADE_PARALLEL = 1
	ALL_PARALLEL     = 2
)

// NPAR mirrors the klatt.h #define.
const NPAR = 40

// Eparm_e mirrors the enum of the same name.
const (
	ELM_FN = iota
	ELM_F1
	ELM_F2
	ELM_F3
	ELM_B1
	ELM_B2
	ELM_B3
	ELM_AN
	ELM_A1
	ELM_A2
	ELM_A3
	ELM_A4
	ELM_A5
	ELM_A6
	ELM_AB
	ELM_AV
	ELM_AVC
	ELM_ASP
	ELM_AF
	ELM_COUNT
)

// ELEMENT_FEATURES mirrors the enum of the same name.
const (
	ELM_FEATURE_ALV = 0x00000001
	ELM_FEATURE_APR = 0x00000002
	ELM_FEATURE_BCK = 0x00000004
	ELM_FEATURE_BLB = 0x00000008
	ELM_FEATURE_CNT = 0x00000010
	ELM_FEATURE_DNT = 0x00000020
	ELM_FEATURE_FNT = 0x00000040
	ELM_FEATURE_FRC = 0x00000080
	ELM_FEATURE_GLT = 0x00000100
	ELM_FEATURE_HGH = 0x00000200
	ELM_FEATURE_LAT = 0x00000400
	ELM_FEATURE_LBD = 0x00000800
	ELM_FEATURE_LBV = 0x00001000
	ELM_FEATURE_LMD = 0x00002000
	ELM_FEATURE_LOW = 0x00004000
	ELM_FEATURE_MDL = 0x00008000
	ELM_FEATURE_NAS = 0x00010000
	ELM_FEATURE_PAL = 0x00020000
	ELM_FEATURE_PLA = 0x00040000
	ELM_FEATURE_RND = 0x00080000
	ELM_FEATURE_RZD = 0x00100000
	ELM_FEATURE_SMH = 0x00200000
	ELM_FEATURE_STP = 0x00400000
	ELM_FEATURE_UMD = 0x00800000
	ELM_FEATURE_UNR = 0x01000000
	ELM_FEATURE_VCD = 0x02000000
	ELM_FEATURE_VEL = 0x04000000
	ELM_FEATURE_VLS = 0x08000000
	ELM_FEATURE_VWL = 0x10000000
)

// ELEMENTS mirrors the enum of the same name (indices into gElement).
const (
	ELM_END = iota
	ELM_Q
	ELM_P
	ELM_PY
	ELM_PZ
	ELM_T
	ELM_TY
	ELM_TZ
	ELM_K
	ELM_KY
	ELM_KZ
	ELM_B
	ELM_BY
	ELM_BZ
	ELM_D
	ELM_DY
	ELM_DZ
	ELM_G
	ELM_GY
	ELM_GZ
	ELM_M
	ELM_N
	ELM_NG
	ELM_F
	ELM_TH
	ELM_S
	ELM_SH
	ELM_X
	ELM_H
	ELM_V
	ELM_QQ
	ELM_DH
	ELM_DI
	ELM_Z
	ELM_ZZ
	ELM_ZH
	ELM_CH
	ELM_CI
	ELM_J
	ELM_JY
	ELM_L
	ELM_LL
	ELM_RX
	ELM_R
	ELM_W
	ELM_Y
	ELM_I
	ELM_E
	ELM_AA
	ELM_U
	ELM_O
	ELM_OO
	ELM_A
	ELM_EE
	ELM_ER
	ELM_AR
	ELM_AW
	ELM_UU
	ELM_AI
	ELM_IE
	ELM_OI
	ELM_OU
	ELM_OV
	ELM_OA
	ELM_IA
	ELM_IB
	ELM_AIR
	ELM_OOR
	ELM_OR
)

const (
	PHONEME_COUNT = 53
	AMP_ADJ       = 14
)

// stressDur mirrors the StressDur(e,s) macro: (s, ((e->mDU + e->mUD)/2)) —
// the comma operator discards s.
func stressDur(e *Element, s int) int {
	return (int(e.mDU) + int(e.mUD)) / 2
}

// KLATT_WAVEFORM mirrors the enum of the same name.
const (
	KW_SAW = iota
	KW_TRIANGLE
	KW_SIN
	KW_SQUARE
	KW_PULSE
	KW_NOISE
	KW_WARBLE
)

// Interp mirrors class Interp in klatt.cpp.
type Interp struct {
	mSteady     float32
	mFixed      float32
	mProportion int8
	mExtDelay   int8
	mIntDelay   int8
}

// Element mirrors class Element in klatt.cpp. The unused mName/mFont/mDict/
// mIpa fields are kept for 1:1 table parity.
type Element struct {
	mName         string // unused
	mRK           int8
	mDU           int8
	mUD           int8
	mFont         uint8  // unused
	mDict         string // unused
	mIpa          string // unused
	mFeat         uint32 // only ELM_FEATURE_VWL is consulted
	mInterpolator [ELM_COUNT]Interp
}

// PhonemeToElements mirrors class PhonemeToElements: a lookup key plus up to
// 8 data bytes (count first, then element ids).
type PhonemeToElements struct {
	mKey  int
	mData [8]int
}

/*
Order is important - 2 byte phonemes first, otherwise

	the search function will fail
*/
var phonemeToElements = [PHONEME_COUNT]PhonemeToElements{
	/* mKey, count, 0-7 elements */
	/* tS */ {0x5374, [8]int{2, ELM_CH, ELM_CI, 0, 0, 0, 0, 0}},
	/* dZ */ {0x5a64, [8]int{4, ELM_J, ELM_JY, ELM_QQ, ELM_JY, 0, 0, 0}},
	/* rr */ {0x7272, [8]int{3, ELM_R, ELM_QQ, ELM_R, 0, 0, 0, 0}},
	/* eI */ {0x4965, [8]int{2, ELM_AI, ELM_I, 0, 0, 0, 0, 0}},
	/* aI */ {0x4961, [8]int{2, ELM_IE, ELM_I, 0, 0, 0, 0, 0}},
	/* oI */ {0x496f, [8]int{2, ELM_OI, ELM_I, 0, 0, 0, 0, 0}},
	/* aU */ {0x5561, [8]int{2, ELM_OU, ELM_OV, 0, 0, 0, 0, 0}},
	/* @U */ {0x5540, [8]int{2, ELM_OA, ELM_OV, 0, 0, 0, 0, 0}},
	/* I@ */ {0x4049, [8]int{2, ELM_IA, ELM_IB, 0, 0, 0, 0, 0}},
	/* e@ */ {0x4065, [8]int{2, ELM_AIR, ELM_IB, 0, 0, 0, 0, 0}},
	/* U@ */ {0x4055, [8]int{2, ELM_OOR, ELM_IB, 0, 0, 0, 0, 0}},
	/* O@ */ {0x404f, [8]int{2, ELM_OR, ELM_IB, 0, 0, 0, 0, 0}},
	/* oU */ {0x556f, [8]int{2, ELM_OI, ELM_OV, 0, 0, 0, 0, 0}},
	/*    */ {0x0020, [8]int{1, ELM_Q, 0, 0, 0, 0, 0, 0}},
	/* p  */ {0x0070, [8]int{3, ELM_P, ELM_PY, ELM_PZ, 0, 0, 0, 0}},
	/* t  */ {0x0074, [8]int{3, ELM_T, ELM_TY, ELM_TZ, 0, 0, 0, 0}},
	/* k  */ {0x006b, [8]int{3, ELM_K, ELM_KY, ELM_KZ, 0, 0, 0, 0}},
	/* b  */ {0x0062, [8]int{3, ELM_B, ELM_BY, ELM_BZ, 0, 0, 0, 0}},
	/* d  */ {0x0064, [8]int{3, ELM_D, ELM_DY, ELM_DZ, 0, 0, 0, 0}},
	/* g  */ {0x0067, [8]int{3, ELM_G, ELM_GY, ELM_GZ, 0, 0, 0, 0}},
	/* m  */ {0x006d, [8]int{1, ELM_M, 0, 0, 0, 0, 0, 0}},
	/* n  */ {0x006e, [8]int{1, ELM_N, 0, 0, 0, 0, 0, 0}},
	/* N  */ {0x004e, [8]int{1, ELM_NG, 0, 0, 0, 0, 0, 0}},
	/* f  */ {0x0066, [8]int{1, ELM_F, 0, 0, 0, 0, 0, 0}},
	/* T  */ {0x0054, [8]int{1, ELM_TH, 0, 0, 0, 0, 0, 0}},
	/* s  */ {0x0073, [8]int{1, ELM_S, 0, 0, 0, 0, 0, 0}},
	/* S  */ {0x0053, [8]int{1, ELM_SH, 0, 0, 0, 0, 0, 0}},
	/* h  */ {0x0068, [8]int{1, ELM_H, 0, 0, 0, 0, 0, 0}},
	/* v  */ {0x0076, [8]int{3, ELM_V, ELM_QQ, ELM_V, 0, 0, 0, 0}},
	/* D  */ {0x0044, [8]int{3, ELM_DH, ELM_QQ, ELM_DI, 0, 0, 0, 0}},
	/* z  */ {0x007a, [8]int{3, ELM_Z, ELM_QQ, ELM_ZZ, 0, 0, 0, 0}},
	/* Z  */ {0x005a, [8]int{3, ELM_ZH, ELM_QQ, ELM_ZH, 0, 0, 0, 0}},
	/* l  */ {0x006c, [8]int{1, ELM_L, 0, 0, 0, 0, 0, 0}},
	/* r  */ {0x0072, [8]int{1, ELM_R, 0, 0, 0, 0, 0, 0}},
	/* R  */ {0x0052, [8]int{1, ELM_RX, 0, 0, 0, 0, 0, 0}},
	/* w  */ {0x0077, [8]int{1, ELM_W, 0, 0, 0, 0, 0, 0}},
	/* x  */ {0x0078, [8]int{1, ELM_X, 0, 0, 0, 0, 0, 0}},
	/* %  */ {0x0025, [8]int{1, ELM_QQ, 0, 0, 0, 0, 0, 0}},
	/* j  */ {0x006a, [8]int{1, ELM_Y, 0, 0, 0, 0, 0, 0}},
	/* I  */ {0x0049, [8]int{1, ELM_I, 0, 0, 0, 0, 0, 0}},
	/* e  */ {0x0065, [8]int{1, ELM_E, 0, 0, 0, 0, 0, 0}},
	/* &  */ {0x0026, [8]int{1, ELM_AA, 0, 0, 0, 0, 0, 0}},
	/* V  */ {0x0056, [8]int{1, ELM_U, 0, 0, 0, 0, 0, 0}},
	/* 0  */ {0x0030, [8]int{1, ELM_O, 0, 0, 0, 0, 0, 0}},
	/* U  */ {0x0055, [8]int{1, ELM_OO, 0, 0, 0, 0, 0, 0}},
	/* @  */ {0x0040, [8]int{1, ELM_A, 0, 0, 0, 0, 0, 0}},
	/* i  */ {0x0069, [8]int{1, ELM_EE, 0, 0, 0, 0, 0, 0}},
	/* 3  */ {0x0033, [8]int{1, ELM_ER, 0, 0, 0, 0, 0, 0}},
	/* A  */ {0x0041, [8]int{1, ELM_AR, 0, 0, 0, 0, 0, 0}},
	/* O  */ {0x004f, [8]int{1, ELM_AW, 0, 0, 0, 0, 0, 0}},
	/* u  */ {0x0075, [8]int{1, ELM_UU, 0, 0, 0, 0, 0, 0}},
	/* o  */ {0x006f, [8]int{1, ELM_OI, 0, 0, 0, 0, 0, 0}},
	/* .  */ {0x002e, [8]int{1, ELM_END, 0, 0, 0, 0, 0, 0}},
}

// clip mirrors static short clip(float input): clip on boundaries of a
// 16-bit word.
func clip(input float32) int16 {
	temp := int(input)

	if temp < -32767 {
		temp = -32767
	} else if temp > 32767 {
		temp = 32767
	}

	return int16(temp)
}

// amptable is the db-to-linear conversion table of DBtoLIN.
var amptable = [88]float32{
	0.0, 0.0, 0.0, 0.0, 0.0,
	0.0, 0.0, 0.0, 0.0, 0.0,
	0.0, 0.0, 0.0, 6.0, 7.0,
	8.0, 9.0, 10.0, 11.0, 13.0,
	14.0, 16.0, 18.0, 20.0, 22.0,
	25.0, 28.0, 32.0, 35.0, 40.0,
	45.0, 51.0, 57.0, 64.0, 71.0,
	80.0, 90.0, 101.0, 114.0, 128.0,
	142.0, 159.0, 179.0, 202.0, 227.0,
	256.0, 284.0, 318.0, 359.0, 405.0,
	455.0, 512.0, 568.0, 638.0, 719.0,
	811.0, 911.0, 1024.0, 1137.0, 1276.0,
	1438.0, 1622.0, 1823.0, 2048.0, 2273.0,
	2552.0, 2875.0, 3244.0, 3645.0, 4096.0,
	4547.0, 5104.0, 5751.0, 6488.0, 7291.0,
	8192.0, 9093.0, 10207.0, 11502.0, 12976.0,
	14582.0, 16384.0, 18350.0, 20644.0, 23429.0,
	26214.0, 29491.0, 32767.0,
}

// DBtoLIN mirrors static float DBtoLIN(int dB): convert from decibels to a
// linear scale factor.
func DBtoLIN(dB int) float32 {
	// Check limits or argument (can be removed in final product)
	if dB < 0 {
		dB = 0
	} else if dB >= 88 {
		dB = 87
	}

	return amptable[dB] * 0.001
}

// KlattFrame mirrors class klatt_frame.
type KlattFrame struct {
	mF0FundamentalFreq          int // Voicing fund freq in Hz
	mVoicingAmpdb               int // Amp of voicing in dB,            0 to   70
	mFormant1Freq               int // First formant freq in Hz,        200 to 1300
	mFormant1Bandwidth          int // First formant bw in Hz,          40 to 1000
	mFormant2Freq               int // Second formant freq in Hz,       550 to 3000
	mFormant2Bandwidth          int // Second formant bw in Hz,         40 to 1000
	mFormant3Freq               int // Third formant freq in Hz,        1200 to 4999
	mFormant3Bandwidth          int // Third formant bw in Hz,          40 to 1000
	mFormant4Freq               int // Fourth formant freq in Hz,       1200 to 4999
	mFormant4Bandwidth          int // Fourth formant bw in Hz,         40 to 1000
	mFormant5Freq               int // Fifth formant freq in Hz,        1200 to 4999
	mFormant5Bandwidth          int // Fifth formant bw in Hz,          40 to 1000
	mFormant6Freq               int // Sixth formant freq in Hz,        1200 to 4999
	mFormant6Bandwidth          int // Sixth formant bw in Hz,          40 to 2000
	mNasalZeroFreq              int // Nasal zero freq in Hz,           248 to  528
	mNasalZeroBandwidth         int // Nasal zero bw in Hz,             40 to 1000
	mNasalPoleFreq              int // Nasal pole freq in Hz,           248 to  528
	mNasalPoleBandwidth         int // Nasal pole bw in Hz,             40 to 1000
	mAspirationAmpdb            int // Amp of aspiration in dB,         0 to   70
	mNoSamplesInOpenPeriod      int // # of samples in open period,     10 to   65
	mVoicingBreathiness         int // Breathiness in voicing,          0 to   80
	mVoicingSpectralTiltdb      int // Voicing spectral tilt in dB,     0 to   24
	mFricationAmpdb             int // Amp of frication in dB,          0 to   80
	mSkewnessOfAlternatePeriods int // Skewness of alternate periods,   0 to   40 in sample#/2
	mFormant1Ampdb              int // Amp of par 1st formant in dB,    0 to   80
	mFormant1ParallelBandwidth  int // Par. 1st formant bw in Hz,       40 to 1000
	mFormant2Ampdb              int // Amp of F2 frication in dB,       0 to   80
	mFormant2ParallelBandwidth  int // Par. 2nd formant bw in Hz,       40 to 1000
	mFormant3Ampdb              int // Amp of F3 frication in dB,       0 to   80
	mFormant3ParallelBandwidth  int // Par. 3rd formant bw in Hz,       40 to 1000
	mFormant4Ampdb              int // Amp of F4 frication in dB,       0 to   80
	mFormant4ParallelBandwidth  int // Par. 4th formant bw in Hz,       40 to 1000
	mFormant5Ampdb              int // Amp of F5 frication in dB,       0 to   80
	mFormant5ParallelBandwidth  int // Par. 5th formant bw in Hz,       40 to 1000
	mFormant6Ampdb              int // Amp of F6 (same as r6pa),        0 to   80
	mFormant6ParallelBandwidth  int // Par. 6th formant bw in Hz,       40 to 2000
	mParallelNasalPoleAmpdb     int // Amp of par nasal pole in dB,     0 to   80
	mBypassFricationAmpdb       int // Amp of bypass fric. in dB,       0 to   80
	mPalallelVoicingAmpdb       int // Amp of voicing,  par in dB,      0 to   70
	mOverallGaindb              int // Overall gain, 60 dB is unity,    0 to   60
}

// NewKlattFrame mirrors klatt_frame's constructor initializer list.
func NewKlattFrame() KlattFrame {
	return KlattFrame{
		mF0FundamentalFreq:          1330,
		mVoicingAmpdb:               60,
		mFormant1Freq:               500,
		mFormant1Bandwidth:          60,
		mFormant2Freq:               1500,
		mFormant2Bandwidth:          90,
		mFormant3Freq:               2800,
		mFormant3Bandwidth:          150,
		mFormant4Freq:               3250,
		mFormant4Bandwidth:          200,
		mFormant5Freq:               3700,
		mFormant5Bandwidth:          200,
		mFormant6Freq:               4990,
		mFormant6Bandwidth:          500,
		mNasalZeroFreq:              270,
		mNasalZeroBandwidth:         100,
		mNasalPoleFreq:              270,
		mNasalPoleBandwidth:         100,
		mAspirationAmpdb:            0,
		mNoSamplesInOpenPeriod:      30,
		mVoicingBreathiness:         0,
		mVoicingSpectralTiltdb:      10,
		mFricationAmpdb:             0,
		mSkewnessOfAlternatePeriods: 0,
		mFormant1Ampdb:              0,
		mFormant1ParallelBandwidth:  80,
		mFormant2Ampdb:              0,
		mFormant2ParallelBandwidth:  200,
		mFormant3Ampdb:              0,
		mFormant3ParallelBandwidth:  350,
		mFormant4Ampdb:              0,
		mFormant4ParallelBandwidth:  500,
		mFormant5Ampdb:              0,
		mFormant5ParallelBandwidth:  600,
		mFormant6Ampdb:              0,
		mFormant6ParallelBandwidth:  800,
		mParallelNasalPoleAmpdb:     0,
		mBypassFricationAmpdb:       0,
		mPalallelVoicingAmpdb:       0,
		mOverallGaindb:              62,
	}
}

// Slope mirrors class Slope.
type Slope struct {
	mValue float32 /* boundary value */
	mTime  int     /* transition time */
}

// NewSlope mirrors Slope's constructor.
func NewSlope() Slope {
	return Slope{mValue: 0, mTime: 0}
}

// Klatt mirrors class klatt.
type Klatt struct {
	// resonators
	mParallelFormant1            Resonator
	mParallelFormant2            Resonator
	mParallelFormant3            Resonator
	mParallelFormant4            Resonator
	mParallelFormant5            Resonator
	mParallelFormant6            Resonator
	mParallelResoNasalPole       Resonator
	mNasalPole                   Resonator
	mNasalZero                   Resonator
	mCritDampedGlotLowPassFilter Resonator
	mDownSampLowPassFilter       Resonator
	mOutputLowPassFilter         Resonator

	mBaseF0                     int
	mBaseSpeed                  float32
	mBaseDeclination            float32
	mBaseWaveform               int
	mF0Flutter                  int
	mSampleRate                 int
	NspFr                       int
	mF0FundamentalFreq          int // Voicing fund freq in Hz
	mVoicingAmpdb               int // Amp of voicing in dB,    0 to   70
	mSkewnessOfAlternatePeriods int // Skewness of alternate periods,0 to   40
	mTimeCount                  int // used for f0 flutter
	mNPer                       int // Current loc in voicing period   40000 samp/s
	mT0                         int // Fundamental period in output samples times 4
	mNOpen                      int // Number of samples in open phase of period
	mNMod                       int // Position in period to begin noise amp. modul

	// Various amplitude variables used in main loop
	mAmpVoice float32 // mVoicingAmpdb converted to linear gain
	mAmpBypas float32 // mBypassFricationAmpdb converted to linear gain
	mAmpAspir float32 // AP converted to linear gain
	mAmpFrica float32 // mFricationAmpdb converted to linear gain
	mAmpBreth float32 // ATURB converted to linear gain

	// State variables of sound sources
	mSkew     int     // Alternating jitter, in half-period units
	mVLast    float32 // Previous output of voice
	mNLast    float32 // Previous output of random number generator
	mGlotLast float32 // Previous value of glotout
	mDecay    float32 // mVoicingSpectralTiltdb converted to exponential time const
	mOneMd    float32 // in voicing one-pole ELM_FEATURE_LOW-pass filter

	mSeed uint32 // random seed

	mElementCount int
	mElement      []byte
	mElementIndex int
	mFrame        KlattFrame
	mLastElement  *Element
	mTStress      int
	mNTStress     int
	mStressS      Slope
	mStressE      Slope
	mTop          float32
}

// NewKlatt mirrors klatt's constructor initializer list.
func NewKlatt() *Klatt {
	k := &Klatt{}
	k.mBaseF0 = 1330
	k.mBaseSpeed = 10.0
	k.mBaseDeclination = 0.5
	k.mBaseWaveform = KW_SAW
	k.mF0Flutter = 0
	k.mSampleRate = 0
	k.NspFr = 0
	k.mF0FundamentalFreq = 0
	k.mVoicingAmpdb = 0
	k.mSkewnessOfAlternatePeriods = 0
	k.mTimeCount = 0
	k.mNPer = 0
	k.mT0 = 0
	k.mNOpen = 0
	k.mNMod = 0
	k.mAmpVoice = 0
	k.mAmpBypas = 0
	k.mAmpAspir = 0
	k.mAmpFrica = 0
	k.mAmpBreth = 0
	k.mSkew = 0
	k.mVLast = 0
	k.mNLast = 0
	k.mGlotLast = 0
	k.mDecay = 0
	k.mOneMd = 0
	k.mSeed = 5
	k.mElementCount = 0
	k.mElement = nil
	k.mElementIndex = 0
	k.mFrame = NewKlattFrame()
	k.mLastElement = nil
	k.mTStress = 0
	k.mNTStress = 0
	k.mStressS = NewSlope()
	k.mStressE = NewSlope()
	k.mTop = 0
	return k
}

// elementAt reads mElement[j] the way the C++ does in synth()'s unguarded
// mElement[j++] reads: past mElementCount those land in the zeroed slack of
// the darray allocation, so the Go port returns 0 there instead of
// panicking (see the file header note).
func (k *Klatt) elementAt(j int) byte {
	if j >= len(k.mElement) {
		return 0
	}
	return k.mElement[j]
}

/*
function FLUTTER

This function adds F0 flutter, as specified in:

"Analysis, synthesis and perception of voice quality variations among
female and male talkers" D.H. Klatt and L.C. Klatt JASA 87(2) February 1990.
Flutter is added by applying a quasi-random element constructed from three
slowly varying sine waves.
*/
func (k *Klatt) flutter() {
	original_f0 := k.mFrame.mF0FundamentalFreq / 10
	fla := float32(k.mF0Flutter) / 50
	flb := float32(original_f0) / 100
	// C++: (float)sin(2 * PI * 12.7 * mTimeCount) — 2*PI is float, the rest
	// of the product promotes to double inside sin().
	flc := float32(math.Sin(float64(2*PI) * 12.7 * float64(k.mTimeCount)))
	fld := float32(math.Sin(float64(2*PI) * 7.1 * float64(k.mTimeCount)))
	fle := float32(math.Sin(float64(2*PI) * 4.7 * float64(k.mTimeCount)))
	delta_f0 := fla * flb * (flc + fld + fle) * 10
	k.mF0FundamentalFreq += int(delta_f0)
}

// natural_source: Vwave is the differentiated glottal flow waveform, there
// is a weak spectral zero around 800 Hz, magic constants a,b reset
// pitch-synch.
func (k *Klatt) natural_source(aNper int) float32 {
	// See if glottis open
	if aNper < k.mNOpen {
		switch k.mBaseWaveform {
		case KW_TRIANGLE:
			return float32((aNper%200)-100) * 81.92 // triangle
		case KW_SIN:
			return float32(math.Sin(float64(aNper)*0.0314) * 8192) // sin
		case KW_SQUARE:
			if (aNper%200)-100 > 0 {
				return 8192.0
			}
			return -8192.0 // square
		case KW_PULSE:
			if (aNper%200)-100 > 50 {
				return 8192.0
			}
			return -8192.0 // pulse
		case KW_NOISE:
			if int(k.mNLast)&1 != 0 {
				return -8192.0
			}
			return 8192.0
		case KW_WARBLE:
			if int(k.mNLast)&7 != 0 {
				return -8192.0
			}
			return 8192.0
		default: // KW_SAW fallthrough
			return float32(abs((aNper%200)-100)-50) * 163.84 // saw
		}
	}
	// Glottis closed
	return 0.0
}

// abs mirrors the C abs() call of natural_source.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

/* Reset selected parameters pitch-synchronously */

func (k *Klatt) pitch_synch_par_reset(ns int) {
	if k.mF0FundamentalFreq > 0 {
		k.mT0 = (40 * k.mSampleRate) / k.mF0FundamentalFreq

		/* Period in samp*4 */
		k.mAmpVoice = DBtoLIN(k.mVoicingAmpdb)

		/* Duration of period before amplitude modulation */
		k.mNMod = k.mT0

		if k.mVoicingAmpdb > 0 {
			k.mNMod >>= 1
		}

		/* Breathiness of voicing waveform */
		k.mAmpBreth = DBtoLIN(k.mFrame.mVoicingBreathiness) * 0.1

		/* Set open phase of glottal period */
		/* where  40 <= open phase <= 263 */

		k.mNOpen = 4 * k.mFrame.mNoSamplesInOpenPeriod

		if k.mNOpen >= k.mT0-1 {
			k.mNOpen = k.mT0 - 2
		}

		if k.mNOpen < 40 {
			k.mNOpen = 40 /* F0 max = 1000 Hz */
		}

		var temp int
		var temp1 float32

		temp = k.mSampleRate / k.mNOpen
		k.mCritDampedGlotLowPassFilter.InitResonator(0, temp, k.mSampleRate)

		/* Make gain at F1 about constant */

		temp1 = float32(k.mNOpen) * .00833
		k.mCritDampedGlotLowPassFilter.SetGain(temp1 * temp1)

		/* Truncate skewness so as not to exceed duration of closed phase
		of glottal period */

		temp = k.mT0 - k.mNOpen

		if k.mSkewnessOfAlternatePeriods > temp {
			k.mSkewnessOfAlternatePeriods = temp
		}

		if k.mSkew >= 0 {
			k.mSkew = k.mSkewnessOfAlternatePeriods /* Reset mSkew to requested mSkewnessOfAlternatePeriods */
		} else {
			k.mSkew = -k.mSkewnessOfAlternatePeriods
		}

		/* Add skewness to closed portion of voicing period */

		k.mT0 = k.mT0 + k.mSkew
		k.mSkew = -k.mSkew
	} else {
		k.mT0 = 4 /* Default for f0 undefined */
		k.mAmpVoice = 0.0
		k.mNMod = k.mT0
		k.mAmpBreth = 0.0
	}

	/* Reset these pars pitch synchronously or at update rate if f0=0 */

	if k.mT0 != 4 || ns == 0 {
		/* Set one-pole ELM_FEATURE_LOW-pass filter that tilts glottal source */
		k.mDecay = 0.033 * float32(k.mFrame.mVoicingSpectralTiltdb) /* Function of samp_rate ? */

		if k.mDecay > 0.0 {
			k.mOneMd = 1.0 - k.mDecay
		} else {
			k.mOneMd = 1.0
		}
	}
}

/* Get variable parameters from host computer,
initially also get definition of fixed pars
*/

func (k *Klatt) frame_init() {
	var mOverallGaindb int /* Overall gain, 60 dB is unity  0 to   60  */
	var amp_parF1 float32  /* mFormant1Ampdb converted to linear gain  */
	var amp_parFN float32  /* mParallelNasalPoleAmpdb converted to linear gain  */
	var amp_parF2 float32  /* mFormant2Ampdb converted to linear gain  */
	var amp_parF3 float32  /* mFormant3Ampdb converted to linear gain  */
	var amp_parF4 float32  /* mFormant4Ampdb converted to linear gain  */
	var amp_parF5 float32  /* mFormant5Ampdb converted to linear gain  */
	var amp_parF6 float32  /* mFormant6Ampdb converted to linear gain  */

	/* Read  speech frame definition into temp store
	   and move some parameters into active use immediately
	   (voice-excited ones are updated pitch synchronously
	   to avoid waveform glitches).
	*/

	k.mF0FundamentalFreq = k.mFrame.mF0FundamentalFreq
	k.mVoicingAmpdb = k.mFrame.mVoicingAmpdb - 7

	if k.mVoicingAmpdb < 0 {
		k.mVoicingAmpdb = 0
	}

	k.mAmpAspir = DBtoLIN(k.mFrame.mAspirationAmpdb) * .05
	k.mAmpFrica = DBtoLIN(k.mFrame.mFricationAmpdb) * 0.25
	k.mSkewnessOfAlternatePeriods = k.mFrame.mSkewnessOfAlternatePeriods

	/* Fudge factors (which comprehend affects of formants on each other?)
	   with these in place ALL_PARALLEL should sound as close as
	   possible to CASCADE_PARALLEL.
	   Possible problem feeding in Holmes's amplitudes given this.
	*/
	amp_parF1 = DBtoLIN(k.mFrame.mFormant1Ampdb) * 0.4           /* -7.96 dB */
	amp_parF2 = DBtoLIN(k.mFrame.mFormant2Ampdb) * 0.15          /* -16.5 dB */
	amp_parF3 = DBtoLIN(k.mFrame.mFormant3Ampdb) * 0.06          /* -24.4 dB */
	amp_parF4 = DBtoLIN(k.mFrame.mFormant4Ampdb) * 0.04          /* -28.0 dB */
	amp_parF5 = DBtoLIN(k.mFrame.mFormant5Ampdb) * 0.022         /* -33.2 dB */
	amp_parF6 = DBtoLIN(k.mFrame.mFormant6Ampdb) * 0.03          /* -30.5 dB */
	amp_parFN = DBtoLIN(k.mFrame.mParallelNasalPoleAmpdb) * 0.6  /* -4.44 dB */
	k.mAmpBypas = DBtoLIN(k.mFrame.mBypassFricationAmpdb) * 0.05 /* -26.0 db */

	// Set coeficients of nasal resonator and zero antiresonator
	k.mNasalPole.InitResonator(k.mFrame.mNasalPoleFreq, k.mFrame.mNasalPoleBandwidth, k.mSampleRate)

	k.mNasalZero.InitAntiresonator(k.mFrame.mNasalZeroFreq, k.mFrame.mNasalZeroBandwidth, k.mSampleRate)

	// Set coefficients of parallel resonators, and amplitude of outputs
	k.mParallelFormant1.InitResonator(k.mFrame.mFormant1Freq, k.mFrame.mFormant1ParallelBandwidth, k.mSampleRate)
	k.mParallelFormant1.SetGain(amp_parF1)

	k.mParallelResoNasalPole.InitResonator(k.mFrame.mNasalPoleFreq, k.mFrame.mNasalPoleBandwidth, k.mSampleRate)
	k.mParallelResoNasalPole.SetGain(amp_parFN)

	k.mParallelFormant2.InitResonator(k.mFrame.mFormant2Freq, k.mFrame.mFormant2ParallelBandwidth, k.mSampleRate)
	k.mParallelFormant2.SetGain(amp_parF2)

	k.mParallelFormant3.InitResonator(k.mFrame.mFormant3Freq, k.mFrame.mFormant3ParallelBandwidth, k.mSampleRate)
	k.mParallelFormant3.SetGain(amp_parF3)

	k.mParallelFormant4.InitResonator(k.mFrame.mFormant4Freq, k.mFrame.mFormant4ParallelBandwidth, k.mSampleRate)
	k.mParallelFormant4.SetGain(amp_parF4)

	k.mParallelFormant5.InitResonator(k.mFrame.mFormant5Freq, k.mFrame.mFormant5ParallelBandwidth, k.mSampleRate)
	k.mParallelFormant5.SetGain(amp_parF5)

	k.mParallelFormant6.InitResonator(k.mFrame.mFormant6Freq, k.mFrame.mFormant6ParallelBandwidth, k.mSampleRate)
	k.mParallelFormant6.SetGain(amp_parF6)

	/* fold overall gain into output resonator */
	mOverallGaindb = k.mFrame.mOverallGaindb - 3

	if mOverallGaindb <= 0 {
		mOverallGaindb = 57
	}

	/* output ELM_FEATURE_LOW-pass filter - resonator with freq 0 and BW = globals->mSampleRate
	   Thus 3db point is globals->mSampleRate/2 i.e. Nyquist limit.
	   Only 3db down seems rather mild...
	*/
	k.mOutputLowPassFilter.InitResonator(0, k.mSampleRate, k.mSampleRate)
	k.mOutputLowPassFilter.SetGain(DBtoLIN(mOverallGaindb))
}

/*
function PARWAV

CONVERT FRAME OF PARAMETER DATA TO A WAVEFORM CHUNK
Synthesize globals->mNspFr samples of waveform and store in jwave[].
*/

func (k *Klatt) parwave(jwave []int16) {
	/* Output of cascade branch, also final output  */

	/* Initialize synthesizer and get specification for current speech
	frame from host microcomputer */

	k.frame_init()

	if k.mF0Flutter != 0 {
		k.mTimeCount++ /* used for f0 flutter */
		k.flutter()    /* add f0 flutter */
	}

	/* MAIN LOOP, for each output sample of current frame: */

	jw := 0
	for ns := 0; ns < k.NspFr; ns++ {
		var noise float32
		var n4 int
		var sourc float32       /* Sound source if all-parallel config used  */
		var glotout float32     /* Output of glottal sound source  */
		var par_glotout float32 /* Output of parallelglottal sound sourc  */
		var voice float32 = 0   /* Current sample of voicing waveform  */
		var frics float32       /* Frication sound source  */
		var aspiration float32  /* Aspiration sound source  */
		var nrand int           /* Varible used by random number generator  */

		/* Our own code like rand(), but portable
		whole upper 31 bits of seed random
		assumes 32-bit unsigned arithmetic
		with untested code to handle larger.
		*/
		k.mSeed = k.mSeed*1664525 + 1

		k.mSeed &= 0xFFFFFFFF

		/* Shift top bits of seed up to top of int then back down to LS 14 bits */
		/* Assumes 8 bits per sizeof unit i.e. a "byte" */
		/* C++ (with sizeof(int)==4): (((int)mSeed) << 0) >> 18 — an
		   arithmetic shift of the signed reinterpretation. */
		nrand = int(int32(k.mSeed)) >> (8*4 - 14)

		/* Tilt down noise spectrum by soft ELM_FEATURE_LOW-pass filter having
		 *    a pole near the origin in the z-plane, i.e.
		 *    output = input + (0.75 * lastoutput) */

		noise = float32(nrand) + (0.75 * k.mNLast) /* Function of samp_rate ? */

		k.mNLast = noise

		/* Amplitude modulate noise (reduce noise amplitude during
		second half of glottal period) if voicing simultaneously present
		*/

		if k.mNPer > k.mNMod {
			noise *= 0.5
		}

		/* Compute frication noise */
		frics = k.mAmpFrica * noise
		sourc = frics

		/* Compute voicing waveform : (run glottal source simulation at
		4 times normal sample rate to minimize quantization noise in
		period of female voice)
		*/

		for n4 = 0; n4 < 4; n4++ {
			/* use a more-natural-shaped source waveform with excitation
			occurring both upon opening and upon closure, stronest at closure */
			voice = k.natural_source(k.mNPer)

			/* Reset period when counter 'mNPer' reaches mT0 */

			if k.mNPer >= k.mT0 {
				k.mNPer = 0
				k.pitch_synch_par_reset(ns)
			}

			/* Low-pass filter voicing waveform before downsampling from 4*globals->mSampleRate */
			/* to globals->mSampleRate samples/sec.  Resonator f=.09*globals->mSampleRate, bw=.06*globals->mSampleRate  */

			voice = k.mDownSampLowPassFilter.Resonate(voice) /* in=voice, out=voice */

			/* Increment counter that keeps track of 4*globals->mSampleRate samples/sec */
			k.mNPer++
		}

		/* Tilt spectrum of voicing source down by soft ELM_FEATURE_LOW-pass filtering, amount
		of tilt determined by mVoicingSpectralTiltdb
		*/
		voice = (voice * k.mOneMd) + (k.mVLast * k.mDecay)

		k.mVLast = voice

		/* Add breathiness during glottal open phase */
		if k.mNPer < k.mNOpen {
			/* Amount of breathiness determined by parameter mVoicingBreathiness */
			/* Use nrand rather than noise because noise is ELM_FEATURE_LOW-passed */
			voice += k.mAmpBreth * float32(nrand)
		}

		/* Set amplitude of voicing */
		glotout = k.mAmpVoice * voice

		/* Compute aspiration amplitude and add to voicing source */
		aspiration = k.mAmpAspir * noise

		glotout += aspiration

		par_glotout = glotout

		/* NIS - rsynth "hack"
		As Holmes' scheme is weak at nasals and (physically) nasal cavity
		is "back near glottis" feed glottal source through nasal resonators
		Don't think this is quite right, but improves things a bit
		*/
		par_glotout = k.mNasalZero.Antiresonate(par_glotout)
		par_glotout = k.mNasalPole.Resonate(par_glotout)
		/* And just use mParallelFormant1 NOT mParallelResoNasalPole */
		out := k.mParallelFormant1.Resonate(par_glotout)
		/* Sound sourc for other parallel resonators is frication
		plus first difference of voicing waveform.
		*/
		sourc += par_glotout - k.mGlotLast
		k.mGlotLast = par_glotout

		/* Standard parallel vocal tract
		Formants F6,F5,F4,F3,F2, outputs added with alternating sign
		*/
		out = k.mParallelFormant6.Resonate(sourc) - out
		out = k.mParallelFormant5.Resonate(sourc) - out
		out = k.mParallelFormant4.Resonate(sourc) - out
		out = k.mParallelFormant3.Resonate(sourc) - out
		out = k.mParallelFormant2.Resonate(sourc) - out

		out = k.mAmpBypas*sourc - out
		out = k.mOutputLowPassFilter.Resonate(out)

		jwave[jw] = clip(out) /* Convert back to integer */
		jw++
	}
}

// phonemeToElementLookup mirrors static char * phoneme_to_element_lookup:
// returns the next index and the matched data array (nil when no entry
// matches — the C++ "should never happen" path).
func phonemeToElementLookup(s []byte, si int) (int, *[8]int) {
	key8 := int(int8(s[si]))
	var key16 int
	if si+1 < len(s) {
		key16 = key8 + (int(int8(s[si+1])) << 8)
	} else {
		key16 = key8
	}
	if si+1 < len(s) && s[si+1] == 0 {
		key16 = -1 // avoid key8==key16
	}
	for i := 0; i < PHONEME_COUNT; i++ {
		if phonemeToElements[i].mKey == key16 {
			return si + 2, &phonemeToElements[i].mData
		}
		if phonemeToElements[i].mKey == key8 {
			return si + 1, &phonemeToElements[i].mData
		}
	}
	// should never happen
	return si + 1, nil
}

// PhoneToElm mirrors static int klatt::phone_to_elm(char *aPhoneme, int
// aCount, darray *aElement). aPhoneme must have at least aCount readable
// bytes (Speech passes the zero-slack-padded darray data, like the C++).
func PhoneToElm(aPhoneme []byte, aCount int, aElement *Darray) int {
	stress := 0
	s := 0
	t := 0
	limit := aCount

	for s < limit && aPhoneme[s] != 0 {
		var e *[8]int
		s, e = phonemeToElementLookup(aPhoneme, s)

		if e != nil {
			n := e[0]
			i := 1

			for n > 0 {
				n--
				x := e[i]
				i++
				p := &gElement[x]
				/* This works because only vowels have mUD != mDU,
				and we set stress just before a vowel
				*/
				aElement.Put(int(x))

				if p.mFeat&ELM_FEATURE_VWL == 0 {
					stress = 0
				}

				stressdur := stressDur(p, stress)

				t += stressdur

				aElement.Put(stressdur)
				aElement.Put(stress)
			}
		} else {
			ch := aPhoneme[s]
			s++

			switch ch {
			case '\'': /* Primary stress */
				stress = 3
			case ',': /* Secondary stress */
				stress = 2
			case '+': /* Tertiary stress */
				stress = 1
			case '-': /* hyphen in input */
			default:
				// fprintf(stderr, "Ignoring %c ...") — dropped, as in C++.
			}
		}
	}

	return t
}

/* 'a' is dominant element, 'b' is dominated
   ext is flag to say to use external times from 'a' rather
   than internal i.e. ext != 0 if 'a' is NOT current element.
*/

func setTrans(t []Slope, a *Element, b *Element, ext int, _ int) {
	for i := 0; i < ELM_COUNT; i++ {
		if ext != 0 {
			t[i].mTime = int(a.mInterpolator[i].mExtDelay)
		} else {
			t[i].mTime = int(a.mInterpolator[i].mIntDelay)
		}

		if t[i].mTime != 0 {
			t[i].mValue = a.mInterpolator[i].mFixed + (float32(a.mInterpolator[i].mProportion)*b.mInterpolator[i].mSteady)*0.01 // mProportion is in scale 0..100, so *0.01.
		} else {
			t[i].mValue = b.mInterpolator[i].mSteady
		}
	}
}

func lerp(a float32, b float32, t int, d int) float32 {
	if t <= 0 {
		return a
	}

	if t >= d {
		return b
	}

	f := float32(t) / float32(d)
	return a + (b-a)*f
}

func interpolate(aStartSlope *Slope, aEndSlope *Slope, aMidValue float32, aTime int, aDuration int) float32 {
	steadyTime := aDuration - (aStartSlope.mTime + aEndSlope.mTime)

	if steadyTime >= 0 {
		// Interpolate to a midpoint, stay there for a while, then interpolate to end

		if aTime < aStartSlope.mTime {
			// interpolate to the first value
			return lerp(aStartSlope.mValue, aMidValue, aTime, aStartSlope.mTime)
		}
		// reached midpoint

		aTime -= aStartSlope.mTime

		if aTime <= steadyTime {
			// still at steady state
			return aMidValue
		}

		// interpolate to the end
		return lerp(aMidValue, aEndSlope.mValue, aTime-steadyTime, aEndSlope.mTime)
	}
	// No steady state
	f := 1.0 - float32(aTime)/float32(aDuration)
	sp := lerp(aStartSlope.mValue, aMidValue, aTime, aStartSlope.mTime)
	ep := lerp(aEndSlope.mValue, aMidValue, aDuration-aTime, aEndSlope.mTime)
	return f*sp + (1.0-f)*ep
}

func (k *Klatt) Initsynth(aElementCount int, aElement []byte) {
	k.mElement = aElement
	k.mElementCount = aElementCount
	k.mElementIndex = 0
	k.mLastElement = &gElement[0]
	k.mSeed = 5
	k.mTStress = 0
	k.mNTStress = 0
	k.mFrame.mF0FundamentalFreq = k.mBaseF0
	k.mTop = 1.1 * float32(k.mFrame.mF0FundamentalFreq)
	k.mFrame.mNasalPoleFreq = int(k.mLastElement.mInterpolator[ELM_FN].mSteady)
	k.mFrame.mFormant1ParallelBandwidth = 60
	k.mFrame.mFormant1Bandwidth = 60
	k.mFrame.mFormant2ParallelBandwidth = 90
	k.mFrame.mFormant2Bandwidth = 90
	k.mFrame.mFormant3ParallelBandwidth = 150
	k.mFrame.mFormant3Bandwidth = 150
	//	mFrame.mFormant4ParallelBandwidth = (default)

	// Set stress attack/decay slope
	k.mStressS.mTime = 40
	k.mStressE.mTime = 40
	k.mStressE.mValue = 0.0
}

func (k *Klatt) Synth(_ int, aSamplePointer []int16) int {
	samp := 0 // index into aSamplePointer (C++: short *samp)

	if k.mElementIndex >= k.mElementCount {
		return -1
	}

	currentElement := &gElement[k.mElement[k.mElementIndex]]
	k.mElementIndex++
	dur := int(k.mElement[k.mElementIndex])
	k.mElementIndex++
	k.mElementIndex++ // skip stress

	if currentElement.mRK == 31 { // "END"
		// Reset the fundamental frequency top
		k.mFrame.mF0FundamentalFreq = k.mBaseF0
		k.mTop = 1.1 * float32(k.mFrame.mF0FundamentalFreq)
	}

	// Skip zero length elements which are only there to affect
	// boundary values of adjacent elements

	if dur > 0 {
		var ne *Element
		if k.mElementIndex < k.mElementCount {
			ne = &gElement[k.mElement[k.mElementIndex]]
		} else {
			ne = &gElement[0]
		}
		var start [ELM_COUNT]Slope
		var end [ELM_COUNT]Slope
		var t int

		if currentElement.mRK > k.mLastElement.mRK {
			setTrans(start[:], currentElement, k.mLastElement, 0, 's')
			// we dominate last
		} else {
			setTrans(start[:], k.mLastElement, currentElement, 1, 's')
			// last dominates us
		}

		if ne.mRK > currentElement.mRK {
			setTrans(end[:], ne, currentElement, 1, 'e')
			// next dominates us
		} else {
			setTrans(end[:], currentElement, ne, 0, 'e')
			// we dominate next
		}

		for t = 0; t < dur; t, k.mTStress = t+1, k.mTStress+1 {
			base := k.mTop * 0.8 // 3 * top / 5
			var tp [ELM_COUNT]float32

			if k.mTStress == k.mNTStress {
				j := k.mElementIndex
				k.mStressS = k.mStressE
				k.mTStress = 0
				k.mNTStress = dur

				for j <= k.mElementCount {
					var e *Element
					var du int
					var s int
					if j < k.mElementCount {
						e = &gElement[k.mElement[j]]
						j++
						du = int(k.mElement[j])
						j++
						s = int(k.mElement[j])
						j++
					} else {
						e = &gElement[0]
						du = 0
						s = 3
					}

					if s != 0 || e.mFeat&ELM_FEATURE_VWL != 0 {
						d := 0

						if s != 0 {
							k.mStressE.mValue = float32(s) / 3
						} else {
							k.mStressE.mValue = 0.1
						}

						for {
							d += du
							if j < k.mElementCount {
								e = &gElement[k.mElement[j]]
								j++
							} else {
								e = &gElement[0]
							}
							// C++ reads mElement[j++] unguarded here (and
							// in the while condition below); past
							// mElementCount those are the zeroed darray
							// slack — elementAt reproduces that.
							du = int(k.elementAt(j))
							j++
							if !(e.mFeat&ELM_FEATURE_VWL != 0 && int(k.elementAt(j)) == s) {
								break
							}
							j++
						}

						k.mNTStress += d / 2

						break
					}

					k.mNTStress += du
				}
			}

			for j := 0; j < ELM_COUNT; j++ {
				tp[j] = interpolate(&start[j], &end[j], currentElement.mInterpolator[j].mSteady, t, dur)
			}

			// Now call the synth for each frame

			k.mFrame.mF0FundamentalFreq = int(base + (k.mTop-base)*interpolate(&k.mStressS, &k.mStressE, 0, k.mTStress, k.mNTStress))
			k.mFrame.mVoicingAmpdb = int(tp[ELM_AV])
			k.mFrame.mPalallelVoicingAmpdb = int(tp[ELM_AV])
			k.mFrame.mFricationAmpdb = int(tp[ELM_AF])
			k.mFrame.mNasalZeroFreq = int(tp[ELM_FN])
			k.mFrame.mAspirationAmpdb = int(tp[ELM_ASP])
			k.mFrame.mVoicingBreathiness = int(tp[ELM_AVC])
			k.mFrame.mFormant1ParallelBandwidth = int(tp[ELM_B1])
			k.mFrame.mFormant1Bandwidth = int(tp[ELM_B1])
			k.mFrame.mFormant2ParallelBandwidth = int(tp[ELM_B2])
			k.mFrame.mFormant2Bandwidth = int(tp[ELM_B2])
			k.mFrame.mFormant3ParallelBandwidth = int(tp[ELM_B3])
			k.mFrame.mFormant3Bandwidth = int(tp[ELM_B3])
			k.mFrame.mFormant1Freq = int(tp[ELM_F1])
			k.mFrame.mFormant2Freq = int(tp[ELM_F2])
			k.mFrame.mFormant3Freq = int(tp[ELM_F3])

			// AMP_ADJ + is a kludge to get amplitudes up to
			// klatt-compatible levels.
			//
			// pars.mParallelNasalPoleAmpdb = AMP_ADJ + tp[ELM_AN];

			k.mFrame.mBypassFricationAmpdb = AMP_ADJ + int(tp[ELM_AB])
			k.mFrame.mFormant5Ampdb = AMP_ADJ + int(tp[ELM_A5])
			k.mFrame.mFormant6Ampdb = AMP_ADJ + int(tp[ELM_A6])
			k.mFrame.mFormant1Ampdb = AMP_ADJ + int(tp[ELM_A1])
			k.mFrame.mFormant2Ampdb = AMP_ADJ + int(tp[ELM_A2])
			k.mFrame.mFormant3Ampdb = AMP_ADJ + int(tp[ELM_A3])
			k.mFrame.mFormant4Ampdb = AMP_ADJ + int(tp[ELM_A4])

			k.parwave(aSamplePointer[samp:])

			samp += k.NspFr

			// Declination of f0 envelope 0.25Hz / cS
			k.mTop -= k.mBaseDeclination // 0.5;
		}
	}

	k.mLastElement = currentElement

	return samp
}

// Init mirrors klatt::init(int aBaseFrequency = 1330, float aBaseSpeed =
// 10.0f, float aBaseDeclination = 0.5f, int aBaseWaveform = KW_SAW). Go has
// no default arguments; callers pass all four (Speech does).
func (k *Klatt) Init(aBaseFrequency int, aBaseSpeed float32, aBaseDeclination float32, aBaseWaveform int) {
	k.mBaseF0 = aBaseFrequency
	k.mBaseSpeed = aBaseSpeed
	k.mBaseDeclination = aBaseDeclination
	k.mBaseWaveform = aBaseWaveform

	k.mSampleRate = 11025
	k.mF0Flutter = 0
	k.mF0FundamentalFreq = k.mBaseF0
	k.mFrame.mF0FundamentalFreq = k.mBaseF0

	FLPhz := (950 * k.mSampleRate) / 10000
	BLPhz := (630 * k.mSampleRate) / 10000
	// C++: mNspFr = (int)(mSampleRate * mBaseSpeed) / 1000 — the multiply
	// happens in float and is truncated to int afterwards.
	k.NspFr = int(float32(k.mSampleRate)*k.mBaseSpeed) / 1000

	k.mDownSampLowPassFilter.InitResonator(FLPhz, BLPhz, k.mSampleRate)

	k.mNPer = 0 /* LG */
	k.mT0 = 0   /* LG */

	k.mVLast = 0    /* Previous output of voice  */
	k.mNLast = 0    /* Previous output of random number generator  */
	k.mGlotLast = 0 /* Previous value of glotout  */
}
