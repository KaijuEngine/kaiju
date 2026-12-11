// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "math"

// Explicit float32 and float64 conversions on products round the result before
// an addition or subtraction. Go otherwise permits a fused multiply-add, even
// across assignments or inlined calls. The reference solver rounds twice.

// Math constants matching include/box3d/math_functions.h and src/math_internal.h.
const (
	PI        float32 = 3.14159265359
	DegToRad  float32 = 0.01745329251
	RadToDeg  float32 = 57.2957795131
	MinScale  float32 = 0.01
	fltMin    float32 = 1.17549435e-38
	fltMax    float32 = math.MaxFloat32
	fltEps    float32 = 1.19209290e-07
	twoPI     float32 = 6.283185307
	piOverTwo float32 = 1.570796327
	piOver4   float32 = 0.785398163
	sqrt3     float32 = 1.732050808
)

// Vec2 is a 2D vector.
type Vec2 struct {
	X, Y float32
}

// Vec3 is a 3D vector.
type Vec3 struct {
	X, Y, Z float32
}

// CosSin is a deterministic cosine/sine pair.
type CosSin struct {
	Cosine float32
	Sine   float32
}

// Quat is a unit quaternion (v, s).
type Quat struct {
	V Vec3
	S float32
}

// Transform is a rigid transform (position + quaternion).
type Transform struct {
	P Vec3
	Q Quat
}

// Single-precision world types matching Box3D default build.
type Pos = Vec3
type WorldTransform = Transform

// Matrix3 is a 3x3 column-major matrix.
type Matrix3 struct {
	CX, CY, CZ Vec3
}

// AABB is an axis-aligned bounding box.
type AABB struct {
	LowerBound Vec3
	UpperBound Vec3
}

// Plane represents dot(Normal, point) - Offset = 0.
type Plane struct {
	Normal Vec3
	Offset float32
}

// SegmentDistanceResult holds closest points and fractions between two lines/segments.
type SegmentDistanceResult struct {
	Point1    Vec3
	Fraction1 float32
	Point2    Vec3
	Fraction2 float32
}

// Internal math types from src/math_internal.h.
type b3Matrix2 struct {
	CX, CY Vec2
}

type b3Triangle struct {
	Vertices   [3]Vec3
	I1, I2, I3 int
}

type b3TrianglePoint struct {
	Point   Vec3
	Feature TriangleFeature
}

type b3ShapeExtent struct {
	MinExtent float32
	MaxExtent Vec3
}

// Standard math constants.
var (
	Vec3Zero               = Vec3{0, 0, 0}
	Vec3One                = Vec3{1, 1, 1}
	Vec3AxisX              = Vec3{1, 0, 0}
	Vec3AxisY              = Vec3{0, 1, 0}
	Vec3AxisZ              = Vec3{0, 0, 1}
	QuatIdentity           = Quat{V: Vec3{0, 0, 0}, S: 1}
	TransformIdentity      = Transform{P: Vec3{0, 0, 0}, Q: QuatIdentity}
	Mat3Zero               = Matrix3{}
	Mat3Identity           = Matrix3{CX: Vec3{1, 0, 0}, CY: Vec3{0, 1, 0}, CZ: Vec3{0, 0, 1}}
	PosZero                = Pos{0, 0, 0}
	WorldTransformIdentity = WorldTransform{P: PosZero, Q: QuatIdentity}
	b3Bounds3Empty         = AABB{LowerBound: Vec3{fltMax, fltMax, fltMax}, UpperBound: Vec3{-fltMax, -fltMax, -fltMax}}
)

func b3Sqrtf(x float32) float32 {
	return float32(math.Sqrt(float64(x)))
}

func MinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func MaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func ClampInt(a, lower, upper int) int {
	if a < lower {
		return lower
	}
	if upper < a {
		return upper
	}
	return a
}

func AbsFloat(a float32) float32 {
	if a < 0 {
		return -a
	}
	return a
}

