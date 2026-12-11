package speech

// This file corresponds to src/audiosource/speech/resonator.h +
// resonator.cpp (SoLoud 20200207).
//
// Float fidelity notes: the C++ computes in float with the PI literal
// (3.1415926535897932384626433832795f) and promotes to double only inside
// exp()/cos(); the Go port mirrors each promotion exactly (float32 math for
// the argument expressions, float64 only for the libm calls).

import "math"

// PI mirrors the resonator.cpp PI #define (a float constant).
const PI float32 = 3.1415926535897932384626433832795

// Resonator mirrors class resonator.
type Resonator struct {
	mA  float32
	mB  float32
	mC  float32
	mP1 float32
	mP2 float32
}

// InitResonator mirrors resonator::initResonator: convert formant
// frequencies and bandwidth into resonator difference equation coefficients.
func (r *Resonator) InitResonator(aFrequency int, aBandwidth int, aSamplerate int) {
	// C++: float arg = (-PI / aSamplerate) * aBandwidth;
	arg := (-PI / float32(aSamplerate)) * float32(aBandwidth)
	// C++: float r = (float)exp(arg);
	r_ := float32(math.Exp(float64(arg)))
	r.mC = -(r_ * r_)
	// C++: arg = (-2.0f * PI / aSamplerate) * aFrequency;
	arg = (-2.0 * PI / float32(aSamplerate)) * float32(aFrequency)
	// C++: mB = r * (float)cos(arg) * 2.0f;
	r.mB = r_ * float32(math.Cos(float64(arg))) * 2.0
	r.mA = 1.0 - r.mB - r.mC
}

// InitAntiresonator mirrors resonator::initAntiresonator: convert formant
// frequencies and bandwidth into anti-resonator difference equation
// constants (first compute an ordinary resonator, then invert).
func (r *Resonator) InitAntiresonator(aFrequency int, aBandwidth int, aSamplerate int) {
	r.InitResonator(aFrequency, aBandwidth, aSamplerate) /* First compute ordinary resonator coefficients */
	/* Now convert to antiresonator coefficients */
	r.mA = 1.0 / r.mA /* a'=  1/a */
	r.mB *= -r.mA     /* b'= -b/a */
	r.mC *= -r.mA     /* c'= -c/a */
}

// Resonate mirrors resonator::resonate: generic resonator function.
func (r *Resonator) Resonate(input float32) float32 {
	x := r.mA*input + r.mB*r.mP1 + r.mC*r.mP2
	r.mP2 = r.mP1
	r.mP1 = x
	return x
}

// Antiresonate mirrors resonator::antiresonate: generic anti-resonator
// function. Same as resonate except that a,b,c need to be set with
// InitAntiresonator() and we save inputs in p1/p2 rather than outputs.
// There is currently only one of these - "mNasalZero".
func (r *Resonator) Antiresonate(input float32) float32 {
	x := r.mA*input + r.mB*r.mP1 + r.mC*r.mP2
	r.mP2 = r.mP1
	r.mP1 = input
	return x
}

// NewResonator mirrors resonator::resonator() (mA = mB = mC = mP1 = mP2 = 0).
func NewResonator() *Resonator {
	r := &Resonator{}
	r.mA = 0
	r.mB = 0
	r.mC = 0
	r.mP1 = 0
	r.mP2 = 0
	return r
}

// SetGain mirrors resonator::setGain.
func (r *Resonator) SetGain(aG float32) {
	r.mA *= aG
}
