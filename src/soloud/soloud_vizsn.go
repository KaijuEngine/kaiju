package soloud

// This file corresponds to include/soloud_vizsn.h +
// src/audiosource/vizsn/soloud_vizsn.cpp (SoLoud 20200207).
//
// vizsn speech synthesizer (c) by Ville-Matias Heikkilä, released under
// WTFPL (http://www.wtfpl.net/txt/copying/). Integration and changes to
// work with SoLoud by Jari Komppa, released under same license.
//
// Port notes:
//   - The C++ uses the process-global libc rand() in vcsrc/noisrc with no
//     guaranteed seed; per plan §4.6 the Go port uses a private fixed-seed
//     math/rand source (vizsnRand), keeping synthesis deterministic.
//   - The #define filter(i,v) token-pasting macro is unused by the 20200207
//     code and has no Go counterpart.
//   - mS is a char* into the parent's text; the Go port keeps it as a
//     re-sliced []int8 view of Vizsn.mText.
//   - The SOLOUD_ASSERT(mBufwrite < 2048) calls are debug-only in C++; the
//     buffer arithmetic is unchanged and the asserts are dropped (the
//     per-phone sample budget 300+500+... stays well under 2048).

import (
	"math"
	"math/rand"
)

// Resonator slots.
const (
	RLP  = 0
	RNZ  = 1
	RNPC = 2
	ROUT = 3
	R1P  = 4
	R2P  = 5
	R3P  = 6
	R4P  = 7
	R5P  = 8
	R6P  = 9
)

// Phoneme constants.
const (
	P_A = iota
	P_AE
	P_E
	P_OE
	P_O
	P_I
	P_Y
	P_U
	P_H
	P_V
	P_J
	P_S
	P_L
	P_R
	P_K
	P_T
	P_P
	P_N
	P_M
	P_NG
)

// P_NEW aliases P_L (12); P_END/P_CLR are the stream terminators.
const (
	P_NEW = 12
	P_END = -1
	P_CLR = -2
)

// plosive mirrors the plosive(a) macro.
func plosive(a int8) bool {
	if (a >= P_K && a <= P_P) || a == P_CLR {
		return true
	}
	return false
}

var vowtab = [8][4][2]float32{
	/* a */ {{0.10, 1.6}, {0, 0}, {0.2, 1.5}, {0, 0}},
	/* ä */ {{0.10, 1.6}, {0, 0}, {0.2, 0}, {0, 0}},

	/* e */ {{0.08, 1.8}, {0, 0}, {0.2, -0.8}, {0, 0}},
	/* ö */ {{0.08, 1.8}, {0, 0}, {0.3, 0.9}, {0, 0}},
	/* o */ {{0.08, 1.8}, {0, 0}, {0.2, 1.6}, {0, 0}},

	/* i */ {{0.05, 1.9}, {0, 0}, {0.2, -1.5}, {0, 0}},
	/* y */ {{0.05, 1.9}, {0, 0}, {0.2, 0.8}, {0, 0}},
	/* u */ {{0.05, 1.9}, {0, 0}, {0.1, 1.7}, {0, 0}},
}

