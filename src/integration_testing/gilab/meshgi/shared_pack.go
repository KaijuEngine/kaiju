package meshgi

import "math"

// Shared exponent, 9 bits per channel. All eight quantized samples at a
// site occupy 32 bytes. Never raise a subnormal to a minimum positive RGB.
func sharedPack(v vec) uint32 {
	peak := max(v[0], v[1], v[2])
	_, e := math.Frexp(float64(peak))
	e = min(16, max(-15, e))
	if e < 16 && math.Ldexp(float64(peak), 9-e) >= 511.5 {
		e++
	}
	p := uint32(e+15) << 27
	for k, x := range v {
		p |= uint32(min(511., math.Ldexp(float64(x), 9-e)+.5)) << (9 * k)
	}
	return p
}
func sharedUnpack(p uint32) vec {
	scale := scalar(math.Ldexp(1, int(p>>27)-24))
	return vec{scalar(p&511) * scale, scalar(p>>9&511) * scale, scalar(p>>18&511) * scale}
}
