// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"math"
	"testing"
)

const (
	kRoot2        float32 = 1.41421356
	kHalfRoot2    float32 = 0.70710678
	kHalfDiagonal float32 = 0.87
)

var (
	kManifoldAxisX = Vec3{X: 1.0, Y: 0.0, Z: 0.0}
	kManifoldAxisY = Vec3{X: 0.0, Y: 1.0, Z: 0.0}
	kManifoldAxisZ = Vec3{X: 0.0, Y: 0.0, Z: 1.0}
)

// ComputeCosSin is a rational approximation good to about 1e-3. That is coarse enough to
// shift an edge off the position the analytic result expects, so these fixtures need libm.
func manifoldExactQuat(axis Vec3, radians float32) Quat {
	half := 0.5 * float64(radians)
	s := float32(math.Sin(half))
	return Quat{
		V: Vec3{X: s * axis.X, Y: s * axis.Y, Z: s * axis.Z},
		S: float32(math.Cos(half)),
	}
}

func manifoldExactRotation(axis Vec3, radians float32) Transform {
	return Transform{P: Vec3Zero, Q: manifoldExactQuat(axis, radians)}
}

// Cube A yawed 45 degrees presents an edge along y at x = +h*root2.
// Cube B rolled 45 degrees presents an edge along z at x = -h*root2.
// Sliding B along x makes those two edges the closest features, so the axis of minimum
// penetration is x, the separation is d - 2*h*root2 and the contact point sits at x = d/2.
// Both hulls are far from a face axis here, which keeps the edge query in charge.
func makeCrossedEdgeHulls(halfWidth float32) (BoxHull, BoxHull) {
	hullA := MakeTransformedBoxHull(halfWidth, halfWidth, halfWidth, manifoldExactRotation(kManifoldAxisY, 0.25*PI))
	hullB := MakeTransformedBoxHull(halfWidth, halfWidth, halfWidth, manifoldExactRotation(kManifoldAxisZ, 0.25*PI))
	return hullA, hullB
}

func slideX(x float32) Transform {
	return Transform{P: Vec3{X: x, Y: 0.0, Z: 0.0}, Q: QuatIdentity}
}

func slideY(y float32) Transform {
	return Transform{P: Vec3{X: 0.0, Y: y, Z: 0.0}, Q: QuatIdentity}
}

func minManifoldSeparation(manifold *LocalManifold) float32 {
	minSeparation := fltMax
	for i := 0; i < manifold.PointCount; i++ {
		minSeparation = MinFloat(minSeparation, manifold.Points[i].Separation)
	}
	return minSeparation
}

func ensureFacePoints(t *testing.T, count int) {
	t.Helper()
	testEnsure(t, 4 <= count && count <= MaxManifoldPoints, "4 <= count <= MaxManifoldPoints")
}

// The edge pair axis is built by intersecting the two Gauss map arcs. Walk the crossed edges from
// speculative contact into deep overlap and check the axis, the separation and the point.
func crossedEdgeTest(t *testing.T) {
	hullA, hullB := makeCrossedEdgeHulls(0.5)

	distances := []float32{1.42, kRoot2, 1.41, 1.3}

	for _, d := range distances {
		expected := d - kRoot2

		points := make([]LocalManifoldPoint, 8)
		manifold := LocalManifold{Points: points}
		var cache SATCache
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, slideX(d), &cache)

		testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
		testEnsure(t, cache.Type == uint8(EdgePairAxis), "cache.Type == EdgePairAxis")
		testEnsureSmall(t, manifold.Normal.X-1.0, 1e-6, "normal.X")
		testEnsureSmall(t, manifold.Normal.Y, 1e-6, "normal.Y")
		testEnsureSmall(t, manifold.Normal.Z, 1e-6, "normal.Z")
		testEnsureSmall(t, manifold.Points[0].Separation-expected, 1e-5, "separation")
		testEnsureSmall(t, manifold.Points[0].Point.X-0.5*d, 1e-5, "point.X")
		testEnsureSmall(t, manifold.Points[0].Point.Y, 1e-5, "point.Y")
		testEnsureSmall(t, manifold.Points[0].Point.Z, 1e-5, "point.Z")

		// The forced edge query must agree with what the full solver chose
		manual := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		manualCache := SATCache{Type: uint8(ManualEdgePairAxis)}
		CollideHulls(&manual, 8, &hullA.Base, &hullB.Base, slideX(d), &manualCache)

		testEnsure(t, manual.PointCount == 1, "manual.PointCount == 1")
		testEnsureSmall(t, manual.Points[0].Separation-expected, 1e-5, "manual separation")
	}

	// Beyond the speculative distance the query reports the axis without building a contact.
	// The axis carries its own orientation now, so a sign error here would read as deep overlap.
	{
		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SATCache
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, slideX(1.5), &cache)

		testEnsure(t, manifold.PointCount == 0, "manifold.PointCount == 0")
		testEnsure(t, cache.Type == uint8(EdgePairAxis), "cache.Type == EdgePairAxis")
		testEnsureSmall(t, cache.Separation-(1.5-kRoot2), 1e-5, "cache.Separation")
	}
}

// The parallel edge rejection compares dot products against the edge length, so it is a sine
// threshold and must hold at any size.
func edgeAxisScaleTest(t *testing.T) {
	scales := []float32{100.0, 1.0, 0.2}

	for _, s := range scales {
		hullA, hullB := makeCrossedEdgeHulls(0.5 * s)

		const expected float32 = -0.002
		d := s*kRoot2 + expected

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SATCache
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, slideX(d), &cache)

		// Differencing coordinates of magnitude d costs precision proportional to the scale
		tolerance := 1e-5*s + 1e-6

		testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
		testEnsure(t, cache.Type == uint8(EdgePairAxis), "cache.Type == EdgePairAxis")
		testEnsureSmall(t, manifold.Normal.X-1.0, 1e-6, "normal.X")
		testEnsureSmall(t, manifold.Points[0].Separation-expected, tolerance, "separation")
		testEnsureSmall(t, manifold.Points[0].Point.X-0.5*d, tolerance, "point.X")
		testEnsureSmall(t, manifold.Points[0].Point.Y, tolerance, "point.Y")
		testEnsureSmall(t, manifold.Points[0].Point.Z, tolerance, "point.Z")
	}
}

// The cached edge pair rebuilds the axis without a fresh query. An untouched cache proves the
// cached branch answered rather than falling through to the full SAT.
func edgeCacheTest(t *testing.T) {
	hullA, hullB := makeCrossedEdgeHulls(0.5)

	manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
	var cache SATCache

	CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, slideX(1.41), &cache)
	testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
	testEnsure(t, cache.Type == uint8(EdgePairAxis), "cache.Type == EdgePairAxis")
	// Cached edges are the even half of each twin pair
	testEnsure(t, (cache.IndexA&1) == 0 && int32(cache.IndexA) < hullA.Base.EdgeCount, "even cache.IndexA")
	testEnsure(t, (cache.IndexB&1) == 0 && int32(cache.IndexB) < hullB.Base.EdgeCount, "even cache.IndexB")

	seededSeparation := cache.Separation
	testEnsureSmall(t, seededSeparation-(1.41-kRoot2), 1e-5, "seededSeparation")

	// Small motion, the cached features still describe the contact
	CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, slideX(1.4105), &cache)
	testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
	testEnsure(t, cache.Separation == seededSeparation, "cache.Separation == seededSeparation")
	testEnsureSmall(t, manifold.Points[0].Separation-(1.4105-kRoot2), 1e-5, "cached separation")
	testEnsureSmall(t, manifold.Normal.X-1.0, 1e-6, "cached normal.X")

	// Jump past the speculative distance. The cached axis alone must report the separation.
	CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, slideX(1.5), &cache)
	testEnsure(t, manifold.PointCount == 0, "manifold.PointCount == 0")
	testEnsure(t, cache.Separation == seededSeparation, "cache.Separation preserved")
}

