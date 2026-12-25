// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"crypto/sha256"
	"fmt"
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

// Public GalleryCamera.Update fixed-step replay in tools/gi-production/gameplay/tour.go.
// The route turns around and comes back. The separate vault and door routes
// are not keyframes on this tour. Each camera is reconstructed from scratch.
func visibleCamera(name string, tick int) (matrix.Vec3, matrix.Mat4, matrix.Mat4) {
	p, r, fov := matrix.Vec3{0, 1.55, 3.5}, matrix.Vec3{-8, 0, 0}, matrix.Float(60)
	if name == "nocturne" {
		p, r, fov = matrix.Vec3{0, 1.65, 4.9}, matrix.Vec3{-11.481992, 0, 0}, 55
	}
	u := matrix.Float((tick-1)%360) / 360
	p[0] += .8 * matrix.Sin(u*2*matrix.Deg2Rad(180))
	p[2] = visibleFMA(-.8, 1-matrix.Cos(u*2*matrix.Deg2Rad(180)), p[2])
	if u > .34 && u < .84 {
		r[1] += 155 * (1 - matrix.Cos((u-.34)*4*matrix.Deg2Rad(180))) * .5
	}
	// Reproduce Quaternion.ToMat4().Forward(), applyPose and Mat4LookAt.
	// Go ARM64 fuses the first product in translation dot products and
	// the second in the self-dot for Normalize. Plain amd64 evaluation
	// changes multiple view hashes even with identical Euler angles.
	q := matrix.QuaternionFromEuler(r)
	x, y, z, w := q.X(), q.Y(), q.Z(), q.W()
	inv := 1 / visibleFMA(w, w, visibleFMA(z, z, visibleFMA(x, x, y*y)))
	forward := matrix.Vec3{2 * visibleFMA(x, z, y*w) * inv, 2 * visibleFMA(-x, w, y*z) * inv, visibleFMA(w, w, visibleFMA(z, z, visibleFMA(-y, y, -x*x))) * inv}
	dot := func(a, b matrix.Vec3) matrix.Float { return visibleFMA(a[2], b[2], visibleFMA(a[0], b[0], a[1]*b[1])) }
	norm := func(a matrix.Vec3) matrix.Vec3 {
		return a.Scale(1 / matrix.Sqrt(visibleFMA(a[2], a[2], visibleFMA(a[1], a[1], a[0]*a[0]))))
	}
	f := norm(p.Subtract(p.Subtract(norm(forward))))
	s := norm(matrix.Vec3Up().Cross(f))
	a := f.Cross(s)
	a[1] = visibleFMA(-f[0], s[2], f[2]*s[0])
	view := matrix.Mat4{s[0], a[0], f[0], 0, s[1], a[1], f[1], 0, s[2], a[2], f[2], 0, dot(s.Negative(), p), dot(a.Negative(), p), dot(f.Negative(), p), 1}
	proj := matrix.Mat4Identity()
	proj.Perspective(matrix.Deg2Rad(fov), matrix.Float(visibleWidth)/visibleHeight, .05, 40)
	return p, view, proj
}

func visibleFMA(x, y, z matrix.Float) matrix.Float {
	return matrix.Float(math.FMA(float64(x), float64(y), float64(z)))
}

func visibleTourView(name string, tick int) demandView {
	_, view, proj := visibleCamera(name, tick)
	fx := math.Abs(float64(proj[0])) * visibleWidth / 2
	fy := math.Abs(float64(proj[5])) * visibleHeight / 2
	axis := func(i int) contactPoint {
		return contactPoint{float64(view[i]), float64(view[i+4]), float64(view[i+8])}
	}
	// Invert the actual FP32 camera in FP64. The rounded basis is only
	// approximately orthogonal. Keep both projection scales.
	x, y, z := axis(0), axis(1), axis(2)
	inv := 1 / x.Dot(y.Cross(z))
	right, up, back := y.Cross(z).Scale(inv), z.Cross(x).Scale(inv), x.Cross(y).Scale(inv)
	origin := right.Scale(-float64(view[12])).Add(up.Scale(-float64(view[13]))).Add(back.Scale(-float64(view[14])))
	return demandView{origin, right.Scale(fy / fx), up.Negative(), back.Negative(), visibleWidth, visibleHeight, fy, .05, 40}
}

func TestVisibleCamera(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("saved mobile cameras use float32")
	}
	// SHA-256 of "tick view projection eye\n" using the original text fields
	// from AFTERLIGHT_TOUR. Each of the four gi-bare3-<scene>-duo.json
	// launches independently yielded the same digest per scene.
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		want := "8db91a55e74b30fae0408319a0e3f166586599c5b2d26368c69670de656c415e"
		if name == "nocturne" {
			want = "ebc0b91e6abd9a4781c62d493002aa5ea7bf3853cd6c863d15e87fa1939ec637"
		}
		h := sha256.New()
		for tick := 10; tick <= 372; tick++ {
			p, v, q := visibleCamera(name, tick)
			s := fmt.Sprintf("%d %x %x %g,%g,%g\n", tick, sha256.Sum256([]byte(fmt.Sprint(v))), sha256.Sum256([]byte(fmt.Sprint(q))), p[0], p[1], p[2])
			h.Write([]byte(s))
			if tick >= 370 && visibleTourView(name, tick) != visibleTourView(name, tick-360) {
				t.Fatal("tour return mismatch", name, tick)
			}
		}
		if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
			t.Errorf("%s got %s", name, got)
		}
	}
}