/* integerisoi (8bit): kerro kolmella */
var voo = [13][5 + 3*10]float32{
	/* frikatiivit & puolivokaalit */

	/* h */
	{0.0, 0.0, 0.36, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* v */
	{0.7, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		0.005, 1.9, -0.95, 0.0, 0.0, 0.0, 0.04, 1.5, -0.93, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* j */
	{0.7, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		0.005, 1.9, -0.95, 0.0, 0.0, 0.0, 0.04, -1.5, -0.93, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* s */
	{0.0, 0.0, 0.36, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.7, 0.1, -0.02,
		0.0, 0.1, -0.02, 0.0, 1.76, -0.85, 0.01, 0.42, -0.93, 0.02, -1.37, -0.68, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* l */
	{0.8, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.88, -0.92, 1.17, 0.8, -0.02,
		0.1, -0.5, -0.93, 0.6, 1.0, -0.93, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* r */
	{0.8, 0.4, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		-0.2, 0.0, -0.93, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* klusiilit */

	/* k */
	{0.0, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		0.0, 1.95, -0.94, 0.4, 1.0, -0.93, 0.6, 1.0, -0.89, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* t */
	{0.0, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		0.0, 1.6, -0.94, 0.0, 0.3, -0.93, 1.5, -0.6, -0.89, 1.8, -1.5, -0.68, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* p */
	{0.0, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 22.0, -42.0, 21.0, 0.04, 1.9, -0.92, 1.17, 0.8, -0.02,
		0.01, 1.9, -0.94, 1.5, 1.7, -0.93, 1.0, 1.0, -0.89, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* nasaalit */

	/* n */
	{0.81, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 15.0, -20.0, 10.0, 0.04, 1.88, -0.92, 1.17, 0.1, -0.02,
		0.02, 1.83, -0.97, 0.10, 0.26, -0.83, 0.06, -0.85, -0.82, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* m */
	{0.81, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 15.0, -20.0, 10.0, 0.04, 1.88, -0.92, 1.17, 0.1, -0.02,
		0.08, 1.5, -0.94, 0.06, 1.0, -0.9, 0.05, 1.5, -0.89, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},

	/* ng */
	{0.81, 0.0, 0.0, 0.0, 0.0, 0.32, 1.36, -0.67, 15.0, -20.0, 10.0, 0.04, 1.88, -0.92, 1.17, 0.1, -0.02,
		0.1, 1.6, -0.94, 0.7, -1.0, -0.91, 0.1, 1.16, -0.91, 0.03, -1.3, -0.68, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0},
}

var keyz = [28]int8{
	P_A, P_P, P_S, P_T, P_E, P_V, P_NG,
	P_H, P_I, P_J, P_K, P_L, P_M, P_N,
	P_O, P_P, P_K, P_R, P_S, P_T, P_U,
	P_V, P_U, P_S, P_Y, P_S, P_AE, P_OE,
}

// vizsnRand replaces the C++ libc rand() calls (see the file header note).
var vizsnRand = rand.New(rand.NewSource(0))

// VizsnResonator mirrors struct VizsnResonator.
type VizsnResonator struct {
	a, b, c, p1, p2 float32
}

// Resonate mirrors VizsnResonator::resonate.
func (r *VizsnResonator) Resonate(i float32) float32 {
	x := (r.a * i) + (r.b * r.p1) + (r.c * r.p2)
	r.p2 = r.p1
	r.p1 = x
	return x
}

// Antiresonate mirrors VizsnResonator::antiresonate.
func (r *VizsnResonator) Antiresonate(i float32) float32 {
	x := r.a*i + r.b*r.p1 + r.c*r.p2
	r.p2 = r.p1
	r.p1 = i
	return x
}

// VizsnBank mirrors struct VizsnBank.
type VizsnBank struct {
	r                                 [10]VizsnResonator
	pitch                             float32
	frica, voice, aspir, bypas, breth float32
}

// VizsnInstance mirrors class SoLoud::VizsnInstance.
type VizsnInstance struct {
	AudioSourceInstance
	mParent *Vizsn

	mBank0, mBank1, mBank0to1 VizsnBank
	mNper, mNmod, mNopen      int
	mEchobuf                  [1024]int
	mPtr                      int
	mCurrentVoiceType         int
	mPitch                    float32
	// mS: the remaining text (a re-slice of mParent.mText, C++ char *mS).
	mS        []int8
	mBuf      [2048]float32
	mBufwrite uint
	mBufread  uint
	mA        int
	mB        int
	mOrgv     int
	mGlotlast float32
}

// NewVizsnInstance mirrors VizsnInstance::VizsnInstance(Vizsn *aParent).
func NewVizsnInstance(aParent *Vizsn) *VizsnInstance {
	i := NewAudioSourceInstance()
	v := &VizsnInstance{
		AudioSourceInstance: *i,
		mParent:             aParent,
	}
	v.mPtr = 0
	v.mCurrentVoiceType = 6
	for j := range v.mEchobuf {
		v.mEchobuf[j] = 0
	}
	v.mPitch = 800
	v.mS = aParent.mText
	v.mBufwrite = 0
	v.mBufread = 0
	v.mA = 0
	v.mB = 100
	v.mOrgv = -1
	v.mGlotlast = 0
	v.vGetAudio = v.getAudio
	v.vHasEnded = v.hasEnded
	return v
}

// getAudio mirrors VizsnInstance::getAudio.
func (v *VizsnInstance) getAudio(aBuffer []float32, aSamplesToRead uint, _ uint) uint {
	idx := uint(0)
	var i, j int
	if v.mBufwrite > v.mBufread {
		for ; v.mBufwrite > v.mBufread && idx < aSamplesToRead; v.mBufread++ {
			aBuffer[idx] = v.mBuf[v.mBufread]
			idx++
		}
	}
	if idx == aSamplesToRead {
		return aSamplesToRead
	}
	v.mBufwrite = 0
	v.mBufread = 0
	for idx+v.mBufwrite < aSamplesToRead {
		v.setphone(&v.mBank0, v.mS[0], v.mPitch)

		if v.mS[0] == P_END {
			v.mBuf[v.mBufwrite] = 0
			v.mBufwrite++
			break
		}

		v.setphone(&v.mBank1, v.mS[1], v.mPitch) //pitch+=50);  -- RAISE SOUND

		v.slidePrepare(50)

		v.mNper = 0

		if plosive(v.mS[0]) {
			for i = 100; i != 0; i-- {
				v.mBuf[v.mBufwrite] = v.genwave()
				v.mBufwrite++
			}
		} else {
			for i = 300; i != 0; i-- {
				v.mBuf[v.mBufwrite] = v.genwave()
				v.mBufwrite++
			}
		}

		if !plosive(v.mS[1]) {
			for i = 50; i != 0; i-- {
				for j = 10; j != 0; j-- {
					v.mBuf[v.mBufwrite] = v.genwave()
					v.mBufwrite++
				}
				v.slideTick()
			}
		} else {
			for i = 50; i != 0; i-- {
				for j = 3; j != 0; j-- {
					v.mBuf[v.mBufwrite] = v.genwave()
					v.mBufwrite++
				}
			}
		}

		v.mS = v.mS[1:]

		// memcpy(&mBank0, &mBank1, sizeof(VizsnBank));
		v.mBank0 = v.mBank1
	}
	for ; idx < aSamplesToRead; idx++ {
		aBuffer[idx] = v.mBuf[v.mBufread]
		v.mBufread++
	}
	return aSamplesToRead
}

// vcsrc mirrors VizsnInstance::vcsrc.
func (v *VizsnInstance) vcsrc(aPitch int, aVoicetype int) float32 {
	v.mA += aPitch

	if v.mOrgv != aVoicetype {
		v.mOrgv = aVoicetype
		v.mA = 0
		v.mB = 100
	}

	switch aVoicetype {
	case 0:
		return float32(v.mA&(256+128+32)) * 5 * 0.0002
	case 1: // ilmava
		return float32(math.Sin(float64(v.mA)*0.0002)*math.Cos(float64(v.mA)*0.0003)*0.2 + float64(float32(vizsnRand.Int31()%200-100)/300.0))
	case 2: // burpy
		return float32(math.Tan(float64(v.mA)*0.00002)) * 0.01
	case 3: // square wave
		if v.mA&65535 > 32768 {
			return 65535 * 0.00001
		}
		return 0
	case 4: // kuisku
		return float32(v.mA) * float32(v.mA) * 0.0000000002
	case 5:
		v.mA += 3
		v.mB++
		if v.mA&255 > (v.mB>>2)&255 {
			return 0.3
		}
		return 0.0
	case 7: // robottipulssi
		return float32((v.mA>>8)&(256+128)) * 0.001
	case 8: // -- hiukka ihmisempi tsaatana
		return float32(vizsnRand.Int31()%int32(1+((v.mA&65535)>>8))) / 256
	case 9: // -- noise: tsaatana
		return float32(vizsnRand.Int31()&32767) / 32767
	default: // case 6 fallthrough: -- sawtooth: near natural
		return float32(v.mA&65535) * (0.001 / 256)
	}
}

// noisrc mirrors VizsnInstance::noisrc.
func (v *VizsnInstance) noisrc() float32 {
	return float32(vizsnRand.Int31()&32767) / 32768
}

// genwave mirrors VizsnInstance::genwave.
func (v *VizsnInstance) genwave() float32 {
	var s, o, noise, voice, glot, parglot float32
	var ob int

	noise = v.noisrc()

	if v.mNper > v.mNmod {
		noise *= 0.5
	}

	s = v.mBank0.frica * noise

	voice = v.vcsrc(int(math.Floor(float64(v.mBank0.pitch))), v.mCurrentVoiceType)
	voice = v.mBank0.r[RLP].Resonate(voice)

	if v.mNper < v.mNopen {
		voice += v.mBank0.breth * noise
	}

	glot = (v.mBank0.voice * voice) + (v.mBank0.aspir * noise)
	parglot = glot

	parglot = v.mBank0.r[RNZ].Antiresonate(parglot)
	parglot = v.mBank0.r[RNPC].Resonate(parglot)
	s += parglot - v.mGlotlast
	v.mGlotlast = parglot
	o = v.mBank0.r[R1P].Resonate(parglot)

	for i := R4P; i > R2P; i-- {
		o = v.mBank0.r[i].Resonate(s) - o
	}

	o = v.mBank0.r[ROUT].Resonate(v.mBank0.bypas*s - o)

	/*********/

	ob = int(math.Floor(float64(o*400*256 + float32(v.mEchobuf[v.mPtr]/4))))
	v.mEchobuf[v.mPtr] = ob
	v.mPtr = (v.mPtr + 1) & 1023

	ob = (ob >> 8) + 128

	if ob < 0 {
		ob = 0
	}
	if ob > 255 {
		ob = 255
	}

	v.mNper++

	return float32(ob) * (1.0 / 255.0)
}

// setphone mirrors VizsnInstance::setphone.
func (v *VizsnInstance) setphone(aB *VizsnBank, aP int8, _ float32) {
	aB.frica = 0
	aB.aspir = 0
	aB.bypas = 0
	aB.breth = 0
	aB.voice = 0
	aB.pitch = v.mPitch

	if aP < 0 {
		for i := 0; i < 10; i++ {
			aB.r[i].p1 = 0
			aB.r[i].p2 = 0
			aB.r[i].a = 0
			aB.r[i].b = 0
			aB.r[i].c = 0
		}
	} else {
		if aP < 8 {
			/* vokaali */
			r := &aB.r
			s := &vowtab[aP]

			r[R1P].c = -0.95
			r[R2P].c = -0.93
			r[R3P].c = -0.88
			r[R4P].c = -0.67
			r[RLP].a = 0.31
			r[RLP].b = 1.35
			r[RLP].c = -0.67
			r[RNZ].a = 22.0
			r[RNZ].b = -42.0
			r[RNZ].c = 21.0
			r[RNPC].a = 0.04
			r[RNPC].b = 1.87
			r[RNPC].c = -0.92
			r[ROUT].a = 1.16
			r[ROUT].b = 0.08
			r[ROUT].c = -0.02

			// r += R1P; for (i = 4; i; i--) { r->a = *s++; r->b = *s++; r++; }
			for i := 0; i < 4; i++ {
				r[R1P+i].a = s[i][0]
				r[R1P+i].b = s[i][1]
			}

			aB.voice = 0.8
		} else {
			/* v */
			vv := voo[aP-8]
			vi := 0

			aB.voice = vv[vi]
			vi++
			aB.aspir = vv[vi]
			vi++
			aB.frica = vv[vi]
			vi++
			aB.bypas = vv[vi]
			vi++
			aB.breth = vv[vi]
			vi++

			for j := 0; j < 10; j++ {
				aB.r[j].a = vv[vi]
				vi++
				aB.r[j].b = vv[vi]
				vi++
				aB.r[j].c = vv[vi]
				vi++
			}

			aB.voice = 0.8

			aB.breth = 0.18
		}
	}
}

// slidePrepare mirrors VizsnInstance::slidePrepare.
func (v *VizsnInstance) slidePrepare(aNumtix int) {
	for i := 0; i < 10; i++ {
		v.mBank0to1.r[i].a = (v.mBank1.r[i].a - v.mBank0.r[i].a) / float32(aNumtix)
		v.mBank0to1.r[i].b = (v.mBank1.r[i].b - v.mBank0.r[i].b) / float32(aNumtix)
		v.mBank0to1.r[i].c = (v.mBank1.r[i].c - v.mBank0.r[i].c) / float32(aNumtix)
	}

	v.mBank0to1.pitch = (v.mBank1.pitch - v.mBank0.pitch) / float32(aNumtix)
}

// slideTick mirrors VizsnInstance::slideTick.
func (v *VizsnInstance) slideTick() {
	for i := 0; i < 10; i++ {
		v.mBank0.r[i].a += v.mBank0to1.r[i].a
		v.mBank0.r[i].b += v.mBank0to1.r[i].b
		v.mBank0.r[i].c += v.mBank0to1.r[i].c
	}

	v.mBank0.pitch += v.mBank0to1.pitch
}

// hasEnded mirrors VizsnInstance::hasEnded.
func (v *VizsnInstance) hasEnded() bool {
	return v.mS[0] == P_END
}

// asInstance returns the embedded AudioSourceInstance (the mixer's view).
func (v *VizsnInstance) asInstance() *AudioSourceInstance {
	return &v.AudioSourceInstance
}

// Vizsn mirrors class SoLoud::Vizsn.
type Vizsn struct {
	AudioSource
	// mText: the phone stream (C++ char*, built by setText).
	mText []int8
}

// NewVizsn mirrors Vizsn::Vizsn().
func NewVizsn() *Vizsn {
	v := &Vizsn{AudioSource: *NewAudioSource()}
	v.mBaseSamplerate = 8000
	v.mText = nil
	v.vCreateInstance = v.createInstance
	return v
}

// SetText mirrors void Vizsn::setText(char *aText). The C++ NULL check has
// no Go equivalent; an empty string produces a lone END phone.
func (v *Vizsn) SetText(aText string) {
	v.Stop()
	length := len(aText)
	mText := make([]int8, length+3)
	// memcpy(mText+1, aText, len)
	for i := 0; i < length; i++ {
		mText[i+1] = int8(aText[i])
	}
	mText[0] = P_CLR
	for i := 0; i < length; i++ {
		c := int(mText[i+1])
		if c == 0x84 || c == -124 {
			c = '{' // ä
		}
		if c == 0x94 || c == -108 {
			c = '|' // ö
		}
		if c >= 'a' && c <= '|' {
			mText[i+1] = keyz[c-'a']
		} else {
			mText[i+1] = P_CLR
		}
	}
	mText[length+1] = P_END
	mText[length+2] = 0
	v.mText = mText
}

// createInstance mirrors AudioSourceInstance *Vizsn::createInstance().
func (v *Vizsn) createInstance() *AudioSourceInstance {
	return NewVizsnInstance(v).asInstance()
}