// Sliding B along the direction of edge A walks the closest point off the end of the segment.
func edgeEndpointTest(t *testing.T) {
	hullA, hullB := makeCrossedEdgeHulls(0.5)

	const d float32 = 1.41
	expected := d - kRoot2

	// Just inside the end of edge A
	{
		transform := Transform{P: Vec3{X: d, Y: 0.49, Z: 0.0}, Q: QuatIdentity}
		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		cache := SATCache{Type: uint8(ManualEdgePairAxis)}
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

		testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
		testEnsureSmall(t, manifold.Points[0].Separation-expected, 1e-5, "separation")
		testEnsureSmall(t, manifold.Points[0].Point.Y-0.49, 1e-5, "point.Y")
	}

	// Off the end. The edge pair no longer describes a contact, so the builder rejects it and
	// clears the cache rather than clamping to a point that is not on the hulls.
	{
		transform := Transform{P: Vec3{X: d, Y: 0.55, Z: 0.0}, Q: QuatIdentity}
		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		cache := SATCache{Type: uint8(ManualEdgePairAxis)}
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

		testEnsure(t, manifold.PointCount == 0, "manifold.PointCount == 0")
		testEnsure(t, cache.Type == uint8(InvalidAxis), "cache.Type == InvalidAxis")

		// The true gap is a vertex to edge distance well past the speculative distance
		var freshCache SATCache
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &freshCache)
		testEnsure(t, manifold.PointCount == 0, "fresh manifold.PointCount == 0")
		testEnsure(t, freshCache.Separation > 0.0, "freshCache.Separation > 0.0")
	}
}

var kTiltAxes = []Vec3{
	{X: 0.57735027, Y: 0.57735027, Z: 0.57735027},
	{X: 0.70710678, Y: 0.0, Z: 0.70710678},
	{X: 0.26726124, Y: 0.53452248, Z: 0.80178373},
	{X: -0.48507125, Y: 0.72760688, Z: -0.48507125},
}

// Angles that straddle the 0.005 rejection threshold
var kTiltAngles = []float32{0.0, 1e-7, 1e-6, 1e-5, 1e-4, 1e-3, 0.004, 0.005, 0.006, 0.01, 0.05}

// Cubes stacked face to face and tipped by a hair. A third of the edge pairs are then nearly
// parallel, the angle between them is at the noise floor and the arc intersection carries no
// information. The face contact has to survive that untouched.
func parallelEdgeTest(t *testing.T) {
	hullA := MakeBoxHull(0.5, 0.5, 0.5)
	hullB := MakeBoxHull(0.5, 0.5, 0.5)

	const overlap float32 = 0.01

	for _, axis := range kTiltAxes {
		for _, angle := range kTiltAngles {
			transform := Transform{P: Vec3{X: 0.0, Y: 1.0 - overlap, Z: 0.0}, Q: manifoldExactQuat(axis, angle)}

			manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
			var cache SATCache
			CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

			ensureFacePoints(t, manifold.PointCount)
			testEnsure(t, cache.Type == uint8(FaceAxisA) || cache.Type == uint8(FaceAxisB), "face axis")
			testEnsure(t, Dot(manifold.Normal, kManifoldAxisY) > 0.998, "normal along +Y")

			// The tilt can only lift or sink a face point by the length of the arc it sweeps
			bound := kHalfDiagonal*angle + 1e-5
			for k := 0; k < manifold.PointCount; k++ {
				testEnsureSmall(t, manifold.Points[k].Separation+overlap, bound, "face separation")
			}
		}
	}
}

// Same stack, but force the edge query to answer. With the edges exactly parallel no pair forms a
// Minkowski face at all, and once a pair does form its separation can never be positive because
// the hulls overlap.
func parallelEdgeManualTest(t *testing.T) {
	hullA := MakeBoxHull(0.5, 0.5, 0.5)
	hullB := MakeBoxHull(0.5, 0.5, 0.5)

	const overlap float32 = 0.01

	for _, axis := range kTiltAxes {
		for _, angle := range kTiltAngles {
			transform := Transform{P: Vec3{X: 0.0, Y: 1.0 - overlap, Z: 0.0}, Q: manifoldExactQuat(axis, angle)}

			manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
			cache := SATCache{Type: uint8(ManualEdgePairAxis)}
			CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

			if angle == 0.0 {
				// Every pair is parallel so the query finds nothing and leaves the cache alone
				testEnsure(t, manifold.PointCount == 0, "parallel angle 0 -> 0 points")
				testEnsure(t, cache.Type == uint8(ManualEdgePairAxis), "cache unchanged")
				continue
			}

			// The closest points can fall off the ends of the segments
			if manifold.PointCount == 0 {
				continue
			}

			testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
			testEnsure(t, Dot(manifold.Normal, kManifoldAxisY) > 0.99, "normal along +Y")

			separation := manifold.Points[0].Separation
			testEnsure(t, separation <= 0.0, "separation <= 0.0")
			testEnsure(t, separation >= -overlap-kHalfDiagonal*angle-1e-4, "separation lower bound")
		}
	}
}

type manifoldRng struct {
	seed uint32
}

func (r *manifoldRng) nextFloat(lower, upper float32) float32 {
	r.seed = 1664525*r.seed + 1013904223
	f := float32(r.seed>>8) / float32(1<<24)
	return lower + f*(upper-lower)
}

func (r *manifoldRng) nextDirection() Vec3 {
	v := Vec3{X: r.nextFloat(-1.0, 1.0), Y: r.nextFloat(-1.0, 1.0), Z: r.nextFloat(-1.0, 1.0)}
	return Normalize(v)
}

// Overlapping hulls admit no separating axis, so an edge separation that comes back positive is
// always noise. It shows up as a manifold with no points, which the solver reads as no contact.
func overlapNeverEmptyTest(t *testing.T) {
	rng := manifoldRng{seed: 12345}
	hullA := MakeBoxHull(0.5, 0.5, 0.5)
	hullB := MakeBoxHull(0.4, 0.6, 0.5)

	for i := 0; i < 2000; i++ {
		axis := rng.nextDirection()

		// Half the samples are nearly aligned, where the edge cross products are smallest
		var angle float32
		if (i & 1) != 0 {
			angle = rng.nextFloat(-0.01, 0.01)
		} else {
			angle = rng.nextFloat(-PI, PI)
		}

		// Shorter than the smallest half width, so the center of B is inside A
		offset := MulSV(0.4, rng.nextDirection())

		transform := Transform{P: offset, Q: manifoldExactQuat(axis, angle)}

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SATCache
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

		testEnsure(t, manifold.PointCount > 0, "manifold.PointCount > 0")
		testEnsureSmall(t, Length(manifold.Normal)-1.0, 1e-5, "unit normal")

		// Clipping keeps points that are separated, but the deepest one must penetrate
		testEnsure(t, minManifoldSeparation(&manifold) < 0.0, "minSeparation < 0.0")
	}
}

