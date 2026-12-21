/******************************************************************************/
/* mat4.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

const (
	Mat4Row0 = iota
	Mat4Row1
	Mat4Row2
	Mat4Row3
)

const (
	Mat4Col0 = iota
	Mat4Col1
	Mat4Col2
	Mat4Col3
)

const (
	x0y0 = iota
	x1y0
	x2y0
	x3y0
	x0y1
	x1y1
	x2y1
	x3y1
	x0y2
	x1y2
	x2y2
	x3y2
	x0y3
	x1y3
	x2y3
	x3y3
)

const (
	Mat4x0y0 = x0y0
	Mat4x1y0 = x1y0
	Mat4x2y0 = x2y0
	Mat4x3y0 = x3y0
	Mat4x0y1 = x0y1
	Mat4x1y1 = x1y1
	Mat4x2y1 = x2y1
	Mat4x3y1 = x3y1
	Mat4x0y2 = x0y2
	Mat4x1y2 = x1y2
	Mat4x2y2 = x2y2
	Mat4x3y2 = x3y2
	Mat4x0y3 = x0y3
	Mat4x1y3 = x1y3
	Mat4x2y3 = x2y3
	Mat4x3y3 = x3y3
)

type Mat4 [16]Float

func NewMat4() Mat4 {
	return Mat4Identity()
}

func Mat4FromSlice(a []Float) Mat4 {
	return Mat4{
		a[0], a[1], a[2], a[3],
		a[4], a[5], a[6], a[7],
		a[8], a[9], a[10], a[11],
		a[12], a[13], a[14], a[15],
	}
}

func Mat4Identity() Mat4 {
	return Mat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func Mat4Zero() Mat4 {
	return Mat4{}
}

func (m *Mat4) Mat3() Mat3 {
	return Mat3{
		m[x0y0], m[x1y0], m[x2y0],
		m[x0y1], m[x1y1], m[x2y1],
		m[x0y2], m[x1y2], m[x2y2],
	}
}

func (m *Mat4) Reset() {
	m[x0y0] = 1
	m[x1y0] = 0
	m[x2y0] = 0
	m[x3y0] = 0
	m[x0y1] = 0
	m[x1y1] = 1
	m[x2y1] = 0
	m[x3y1] = 0
	m[x0y2] = 0
	m[x1y2] = 0
	m[x2y2] = 1
	m[x3y2] = 0
	m[x0y3] = 0
	m[x1y3] = 0
	m[x2y3] = 0
	m[x3y3] = 1
}

func (m *Mat4) Zero() {
	for i := 0; i < len(m); i++ {
		m[i] = 0.0
	}
}

func (m Mat4) Mat4ProjToVulkan() Mat4 {
	res := m
	res[x1y1] *= -1.0
	return res
}

func (m Mat4) At(rowIndex, colIndex int) Float {
	return m[rowIndex*4+colIndex]
}

func (m Mat4) RowVector(row int) Vec4 {
	return Vec4{m[row*4+0], m[row*4+1], m[row*4+2], m[row*4+3]}
}

func (m Mat4) ColumnVector(col int) Vec4 {
	return Vec4{m[col+0], m[col+4], m[col+8], m[col+12]}
}

func (m Mat4) Mat4Project(pos Vec3, viewport Vec4) Vec3 {
	pos4 := Vec4{pos.X(), pos.Y(), pos.Z(), 1.0}
	pos4 = Mat4MultiplyVec4(m, pos4)
	z := pos4.Z()
	pos4.Shrink(pos4.W())
	pos4.Scale(0.5)
	pos4.Add(Vec4{0.5, 0.5, 0.5, 0.5})
	return Vec3{pos4.X()*viewport.Z() + viewport.X(),
		pos4.Y()*viewport.W() + viewport.Y(), z}
}

func Mat4ToScreenSpace(pos Vec3, view, projection Mat4, viewport Vec4) (Vec3, bool) {
	clip := Mat4MultiplyVec4(projection, Mat4MultiplyVec4(view, pos.AsVec4()))
	if clip.W() <= 0.0001 {
		return Vec3{}, false
	}
	invW := 1.0 / clip.W()
	ndcX := clip.X() * invW
	ndcY := clip.Y() * invW
	ndcZ := clip.Z() * invW
	screenX := (ndcX+1.0)*0.5*viewport.Z() + viewport.X()
	screenY := (ndcY+1.0)*0.5*viewport.W() + viewport.Y()
	return Vec3{screenX, screenY, ndcZ}, true
}

func (m Mat4) Mat4UnProject(p Vec3, invViewProj Mat4, viewport Vec4) Vec3 {
	var v Vec4
	v.SetX((p.X()-viewport.X())/viewport.Z()*2.0 - 1.0)
	v.SetY(-(p.Y()-viewport.Y())/viewport.W()*2.0 + 1.0)
	v.SetZ(p.Z())
	v.SetW(1.0)
	v = Mat4MultiplyVec4(invViewProj, v)
	if v.W() != 0 {
		v.Scale(1.0 / v.W())
	}
	return Vec3{v.X(), v.Y(), v.Z()}
}

func (m Mat4) Transpose() Mat4 {
	var res Mat4
	res[x0y0] = m[x0y0]
	res[x1y0] = m[x0y1]
	res[x2y0] = m[x0y2]
	res[x3y0] = m[x0y3]
	res[x0y1] = m[x1y0]
	res[x1y1] = m[x1y1]
	res[x2y1] = m[x1y2]
	res[x3y1] = m[x1y3]
	res[x0y2] = m[x2y0]
	res[x1y2] = m[x2y1]
	res[x2y2] = m[x2y2]
	res[x3y2] = m[x2y3]
	res[x0y3] = m[x3y0]
	res[x1y3] = m[x3y1]
	res[x2y3] = m[x3y2]
	res[x3y3] = m[x3y3]
	return res
}

func (m *Mat4) TransposeAssign() {
	result := *m
	m[x0y1] = result[x1y0]
	m[x0y2] = result[x2y0]
	m[x0y3] = result[x3y0]
	m[x1y0] = result[x0y1]
	m[x1y2] = result[x2y1]
	m[x1y3] = result[x3y1]
	m[x2y0] = result[x0y2]
	m[x2y1] = result[x1y2]
	m[x2y3] = result[x3y2]
	m[x3y0] = result[x0y3]
	m[x3y1] = result[x1y3]
	m[x3y2] = result[x2y3]
}

func (m *Mat4) AddAssign(rhs Mat4) {
	m[x0y0] += rhs[x0y0]
	m[x1y0] += rhs[x1y0]
	m[x2y0] += rhs[x2y0]
	m[x3y0] += rhs[x3y0]
	m[x0y1] += rhs[x0y1]
	m[x1y1] += rhs[x1y1]
	m[x2y1] += rhs[x2y1]
	m[x3y1] += rhs[x3y1]
	m[x0y2] += rhs[x0y2]
	m[x1y2] += rhs[x1y2]
	m[x2y2] += rhs[x2y2]
	m[x3y2] += rhs[x3y2]
	m[x0y3] += rhs[x0y3]
	m[x1y3] += rhs[x1y3]
	m[x2y3] += rhs[x2y3]
	m[x3y3] += rhs[x3y3]
}

func (m *Mat4) SubtractAssign(rhs Mat4) {
	m[x0y0] -= rhs[x0y0]
	m[x1y0] -= rhs[x1y0]
	m[x2y0] -= rhs[x2y0]
	m[x3y0] -= rhs[x3y0]
	m[x0y1] -= rhs[x0y1]
	m[x1y1] -= rhs[x1y1]
	m[x2y1] -= rhs[x2y1]
	m[x3y1] -= rhs[x3y1]
	m[x0y2] -= rhs[x0y2]
	m[x1y2] -= rhs[x1y2]
	m[x2y2] -= rhs[x2y2]
	m[x3y2] -= rhs[x3y2]
	m[x0y3] -= rhs[x0y3]
	m[x1y3] -= rhs[x1y3]
	m[x2y3] -= rhs[x2y3]
	m[x3y3] -= rhs[x3y3]
}

func (m *Mat4) NegateAssign() {
	for i := 0; i < len(m); i++ {
		m[i] *= -1.0
	}
}

func (a *Mat4) MultiplyAssign(b Mat4) {
	*a = Mat4Multiply(*a, b)
}

func (m *Mat4) Orthographic(left, right, bottom, top, near, far Float) {
	m.Zero()
	m[x0y0] = 2.0 / (right - left)
	// Vulkan inverts x1y1 (see mat4_projection_gl2vulkan)
	//m[x1y1] = -2.0 / (top - bottom)
	m[x1y1] = mat4X1Y1(2.0 / (top - bottom))
	m[x2y2] = -1.0 / (far - near)
	m[x0y3] = -(right + left) / (right - left)
	m[x1y3] = -(top + bottom) / (top - bottom)
	m[x2y3] = -near / (far - near)
	m[x3y3] = 1.0
}

func (m *Mat4) Perspective(fovy, aspect, nearVal, farVal Float) {
	var f, fn Float
	m.Zero()
	f = 1.0 / Tan(fovy*0.5)
	fn = 1.0 / (nearVal - farVal)
	m[x0y0] = f / aspect
	m[x1y1] = mat4X1Y1(f)
	m[x2y2] = (nearVal + farVal) * fn
	m[x3y2] = -1.0
	m[x2y3] = 2.0 * nearVal * farVal * fn
}

func (m *Mat4) Translate(translation Vec3) {
	(*m)[x0y3] += translation.X()
	(*m)[x1y3] += translation.Y()
	(*m)[x2y3] += translation.Z()
}

func (m *Mat4) SetTranslation(translation Vec3) {
	(*m)[x0y3] = translation.X()
	(*m)[x1y3] = translation.Y()
	(*m)[x2y3] = translation.Z()
}

func (m *Mat4) Scale(scale Vec3) {
	for row, factor := range scale {
		for col := range 3 {
			m[row*4+col] *= factor
		}
	}
}

func (m *Mat4) LookAt(eye, center, up Vec3) {
	f := eye.Subtract(center)
	f.Normalize()
	s := Vec3Cross(up, f)
	if s.LengthSquared() <= FloatEpsilon*FloatEpsilon*up.LengthSquared() {
		// A parallel up vector leaves roll unconstrained.
		s = f.Orthogonal()
	}
	s.Normalize()
	u := Vec3Cross(f, s)
	ns := s.Negative()
	nu := u.Negative()
	nf := f.Negative()
	*m = Mat4{
		s.X(), u.X(), f.X(), 0.0,
		s.Y(), u.Y(), f.Y(), 0.0,
		s.Z(), u.Z(), f.Z(), 0.0,
		Vec3Dot(ns, eye), Vec3Dot(nu, eye), Vec3Dot(nf, eye), 1.0}
}

func Mat4LookAt(eye, center, up Vec3) Mat4 {
	m := Mat4Identity()
	m.LookAt(eye, center, up)
	return m
}

func (m *Mat4) Rotate(rotate Vec3) {
	q := QuaternionFromEuler(rotate)
	rm := q.ToMat4()
	m.MultiplyAssign(rm)
}

func (m *Mat4) RotateX(angles Float) {
	rot := Mat4Identity()
	c := Cos(Deg2Rad(angles))
	s := Sin(Deg2Rad(angles))
	rot[x1y1] = c
	rot[x2y1] = s
	rot[x1y2] = -s
	rot[x2y2] = c
	m.MultiplyAssign(rot)
}

func (m *Mat4) RotateY(angles Float) {
	rot := Mat4{}
	c := Cos(Deg2Rad(angles))
	s := Sin(Deg2Rad(angles))
	rot[x0y0] = c
	rot[x2y0] = -s
	rot[x0y2] = s
	rot[x2y2] = c
	rot[x1y1] = 1
	rot[x3y3] = 1
	m.MultiplyAssign(rot)
}

func (m *Mat4) RotateZ(angles Float) {
	rot := Mat4Identity()
	c := Cos(Deg2Rad(angles))
	s := Sin(Deg2Rad(angles))
	rot[x0y0] = c
	rot[x1y0] = s
	rot[x0y1] = -s
	rot[x1y1] = c
	m.MultiplyAssign(rot)
}

func (m *Mat4) RotateAngles(axis Vec3, angle Float) {
	m.MultiplyAssign(QuaternionAxisAngle(axis.Normal(), Deg2Rad(angle)).ToMat4())
}

func (m *Mat4) Inverse() {
	t := [6]Float{0.0, 0.0, 0.0, 0.0, 0.0, 0.0}
	a := m[x0y0]
	b := m[x0y1]
	c := m[x0y2]
	d := m[x0y3]
	e := m[x1y0]
	f := m[x1y1]
	g := m[x1y2]
	h := m[x1y3]
	i := m[x2y0]
	j := m[x2y1]
	k := m[x2y2]
	l := m[x2y3]
	n := m[x3y0]
	o := m[x3y1]
	p := m[x3y2]
	q := m[x3y3]
	t[0] = k*q - p*l
	t[1] = j*q - o*l
	t[2] = j*p - o*k
	t[3] = i*q - n*l
	t[4] = i*p - n*k
	t[5] = i*o - n*j
	m[x0y0] = f*t[0] - g*t[1] + h*t[2]
	m[x1y0] = -(e*t[0] - g*t[3] + h*t[4])
	m[x2y0] = e*t[1] - f*t[3] + h*t[5]
	m[x3y0] = -(e*t[2] - f*t[4] + g*t[5])
	m[x0y1] = -(b*t[0] - c*t[1] + d*t[2])
	m[x1y1] = a*t[0] - c*t[3] + d*t[4]
	m[x2y1] = -(a*t[1] - b*t[3] + d*t[5])
	m[x3y1] = a*t[2] - b*t[4] + c*t[5]
	t[0] = g*q - p*h
	t[1] = f*q - o*h
	t[2] = f*p - o*g
	t[3] = e*q - n*h
	t[4] = e*p - n*g
	t[5] = e*o - n*f
	m[x0y2] = b*t[0] - c*t[1] + d*t[2]
	m[x1y2] = -(a*t[0] - c*t[3] + d*t[4])
	m[x2y2] = a*t[1] - b*t[3] + d*t[5]
	m[x3y2] = -(a*t[2] - b*t[4] + c*t[5])
	t[0] = g*l - k*h
	t[1] = f*l - j*h
	t[2] = f*k - j*g
	t[3] = e*l - i*h
	t[4] = e*k - i*g
	t[5] = e*j - i*f
	m[x0y3] = -(b*t[0] - c*t[1] + d*t[2])
	m[x1y3] = a*t[0] - c*t[3] + d*t[4]
	m[x2y3] = -(a*t[1] - b*t[3] + d*t[5])
	m[x3y3] = a*t[2] - b*t[4] + c*t[5]
	det := 1.0 / (a*m[x0y0] + b*m[x1y0] + c*m[x2y0] + d*m[x3y0])
	m[x0y0] *= det
	m[x0y1] *= det
	m[x0y2] *= det
	m[x0y3] *= det
	m[x1y0] *= det
	m[x1y1] *= det
	m[x1y2] *= det
	m[x1y3] *= det
	m[x2y0] *= det
	m[x2y1] *= det
	m[x2y2] *= det
	m[x2y3] *= det
	m[x3y0] *= det
	m[x3y1] *= det
	m[x3y2] *= det
	m[x3y3] *= det
}

func (m Mat4) TransformPoint(point Vec3) Vec3 {
	pt0 := Vec4{point.X(), point.Y(), point.Z(), 1.0}
	res := Mat4MultiplyVec4(m, pt0)
	v3 := Vec3{res.X(), res.Y(), res.Z()}
	v3.ShrinkAssign(res.W())
	return v3
}

func (m Mat4) Right() Vec3 {
	return Vec3{m[x0y0], m[x1y0], m[x2y0]}
}

func (m Mat4) Up() Vec3 {
	return Vec3{m[x0y1], m[x1y1], m[x2y1]}
}

func (m Mat4) Forward() Vec3 {
	return Vec3{m[x0y2], m[x1y2], m[x2y2]}
}

func (m Mat4) ToQuaternion() Quaternion {
	return QuaternionFromMat4(m)
}

func (m Mat4) Inverted() Mat4 {
	res := Mat4{}
	res[x0y0] = m[x0y0]
	res[x1y0] = m[x0y1]
	res[x2y0] = m[x0y2]
	res[x3y0] = -(m[x3y0]*m[x0y0] + m[x3y1]*m[x0y1] + m[x3y2]*m[x0y2])
	res[x0y1] = m[x1y0]
	res[x1y1] = m[x1y1]
	res[x2y1] = m[x1y2]
	res[x3y1] = -(m[x3y0]*m[x1y0] + m[x3y1]*m[x1y1] + m[x3y2]*m[x1y2])
	res[x0y2] = m[x2y0]
	res[x1y2] = m[x2y1]
	res[x2y2] = m[x2y2]
	res[x3y2] = -(m[x3y0]*m[x2y0] + m[x3y1]*m[x2y1] + m[x3y2]*m[x2y2])
	res[x0y3] = 0.0
	res[x1y3] = 0.0
	res[x2y3] = 0.0
	res[x3y3] = 1.0
	return res
}

func (m Mat4) IsIdentity() bool {
	match := Mat4Identity()
	success := true
	for i := 0; i < len(match) && success; i++ {
		success = match[i] == m[i]
	}
	return success
}

func Mat4Approx(a, b Mat4) bool {
	res := true
	for i := range a {
		res = res && Abs(a[i]-b[i]) < FloatSmallestNonzero
	}
	return res
}

func Mat4ApproxTo(a, b Mat4, delta Float) bool {
	res := true
	for i := range a {
		res = res && Abs(a[i]-b[i]) < delta
	}
	return res
}

func (m Mat4) Equals(other Mat4) bool {
	return Mat4Approx(m, other)
}

func (m Mat4) ExtractPosition() Vec3 {
	return Vec3{m[x0y3], m[x1y3], m[x2y3]}
}

func (m Mat4) ExtractScale() Vec3 {
	sx := Sqrt(m[x0y0]*m[x0y0] + m[x1y0]*m[x1y0] + m[x2y0]*m[x2y0])
	sy := Sqrt(m[x0y1]*m[x0y1] + m[x1y1]*m[x1y1] + m[x2y1]*m[x2y1])
	sz := Sqrt(m[x0y2]*m[x0y2] + m[x1y2]*m[x1y2] + m[x2y2]*m[x2y2])
	det := m[x0y0]*(m[x1y1]*m[x2y2]-m[x1y2]*m[x2y1]) -
		m[x0y1]*(m[x1y0]*m[x2y2]-m[x1y2]*m[x2y0]) +
		m[x0y2]*(m[x1y0]*m[x2y1]-m[x1y1]*m[x2y0])
	if det < 0 {
		if sx >= sy && sx >= sz {
			sx = -sx
		} else if sy >= sx && sy >= sz {
			sy = -sy
		} else {
			sz = -sz
		}
	}
	return Vec3{sx, sy, sz}
}

func (m Mat4) ExtractRotation() Quaternion {
	scale := m.ExtractScale()
	if scale.X() == 0 || scale.Y() == 0 || scale.Z() == 0 {
		return QuaternionIdentity()
	}
	// Divide out the same signed basis lengths used for decomposition.
	for row, length := range scale {
		for col := range 3 {
			m[row*4+col] /= length
		}
	}
	return QuaternionFromMat4(m)
}