func MinFloat(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func MaxFloat(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func ClampFloat(a, lower, upper float32) float32 {
	if a < lower {
		return lower
	}
	if upper < a {
		return upper
	}
	return a
}

func LerpFloat(a, b, alpha float32) float32 {
	return float32((1.0-alpha)*a) + float32(alpha*b)
}

// Atan2 computes a deterministic approximate arctangent in [-pi, pi].
func Atan2(y, x float32) float32 {
	if x == 0.0 && y == 0.0 {
		return 0.0
	}
	ax := AbsFloat(x)
	ay := AbsFloat(y)
	mx := MaxFloat(ay, ax)
	mn := MinFloat(ay, ax)
	a := mn / mx

	s := a * a
	c := s * a
	q := s * s
	r := float32(float32(0.024840285)*q) + float32(0.18681418)
	t := float32(float32(-0.094097948)*q) - float32(0.33213072)
	r = float32(r*s) + t
	r = float32(r*c) + a

	if ay > ax {
		r = float32(1.57079637) - r
	}
	if x < 0 {
		r = float32(3.14159274) - r
	}
	if y < 0 {
		r = -r
	}
	return r
}

// UnwindAngle wraps radians into [-pi, pi] using IEEE remainderf.
func UnwindAngle(radians float32) float32 {
	return float32(math.Remainder(float64(radians), float64(float32(2.0)*PI)))
}

// ComputeCosSin computes deterministic cosine and sine using Bhaskara's approximation.
func ComputeCosSin(radians float32) CosSin {
	x := UnwindAngle(radians)
	pi2 := PI * PI

	var c float32
	if x < -0.5*PI {
		y := x + PI
		y2 := float32(y * y)
		c = -(pi2 - float32(4.0*y2)) / (pi2 + y2)
	} else if x > 0.5*PI {
		y := x - PI
		y2 := float32(y * y)
		c = -(pi2 - float32(4.0*y2)) / (pi2 + y2)
	} else {
		y2 := float32(x * x)
		c = (pi2 - float32(4.0*y2)) / (pi2 + y2)
	}

	var s float32
	if x < 0.0 {
		y := x + PI
		s = -16.0 * y * (PI - y) / (5.0*pi2 - float32(4.0*y*(PI-y)))
	} else {
		s = 16.0 * x * (PI - x) / (5.0*pi2 - float32(4.0*x*(PI-x)))
	}

	mag := b3Sqrtf(float32(s*s) + float32(c*c))
	invMag := float32(0.0)
	if mag > 0.0 {
		invMag = 1.0 / mag
	}
	return CosSin{Cosine: c * invMag, Sine: s * invMag}
}

func Sin(radians float32) float32 { return ComputeCosSin(radians).Sine }
func Cos(radians float32) float32 { return ComputeCosSin(radians).Cosine }

func Add(a, b Vec3) Vec3           { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func Sub(a, b Vec3) Vec3           { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func Mul(a, b Vec3) Vec3           { return Vec3{float32(a.X * b.X), float32(a.Y * b.Y), float32(a.Z * b.Z)} }
func Neg(a Vec3) Vec3              { return Vec3{float32(-a.X), float32(-a.Y), float32(-a.Z)} }
func Dot(a, b Vec3) float32        { return float32(a.X*b.X) + float32(a.Y*b.Y) + float32(a.Z*b.Z) }
func Length(v Vec3) float32        { return b3Sqrtf(Dot(v, v)) }
func LengthSquared(a Vec3) float32 { return Dot(a, a) }

func Distance(a, b Vec3) float32 {
	dv := Vec3{b.X - a.X, b.Y - a.Y, b.Z - a.Z}
	return Length(dv)
}

func DistanceSquared(a, b Vec3) float32 {
	dv := Vec3{b.X - a.X, b.Y - a.Y, b.Z - a.Z}
	return LengthSquared(dv)
}

func Normalize(a Vec3) Vec3 {
	lengthSquared := LengthSquared(a)
	if lengthSquared > 1000.0*fltMin {
		s := float32(1.0) / b3Sqrtf(lengthSquared)
		return Vec3{s * a.X, s * a.Y, s * a.Z}
	}
	return Vec3{}
}

func GetLengthAndNormalize(length *float32, a Vec3) Vec3 {
	lengthSquared := LengthSquared(a)
	if lengthSquared > 1000.0*fltMin {
		l := b3Sqrtf(lengthSquared)
		*length = l
		s := float32(1.0) / l
		return Vec3{s * a.X, s * a.Y, s * a.Z}
	}
	*length = 0.0
	return Vec3{}
}

func Perp(a Vec3) Vec3 {
	var p Vec3
	if a.X < -0.5 || 0.5 < a.X {
		p = Vec3{a.Y, -a.X, 0.0}
	} else {
		p = Vec3{0.0, a.Z, -a.Y}
	}
	return Normalize(p)
}

func IsNormalized(a Vec3) bool {
	aa := Dot(a, a)
	return AbsFloat(1.0-aa) < 100.0*fltEps
}

func MulAdd(a Vec3, s float32, b Vec3) Vec3 {
	return Vec3{a.X + float32(s*b.X), a.Y + float32(s*b.Y), a.Z + float32(s*b.Z)}
}

func MulSub(a Vec3, s float32, b Vec3) Vec3 {
	return Vec3{a.X - float32(s*b.X), a.Y - float32(s*b.Y), a.Z - float32(s*b.Z)}
}

func MulSV(s float32, a Vec3) Vec3 {
	return Vec3{float32(s * a.X), float32(s * a.Y), float32(s * a.Z)}
}

func Cross(a, b Vec3) Vec3 {
	return Vec3{
		X: float32(a.Y*b.Z) - float32(a.Z*b.Y),
		Y: float32(a.Z*b.X) - float32(a.X*b.Z),
		Z: float32(a.X*b.Y) - float32(a.Y*b.X),
	}
}

func Lerp(a, b Vec3, alpha float32) Vec3 {
	b3Assert(0.0 <= alpha && alpha <= 1.0, "0 <= alpha <= 1")
	return Vec3{
		X: float32((1.0-alpha)*a.X) + float32(alpha*b.X),
		Y: float32((1.0-alpha)*a.Y) + float32(alpha*b.Y),
		Z: float32((1.0-alpha)*a.Z) + float32(alpha*b.Z),
	}
}

func Blend2(s float32, a Vec3, t float32, b Vec3) Vec3 {
	return Vec3{
		X: float32(s*a.X) + float32(t*b.X),
		Y: float32(s*a.Y) + float32(t*b.Y),
		Z: float32(s*a.Z) + float32(t*b.Z),
	}
}

func Blend3(s float32, a Vec3, t float32, b Vec3, u float32, c Vec3) Vec3 {
	return Vec3{
		X: float32(s*a.X) + float32(t*b.X) + float32(u*c.X),
		Y: float32(s*a.Y) + float32(t*b.Y) + float32(u*c.Y),
		Z: float32(s*a.Z) + float32(t*b.Z) + float32(u*c.Z),
	}
}

func Abs(a Vec3) Vec3 {
	return Vec3{AbsFloat(a.X), AbsFloat(a.Y), AbsFloat(a.Z)}
}

func Sign(a Vec3) Vec3 {
	sx, sy, sz := float32(-1.0), float32(-1.0), float32(-1.0)
	if a.X >= 0.0 {
		sx = 1.0
	}
	if a.Y >= 0.0 {
		sy = 1.0
	}
	if a.Z >= 0.0 {
		sz = 1.0
	}
	return Vec3{sx, sy, sz}
}

func Min(a, b Vec3) Vec3 {
	return Vec3{MinFloat(a.X, b.X), MinFloat(a.Y, b.Y), MinFloat(a.Z, b.Z)}
}

func Max(a, b Vec3) Vec3 {
	return Vec3{MaxFloat(a.X, b.X), MaxFloat(a.Y, b.Y), MaxFloat(a.Z, b.Z)}
}

func Clamp(a, lower, upper Vec3) Vec3 {
	return Vec3{
		X: ClampFloat(a.X, lower.X, upper.X),
		Y: ClampFloat(a.Y, lower.Y, upper.Y),
		Z: ClampFloat(a.Z, lower.Z, upper.Z),
	}
}

func SafeScale(a Vec3) Vec3 {
	absScale := Abs(a)
	minScale := Vec3{MinScale, MinScale, MinScale}
	return Mul(Sign(a), Max(absScale, minScale))
}

func IsNormalizedQuat(q Quat) bool {
	qq := float32(q.V.X*q.V.X) + float32(q.V.Y*q.V.Y) + float32(q.V.Z*q.V.Z) + float32(q.S*q.S)
	return 1.0-20.0*fltEps < qq && qq < 1.0+20.0*fltEps
}

func RotateVector(q Quat, v Vec3) Vec3 {
	t1 := Cross(q.V, v)
	t2 := MulAdd(t1, q.S, v)
	t3 := Cross(q.V, t2)
	return MulAdd(v, 2.0, t3)
}

func InvRotateVector(q Quat, v Vec3) Vec3 {
	t1 := Cross(q.V, v)
	t2 := MulSub(t1, q.S, v)
	t3 := Cross(q.V, t2)
	return MulAdd(v, 2.0, t3)
}

func DotQuat(a, b Quat) float32 {
	return Dot(a.V, b.V) + float32(a.S*b.S)
}

func MulQuat(q1, q2 Quat) Quat {
	t1 := Cross(q1.V, q2.V)
	t2 := MulAdd(t1, q1.S, q2.V)
	t3 := MulAdd(t2, q2.S, q1.V)
	return Quat{V: t3, S: float32(q1.S*q2.S) - Dot(q1.V, q2.V)}
}

func InvMulQuat(q1, q2 Quat) Quat {
	t1 := Cross(q2.V, q1.V)
	t2 := MulAdd(t1, q1.S, q2.V)
	t3 := MulSub(t2, q2.S, q1.V)
	return Quat{V: t3, S: float32(q1.S*q2.S) + Dot(q1.V, q2.V)}
}

func Conjugate(q Quat) Quat {
	return Quat{V: Vec3{-q.V.X, -q.V.Y, -q.V.Z}, S: q.S}
}

func NegateQuat(q Quat) Quat {
	return Quat{V: Vec3{-q.V.X, -q.V.Y, -q.V.Z}, S: -q.S}
}

func NormalizeQuat(q Quat) Quat {
	lengthSq := DotQuat(q, q)
	if lengthSq > 1000.0*fltMin {
		s := float32(1.0) / b3Sqrtf(lengthSq)
		return Quat{V: Vec3{s * q.V.X, s * q.V.Y, s * q.V.Z}, S: s * q.S}
	}
	return QuatIdentity
}

func MakeQuatFromAxisAngle(axis Vec3, radians float32) Quat {
	b3Assert(IsNormalized(axis), "IsNormalized(axis)")
	cs := ComputeCosSin(0.5 * radians)
	return Quat{V: Vec3{cs.Sine * axis.X, cs.Sine * axis.Y, cs.Sine * axis.Z}, S: cs.Cosine}
}

func GetAxisAngle(radians *float32, q Quat) Vec3 {
	length := Length(q.V)
	*radians = 2.0 * Atan2(length, q.S)
	if length > 0.0 {
		invLength := float32(1.0) / length
		return Vec3{invLength * q.V.X, invLength * q.V.Y, invLength * q.V.Z}
	}
	return Vec3Zero
}

func GetQuatAngle(q Quat) float32 {
	length := Length(q.V)
	return 2.0 * Atan2(length, q.S)
}

func MakeQuatFromMatrix(m *Matrix3) Quat {
	c1 := m.CX
	c2 := m.CY
	c3 := m.CZ
	var q Quat
	trace := m.CX.X + m.CY.Y + m.CZ.Z
	if trace >= 0.0 {
		q.V.X = c2.Z - c3.Y
		q.V.Y = c3.X - c1.Z
		q.V.Z = c1.Y - c2.X
		q.S = trace + 1.0
	} else {
		if c1.X > c2.Y && c1.X > c3.Z {
			q.V.X = c1.X - c2.Y - c3.Z + 1.0
			q.V.Y = c2.X + c1.Y
			q.V.Z = c3.X + c1.Z
			q.S = c2.Z - c3.Y
		} else if c2.Y > c3.Z {
			q.V.X = c1.Y + c2.X
			q.V.Y = c2.Y - c3.Z - c1.X + 1.0
			q.V.Z = c3.Y + c2.Z
			q.S = c3.X - c1.Z
		} else {
			q.V.X = c1.Z + c3.X
			q.V.Y = c2.Z + c3.Y
			q.V.Z = c3.Z - c1.X - c2.Y + 1.0
			q.S = c1.Y - c2.X
		}
	}
	return NormalizeQuat(q)
}

func ComputeQuatBetweenUnitVectors(v1, v2 Vec3) Quat {
	b3Assert(IsNormalized(v1), "IsNormalized(v1)")
	b3Assert(IsNormalized(v2), "IsNormalized(v2)")
	var out Quat
	m := Lerp(v1, v2, 0.5)
	tolerance := 100.0 * fltEps
	if LengthSquared(m) > tolerance*tolerance {
		out.V = Cross(v1, m)
		out.S = Dot(v1, m)
	} else {
		if AbsFloat(v1.X) > 0.5 {
			out.V = Vec3{v1.Y, -v1.X, 0.0}
		} else {
			out.V = Vec3{0.0, v1.Z, -v1.Y}
		}
		out.S = 0.0
	}
	return NormalizeQuat(out)
}

func GetTwistAngle(q Quat) float32 {
	var twist float32
	if q.S < 0.0 {
		twist = Atan2(-q.V.Z, -q.S)
	} else {
		twist = Atan2(q.V.Z, q.S)
	}
	twist *= 2.0
	b3Assert(-PI <= twist && twist <= PI, "-PI <= twist <= PI")
	return twist
}

func GetSwingAngle(q Quat) float32 {
	x := b3Sqrtf(float32(q.V.Z*q.V.Z) + float32(q.S*q.S))
	y := b3Sqrtf(float32(q.V.X*q.V.X) + float32(q.V.Y*q.V.Y))
	swing := 2.0 * Atan2(y, x)
	b3Assert(0.0 <= swing && swing <= PI, "0 <= swing <= PI")
	return swing
}

func NLerp(q1, q2 Quat, alpha float32) Quat {
	b3Validate(0.0 <= alpha && alpha <= 1.0, "0 <= alpha <= 1")
	if DotQuat(q1, q2) < 0.0 {
		q1 = Quat{V: Vec3{-q1.V.X, -q1.V.Y, -q1.V.Z}, S: -q1.S}
	}
	q := Quat{
		V: Lerp(q1.V, q2.V, alpha),
		S: float32((1.0-alpha)*q1.S) + float32(alpha*q2.S),
	}
	return NormalizeQuat(q)
}

func MulTransforms(a, b Transform) Transform {
	return Transform{
		P: Add(RotateVector(a.Q, b.P), a.P),
		Q: MulQuat(a.Q, b.Q),
	}
}

func InvMulTransforms(a, b Transform) Transform {
	return Transform{
		P: InvRotateVector(a.Q, Sub(b.P, a.P)),
		Q: InvMulQuat(a.Q, b.Q),
	}
}

func InvertTransform(t Transform) Transform {
	return Transform{
		P: InvRotateVector(t.Q, Neg(t.P)),
		Q: Conjugate(t.Q),
	}
}

func TransformPoint(t Transform, v Vec3) Vec3 {
	return Add(RotateVector(t.Q, v), t.P)
}

func InvTransformPoint(t Transform, v Vec3) Vec3 {
	return InvRotateVector(t.Q, Sub(v, t.P))
}

func ToPos(v Vec3) Pos                 { return v }
func ToVec3(p Pos) Vec3                { return p }
func RoundDownFloat(x float64) float32 { return float32(x) }
func RoundUpFloat(x float64) float32   { return float32(x) }
func SubPos(a, b Pos) Vec3             { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func OffsetPos(p Pos, d Vec3) Pos      { return Pos{p.X + d.X, p.Y + d.Y, p.Z + d.Z} }
func LerpPosition(a, b Pos, t float32) Pos {
	return Pos{float32((1.0-t)*a.X) + float32(t*b.X), float32((1.0-t)*a.Y) + float32(t*b.Y), float32((1.0-t)*a.Z) + float32(t*b.Z)}
}
func TransformWorldPoint(t WorldTransform, p Vec3) Pos                { return TransformPoint(t, p) }
func InvTransformWorldPoint(t WorldTransform, p Pos) Vec3             { return InvTransformPoint(t, p) }
func MulWorldTransforms(a WorldTransform, b Transform) WorldTransform { return MulTransforms(a, b) }
func InvMulWorldTransforms(a, b WorldTransform) Transform             { return InvMulTransforms(a, b) }
func ToRelativeTransform(t WorldTransform, base Pos) Transform {
	return Transform{P: SubPos(t.P, base), Q: t.Q}
}
func MakeWorldTransform(t Transform) WorldTransform { return t }

func OffsetAABB(localBox AABB, origin Pos) AABB {
	return AABB{
		LowerBound: Vec3{origin.X + localBox.LowerBound.X, origin.Y + localBox.LowerBound.Y, origin.Z + localBox.LowerBound.Z},
		UpperBound: Vec3{origin.X + localBox.UpperBound.X, origin.Y + localBox.UpperBound.Y, origin.Z + localBox.UpperBound.Z},
	}
}

func Det(m Matrix3) float32 {
	return Dot(m.CX, Cross(m.CY, m.CZ))
}

func MulMV(m Matrix3, a Vec3) Vec3 {
	return Vec3{
		X: float32(m.CX.X*a.X) + float32(m.CY.X*a.Y) + float32(m.CZ.X*a.Z),
		Y: float32(m.CX.Y*a.X) + float32(m.CY.Y*a.Y) + float32(m.CZ.Y*a.Z),
		Z: float32(m.CX.Z*a.X) + float32(m.CY.Z*a.Y) + float32(m.CZ.Z*a.Z),
	}
}

func NegateMat3(a Matrix3) Matrix3 {
	return Matrix3{
		CX: Vec3{-a.CX.X, -a.CX.Y, -a.CX.Z},
		CY: Vec3{-a.CY.X, -a.CY.Y, -a.CY.Z},
		CZ: Vec3{-a.CZ.X, -a.CZ.Y, -a.CZ.Z},
	}
}

func AddMM(a, b Matrix3) Matrix3 {
	return Matrix3{
		CX: Vec3{a.CX.X + b.CX.X, a.CX.Y + b.CX.Y, a.CX.Z + b.CX.Z},
		CY: Vec3{a.CY.X + b.CY.X, a.CY.Y + b.CY.Y, a.CY.Z + b.CY.Z},
		CZ: Vec3{a.CZ.X + b.CZ.X, a.CZ.Y + b.CZ.Y, a.CZ.Z + b.CZ.Z},
	}
}

func SubMM(a, b Matrix3) Matrix3 {
	return Matrix3{
		CX: Vec3{a.CX.X - b.CX.X, a.CX.Y - b.CX.Y, a.CX.Z - b.CX.Z},
		CY: Vec3{a.CY.X - b.CY.X, a.CY.Y - b.CY.Y, a.CY.Z - b.CY.Z},
		CZ: Vec3{a.CZ.X - b.CZ.X, a.CZ.Y - b.CZ.Y, a.CZ.Z - b.CZ.Z},
	}
}

func MulSM(s float32, a Matrix3) Matrix3 {
	return Matrix3{
		CX: Vec3{s * a.CX.X, s * a.CX.Y, s * a.CX.Z},
		CY: Vec3{s * a.CY.X, s * a.CY.Y, s * a.CY.Z},
		CZ: Vec3{s * a.CZ.X, s * a.CZ.Y, s * a.CZ.Z},
	}
}

func MulMM(a, b Matrix3) Matrix3 {
	return Matrix3{
		CX: MulMV(a, b.CX),
		CY: MulMV(a, b.CY),
		CZ: MulMV(a, b.CZ),
	}
}

func Transpose(m Matrix3) Matrix3 {
	return Matrix3{
		CX: Vec3{m.CX.X, m.CY.X, m.CZ.X},
		CY: Vec3{m.CX.Y, m.CY.Y, m.CZ.Y},
		CZ: Vec3{m.CX.Z, m.CY.Z, m.CZ.Z},
	}
}

func InvertMatrix(m Matrix3) Matrix3 {
	det := Det(m)
	if AbsFloat(det) > 1000.0*fltMin {
		invDet := float32(1.0) / det
		out := Matrix3{
			CX: MulSV(invDet, Cross(m.CY, m.CZ)),
			CY: MulSV(invDet, Cross(m.CZ, m.CX)),
			CZ: MulSV(invDet, Cross(m.CX, m.CY)),
		}
		return Transpose(out)
	}
	return Mat3Zero
}

func Solve3(m Matrix3, a Vec3) Vec3 {
	det := Det(m)
	if AbsFloat(det) > 1000.0*fltMin {
		invDet := float32(1.0) / det
		s := Matrix3{
			CX: Cross(m.CY, m.CZ),
			CY: Cross(m.CZ, m.CX),
			CZ: Cross(m.CX, m.CY),
		}
		return Vec3{
			X: invDet * Dot(s.CX, a),
			Y: invDet * Dot(s.CY, a),
			Z: invDet * Dot(s.CZ, a),
		}
	}
	return Vec3Zero
}

func InvertT(m Matrix3) Matrix3 {
	det := Det(m)
	if AbsFloat(det) > 1000.0*fltMin {
		invDet := float32(1.0) / det
		return Matrix3{
			CX: MulSV(invDet, Cross(m.CY, m.CZ)),
			CY: MulSV(invDet, Cross(m.CZ, m.CX)),
			CZ: MulSV(invDet, Cross(m.CX, m.CY)),
		}
	}
	return Mat3Zero
}

func AbsMatrix3(m Matrix3) Matrix3 {
	return Matrix3{
		CX: Abs(m.CX),
		CY: Abs(m.CY),
		CZ: Abs(m.CZ),
	}
}

func MakeMatrixFromQuat(q Quat) Matrix3 {
	xx := float32(q.V.X * q.V.X)
	yy := float32(q.V.Y * q.V.Y)
	zz := float32(q.V.Z * q.V.Z)
	xy := float32(q.V.X * q.V.Y)
	xz := float32(q.V.X * q.V.Z)
	xw := float32(q.V.X * q.S)
	yz := float32(q.V.Y * q.V.Z)
	yw := float32(q.V.Y * q.S)
	zw := float32(q.V.Z * q.S)
	return Matrix3{
		CX: Vec3{1.0 - 2.0*(yy+zz), 2.0 * (xy + zw), 2.0 * (xz - yw)},
		CY: Vec3{2.0 * (xy - zw), 1.0 - 2.0*(xx+zz), 2.0 * (yz + xw)},
		CZ: Vec3{2.0 * (xz + yw), 2.0 * (yz - xw), 1.0 - 2.0*(xx+yy)},
	}
}

func Steiner(mass float32, origin Vec3) Matrix3 {
	squared := Mul(origin, origin)
	ixx := mass * (squared.Y + squared.Z)
	iyy := mass * (squared.X + squared.Z)
	izz := mass * (squared.X + squared.Y)
	ixy := -mass * origin.X * origin.Y
	ixz := -mass * origin.X * origin.Z
	iyz := -mass * origin.Y * origin.Z
	return Matrix3{
		CX: Vec3{ixx, ixy, ixz},
		CY: Vec3{ixy, iyy, iyz},
		CZ: Vec3{ixz, iyz, izz},
	}
}

func MakeAABB(points []Vec3, radius float32) AABB {
	b3Assert(len(points) > 0, "len(points) > 0")
	a := AABB{LowerBound: points[0], UpperBound: points[0]}
	for i := 1; i < len(points); i++ {
		a.LowerBound = Min(a.LowerBound, points[i])
		a.UpperBound = Max(a.UpperBound, points[i])
	}
	r := Vec3{radius, radius, radius}
	a.LowerBound = Sub(a.LowerBound, r)
	a.UpperBound = Add(a.UpperBound, r)
	return a
}

func AABBContains(a, b AABB) bool {
	if a.LowerBound.X > b.LowerBound.X || b.UpperBound.X > a.UpperBound.X {
		return false
	}
	if a.LowerBound.Y > b.LowerBound.Y || b.UpperBound.Y > a.UpperBound.Y {
		return false
	}
	if a.LowerBound.Z > b.LowerBound.Z || b.UpperBound.Z > a.UpperBound.Z {
		return false
	}
	return true
}

func AABBArea(a AABB) float32 {
	delta := Sub(a.UpperBound, a.LowerBound)
	return 2.0 * (float32(delta.X*delta.Y) + float32(delta.Y*delta.Z) + float32(delta.Z*delta.X))
}

func AABBCenter(a AABB) Vec3 {
	return MulSV(0.5, Add(a.UpperBound, a.LowerBound))
}

func AABBExtents(a AABB) Vec3 {
	return MulSV(0.5, Sub(a.UpperBound, a.LowerBound))
}

func AABBUnion(a, b AABB) AABB {
	return AABB{
		LowerBound: Min(a.LowerBound, b.LowerBound),
		UpperBound: Max(a.UpperBound, b.UpperBound),
	}
}

func AABBInflate(a AABB, extension float32) AABB {
	r := Vec3{extension, extension, extension}
	return AABB{
		LowerBound: Sub(a.LowerBound, r),
		UpperBound: Add(a.UpperBound, r),
	}
}

func AABBOverlaps(a, b AABB) bool {
	if a.UpperBound.X < b.LowerBound.X || a.LowerBound.X > b.UpperBound.X {
		return false
	}
	if a.UpperBound.Y < b.LowerBound.Y || a.LowerBound.Y > b.UpperBound.Y {
		return false
	}
	if a.UpperBound.Z < b.LowerBound.Z || a.LowerBound.Z > b.UpperBound.Z {
		return false
	}
	return true
}

func AABBTransform(transform Transform, a AABB) AABB {
	center := TransformPoint(transform, AABBCenter(a))
	m := MakeMatrixFromQuat(transform.Q)
	extent := MulMV(AbsMatrix3(m), AABBExtents(a))
	return AABB{LowerBound: Sub(center, extent), UpperBound: Add(center, extent)}
}

func ClosestPointToAABB(point Vec3, a AABB) Vec3 {
	return Clamp(point, a.LowerBound, a.UpperBound)
}

func SpringDamper(hertz, dampingRatio, position, velocity, timeStep float32) float32 {
	omega := 2.0 * PI * hertz
	omegaH := omega * timeStep
	return (velocity - float32(omega*omegaH*position)) / (1.0 + float32(2.0*dampingRatio*omegaH) + float32(omegaH*omegaH))
}

func LineDistance(p1, d1, p2, d2 Vec3) SegmentDistanceResult {
	var result SegmentDistanceResult
	a11 := Dot(d1, d1)
	a12 := -Dot(d1, d2)
	a21 := Dot(d2, d1)
	a22 := -Dot(d2, d2)

	w := Sub(p1, p2)
	b1 := -Dot(d1, w)
	b2 := -Dot(d2, w)

	det := float32(a11*a22) - float32(a12*a21)
	if det*det < 1000.0*fltMin {
		s1 := Dot(Sub(p2, p1), d1) / Dot(d1, d1)
		s2 := float32(0.0)
		result.Point1 = MulAdd(p1, s1, d1)
		result.Fraction1 = s1
		result.Point2 = MulAdd(p2, s2, d2)
		result.Fraction2 = s2
		return result
	}

	s1 := (float32(a22*b1) - float32(a12*b2)) / det
	s2 := (float32(a11*b2) - float32(a21*b1)) / det
	result.Point1 = MulAdd(p1, s1, d1)
	result.Fraction1 = s1
	result.Point2 = MulAdd(p2, s2, d2)
	result.Fraction2 = s2
	return result
}

func SegmentDistance(p1, q1, p2, q2 Vec3) SegmentDistanceResult {
	var result SegmentDistanceResult
	d1 := Sub(q1, p1)
	d2 := Sub(q2, p2)
	r := Sub(p1, p2)

	a := Dot(d1, d1)
	b := Dot(d1, d2)
	c := Dot(d1, r)
	e := Dot(d2, d2)
	f := Dot(d2, r)

	if a < 100.0*fltEps && e < 100.0*fltEps {
		result.Point1 = p1
		result.Fraction1 = 0.0
		result.Point2 = p2
		result.Fraction2 = 0.0
		return result
	}
	if a < 100.0*fltEps {
		s2 := ClampFloat(f/e, 0.0, 1.0)
		result.Point1 = p1
		result.Fraction1 = 0.0
		result.Point2 = MulAdd(p2, s2, d2)
		result.Fraction2 = s2
		return result
	}
	if e < 100.0*fltEps {
		s1 := ClampFloat(-c/a, 0.0, 1.0)
		result.Point1 = MulAdd(p1, s1, d1)
		result.Fraction1 = s1
		result.Point2 = p2
		result.Fraction2 = 0.0
		return result
	}

	denom := float32(a*e) - float32(b*b)
	var s1 float32
	if denom > 1000.0*fltMin {
		s1 = ClampFloat((float32(b*f)-float32(c*e))/denom, 0.0, 1.0)
	}
	s2 := (float32(b*s1) + f) / e

	if s2 < 0.0 {
		s1 = ClampFloat(-c/a, 0.0, 1.0)
		s2 = 0.0
	} else if s2 > 1.0 {
		s1 = ClampFloat((b-c)/a, 0.0, 1.0)
		s2 = 1.0
	}

	result.Point1 = MulAdd(p1, s1, d1)
	result.Fraction1 = s1
	result.Point2 = MulAdd(p2, s2, d2)
	result.Fraction2 = s2
	return result
}

func PointToSegmentDistance(a, b, q Vec3) Vec3 {
	ab := Sub(b, a)
	aq := Sub(q, a)
	alpha := Dot(ab, aq)
	if alpha <= 0.0 {
		return a
	}
	denominator := Dot(ab, ab)
	if alpha > denominator {
		return b
	}
	alpha /= denominator
	return MulAdd(a, alpha, ab)
}

func IsValidFloat(a float32) bool {
	f := float64(a)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func IsValidVec3(a Vec3) bool {
	return IsValidFloat(a.X) && IsValidFloat(a.Y) && IsValidFloat(a.Z)
}

func IsValidQuat(a Quat) bool {
	if !IsValidVec3(a.V) || !IsValidFloat(a.S) {
		return false
	}
	return IsNormalizedQuat(a)
}

func IsValidTransform(a Transform) bool {
	return IsValidVec3(a.P) && IsValidQuat(a.Q)
}

func IsValidMatrix3(a Matrix3) bool {
	return IsValidVec3(a.CX) && IsValidVec3(a.CY) && IsValidVec3(a.CZ)
}

func IsValidAABB(a AABB) bool {
	if !IsValidVec3(a.LowerBound) || !IsValidVec3(a.UpperBound) {
		return false
	}
	return a.LowerBound.X <= a.UpperBound.X && a.LowerBound.Y <= a.UpperBound.Y && a.LowerBound.Z <= a.UpperBound.Z
}

func IsBoundedAABB(a AABB) bool {
	h := Huge()
	if a.LowerBound.X < -h || a.LowerBound.Y < -h || a.LowerBound.Z < -h {
		return false
	}
	if a.UpperBound.X > h || a.UpperBound.Y > h || a.UpperBound.Z > h {
		return false
	}
	return true
}

func IsSaneAABB(a AABB) bool {
	return IsValidAABB(a) && IsBoundedAABB(a)
}

func IsValidPlane(a Plane) bool {
	return IsValidVec3(a.Normal) && IsNormalized(a.Normal) && IsValidFloat(a.Offset)
}

func IsValidPosition(p Pos) bool {
	return IsValidVec3(p)
}

func IsValidWorldTransform(t WorldTransform) bool {
	return IsValidPosition(t.P) && IsValidQuat(t.Q)
}

func IsValidRay(input *RayCastInput) bool {
	return IsValidVec3(input.Origin) && IsValidVec3(input.Translation) &&
		IsValidFloat(input.MaxFraction) && 0.0 <= input.MaxFraction && input.MaxFraction < Huge()
}

// Internal math helpers from src/math_internal.h and src/math_functions.c.

func b3ClosestPointOnTriangle(a, b, c, p Vec3) b3TrianglePoint {
	ab := Sub(b, a)
	ac := Sub(c, a)
	ap := Sub(p, a)

	d1 := Dot(ab, ap)
	d2 := Dot(ac, ap)
	if d1 <= 0.0 && d2 <= 0.0 {
		return b3TrianglePoint{Point: a, Feature: FeatureVertex1}
	}

	bp := Sub(p, b)
	d3 := Dot(ab, bp)
	d4 := Dot(ac, bp)
	if d3 >= 0.0 && d4 <= d3 {
		return b3TrianglePoint{Point: b, Feature: FeatureVertex2}
	}

	vc := float32(d1*d4) - float32(d3*d2)
	if vc <= 0.0 && d1 >= 0.0 && d3 <= 0.0 {
		t := d1 / (d1 - d3)
		return b3TrianglePoint{Point: MulAdd(a, t, ab), Feature: FeatureEdge1}
	}

	cp := Sub(p, c)
	d5 := Dot(ab, cp)
	d6 := Dot(ac, cp)
	if d6 >= 0.0 && d5 <= d6 {
		return b3TrianglePoint{Point: c, Feature: FeatureVertex3}
	}

	vb := float32(d5*d2) - float32(d1*d6)
	if vb <= 0.0 && d2 >= 0.0 && d6 <= 0.0 {
		t := d2 / (d2 - d6)
		return b3TrianglePoint{Point: MulAdd(a, t, ac), Feature: FeatureEdge3}
	}

	va := float32(d3*d6) - float32(d5*d4)
	if va <= 0.0 && d4 >= d3 && d5 >= d6 {
		bc := Sub(c, b)
		t := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return b3TrianglePoint{Point: MulAdd(b, t, bc), Feature: FeatureEdge2}
	}

	t1 := vb / (va + vb + vc)
	t2 := vc / (va + vb + vc)
	q := MulAdd(a, t1, ab)
	q = MulAdd(q, t2, ac)
	return b3TrianglePoint{Point: q, Feature: FeatureTriangleFace}
}

func b3SphereInertia(mass, radius float32) Matrix3 {
	i := 0.4 * mass * radius * radius
	return b3MakeDiagonalMatrix(i, i, i)
}

func b3CylinderInertia(mass, radius, height float32) Matrix3 {
	ixx := mass * (float32(3*radius*radius) + float32(height*height)) / 12.0
	iyy := 0.5 * mass * radius * radius
	return b3MakeDiagonalMatrix(ixx, iyy, ixx)
}

func b3BoxInertia(mass float32, minV, maxV Vec3) Matrix3 {
	delta := Sub(maxV, minV)
	squared := Mul(delta, delta)
	ixx := mass * (squared.Y + squared.Z) / 12.0
	iyy := mass * (squared.X + squared.Z) / 12.0
	izz := mass * (squared.X + squared.Y) / 12.0
	return b3MakeDiagonalMatrix(ixx, iyy, izz)
}

func b3AlignUp8(x uint64) uint64 { return (x + 7) &^ 7 }

func b3CeilingInt(numerator, denominator int) int {
	b3Validate(denominator > 0, "denominator > 0")
	return (numerator + denominator - 1) / denominator
}

func b3CeilingPow2(numerator, denominator, exponent int) int {
	b3Validate(exponent > 0 && denominator == (1<<exponent), "denominator == 1<<exponent")
	return (numerator + denominator - 1) >> exponent
}

func b3Dot2(v1, v2 Vec2) float32      { return float32(v1.X*v2.X) + float32(v1.Y*v2.Y) }
func b3Length2(v Vec2) float32        { return b3Sqrtf(b3Dot2(v, v)) }
func b3LengthSquared2(v Vec2) float32 { return b3Dot2(v, v) }
func b3MinVec2(v1, v2 Vec2) Vec2      { return Vec2{MinFloat(v1.X, v2.X), MinFloat(v1.Y, v2.Y)} }
func b3MaxVec2(v1, v2 Vec2) Vec2      { return Vec2{MaxFloat(v1.X, v2.X), MaxFloat(v1.Y, v2.Y)} }
func b3Add2(a, b Vec2) Vec2           { return Vec2{a.X + b.X, a.Y + b.Y} }
func b3Sub2(a, b Vec2) Vec2           { return Vec2{a.X - b.X, a.Y - b.Y} }
func b3Neg2(v Vec2) Vec2              { return Vec2{-v.X, -v.Y} }
func b3MulSV2(s float32, v Vec2) Vec2 { return Vec2{float32(s * v.X), float32(s * v.Y)} }
func b3MulAdd2(a Vec2, s float32, b Vec2) Vec2 {
	return Vec2{a.X + float32(s*b.X), a.Y + float32(s*b.Y)}
}
func b3MulSub2(a Vec2, s float32, b Vec2) Vec2 {
	return Vec2{a.X - float32(s*b.X), a.Y - float32(s*b.Y)}
}
func b3Cross2(a, b Vec2) float32 { return float32(a.X*b.Y) - float32(a.Y*b.X) }
func b3DistanceSquared2(a, b Vec2) float32 {
	dx := b.X - a.X
	dy := b.Y - a.Y
	return float32(dx*dx) + float32(dy*dy)
}

func b3MulMV2(m b3Matrix2, a Vec2) Vec2 {
	return Vec2{float32(m.CX.X*a.X) + float32(m.CY.X*a.Y), float32(m.CX.Y*a.X) + float32(m.CY.Y*a.Y)}
}

func b3MulMM2(m1, m2 b3Matrix2) b3Matrix2 {
	return b3Matrix2{CX: b3MulMV2(m1, m2.CX), CY: b3MulMV2(m1, m2.CY)}
}

func b3Det2(m b3Matrix2) float32 {
	return float32(m.CX.X*m.CY.Y) - float32(m.CX.Y*m.CY.X)
}

func b3Invert2(m b3Matrix2) b3Matrix2 {
	det := b3Det2(m)
	if AbsFloat(det) > 1000.0*fltMin {
		invDet := float32(1.0) / det
		return b3Matrix2{
			CX: Vec2{invDet * m.CY.Y, -invDet * m.CX.Y},
			CY: Vec2{-invDet * m.CY.X, invDet * m.CX.X},
		}
	}
	return b3Matrix2{}
}

func b3Solve2(m b3Matrix2, b Vec2) Vec2 {
	det := b3Det2(m)
	if det > 1000.0*fltMin {
		invDet := float32(1.0) / det
		return Vec2{
			X: float32(invDet*m.CY.Y*b.X) - float32(invDet*m.CY.X*b.Y),
			Y: float32(-invDet*m.CX.Y*b.X) + float32(invDet*m.CX.X*b.Y),
		}
	}
	return Vec2{}
}

func b3ClampLength(v Vec3, maxLength float32) Vec3 {
	lengthSq := LengthSquared(v)
	if lengthSq <= maxLength*maxLength {
		return v
	}
	length := b3Sqrtf(lengthSq)
	return MulSV(maxLength/length, v)
}

func b3ArbitraryPerp(v Vec3) Vec3 {
	var p Vec3
	if v.X < -0.5 || 0.5 < v.X {
		a, b := float32(0.67), float32(-0.42)
		p = Vec3{float32(a*v.Y) + float32(b*v.Z), -a * v.X, -b * v.X}
	} else if v.Y < -0.5 || 0.5 < v.Y {
		a, c := float32(0.67), float32(-0.42)
		p = Vec3{a * v.Y, float32(-a*v.X) + float32(c*v.Z), -c * v.Y}
	} else {
		b3Validate(v.Z < -0.5 || 0.5 < v.Z, "unit vector")
		a, b := float32(0.67), float32(-0.42)
		p = Vec3{a * v.Z, b * v.Z, float32(-a*v.X) - float32(b*v.Y)}
	}
	return Normalize(p)
}

func b3QuatFromExponentialMap(v Vec3) Quat {
	const threshold float32 = 0.018581361
	angle := Length(v)
	if angle < threshold {
		return Quat{
			V: MulSV(0.5+angle*angle/48.0, v),
			S: Cos(0.5 * angle),
		}
	}
	return MakeQuatFromAxisAngle(MulSV(1.0/angle, v), angle)
}

func b3IntegrateRotation(q1 Quat, deltaRotation Vec3) Quat {
	qd := Quat{V: MulSV(0.5, deltaRotation), S: 0.0}
	qd = MulQuat(qd, q1)
	q2 := Quat{V: Add(q1.V, qd.V), S: qd.S + q1.S}
	return NormalizeQuat(q2)
}

func b3DeltaQuatToRotation(q, target Quat) Vec3 {
	s := q
	if DotQuat(q, target) < 0.0 {
		s = NegateQuat(q)
	}
	diff := Quat{V: Sub(target.V, s.V), S: target.S - s.S}
	product := MulQuat(diff, Conjugate(s))
	return MulSV(2.0, product.V)
}

func b3ScalarTripleProduct(a, b, c Vec3) float32 {
	d := Vec3{
		X: float32(b.Y*c.Z) - float32(b.Z*c.Y),
		Y: float32(b.Z*c.X) - float32(b.X*c.Z),
		Z: float32(b.X*c.Y) - float32(b.Y*c.X),
	}
	return float32(a.X*d.X) + float32(a.Y*d.Y) + float32(a.Z*d.Z)
}

func b3GetByIndex(v Vec3, index int) float32 {
	b3Validate(0 <= index && index < 3, "0 <= index < 3")
	switch index {
	case 0:
		return v.X
	case 1:
		return v.Y
	default:
		return v.Z
	}
}

func b3MajorAxis(v Vec3) int {
	if v.X < v.Y {
		if v.Y < v.Z {
			return 2
		}
		return 1
	}
	if v.X < v.Z {
		return 2
	}
	return 0
}

func b3MinElement(v Vec3) float32 { return MinFloat(v.X, MinFloat(v.Y, v.Z)) }
func b3MaxElement(v Vec3) float32 { return MaxFloat(v.X, MaxFloat(v.Y, v.Z)) }
func b3MaxElementIndex(v Vec3) int { return b3MajorAxis(v) }

func b3Blend3(s float32, a Vec3, t float32, b Vec3, u float32, c Vec3) Vec3 {
	return Vec3{
		X: float32(s*a.X) + float32(t*b.X) + float32(u*c.X),
		Y: float32(s*a.Y) + float32(t*b.Y) + float32(u*c.Y),
		Z: float32(s*a.Z) + float32(t*b.Z) + float32(u*c.Z),
	}
}

func b3ModifiedCross(a, b Vec3) Vec3 {
	return Vec3{
		X: float32(a.Y*b.Z) + float32(a.Z*b.Y),
		Y: float32(a.Z*b.X) + float32(a.X*b.Z),
		Z: float32(a.X*b.Y) + float32(a.Y*b.X),
	}
}

func b3MakeDiagonalMatrix(a, b, c float32) Matrix3 {
	return Matrix3{
		CX: Vec3{a, 0, 0},
		CY: Vec3{0, b, 0},
		CZ: Vec3{0, 0, c},
	}
}

func b3NormalizePlane(plane Plane) Plane {
	invLength := float32(1.0) / Length(plane.Normal)
	return Plane{Normal: MulSV(invLength, plane.Normal), Offset: invLength * plane.Offset}
}

func b3MakePlaneFromNormalAndPoint(normal, point Vec3) Plane {
	return Plane{Normal: normal, Offset: Dot(normal, point)}
}

func b3MakePlaneFromPoints(p1, p2, p3 Vec3) Plane {
	n := Normalize(Cross(Sub(p2, p1), Sub(p3, p1)))
	return Plane{Normal: n, Offset: Dot(n, p1)}
}

func b3MakeNormalFromPoints(p1, p2, p3 Vec3) Vec3 {
	return Normalize(Cross(Sub(p2, p1), Sub(p3, p1)))
}

func b3TransformPlane(transform Transform, plane Plane) Plane {
	normal := RotateVector(transform.Q, plane.Normal)
	return Plane{Normal: normal, Offset: plane.Offset + Dot(normal, transform.P)}
}

func b3PlaneSeparation(plane Plane, point Vec3) float32 {
	return Dot(plane.Normal, point) - plane.Offset
}

func b3SignedVolume(v1, v2, v3, p Vec3) float32 {
	e1 := Sub(v2, v1)
	e2 := Sub(v3, v1)
	n := Cross(e1, e2)
	return Dot(n, Sub(p, v1))
}

func b3IsWithinSegments(result *SegmentDistanceResult) bool {
	return 0.0 <= result.Fraction1 && result.Fraction1 <= 1.0 &&
		0.0 <= result.Fraction2 && result.Fraction2 <= 1.0
}

func b3RotateInertia(q Quat, centralInertia Matrix3) Matrix3 {
	rotationMatrix := MakeMatrixFromQuat(q)
	return MulMM(rotationMatrix, MulMM(centralInertia, Transpose(rotationMatrix)))
}

func b3TransformInertia(transform Transform, centralInertia Matrix3, mass float32) Matrix3 {
	inertia := b3RotateInertia(transform.Q, centralInertia)
	return AddMM(inertia, Steiner(mass, transform.P))
}

func b3AABBAddPoint(a AABB, point Vec3) AABB {
	return AABB{LowerBound: Min(a.LowerBound, point), UpperBound: Max(a.UpperBound, point)}
}