// A cube pitched 45 degrees rests on an edge along x at y = -h*root2. The two faces meeting there
// have normals (0,-r,r) and (0,-r,-r), so the arc between them spans the whole lower quadrant.
// A triangle edge crossing under it at an angle picks out an interior point of that arc, which is
// where a wrong lerp parameter would show up.
func triangleEdgeTest(t *testing.T) {
	beta := 20.0 * PI / 180.0
	gamma := 30.0 * PI / 180.0

	hull := MakeTransformedBoxHull(0.5, 0.5, 0.5, manifoldExactRotation(kManifoldAxisX, 0.25*PI))

	// Tipping the triangle plane about z keeps its normal off the hull edge, which the Minkowski
	// test needs. Tipping the edge within that plane moves the arc intersection off the midpoint.
	sinB := float32(math.Sin(float64(beta)))
	cosB := float32(math.Cos(float64(beta)))
	sinG := float32(math.Sin(float64(gamma)))
	cosG := float32(math.Cos(float64(gamma)))

	triNormal := Vec3{X: sinB, Y: cosB, Z: 0.0}
	triEdge := Vec3{X: sinG * cosB, Y: -sinG * sinB, Z: cosG}

	// Perpendicular to both edges and pointing out of the hull
	axis := Normalize(Cross(kManifoldAxisX, triEdge))
	hullPoint := Vec3{X: 0.0, Y: -kHalfRoot2, Z: 0.0}

	gaps := []float32{0.03, 0.01, 0.0, -0.01, -0.1}

	for _, gap := range gaps {
		trianglePoint := MulAdd(hullPoint, gap, axis)

		v1 := MulAdd(trianglePoint, -1.0, triEdge)
		v2 := MulAdd(trianglePoint, 1.0, triEdge)
		v3 := MulAdd(v1, 1.5, Cross(triNormal, triEdge))

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		cache := SATCache{Type: uint8(ManualEdgePairAxis)}
		CollideTriangleAndHull(&manifold, 8, v1, v2, v3, &hull.Base, &cache, true)

		expectedNormal := Neg(axis)
		expectedPoint := MulAdd(hullPoint, 0.5*gap, axis)

		testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
		testEnsure(t, cache.Type == uint8(EdgePairAxis), "cache.Type == EdgePairAxis")
		testEnsureSmall(t, manifold.Normal.X-expectedNormal.X, 1e-5, "normal.X")
		testEnsureSmall(t, manifold.Normal.Y-expectedNormal.Y, 1e-5, "normal.Y")
		testEnsureSmall(t, manifold.Normal.Z-expectedNormal.Z, 1e-5, "normal.Z")
		testEnsureSmall(t, manifold.Points[0].Separation-gap, 1e-5, "separation")
		testEnsureSmall(t, manifold.Points[0].Point.X-expectedPoint.X, 1e-5, "point.X")
		testEnsureSmall(t, manifold.Points[0].Point.Y-expectedPoint.Y, 1e-5, "point.Y")
		testEnsureSmall(t, manifold.Points[0].Point.Z-expectedPoint.Z, 1e-5, "point.Z")
	}

	// The tipped triangle plane buries a corner of the hull, so neither face axis separates and
	// the edge axis has to carry the speculative cull on its own.
	culled := []float32{0.03, 0.05}

	for _, gap := range culled {
		trianglePoint := MulAdd(hullPoint, gap, axis)

		v1 := MulAdd(trianglePoint, -1.0, triEdge)
		v2 := MulAdd(trianglePoint, 1.0, triEdge)
		v3 := MulAdd(v1, 1.5, Cross(triNormal, triEdge))

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SATCache
		CollideTriangleAndHull(&manifold, 8, v1, v2, v3, &hull.Base, &cache, true)

		testEnsure(t, manifold.PointCount == 0, "culled manifold.PointCount == 0")
		testEnsure(t, cache.Type == uint8(EdgePairAxis), "culled cache.Type == EdgePairAxis")
		testEnsureSmall(t, cache.Separation-gap, 1e-5, "culled cache.Separation")
	}
}

// The same cube resting its bottom edge on a triangle whose first edge runs along x. Tipping the
// triangle takes that pair from exactly parallel through the rejection threshold.
func triangleParallelEdgeTest(t *testing.T) {
	hull := MakeTransformedBoxHull(0.5, 0.5, 0.5, manifoldExactRotation(kManifoldAxisX, 0.25*PI))

	const overlap float32 = 0.01
	y := -kHalfRoot2 + overlap

	for _, axis := range kTiltAxes {
		for _, angle := range kTiltAngles {
			q := manifoldExactQuat(axis, angle)

			v1 := RotateVector(q, Vec3{X: -2.0, Y: y, Z: -1.0})
			v2 := RotateVector(q, Vec3{X: 0.0, Y: y, Z: 2.0})
			v3 := RotateVector(q, Vec3{X: 2.0, Y: y, Z: -1.0})

			manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
			var cache SATCache
			CollideTriangleAndHull(&manifold, 8, v1, v2, v3, &hull.Base, &cache, true)

			ensureFacePoints(t, manifold.PointCount)
			testEnsure(t, cache.Type == uint8(FaceAxisA), "cache.Type == FaceAxisA")
			testEnsure(t, Dot(manifold.Normal, kManifoldAxisY) > 0.99, "normal along +Y")

			// The tilt can only sink the contact by the length of the arc it sweeps
			bound := kHalfDiagonal*angle + 1e-5
			testEnsureSmall(t, minManifoldSeparation(&manifold)+overlap, bound, "minSeparation")
		}
	}
}

// A crossed ridge pair must land on a four point roof face contact. The clipped face
// separation can be no deeper than root2 times the vertical overlap.
func checkRoofFaceContact(t *testing.T, manifold *LocalManifold, cache *SATCache, overlap float32) {
	t.Helper()
	ensureFacePoints(t, manifold.PointCount)
	testEnsure(t, cache.Type == uint8(FaceAxisA) || cache.Type == uint8(FaceAxisB), "face axis")

	// A roof face of one hull, so 45 degrees off the vertical
	testEnsureSmall(t, manifold.Normal.Y-kHalfRoot2, 1e-4, "roof normal.Y")

	minSeparation := minManifoldSeparation(manifold)
	testEnsure(t, minSeparation < -kHalfRoot2*overlap+1e-4, "roof minSeparation upper")
	testEnsure(t, minSeparation > -kRoot2*overlap-1e-4, "roof minSeparation lower")
}

