package box3d

import (
	"math"
	"testing"
)

const satRoot2 float32 = 1.41421356

var (
	satAxisY = Vec3{0.0, 1.0, 0.0}
	satAxisZ = Vec3{0.0, 0.0, 1.0}
)

func satExactQuat(axis Vec3, radians float32) Quat {
	half := 0.5 * float64(radians)
	s := float32(math.Sin(half))
	c := float32(math.Cos(half))
	return Quat{V: Vec3{s * axis.X, s * axis.Y, s * axis.Z}, S: c}
}

func satExactRotation(axis Vec3, radians float32) Transform {
	return Transform{P: Vec3Zero, Q: satExactQuat(axis, radians)}
}

func satSepAlong(hullA, hullB *HullData, xfB Transform, n Vec3) float32 {
	pointsA := hullA.Points
	maxA := float32(-math.MaxFloat32)
	for i := 0; i < int(hullA.VertexCount); i++ {
		maxA = MaxFloat(maxA, Dot(n, pointsA[i]))
	}

	pointsB := hullB.Points
	minB := float32(math.MaxFloat32)
	for i := 0; i < int(hullB.VertexCount); i++ {
		minB = MinFloat(minB, Dot(n, TransformPoint(xfB, pointsB[i])))
	}

	return minB - maxA
}

func satTryAxis(hullA, hullB *HullData, xfB Transform, n Vec3, best *float32, bestNormal *Vec3) {
	s := satSepAlong(hullA, hullB, xfB, n)
	if s > *best {
		*best = s
		*bestNormal = n
	}
}

func satOracleSeparation(hullA, hullB *HullData, xfB Transform) (float32, Vec3) {
	best := float32(-math.MaxFloat32)
	bestNormal := Vec3Zero

	planesA := hullA.Planes
	for i := 0; i < int(hullA.FaceCount); i++ {
		satTryAxis(hullA, hullB, xfB, planesA[i].Normal, &best, &bestNormal)
		satTryAxis(hullA, hullB, xfB, Neg(planesA[i].Normal), &best, &bestNormal)
	}

	planesB := hullB.Planes
	for i := 0; i < int(hullB.FaceCount); i++ {
		n := RotateVector(xfB.Q, planesB[i].Normal)
		satTryAxis(hullA, hullB, xfB, n, &best, &bestNormal)
		satTryAxis(hullA, hullB, xfB, Neg(n), &best, &bestNormal)
	}

	edgesA := hullA.Edges
	pointsA := hullA.Points
	edgesB := hullB.Edges
	pointsB := hullB.Points

	for i := 0; i < int(hullA.EdgeCount); i += 2 {
		dirA := Sub(pointsA[edgesA[i+1].Origin], pointsA[edgesA[i].Origin])
		for j := 0; j < int(hullB.EdgeCount); j += 2 {
			dirB := RotateVector(xfB.Q, Sub(pointsB[edgesB[j+1].Origin], pointsB[edgesB[j].Origin]))
			cross := Cross(dirA, dirB)
			if Dot(cross, cross) < 1e-10 {
				continue
			}
			cross = Normalize(cross)
			satTryAxis(hullA, hullB, xfB, cross, &best, &bestNormal)
			satTryAxis(hullA, hullB, xfB, Neg(cross), &best, &bestNormal)
		}
	}

	return best, bestNormal
}

type satRNG struct {
	seed uint32
}

func (r *satRNG) nextFloat(lower, upper float32) float32 {
	r.seed = 1664525*r.seed + 1013904223
	t := float32(r.seed>>8) / float32(1<<24)
	return lower + t*(upper-lower)
}

func (r *satRNG) nextDirection() Vec3 {
	v := Vec3{r.nextFloat(-1.0, 1.0), r.nextFloat(-1.0, 1.0), r.nextFloat(-1.0, 1.0)}
	return Normalize(v)
}

