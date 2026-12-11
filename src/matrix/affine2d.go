package matrix

// Affine2D holds the coefficients a, b, c, d, e, f of a 2D affine transform.
type Affine2D [6]float64

func (m Affine2D) Mul(n Affine2D) Affine2D {
	return Affine2D{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}