// Two long roof ridges laid across each other. The axis of minimum penetration is the edge
// pair, but a one point edge contact is weak for stacking. The collider builds the roof face
// contact first and only switches to the edge contact when the edge axis beats the clipped
// face separation by more than the slop. This pins all three regimes of that policy.
func ridgeCrossingTest(t *testing.T) {
	hullA := MakeTransformedBoxHull(1.5, 0.1, 0.1, manifoldExactRotation(kManifoldAxisX, 0.25*PI))
	hullB := MakeTransformedBoxHull(1.5, 0.1, 0.1, manifoldExactRotation(kManifoldAxisX, 0.25*PI))

	ridgeY := 0.1 * kRoot2

	// Shallow overlap. The edge axis is better by only ( root2 - 1 ) * overlap, inside the
	// slop, so the four point face contact carries the crossing at every angle.
	{
		const overlap float32 = 0.01
		lift := 2.0*ridgeY - overlap
		crossingAngles := []float32{0.0, 1e-3, 0.02, 0.1, 0.5}

		for _, angle := range crossingAngles {
			transform := Transform{P: Vec3{X: 0.0, Y: lift, Z: 0.0}, Q: manifoldExactQuat(kManifoldAxisY, angle)}

			manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
			var cache SATCache
			CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

			checkRoofFaceContact(t, &manifold, &cache, overlap)
		}
	}

	// Deep overlap at a clear crossing. The edge axis now beats the clipped face separation
	// by more than the slop, so the edge contact replaces the face contact.
	{
		const overlap float32 = 0.05
		lift := 2.0*ridgeY - overlap
		crossingAngles := []float32{0.05, 0.1, 0.2, 0.5}

		for _, angle := range crossingAngles {
			transform := Transform{P: Vec3{X: 0.0, Y: lift, Z: 0.0}, Q: manifoldExactQuat(kManifoldAxisY, angle)}

			manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
			var cache SATCache
			CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

			testEnsure(t, manifold.PointCount == 1, "edge pointCount == 1")
			testEnsure(t, cache.Type == uint8(EdgePairAxis), "cache.Type == EdgePairAxis")
			testEnsureSmall(t, manifold.Normal.X, 1e-4, "edge normal.X")
			testEnsureSmall(t, manifold.Normal.Y-1.0, 1e-4, "edge normal.Y")
			testEnsureSmall(t, manifold.Normal.Z, 1e-4, "edge normal.Z")
			testEnsureSmall(t, manifold.Points[0].Separation+overlap, 1e-4, "edge separation")
			testEnsureSmall(t, manifold.Points[0].Point.Y-(ridgeY-0.5*overlap), 1e-4, "edge point.Y")

			// Only has to land near the crossing, not at the end of a three meter beam
			testEnsureSmall(t, manifold.Points[0].Point.X, 0.01, "edge point.X")
			testEnsureSmall(t, manifold.Points[0].Point.Z, 0.01, "edge point.Z")
		}
	}

	// Deep overlap near parallel. A one point edge contact off a parallel pair would have a
	// normal built from noise, so the roof faces keep the contact.
	{
		const overlap float32 = 0.05
		lift := 2.0*ridgeY - overlap
		shallowAngles := []float32{0.0, 1e-4, 1e-3, 0.003}

		for _, angle := range shallowAngles {
			transform := Transform{P: Vec3{X: 0.0, Y: lift, Z: 0.0}, Q: manifoldExactQuat(kManifoldAxisY, angle)}

			manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
			var cache SATCache
			CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

			checkRoofFaceContact(t, &manifold, &cache, overlap)
		}
	}
}

// The edge pair axis produced by the arc intersection must match the classic edge cross product.
// Rebuild the axis, the separation and the contact point from the two contributing edges and the
// convex radius, then compare against the manifold. orientRef fixes the sign of the axis to match
// the manifold normal convention for the shape pair. e1 belongs to the shape whose contact point is
// pulled in by the radius (the hull or triangle when it meets a capsule), e2 to the other edge.
func checkEdgeContact(t *testing.T, manifold *LocalManifold, p1, e1, p2, e2, orientRef Vec3,
	radius, normalTol, sepTol, pointTol float32) {
	t.Helper()
	axis := Normalize(Cross(e1, e2))
	if Dot(axis, orientRef) < 0.0 {
		axis = Neg(axis)
	}

	// Normal matches the cross product and is perpendicular to both edges
	testEnsureSmall(t, manifold.Normal.X-axis.X, normalTol, "edge normal.X")
	testEnsureSmall(t, manifold.Normal.Y-axis.Y, normalTol, "edge normal.Y")
	testEnsureSmall(t, manifold.Normal.Z-axis.Z, normalTol, "edge normal.Z")
	testEnsureSmall(t, Dot(manifold.Normal, Normalize(e1)), normalTol, "normal perp e1")
	testEnsureSmall(t, Dot(manifold.Normal, Normalize(e2)), normalTol, "normal perp e2")

	closest := LineDistance(p1, e1, p2, e2)

	// Signed gap between the edge lines along the axis, less the capsule radius
	expectedSeparation := Dot(axis, Sub(closest.Point2, closest.Point1)) - radius
	testEnsureSmall(t, manifold.Points[0].Separation-expectedSeparation, sepTol, "edge separation")

	// Midpoint of the closest approach, pulling the first point in by the radius
	expectedPoint := MulSV(0.5, Add(MulSub(closest.Point1, radius, axis), closest.Point2))
	testEnsureSmall(t, manifold.Points[0].Point.X-expectedPoint.X, pointTol, "edge point.X")
	testEnsureSmall(t, manifold.Points[0].Point.Y-expectedPoint.Y, pointTol, "edge point.Y")
	testEnsureSmall(t, manifold.Points[0].Point.Z-expectedPoint.Z, pointTol, "edge point.Z")
}

func hullEdgeSegment(hull *HullData, edgeIndex int, transform Transform) (point, edge Vec3) {
	edges := GetHullEdges(hull)
	points := GetHullPoints(hull)
	e := edges[edgeIndex]
	tail := TransformPoint(transform, points[e.Origin])
	head := TransformPoint(transform, points[edges[e.Twin].Origin])
	return tail, Sub(head, tail)
}

// Two boxes crossing edge to edge. A holds a vertical edge, B is rolled to present a crossing edge
// and yawed so the arc intersection walks off the midpoint. For every configuration that resolves
// to an edge pair the recovered axis, separation and point must match the cross product oracle to
// tight tolerance. The oracle reads the edges the solver actually latched onto, so the check is
// exact regardless of which pair wins.
func edgeAxisOracleTest(t *testing.T) {
	hullA := MakeTransformedBoxHull(0.5, 0.5, 0.5, manifoldExactRotation(kManifoldAxisY, 0.25*PI))

	rolls := []float32{0.18 * PI, 0.25 * PI, 0.32 * PI}
	yaws := []float32{-0.35, -0.15, 0.0, 0.15, 0.35}
	distances := []float32{1.38, 1.40, kRoot2, 1.44}

	edgeContacts := 0

	for _, roll := range rolls {
		hullB := MakeTransformedBoxHull(0.5, 0.5, 0.5, manifoldExactRotation(kManifoldAxisZ, roll))

		for _, yaw := range yaws {
			for _, dist := range distances {
				transform := Transform{P: Vec3{X: dist, Y: 0.0, Z: 0.0}, Q: manifoldExactQuat(kManifoldAxisY, yaw)}

				manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
				var cache SATCache
				CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

				if cache.Type != uint8(EdgePairAxis) || manifold.PointCount != 1 {
					continue
				}

				p1, e1 := hullEdgeSegment(&hullA.Base, int(cache.IndexA), TransformIdentity)
				p2, e2 := hullEdgeSegment(&hullB.Base, int(cache.IndexB), transform)

				centerA := hullA.Base.Center
				centerB := TransformPoint(transform, hullB.Base.Center)
				orientRef := Sub(centerB, centerA)

				checkEdgeContact(t, &manifold, p1, e1, p2, e2, orientRef, 0.0, 2e-4, 2e-4, 2e-3)
				edgeContacts++
			}
		}
	}

	// The sweep is only meaningful if it actually drove the edge path
	testEnsure(t, edgeContacts >= 15, "edgeContacts >= 15")
}