func TestSeparatingAxis(t *testing.T) {
	t.Run("FaceAxisASeparatedTest", func(t *testing.T) {
		hullA := MakeBoxHull(0.5, 0.5, 0.5)
		hullB := MakeBoxHull(0.5, 0.5, 0.5)

		xfB := Transform{P: Vec3{1.2, 0.0, 0.0}, Q: QuatIdentity}
		aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
		q := b3GetBestAxis(&aq)

		testEnsure(t, q.axisType == FaceAxisA, "expected FaceAxisA")
		testEnsureSmall(t, q.separation-0.2, 1e-5, "sep")
		testEnsureSmall(t, q.normal.X-1.0, 1e-6, "nx")
		testEnsureSmall(t, q.normal.Y, 1e-6, "ny")
		testEnsureSmall(t, q.normal.Z, 1e-6, "nz")

		testEnsureSmall(t, hullA.Base.Planes[q.indexA].Normal.X-1.0, 1e-6, "planeA nx")
		testEnsureSmall(t, hullB.Base.Points[q.indexB].X+0.5, 1e-6, "pointB x")
		testEnsureSmall(t, satSepAlong(&hullA.Base, &hullB.Base, xfB, q.normal)-q.separation, 1e-5, "sepAlong")
	})

	t.Run("FaceAxisBSeparatedTest", func(t *testing.T) {
		hullA := MakeTransformedBoxHull(0.5, 0.5, 0.5, satExactRotation(satAxisZ, 0.25*PI))
		hullB := MakeBoxHull(0.5, 0.5, 0.5)

		aExtent := 0.5 * satRoot2
		gap := float32(0.2)
		d := aExtent + 0.5 + gap
		xfB := Transform{P: Vec3{d, 0.0, 0.0}, Q: QuatIdentity}

		aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
		q := b3GetBestAxis(&aq)

		testEnsure(t, q.axisType == FaceAxisB, "expected FaceAxisB")
		testEnsureSmall(t, q.separation-gap, 1e-5, "sep")
		testEnsureSmall(t, q.normal.X-1.0, 1e-5, "nx")
		testEnsureSmall(t, q.normal.Y, 1e-5, "ny")
		testEnsureSmall(t, q.normal.Z, 1e-5, "nz")

		testEnsureSmall(t, hullB.Base.Planes[q.indexB].Normal.X+1.0, 1e-5, "planeB nx")
		testEnsureSmall(t, hullA.Base.Points[q.indexA].X-aExtent, 1e-4, "pointA x")
		testEnsureSmall(t, satSepAlong(&hullA.Base, &hullB.Base, xfB, q.normal)-q.separation, 1e-4, "sepAlong")
	})

	t.Run("FaceFarSeparatedTest", func(t *testing.T) {
		hullA := MakeBoxHull(0.5, 0.5, 0.5)
		hullB := MakeBoxHull(0.5, 0.5, 0.5)

		xfB := Transform{P: Vec3{3.0, 0.0, 0.0}, Q: QuatIdentity}
		aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
		q := b3GetBestAxis(&aq)

		testEnsure(t, q.axisType == FaceAxisA, "expected FaceAxisA")
		testEnsureSmall(t, q.separation-2.0, 1e-5, "sep")
		testEnsureSmall(t, q.normal.X-1.0, 1e-6, "nx")

		oracleSep, _ := satOracleSeparation(&hullA.Base, &hullB.Base, xfB)
		testEnsureSmall(t, q.separation-oracleSep, 1e-5, "oracleSep")
	})

	t.Run("OffsetFaceAxisBTest", func(t *testing.T) {
		cx := float32(5.0)
		placeA := Transform{P: Vec3{cx, 0.0, 0.0}, Q: satExactQuat(satAxisZ, 0.25*PI)}
		hullA := MakeTransformedBoxHull(0.5, 0.5, 0.5, placeA)
		hullB := MakeBoxHull(0.5, 0.5, 0.5)

		aExtent := cx + 0.5*satRoot2
		gap := float32(0.2)
		d := aExtent + 0.5 + gap
		xfB := Transform{P: Vec3{d, 0.0, 0.0}, Q: QuatIdentity}

		aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
		q := b3GetBestAxis(&aq)

		testEnsure(t, q.axisType == FaceAxisB, "expected FaceAxisB")
		testEnsureSmall(t, q.separation-gap, 1e-4, "sep")
		testEnsureSmall(t, q.normal.X-1.0, 1e-5, "nx")
		testEnsureSmall(t, q.normal.Y, 1e-5, "ny")
		testEnsureSmall(t, q.normal.Z, 1e-5, "nz")

		testEnsureSmall(t, hullB.Base.Planes[q.indexB].Normal.X+1.0, 1e-5, "planeB nx")
		testEnsureSmall(t, hullA.Base.Points[q.indexA].X-aExtent, 1e-4, "pointA x")

		oracleSep, _ := satOracleSeparation(&hullA.Base, &hullB.Base, xfB)
		testEnsureSmall(t, q.separation-oracleSep, 1e-4, "oracleSep")
		testEnsureSmall(t, satSepAlong(&hullA.Base, &hullB.Base, xfB, q.normal)-q.separation, 1e-4, "sepAlong")
	})

	t.Run("EdgePairSweepTest", func(t *testing.T) {
		hullA := MakeTransformedBoxHull(0.5, 0.5, 0.5, satExactRotation(satAxisY, 0.25*PI))
		hullB := MakeTransformedBoxHull(0.5, 0.5, 0.5, satExactRotation(satAxisZ, 0.25*PI))

		distances := []float32{1.43, 1.42, satRoot2, 1.40, 1.38, 1.35, 1.30}
		for _, d := range distances {
			expected := d - satRoot2
			xfB := Transform{P: Vec3{d, 0.0, 0.0}, Q: QuatIdentity}
			aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
			q := b3GetBestAxis(&aq)

			testEnsure(t, q.axisType == EdgePairAxis, "expected EdgePairAxis")
			testEnsureSmall(t, q.separation-expected, 1e-4, "sep")
			testEnsureSmall(t, q.normal.X-1.0, 1e-4, "nx")
			testEnsureSmall(t, q.normal.Y, 1e-4, "ny")
			testEnsureSmall(t, q.normal.Z, 1e-4, "nz")

			testEnsure(t, (q.indexA&1) == 0, "indexA must be even")
			testEnsure(t, (q.indexB&1) == 0, "indexB must be even")

			oracleSep, _ := satOracleSeparation(&hullA.Base, &hullB.Base, xfB)
			testEnsureSmall(t, q.separation-oracleSep, 1e-4, "oracleSep")
			testEnsureSmall(t, satSepAlong(&hullA.Base, &hullB.Base, xfB, q.normal)-q.separation, 1e-4, "sepAlong")
		}
	})

	t.Run("SeparatingAxisOracleTest", func(t *testing.T) {
		rng := satRNG{seed: 987654321}

		separated := 0
		penetrating := 0
		edgeWins := 0
		worstBandShortfall := float32(0.0)
		worstExcess := float32(0.0)

		for i := 0; i < 4000; i++ {
			var halfA, halfB Vec3
			var reach float32

			if (i & 1) != 0 {
				halfA = Vec3{rng.nextFloat(1.0, 1.6), rng.nextFloat(0.08, 0.15), rng.nextFloat(0.08, 0.15)}
				halfB = Vec3{rng.nextFloat(1.0, 1.6), rng.nextFloat(0.08, 0.15), rng.nextFloat(0.08, 0.15)}
				reach = rng.nextFloat(0.0, 0.4)
			} else {
				halfA = Vec3{rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8)}
				halfB = Vec3{rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8)}
				reach = rng.nextFloat(0.0, 1.7)
			}

			dirA := rng.nextDirection()
			angA := rng.nextFloat(0.0, PI)
			hullA := MakeTransformedBoxHull(halfA.X, halfA.Y, halfA.Z, satExactRotation(dirA, angA))
			hullB := MakeBoxHull(halfB.X, halfB.Y, halfB.Z)

			posDir := rng.nextDirection()
			rotDir := rng.nextDirection()
			rotAng := rng.nextFloat(0.0, PI)
			xfB := Transform{P: MulSV(reach, posDir), Q: satExactQuat(rotDir, rotAng)}

			aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
			q := b3GetBestAxis(&aq)

			oracleSep, _ := satOracleSeparation(&hullA.Base, &hullB.Base, xfB)

			testEnsureSmall(t, Length(q.normal)-1.0, 1e-3, "normal len")
			testEnsureSmall(t, satSepAlong(&hullA.Base, &hullB.Base, xfB, q.normal)-q.separation, 2e-3, "sepAlong")

			worstExcess = MaxFloat(worstExcess, q.separation-oracleSep)
			testEnsure(t, q.separation <= oracleSep+2e-3, "separation exceeded oracle")

			if q.separation <= SpeculativeDistance() {
				worstBandShortfall = MaxFloat(worstBandShortfall, oracleSep-q.separation)
				testEnsure(t, q.separation >= oracleSep-4e-3, "separation fell short of oracle in band")
			}

			if oracleSep > 0.0 {
				separated++
			} else {
				penetrating++
			}
			if q.axisType == EdgePairAxis {
				edgeWins++
			}
		}

		t.Logf("oracle: separated=%d penetrating=%d edgeWins=%d worstBandShortfall=%.2e worstExcess=%.2e",
			separated, penetrating, edgeWins, worstBandShortfall, worstExcess)

		testEnsure(t, separated > 100, "separated > 100")
		testEnsure(t, penetrating > 100, "penetrating > 100")
		testEnsure(t, edgeWins > 20, "edgeWins > 20")
	})

	t.Run("OffsetHullOracleTest", func(t *testing.T) {
		rng := satRNG{seed: 24681012}

		separated := 0
		penetrating := 0
		edgeWins := 0
		worstBandShortfall := float32(0.0)
		worstExcess := float32(0.0)
		worstConsistency := float32(0.0)

		for i := 0; i < 3000; i++ {
			halfA := Vec3{rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8)}
			halfB := Vec3{rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8), rng.nextFloat(0.3, 0.8)}

			offLen := rng.nextFloat(2.0, 6.0)
			offset := MulSV(offLen, rng.nextDirection())
			reach := rng.nextFloat(0.0, 1.7)
			dir := rng.nextDirection()

			var hullA, hullB BoxHull
			var xfB Transform

			if (i & 1) != 0 {
				rotA := satExactQuat(rng.nextDirection(), rng.nextFloat(0.0, PI))
				placeA := Transform{P: offset, Q: rotA}
				hullA = MakeTransformedBoxHull(halfA.X, halfA.Y, halfA.Z, placeA)
				hullB = MakeBoxHull(halfB.X, halfB.Y, halfB.Z)
				rotB := satExactQuat(rng.nextDirection(), rng.nextFloat(0.0, PI))
				xfB = Transform{P: MulAdd(offset, reach, dir), Q: rotB}
			} else {
				qB := satExactQuat(rng.nextDirection(), rng.nextFloat(0.0, PI))
				hullA = MakeBoxHull(halfA.X, halfA.Y, halfA.Z)
				hullB = MakeOffsetBoxHull(halfB.X, halfB.Y, halfB.Z, offset)
				xfB = Transform{P: Sub(MulSV(reach, dir), RotateVector(qB, offset)), Q: qB}
			}

			aq := b3ComputeSeparatingAxis(&hullA.Base, &hullB.Base, xfB, true)
			q := b3GetBestAxis(&aq)

			oracleSep, _ := satOracleSeparation(&hullA.Base, &hullB.Base, xfB)

			consistency := AbsFloat(satSepAlong(&hullA.Base, &hullB.Base, xfB, q.normal) - q.separation)
			worstConsistency = MaxFloat(worstConsistency, consistency)
			worstExcess = MaxFloat(worstExcess, q.separation-oracleSep)

			testEnsureSmall(t, Length(q.normal)-1.0, 1e-3, "normal len")
			testEnsure(t, consistency < 1e-3, "consistency < 1e-3")
			testEnsure(t, q.separation <= oracleSep+3e-3, "separation <= oracleSep + 3e-3")

			if q.separation <= SpeculativeDistance() {
				worstBandShortfall = MaxFloat(worstBandShortfall, oracleSep-q.separation)
				testEnsure(t, q.separation >= oracleSep-8e-3, "separation >= oracleSep - 8e-3")
			}

			if oracleSep > 0.0 {
				separated++
			} else {
				penetrating++
			}
			if q.axisType == EdgePairAxis {
				edgeWins++
			}
		}

		t.Logf("offset: separated=%d penetrating=%d edgeWins=%d worstBandShortfall=%.2e worstExcess=%.2e worstConsistency=%.2e",
			separated, penetrating, edgeWins, worstBandShortfall, worstExcess, worstConsistency)

		testEnsure(t, separated > 100, "separated > 100")
		testEnsure(t, penetrating > 100, "penetrating > 100")
		testEnsure(t, edgeWins > 20, "edgeWins > 20")
	})
}