// The same oracle over randomly oriented box pairs. Whenever the solver reports an edge pair the
// recovered axis must be perpendicular to both edges and match the cross product. This casts a wide
// net over the arc that the structured sweep cannot reach.
func edgeAxisRandomOracleTest(t *testing.T) {
	rng := manifoldRng{seed: 246813579}

	edgeContacts := 0

	for i := 0; i < 2000; i++ {
		angleA := rng.nextFloat(0.2, 0.5) * PI
		angleB := rng.nextFloat(0.2, 0.5) * PI
		hullA := MakeTransformedBoxHull(0.5, 0.5, 0.5, manifoldExactRotation(rng.nextDirection(), angleA))
		hullB := MakeBoxHull(0.5, 0.5, 0.5)

		d := rng.nextFloat(1.2, 1.55)
		transform := Transform{P: MulSV(d, rng.nextDirection()), Q: manifoldExactQuat(rng.nextDirection(), angleB)}

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SATCache
		CollideHulls(&manifold, 8, &hullA.Base, &hullB.Base, transform, &cache)

		if cache.Type != uint8(EdgePairAxis) || manifold.PointCount != 1 {
			continue
		}

		p1, e1 := hullEdgeSegment(&hullA.Base, int(cache.IndexA), TransformIdentity)
		p2, e2 := hullEdgeSegment(&hullB.Base, int(cache.IndexB), transform)

		// Skip crossings near parallel where the closest point solve is ill conditioned. The
		// parallel rejection itself is covered by parallelEdgeTest.
		sine := Length(Cross(Normalize(e1), Normalize(e2)))
		if sine < 0.1 {
			continue
		}

		orientRef := Sub(TransformPoint(transform, hullB.Base.Center), hullA.Base.Center)

		checkEdgeContact(t, &manifold, p1, e1, p2, e2, orientRef, 0.0, 1e-3, 1e-3, 5e-3)
		edgeContacts++
	}

	testEnsure(t, edgeContacts >= 100, "edgeContacts >= 100")
}

// A thin capsule stabbed through the +x +y edge of a box so the edge pair is the axis of minimum
// penetration. This drives the isolated edge axis (arc versus circle on the Gauss map) that a
// capsule presents. The edge is nearly parallel to a box face normal, exactly where the old center
// based orientation flickered, so the axis, the penetration and the point are all checked.
func hullCapsuleEdgeDeepTest(t *testing.T) {
	hull := MakeBoxHull(0.5, 0.5, 0.5)

	// The +x +y edge runs along z between the +x and +y faces
	edgePoint := Vec3{X: 0.5, Y: 0.5, Z: 0.0}
	edgeDir := Vec3{X: 0.0, Y: 0.0, Z: 1.0}
	outward := Normalize(Vec3{X: 1.0, Y: 1.0, Z: 0.0})

	// Penetrate far enough that the core segment clearly overlaps the box so the deep path runs,
	// but keep the radius small enough that the edge stays the axis of minimum penetration.
	depths := []float32{0.12, 0.18, 0.25}
	radii := []float32{0.05, 0.1, 0.2}
	tilts := []float32{0.0, 0.25, -0.25}

	count := 0

	for _, depth := range depths {
		for _, radius := range radii {
			for _, tilt := range tilts {
				capsuleDir := Normalize(Vec3{X: 1.0, Y: -1.0, Z: tilt})
				mid := MulAdd(edgePoint, -depth, outward)
				c1 := MulAdd(mid, -0.5, capsuleDir)
				c2 := MulAdd(mid, 0.5, capsuleDir)
				capsule := Capsule{Center1: c1, Center2: c2, Radius: radius}

				manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
				var cache SimplexCache
				CollideHullAndCapsule(&manifold, 8, &hull.Base, &capsule, TransformIdentity, &cache)

				testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")
				testEnsure(t, manifold.Points[0].Separation < 0.0, "separation < 0.0")

				// Hull edge is e1, capsule axis is e2, normal points out of the hull
				checkEdgeContact(t, &manifold, edgePoint, edgeDir, c1, Sub(c2, c1), outward, radius, 1e-4, 1e-4, 1e-4)
				count++
			}
		}
	}

	testEnsure(t, count == len(depths)*len(radii)*len(tilts), "all deep hull-capsule edge configurations")
}

// Force the triangle versus hull edge query over a broad sweep of crossing geometries. A cube tipped
// 45 degrees rests an edge along x at y = -h*root2. A triangle edge is laid across it at a range of
// yaws, plane tips and gaps so the arc intersection lands all over the arc. The manual axis hands
// the winning pair to the builder, and the recovered axis must match the cross product of the chosen
// triangle and hull edges and point from the triangle into the hull.
func triangleHullEdgeSweepTest(t *testing.T) {
	hull := MakeTransformedBoxHull(0.5, 0.5, 0.5, manifoldExactRotation(kManifoldAxisX, 0.25*PI))
	hullEdgePoint := Vec3{X: 0.0, Y: -kHalfRoot2, Z: 0.0}

	// Degrees: triangle plane tip about z, and triangle edge yaw
	betas := []float32{8.0, 20.0, 32.0}
	gammas := []float32{20.0, 35.0, 50.0, 70.0}
	gaps := []float32{0.02, 0.0, -0.03, -0.08}

	edgeContacts := 0

	for _, betaDeg := range betas {
		for _, gammaDeg := range gammas {
			for _, gap := range gaps {
				beta := float64(betaDeg * PI / 180.0)
				gamma := float64(gammaDeg * PI / 180.0)

				sinB := float32(math.Sin(beta))
				cosB := float32(math.Cos(beta))
				sinG := float32(math.Sin(gamma))
				cosG := float32(math.Cos(gamma))

				// Tip the plane off the hull edge so the Minkowski test holds, then yaw the edge
				triNormal := Vec3{X: sinB, Y: cosB, Z: 0.0}
				triEdge := Vec3{X: sinG * cosB, Y: -sinG * sinB, Z: cosG}

				// Perpendicular to both edges and pointing out of the hull
				axis := Normalize(Cross(kManifoldAxisX, triEdge))
				trianglePoint := MulAdd(hullEdgePoint, gap, axis)

				v1 := MulAdd(trianglePoint, -1.0, triEdge)
				v2 := MulAdd(trianglePoint, 1.0, triEdge)
				v3 := MulAdd(v1, 1.5, Cross(triNormal, triEdge))

				triangleVerts := [3]Vec3{v1, v2, v3}
				triangleEdges := [3]Vec3{Sub(v2, v1), Sub(v3, v2), Sub(v1, v3)}
				triangleCenter := MulSV(1.0/3.0, Add(v1, Add(v2, v3)))

				manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
				cache := SATCache{Type: uint8(ManualEdgePairAxis)}
				CollideTriangleAndHull(&manifold, 8, v1, v2, v3, &hull.Base, &cache, true)

				if cache.Type != uint8(EdgePairAxis) || manifold.PointCount != 1 {
					continue
				}

				p1 := triangleVerts[cache.IndexA]
				e1 := triangleEdges[cache.IndexA]

				p2, e2 := hullEdgeSegment(&hull.Base, int(cache.IndexB), TransformIdentity)

				// Normal points from the triangle into the hull
				orientRef := Sub(hull.Base.Center, triangleCenter)

				checkEdgeContact(t, &manifold, p1, e1, p2, e2, orientRef, 0.0, 1e-4, 1e-4, 1e-3)
				edgeContacts++
			}
		}
	}

	testEnsure(t, edgeContacts >= 30, "edgeContacts >= 30")
}

// A capsule laid nearly in a triangle plane and pushed across one edge so the edge pair drives the
// deep contact. This exercises the two sided triangle edge, where the side normal trick chooses
// which half of the arc holds the axis. Validate every edge contact the sweep produces.
func capsuleTriangleEdgeDeepTest(t *testing.T) {
	// Triangle in the y = 0 plane. The v1 v2 edge runs along x at z = 0, the interior lies at z < 0.
	v1 := Vec3{X: -2.0, Y: 0.0, Z: 0.0}
	v2 := Vec3{X: 2.0, Y: 0.0, Z: 0.0}
	v3 := Vec3{X: 0.0, Y: 0.0, Z: -2.0}
	triangle := []Vec3{v1, v2, v3}
	triangleEdges := []Vec3{Sub(v2, v1), Sub(v3, v2), Sub(v1, v3)}
	triangleCenter := MulSV(1.0/3.0, Add(v1, Add(v2, v3)))

	// A nearly in plane core crossing the edge at (0,0,z0) with a small out of plane tilt. The core
	// pierces the triangle just inside the edge so the deep path runs and the tilted edge pair wins.
	z0s := []float32{-0.05, -0.03, -0.01}
	tilts := []float32{0.2, 0.3, 0.4}
	yaws := []float32{0.4, 0.6, 0.8}
	radii := []float32{0.05, 0.1}

	edgeContacts := 0

	for _, z0 := range z0s {
		for _, tilt := range tilts {
			for _, yaw := range yaws {
				for _, radius := range radii {
					capsuleDir := Normalize(Vec3{
						X: float32(math.Sin(float64(yaw))),
						Y: tilt,
						Z: float32(math.Cos(float64(yaw))),
					})
					mid := Vec3{X: 0.0, Y: 0.0, Z: z0}
					c1 := MulAdd(mid, -0.6, capsuleDir)
					c2 := MulAdd(mid, 0.6, capsuleDir)
					capsule := Capsule{Center1: c1, Center2: c2, Radius: radius}

					manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
					var cache SimplexCache
					CollideTriangleAndCapsule(&manifold, 8, triangle, &capsule, &cache)

					// Only the edge contacts exercise the new axis. Face contacts are handled elsewhere.
					if manifold.PointCount != 1 || manifold.Feature < FeatureEdge1 || manifold.Feature > FeatureEdge3 {
						continue
					}

					edgeIndex := int(manifold.Feature - FeatureEdge1)
					p1 := triangle[edgeIndex]
					e1 := triangleEdges[edgeIndex]

					// Normal points from the triangle toward the capsule
					capsuleEdge := Sub(c2, c1)
					capsuleCenter := Lerp(c1, c2, 0.5)
					orientRef := Sub(capsuleCenter, triangleCenter)

					checkEdgeContact(t, &manifold, p1, e1, c1, capsuleEdge, orientRef, radius, 1e-4, 1e-4, 2e-4)
					edgeContacts++
				}
			}
		}
	}

	// The sweep must actually reach the edge path
	testEnsure(t, edgeContacts >= 15, "edgeContacts >= 15")
}

// A sphere driven straight through a box face, from separated, across the surface where the collider
// switches from GJK closest points to the SAT face pick, and on into deep overlap. The separation
// must stay the analytic gap the whole way and the normal must not flip. A jump at the seam would
// read as a pop in the solver. The sweep is fine enough to land samples on both sides of the seam.
func sphereHullSeamTest(t *testing.T) {
	hull := MakeBoxHull(0.5, 0.5, 0.5)
	const radius float32 = 0.15

	yStart := 0.5 + radius + 0.4*SpeculativeDistance()
	const yEnd float32 = 0.1
	const steps = 400
	dy := (yStart - yEnd) / float32(steps)

	var previous float32
	shallowSamples := 0
	deepSamples := 0

	for i := 0; i <= steps; i++ {
		y := yStart - float32(i)*dy
		sphere := Sphere{Center: Vec3{X: 0.0, Y: y, Z: 0.0}, Radius: radius}

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SimplexCache
		CollideHullAndSphere(&manifold, 8, &hull.Base, &sphere, TransformIdentity, &cache)

		testEnsure(t, manifold.PointCount == 1, "manifold.PointCount == 1")

		separation := manifold.Points[0].Separation
		expected := (y - 0.5) - radius

		// Separation is the analytic gap on both sides of the seam
		testEnsureSmall(t, separation-expected, 1e-5, "seam separation")

		// Normal holds the face direction with no flip
		testEnsureSmall(t, manifold.Normal.X, 1e-5, "seam normal.X")
		testEnsureSmall(t, manifold.Normal.Y-1.0, 1e-5, "seam normal.Y")
		testEnsureSmall(t, manifold.Normal.Z, 1e-5, "seam normal.Z")

		// No jump across the seam: consecutive separations track the step
		if i > 0 {
			testEnsureSmall(t, (previous-separation)-dy, 1e-5, "seam step continuity")
		}
		previous = separation

		if y > 0.5 {
			shallowSamples++
		} else {
			deepSamples++
		}
	}

	// The sweep must straddle the surface so both the GJK and the SAT branch run
	testEnsure(t, shallowSamples > 0 && deepSamples > 0, "both shallow and deep samples")
}

// The same seam for a capsule laid parallel to the face. Above the surface the shallow path clips two
// points, in overlap the face path builds two, and every point must sit at the analytic gap through
// the transition with the normal fixed on the face.
func capsuleHullSeamTest(t *testing.T) {
	hull := MakeBoxHull(0.5, 0.5, 0.5)
	const radius float32 = 0.15
	const halfLength float32 = 0.3

	yStart := 0.5 + radius + 0.4*SpeculativeDistance()
	const yEnd float32 = 0.1
	const steps = 400
	dy := (yStart - yEnd) / float32(steps)

	var previous float32
	shallowSamples := 0
	deepSamples := 0

	for i := 0; i <= steps; i++ {
		y := yStart - float32(i)*dy
		capsule := Capsule{
			Center1: Vec3{X: -halfLength, Y: y, Z: 0.0},
			Center2: Vec3{X: halfLength, Y: y, Z: 0.0},
			Radius:  radius,
		}

		manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
		var cache SimplexCache
		CollideHullAndCapsule(&manifold, 8, &hull.Base, &capsule, TransformIdentity, &cache)

		testEnsure(t, manifold.PointCount >= 1, "manifold.PointCount >= 1")

		expected := (y - 0.5) - radius

		// Every point sits at the analytic gap
		for k := 0; k < manifold.PointCount; k++ {
			testEnsureSmall(t, manifold.Points[k].Separation-expected, 1e-5, "capsule seam separation")
		}

		// Normal holds the face direction with no flip
		testEnsureSmall(t, manifold.Normal.X, 1e-5, "capsule seam normal.X")
		testEnsureSmall(t, manifold.Normal.Y-1.0, 1e-5, "capsule seam normal.Y")
		testEnsureSmall(t, manifold.Normal.Z, 1e-5, "capsule seam normal.Z")

		// No jump across the seam
		minSep := minManifoldSeparation(&manifold)
		if i > 0 {
			testEnsureSmall(t, (previous-minSep)-dy, 1e-5, "capsule seam step continuity")
		}
		previous = minSep

		if y > 0.5 {
			shallowSamples++
		} else {
			deepSamples++
		}
	}

	testEnsure(t, shallowSamples > 0 && deepSamples > 0, "both shallow and deep samples")
}

// A capsule core straddling a triangle face inside the interior. The core pierces the plane so the
// deep path runs, and with the tilt kept small the face stays the axis of minimum penetration, so the
// clip must return two points on the triangle face. This is the branch that had no coverage.
func capsuleTriangleFaceDeepTest(t *testing.T) {
	// Triangle in the y = 0 plane, normal +y, centroid at the origin
	v1 := Vec3{X: -3.0, Y: 0.0, Z: -2.0}
	v2 := Vec3{X: 0.0, Y: 0.0, Z: 4.0}
	v3 := Vec3{X: 3.0, Y: 0.0, Z: -2.0}
	triangle := []Vec3{v1, v2, v3}

	yaws := []float32{0.0, 0.6, 1.2, 1.8, 2.4}
	tilts := []float32{0.06, 0.1, 0.15}
	radii := []float32{0.05, 0.1, 0.2}

	// Bias the center just above the plane so the back side cull passes while the lower endpoint dips through
	const bias float32 = 0.01
	const halfLength float32 = 1.0

	faceContacts := 0

	for _, yaw := range yaws {
		for _, tilt := range tilts {
			for _, radius := range radii {
				// Axis is the in-plane heading tipped up so the segment straddles the plane
				cosT := float32(math.Cos(float64(tilt)))
				sinT := float32(math.Sin(float64(tilt)))
				axis := Vec3{
					X: cosT * float32(math.Cos(float64(yaw))),
					Y: sinT,
					Z: cosT * float32(math.Sin(float64(yaw))),
				}
				center := Vec3{X: 0.0, Y: bias, Z: 0.0}
				c1 := MulAdd(center, -halfLength, axis)
				c2 := MulAdd(center, halfLength, axis)
				capsule := Capsule{Center1: c1, Center2: c2, Radius: radius}

				manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
				var cache SimplexCache
				CollideTriangleAndCapsule(&manifold, 8, triangle, &capsule, &cache)

				// Two points on the triangle face with the plane normal
				testEnsure(t, manifold.PointCount == 2, "manifold.PointCount == 2")
				testEnsure(t, manifold.Feature == FeatureTriangleFace, "manifold.Feature == FeatureTriangleFace")
				testEnsureSmall(t, manifold.Normal.X, 1e-5, "normal.X")
				testEnsureSmall(t, manifold.Normal.Y-1.0, 1e-5, "normal.Y")
				testEnsureSmall(t, manifold.Normal.Z, 1e-5, "normal.Z")

				// Separations are the endpoint heights pulled in by the radius. The lower endpoint is below
				// the plane, so the deepest separation is negative.
				lower := MinFloat(c1.Y, c2.Y) - radius
				upper := MaxFloat(c1.Y, c2.Y) - radius
				minSep := MinFloat(manifold.Points[0].Separation, manifold.Points[1].Separation)
				maxSep := MaxFloat(manifold.Points[0].Separation, manifold.Points[1].Separation)
				testEnsureSmall(t, minSep-lower, 1e-5, "minSep")
				testEnsureSmall(t, maxSep-upper, 1e-5, "maxSep")
				testEnsure(t, minSep < 0.0, "minSep < 0.0")

				faceContacts++
			}
		}
	}

	// Every configuration must reach the face path
	testEnsure(t, faceContacts == len(yaws)*len(tilts)*len(radii), "all configurations reached face path")
}

// A capsule laid flat with its core below a box top face. The core sits inside the box so the deep
// path runs, and across a sweep of depths, headings and radii the face clip must return two points.
func hullCapsuleFaceDeepTest(t *testing.T) {
	hull := MakeBoxHull(0.5, 0.5, 0.5)

	depths := []float32{0.1, 0.2, 0.3, 0.4, 0.45}
	yaws := []float32{0.0, 0.4, 0.8, 1.2}
	radii := []float32{0.1, 0.15, 0.2}
	offsets := []float32{-0.1, 0.0, 0.1}
	const halfLength float32 = 0.3

	faceContacts := 0

	for _, y := range depths {
		for _, yaw := range yaws {
			for _, radius := range radii {
				for _, offset := range offsets {
					dir := Vec3{
						X: float32(math.Cos(float64(yaw))),
						Y: 0.0,
						Z: float32(math.Sin(float64(yaw))),
					}
					center := Vec3{X: offset, Y: y, Z: 0.0}
					c1 := MulAdd(center, -halfLength, dir)
					c2 := MulAdd(center, halfLength, dir)
					capsule := Capsule{Center1: c1, Center2: c2, Radius: radius}

					manifold := LocalManifold{Points: make([]LocalManifoldPoint, 8)}
					var cache SimplexCache
					CollideHullAndCapsule(&manifold, 8, &hull.Base, &capsule, TransformIdentity, &cache)

					// Two points on the top face. The hull path does not tag a feature, so the face is
					// identified by the normal and the point count.
					testEnsure(t, manifold.PointCount == 2, "manifold.PointCount == 2")
					testEnsureSmall(t, manifold.Normal.X, 1e-5, "normal.X")
					testEnsureSmall(t, manifold.Normal.Y-1.0, 1e-5, "normal.Y")
					testEnsureSmall(t, manifold.Normal.Z, 1e-5, "normal.Z")

					// Flat capsule, so both points sit at the same analytic gap
					expected := (y - 0.5) - radius
					testEnsureSmall(t, manifold.Points[0].Separation-expected, 1e-5, "sep[0]")
					testEnsureSmall(t, manifold.Points[1].Separation-expected, 1e-5, "sep[1]")
					testEnsure(t, expected < 0.0, "expected < 0.0")

					faceContacts++
				}
			}
		}
	}

	testEnsure(t, faceContacts == len(depths)*len(yaws)*len(radii)*len(offsets), "all configurations reached face path")
}

func checkSpeculativePoints(t *testing.T, manifold *LocalManifold, gap float32) {
	t.Helper()
	testEnsure(t, manifold.PointCount > 0, "manifold.PointCount > 0")
	testEnsureSmall(t, minManifoldSeparation(manifold)-gap, 1e-4, "speculative gap")
}

// Contact recycling treats a pair without points as separated by at least the speculative distance.
// Every manifold routine must report a pair inside that distance or recycling can skip real overlap.
// Discussion #175.
func speculativeMarginTest(t *testing.T) {
	gaps := []float32{0.0, 0.25 * SpeculativeDistance(), 0.75 * SpeculativeDistance()}

	sphere := Sphere{Center: Vec3Zero, Radius: 0.25}
	bigSphere := Sphere{Center: Vec3Zero, Radius: 0.5}
	capsuleX := Capsule{Center1: Vec3{X: -0.5, Y: 0.0, Z: 0.0}, Center2: Vec3{X: 0.5, Y: 0.0, Z: 0.0}, Radius: 0.25}
	capsuleZ := Capsule{Center1: Vec3{X: 0.0, Y: 0.0, Z: -0.5}, Center2: Vec3{X: 0.0, Y: 0.0, Z: 0.5}, Radius: 0.25}
	box := MakeBoxHull(0.5, 0.5, 0.5)

	// Normal is +y
	triangle := []Vec3{{X: -2.0, Y: 0.0, Z: -2.0}, {X: 0.0, Y: 0.0, Z: 2.0}, {X: 2.0, Y: 0.0, Z: -2.0}}

	manifold := LocalManifold{Points: make([]LocalManifoldPoint, MaxManifoldPoints)}

	for _, gap := range gaps {
		manifold.PointCount = 0
		CollideSpheres(&manifold, MaxManifoldPoints, &bigSphere, &sphere, slideY(0.75+gap))
		checkSpeculativePoints(t, &manifold, gap)

		manifold.PointCount = 0
		CollideCapsuleAndSphere(&manifold, MaxManifoldPoints, &capsuleX, &sphere, slideY(0.5+gap))
		checkSpeculativePoints(t, &manifold, gap)

		manifold.PointCount = 0
		CollideCapsules(&manifold, MaxManifoldPoints, &capsuleX, &capsuleZ, slideY(0.5+gap))
		checkSpeculativePoints(t, &manifold, gap)

		{
			manifold.PointCount = 0
			var cache SimplexCache
			CollideHullAndSphere(&manifold, MaxManifoldPoints, &box.Base, &sphere, slideY(0.75+gap), &cache)
			checkSpeculativePoints(t, &manifold, gap)
		}

		{
			manifold.PointCount = 0
			var cache SimplexCache
			CollideHullAndCapsule(&manifold, MaxManifoldPoints, &box.Base, &capsuleX, slideY(0.75+gap), &cache)
			checkSpeculativePoints(t, &manifold, gap)
		}

		{
			manifold.PointCount = 0
			var cache SATCache
			CollideHulls(&manifold, MaxManifoldPoints, &box.Base, &box.Base, slideY(1.0+gap), &cache)
			checkSpeculativePoints(t, &manifold, gap)
		}

		{
			manifold.PointCount = 0
			raised := Sphere{Center: Vec3{X: 0.0, Y: 0.25 + gap, Z: 0.0}, Radius: 0.25}
			CollideTriangleAndSphere(&manifold, MaxManifoldPoints, triangle, &raised)
			checkSpeculativePoints(t, &manifold, gap)
		}

		{
			manifold.PointCount = 0
			raised := capsuleX
			raised.Center1.Y = 0.25 + gap
			raised.Center2.Y = 0.25 + gap
			var cache SimplexCache
			CollideTriangleAndCapsule(&manifold, MaxManifoldPoints, triangle, &raised, &cache)
			checkSpeculativePoints(t, &manifold, gap)
		}

		{
			manifold.PointCount = 0
			raised := MakeTransformedBoxHull(0.5, 0.5, 0.5, slideY(0.5+gap))
			var cache SATCache
			CollideTriangleAndHull(&manifold, MaxManifoldPoints, triangle[0], triangle[1], triangle[2], &raised.Base, &cache, true)
			checkSpeculativePoints(t, &manifold, gap)
		}
	}

	// Beyond the speculative distance the closed form routines report nothing
	farGap := 1.5 * SpeculativeDistance()

	manifold.PointCount = 0
	CollideSpheres(&manifold, MaxManifoldPoints, &bigSphere, &sphere, slideY(0.75+farGap))
	testEnsure(t, manifold.PointCount == 0, "far spheres -> 0 points")

	manifold.PointCount = 0
	CollideCapsuleAndSphere(&manifold, MaxManifoldPoints, &capsuleX, &sphere, slideY(0.5+farGap))
	testEnsure(t, manifold.PointCount == 0, "far capsule-sphere -> 0 points")
}

// The library reports the point count it was built with. A mismatch against the manifold
// this translation unit sees means the app and the library disagree on Manifold.
func maxPointCountTest(t *testing.T) {
	var manifold Manifold
	testEnsure(t, GetMaxManifoldPoints() == len(manifold.Points), "GetMaxManifoldPoints() == len(manifold.Points)")
}

func TestManifold(t *testing.T) {
	t.Run("MaxPointCountTest", maxPointCountTest)
	t.Run("CrossedEdgeTest", crossedEdgeTest)
	t.Run("EdgeAxisScaleTest", edgeAxisScaleTest)
	t.Run("EdgeCacheTest", edgeCacheTest)
	t.Run("EdgeEndpointTest", edgeEndpointTest)
	t.Run("ParallelEdgeTest", parallelEdgeTest)
	t.Run("ParallelEdgeManualTest", parallelEdgeManualTest)
	t.Run("OverlapNeverEmptyTest", overlapNeverEmptyTest)
	t.Run("RidgeCrossingTest", ridgeCrossingTest)
	t.Run("TriangleEdgeTest", triangleEdgeTest)
	t.Run("TriangleParallelEdgeTest", triangleParallelEdgeTest)
	t.Run("EdgeAxisOracleTest", edgeAxisOracleTest)
	t.Run("EdgeAxisRandomOracleTest", edgeAxisRandomOracleTest)
	t.Run("HullCapsuleEdgeDeepTest", hullCapsuleEdgeDeepTest)
	t.Run("TriangleHullEdgeSweepTest", triangleHullEdgeSweepTest)
	t.Run("CapsuleTriangleEdgeDeepTest", capsuleTriangleEdgeDeepTest)
	t.Run("CapsuleTriangleFaceDeepTest", capsuleTriangleFaceDeepTest)
	t.Run("HullCapsuleFaceDeepTest", hullCapsuleFaceDeepTest)
	t.Run("SphereHullSeamTest", sphereHullSeamTest)
	t.Run("CapsuleHullSeamTest", capsuleHullSeamTest)
	t.Run("SpeculativeMarginTest", speculativeMarginTest)
}
