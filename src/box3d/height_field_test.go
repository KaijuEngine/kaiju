package box3d

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

const hfFltEpsilon float32 = 1.1920928955078125e-7

func hfBruteForceShapeCast(hf *HeightFieldData, input *ShapeCastInput) CastOutput {
	var best CastOutput
	bestFraction := input.MaxFraction

	triangleCount := b3GetHeightFieldTriangleCount(hf)
	for t := 0; t < triangleCount; t++ {
		cellIndex := t >> 1
		if hf.MaterialIndices[cellIndex] == HeightFieldHole {
			continue
		}

		tri := b3GetHeightFieldTriangle(hf, t)

		var pair ShapeCastPairInput
		pair.ProxyA = ShapeProxy{Points: tri.Vertices[:], Radius: 0.0}
		pair.ProxyB = input.Proxy
		pair.Transform = TransformIdentity
		pair.TranslationB = input.Translation
		pair.MaxFraction = bestFraction
		pair.CanEncroach = input.CanEncroach

		out := ShapeCast(&pair)
		if out.Hit && out.Fraction < bestFraction {
			bestFraction = out.Fraction
			best = out
			best.TriangleIndex = t
		}
	}

	return best
}

func hfBruteForceRayCast(hf *HeightFieldData, input *RayCastInput) CastOutput {
	var best CastOutput
	bestFraction := input.MaxFraction

	rayStart := input.Origin
	rayDelta := input.Translation

	triangleCount := b3GetHeightFieldTriangleCount(hf)
	for t := 0; t < triangleCount; t++ {
		cellIndex := t >> 1
		if hf.MaterialIndices[cellIndex] == HeightFieldHole {
			continue
		}

		tri := b3GetHeightFieldTriangle(hf, t)
		alpha := b3IntersectRayTriangle(rayStart, rayDelta, tri.Vertices[0], tri.Vertices[1], tri.Vertices[2])
		if alpha < bestFraction {
			bestFraction = alpha
			best.Hit = true
			best.Fraction = alpha
			best.TriangleIndex = t
		}
	}

	return best
}

func hfMakeFlatField(materials []uint8, clockwise bool) *HeightFieldData {
	heights := make([]float32, 9)
	def := HeightFieldDef{
		Heights:             heights,
		MaterialIndices:     materials,
		Scale:               Vec3{1.0, 1.0, 1.0},
		CountX:              3,
		CountZ:              3,
		GlobalMinimumHeight: -1.0,
		GlobalMaximumHeight: 1.0,
		ClockwiseWinding:    clockwise,
	}
	return CreateHeightField(&def)
}

func hfMakeBumpyField(clockwise bool) *HeightFieldData {
	const countX = 9
	const countZ = 7
	heights := make([]float32, countX*countZ)
	for i := 0; i < countZ; i++ {
		for j := 0; j < countX; j++ {
			heights[i*countX+j] = float32(math.Sin(0.9*float64(i))*math.Cos(0.7*float64(j))) + 0.1*float32((i*j)%3)
		}
	}

	materials := make([]uint8, (countX-1)*(countZ-1))
	materials[9] = HeightFieldHole
	materials[20] = HeightFieldHole
	materials[47] = HeightFieldHole

	def := HeightFieldDef{
		Heights:             heights,
		MaterialIndices:     materials,
		Scale:               Vec3{1.5, 0.8, 0.5},
		CountX:              countX,
		CountZ:              countZ,
		GlobalMinimumHeight: -2.0,
		GlobalMaximumHeight: 2.0,
		ClockwiseWinding:    clockwise,
	}
	return CreateHeightField(&def)
}

func hfTriangleNormal(tri b3Triangle) Vec3 {
	e1 := Sub(tri.Vertices[1], tri.Vertices[0])
	e2 := Sub(tri.Vertices[2], tri.Vertices[0])
	return Normalize(Cross(e1, e2))
}

func TestHeightField(t *testing.T) {
	t.Run("HeightFieldCreate", func(t *testing.T) {
		scale := Vec3{1.0, 1.0, 1.0}
		hf := CreateGrid(4, 4, scale, false)

		testEnsure(t, hf.RowCount == 4, "rowCount == 4")
		testEnsure(t, hf.ColumnCount == 4, "columnCount == 4")
		testEnsure(t, hf.Clockwise == 0, "clockwise == 0")
		testEnsure(t, hf.Version == HeightFieldVersion, "version mismatch")

		testEnsureSmall(t, hf.AABB.LowerBound.X, hfFltEpsilon, "lb.x")
		testEnsureSmall(t, hf.AABB.LowerBound.Y, hfFltEpsilon, "lb.y")
		testEnsureSmall(t, hf.AABB.LowerBound.Z, hfFltEpsilon, "lb.z")

		testEnsureSmall(t, hf.AABB.UpperBound.X-3.0, hfFltEpsilon, "ub.x")
		testEnsureSmall(t, hf.AABB.UpperBound.Y, hfFltEpsilon, "ub.y")
		testEnsureSmall(t, hf.AABB.UpperBound.Z-3.0, hfFltEpsilon, "ub.z")

		DestroyHeightField(hf)
	})

	t.Run("HeightFieldTriangleIndex", func(t *testing.T) {
		rowCount := 4
		columnCount := 5
		scale := Vec3{1.0, 1.0, 1.0}
		hf := CreateGrid(rowCount, columnCount, scale, false)

		triangleCount := 2 * (rowCount - 1) * (columnCount - 1)
		for triangleIndex := 0; triangleIndex < triangleCount; triangleIndex++ {
			quadIndex := triangleIndex >> 1
			sub := triangleIndex & 1
			row := quadIndex / (columnCount - 1)
			column := quadIndex - row*(columnCount-1)

			index11 := row*columnCount + column
			index12 := index11 + 1
			index21 := (row+1)*columnCount + column
			index22 := index21 + 1

			tri := b3GetHeightFieldTriangle(hf, triangleIndex)
			if sub == 0 {
				testEnsure(t, tri.I1 == index11, "sub 0 i1")
				testEnsure(t, tri.I2 == index21, "sub 0 i2")
				testEnsure(t, tri.I3 == index12, "sub 0 i3")
			} else {
				testEnsure(t, tri.I1 == index22, "sub 1 i1")
				testEnsure(t, tri.I2 == index12, "sub 1 i2")
				testEnsure(t, tri.I3 == index21, "sub 1 i3")
			}
		}

		DestroyHeightField(hf)
	})

	t.Run("HeightFieldWinding", func(t *testing.T) {
		heights := make([]float32, 9)
		materials := make([]uint8, 4)
		def := HeightFieldDef{
			Heights:             heights,
			MaterialIndices:     materials,
			Scale:               Vec3{1.0, 1.0, 1.0},
			CountX:              3,
			CountZ:              3,
			GlobalMinimumHeight: -1.0,
			GlobalMaximumHeight: 1.0,
		}

		def.ClockwiseWinding = false
		ccw := CreateHeightField(&def)
		def.ClockwiseWinding = true
		cw := CreateHeightField(&def)

		ta := b3GetHeightFieldTriangle(ccw, 0)
		tb := b3GetHeightFieldTriangle(cw, 0)

		na := Normalize(Cross(Sub(ta.Vertices[1], ta.Vertices[0]), Sub(ta.Vertices[2], ta.Vertices[0])))
		nb := Normalize(Cross(Sub(tb.Vertices[1], tb.Vertices[0]), Sub(tb.Vertices[2], tb.Vertices[0])))

		testEnsureSmall(t, na.X, hfFltEpsilon, "na.x")
		testEnsureSmall(t, na.Y-1.0, hfFltEpsilon, "na.y")
		testEnsureSmall(t, na.Z, hfFltEpsilon, "na.z")

		testEnsureSmall(t, nb.X, hfFltEpsilon, "nb.x")
		testEnsureSmall(t, nb.Y+1.0, hfFltEpsilon, "nb.y")
		testEnsureSmall(t, nb.Z, hfFltEpsilon, "nb.z")

		DestroyHeightField(ccw)
		DestroyHeightField(cw)
	})

	t.Run("RayCastFlatField", func(t *testing.T) {
		heights := make([]float32, 16)
		materials := make([]uint8, 9)
		def := HeightFieldDef{
			Heights:             heights,
			MaterialIndices:     materials,
			Scale:               Vec3{1.0, 1.0, 1.0},
			CountX:              4,
			CountZ:              4,
			GlobalMinimumHeight: -1.0,
			GlobalMaximumHeight: 1.0,
			ClockwiseWinding:    false,
		}

		hf := CreateHeightField(&def)

		input := RayCastInput{
			Origin:      Vec3{1.25, 10.0, 1.25},
			Translation: Vec3{0.0, -20.0, 0.0},
			MaxFraction: 1.0,
		}

		out := RayCastHeightField(hf, &input)
		testEnsure(t, out.Hit, "expected hit")
		testEnsureSmall(t, out.Fraction-0.5, 1e-5, "fraction")
		testEnsureSmall(t, out.Normal.X, 1e-5, "nx")
		testEnsureSmall(t, out.Normal.Y-1.0, 1e-5, "ny")
		testEnsureSmall(t, out.Normal.Z, 1e-5, "nz")

		DestroyHeightField(hf)
	})

	t.Run("OverlapAtSurface", func(t *testing.T) {
		scale := Vec3{1.0, 1.0, 1.0}
		hf := CreateGrid(4, 4, scale, false)

		above := []Vec3{{1.5, 1.0, 1.5}}
		proxyAbove := ShapeProxy{Points: above, Radius: 0.5}
		hitAbove := OverlapHeightField(hf, TransformIdentity, &proxyAbove)
		testEnsure(t, !hitAbove, "expected no overlap above")

		through := []Vec3{{1.5, 0.0, 1.5}}
		proxyThrough := ShapeProxy{Points: through, Radius: 0.5}
		hitThrough := OverlapHeightField(hf, TransformIdentity, &proxyThrough)
		testEnsure(t, hitThrough, "expected overlap through surface")

		DestroyHeightField(hf)
	})

	t.Run("FileRoundtrip", func(t *testing.T) {
		heights := []float32{0.0, 0.5, -0.3, 0.1, 0.0, 0.0, 0.0, 0.2, 0.0}
		materials := []uint8{0, HeightFieldHole, 1, 2}

		def := HeightFieldDef{
			Heights:             heights,
			MaterialIndices:     materials,
			Scale:               Vec3{1.5, 2.0, 0.75},
			CountX:              3,
			CountZ:              3,
			GlobalMinimumHeight: -1.0,
			GlobalMaximumHeight: 1.0,
			ClockwiseWinding:    true,
		}

		path := filepath.Join(t.TempDir(), "test_height_field_roundtrip.dat")
		DumpHeightData(&def, path)

		loaded := LoadHeightField(path)
		_ = os.Remove(path)

		testEnsure(t, loaded != nil, "loaded != nil")
		testEnsure(t, int(loaded.RowCount) == def.CountZ, "rowCount")
		testEnsure(t, int(loaded.ColumnCount) == def.CountX, "columnCount")
		testEnsure(t, (loaded.Clockwise != 0) == def.ClockwiseWinding, "clockwise")

		testEnsureSmall(t, loaded.Scale.X-def.Scale.X, hfFltEpsilon, "scale.x")
		testEnsureSmall(t, loaded.Scale.Y-def.Scale.Y, hfFltEpsilon, "scale.y")
		testEnsureSmall(t, loaded.Scale.Z-def.Scale.Z, hfFltEpsilon, "scale.z")
		testEnsureSmall(t, loaded.MinHeight-def.GlobalMinimumHeight, hfFltEpsilon, "minHeight")
		testEnsureSmall(t, loaded.MaxHeight-def.GlobalMaximumHeight, hfFltEpsilon, "maxHeight")

		cellCount := (def.CountX - 1) * (def.CountZ - 1)
		for i := 0; i < cellCount; i++ {
			testEnsure(t, loaded.MaterialIndices[i] == materials[i], "material mismatch")
		}

		quantum := (def.GlobalMaximumHeight - def.GlobalMinimumHeight) / float32(65535)
		for i := 0; i < def.CountX*def.CountZ; i++ {
			recovered := loaded.MinHeight + loaded.HeightScale*float32(loaded.CompressedHeights[i])
			testEnsureSmall(t, recovered-heights[i], 2.0*quantum, "recovered height")
		}

		DestroyHeightField(loaded)
	})

	t.Run("ShapeCastVerticalStraddle", func(t *testing.T) {
		heights := make([]float32, 9)
		materials := []uint8{0, HeightFieldHole, HeightFieldHole, HeightFieldHole}
		def := HeightFieldDef{
			Heights:             heights,
			MaterialIndices:     materials,
			Scale:               Vec3{1.0, 1.0, 1.0},
			CountX:              3,
			CountZ:              3,
			GlobalMinimumHeight: -1.0,
			GlobalMaximumHeight: 1.0,
			ClockwiseWinding:    false,
		}
		hf := CreateHeightField(&def)

		const radius float32 = 0.3

		{
			center := []Vec3{{1.05, 10.0, 0.5}}
			input := ShapeCastInput{
				Proxy:       ShapeProxy{Points: center, Radius: radius},
				Translation: Vec3{0.0, -20.0, 0.0},
				MaxFraction: 1.0,
			}
			out := ShapeCastHeightField(hf, &input)
			testEnsure(t, out.Hit, "x edge straddle hit")
			testEnsureSmall(t, out.Fraction-0.4852098, 2e-3, "x edge fraction")
		}
		{
			center := []Vec3{{0.5, 10.0, 1.05}}
			input := ShapeCastInput{
				Proxy:       ShapeProxy{Points: center, Radius: radius},
				Translation: Vec3{0.0, -20.0, 0.0},
				MaxFraction: 1.0,
			}
			out := ShapeCastHeightField(hf, &input)
			testEnsure(t, out.Hit, "z edge straddle hit")
			testEnsureSmall(t, out.Fraction-0.4852098, 2e-3, "z edge fraction")
		}
		{
			center := []Vec3{{1.05, 10.0, 1.05}}
			input := ShapeCastInput{
				Proxy:       ShapeProxy{Points: center, Radius: radius},
				Translation: Vec3{0.0, -20.0, 0.0},
				MaxFraction: 1.0,
			}
			out := ShapeCastHeightField(hf, &input)
			testEnsure(t, out.Hit, "corner straddle hit")
			testEnsureSmall(t, out.Fraction-0.4854226, 2e-3, "corner fraction")
		}

		DestroyHeightField(hf)
	})

	t.Run("ShapeCastBruteForce", func(t *testing.T) {
		scale := Vec3{2.0, 1.5, 2.0}
		hf := CreateWave(10, 10, scale, 0.1, 0.03333, false)

		{
			origin := []Vec3{{14.5, 4.0, 11.913}}
			input := ShapeCastInput{
				Proxy:       ShapeProxy{Points: origin, Radius: 0.2},
				Translation: Vec3{0.0, -8.0, 6.397},
				MaxFraction: 1.0,
			}
			grid := ShapeCastHeightField(hf, &input)
			brute := hfBruteForceShapeCast(hf, &input)
			testEnsure(t, brute.Hit, "repro brute hit")
			testEnsure(t, grid.Hit == brute.Hit, "repro grid == brute hit")
			testEnsureSmall(t, grid.Fraction-brute.Fraction, 2e-3, "repro fraction")
		}

		radii := []float32{0.15, 0.4, 0.9}
		deltas := []Vec3{
			{0.0, -8.0, 0.0},
			{0.0, -8.0, 6.4},
			{5.1, -8.0, 0.0},
			{0.0, -8.0, -6.4},
			{-5.1, -8.0, 0.0},
			{6.0, -8.0, 5.0},
			{-7.0, -8.0, 4.0},
			{9.0, -3.0, -9.0},
		}

		failures := 0
		for xi := 0; xi < 5; xi++ {
			for zi := 0; zi < 5; zi++ {
				origin := []Vec3{{1.0 + 4.0*float32(xi) + 0.05, 4.0, 1.0 + 4.0*float32(zi) + 0.05}}
				for _, delta := range deltas {
					for _, r := range radii {
						input := ShapeCastInput{
							Proxy:       ShapeProxy{Points: origin, Radius: r},
							Translation: delta,
							MaxFraction: 1.0,
						}
						grid := ShapeCastHeightField(hf, &input)
						brute := hfBruteForceShapeCast(hf, &input)
						diff := AbsFloat(grid.Fraction - brute.Fraction)
						if grid.Hit != brute.Hit || (brute.Hit && diff > 2e-3) {
							t.Logf("mismatch: origin=%v delta=%v r=%.2f grid(hit=%v,f=%.5f) brute(hit=%v,f=%.5f tri=%d)",
								origin[0], delta, r, grid.Hit, grid.Fraction, brute.Hit, brute.Fraction, brute.TriangleIndex)
							failures++
						}
					}
				}
			}
		}

		testEnsure(t, failures == 0, "ShapeCastBruteForce had mismatches")
		DestroyHeightField(hf)
	})

	t.Run("RayCastBruteForce", func(t *testing.T) {
		scale := Vec3{2.0, 1.5, 2.0}
		hf := CreateWave(10, 10, scale, 0.1, 0.03333, false)

		deltas := []Vec3{
			{0.0, -8.0, 0.0},
			{0.0, -8.0, 12.0},
			{12.0, -8.0, 0.0},
			{0.0, -8.0, -12.0},
			{-12.0, -8.0, 0.0},
			{14.0, -8.0, 11.0},
			{-13.0, -8.0, 9.0},
			{16.0, -4.0, -15.0},
		}

		failures := 0
		for xi := 0; xi < 5; xi++ {
			for zi := 0; zi < 5; zi++ {
				origin := Vec3{1.0 + 4.0*float32(xi) + 0.05, 4.0, 1.0 + 4.0*float32(zi) + 0.05}
				for _, delta := range deltas {
					input := RayCastInput{
						Origin:      origin,
						Translation: delta,
						MaxFraction: 1.0,
					}
					grid := RayCastHeightField(hf, &input)
					brute := hfBruteForceRayCast(hf, &input)
					diff := AbsFloat(grid.Fraction - brute.Fraction)
					if grid.Hit != brute.Hit || (brute.Hit && diff > 1e-4) {
						t.Logf("mismatch: origin=%v delta=%v grid(hit=%v,f=%.6f tri=%d) brute(hit=%v,f=%.6f tri=%d)",
							origin, delta, grid.Hit, grid.Fraction, grid.TriangleIndex, brute.Hit, brute.Fraction, brute.TriangleIndex)
						failures++
					}
				}
			}
		}

		testEnsure(t, failures == 0, "RayCastBruteForce had mismatches")
		DestroyHeightField(hf)
	})

	t.Run("ShapeCastBackside", func(t *testing.T) {
		materials := []uint8{1, 0, 0, 0}
		hf := hfMakeFlatField(materials, false)

		above := []Vec3{{0.3, 5.0, 0.25}}
		down := ShapeCastInput{
			Proxy:       ShapeProxy{Points: above, Radius: 0.2},
			Translation: Vec3{0.0, -10.0, 0.0},
			MaxFraction: 1.0,
		}
		out := ShapeCastHeightField(hf, &down)
		testEnsure(t, out.Hit, "down hit")
		testEnsureSmall(t, out.Fraction-0.48, 1e-2, "down fraction")
		testEnsure(t, out.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsure(t, out.TriangleIndex == 0 || out.TriangleIndex == 1, "triIndex 0 or 1")
		testEnsure(t, out.MaterialIndex == 1, "materialIndex == 1")

		below := []Vec3{{0.3, -5.0, 0.25}}
		up := ShapeCastInput{
			Proxy:       ShapeProxy{Points: below, Radius: 0.2},
			Translation: Vec3{0.0, 10.0, 0.0},
			MaxFraction: 1.0,
		}
		missed := ShapeCastHeightField(hf, &up)
		testEnsure(t, !missed.Hit, "backside culled")

		DestroyHeightField(hf)
	})

	t.Run("ShapeCastClockwiseWinding", func(t *testing.T) {
		materials := []uint8{1, 0, 0, 0}
		hf := hfMakeFlatField(materials, true)

		below := []Vec3{{0.3, -5.0, 0.25}}
		up := ShapeCastInput{
			Proxy:       ShapeProxy{Points: below, Radius: 0.2},
			Translation: Vec3{0.0, 10.0, 0.0},
			MaxFraction: 1.0,
		}
		out := ShapeCastHeightField(hf, &up)
		testEnsure(t, out.Hit, "up hit cw")
		testEnsureSmall(t, out.Fraction-0.48, 1e-2, "up fraction cw")
		testEnsure(t, out.Normal.Y < -0.99, "normal.Y < -0.99")
		testEnsure(t, out.TriangleIndex == 0 || out.TriangleIndex == 1, "triIndex 0 or 1")
		testEnsure(t, out.MaterialIndex == 1, "materialIndex == 1")

		above := []Vec3{{0.3, 5.0, 0.25}}
		down := ShapeCastInput{
			Proxy:       ShapeProxy{Points: above, Radius: 0.2},
			Translation: Vec3{0.0, -10.0, 0.0},
			MaxFraction: 1.0,
		}
		missed := ShapeCastHeightField(hf, &down)
		testEnsure(t, !missed.Hit, "down culled cw")

		DestroyHeightField(hf)
	})

	t.Run("RayCastBackside", func(t *testing.T) {
		materials := []uint8{1, 0, 0, 0}
		hf := hfMakeFlatField(materials, false)

		down := RayCastInput{
			Origin:      Vec3{0.3, 5.0, 0.25},
			Translation: Vec3{0.0, -10.0, 0.0},
			MaxFraction: 1.0,
		}
		out := RayCastHeightField(hf, &down)
		testEnsure(t, out.Hit, "ray down hit")
		testEnsureSmall(t, out.Fraction-0.5, 1e-3, "ray down fraction")
		testEnsure(t, out.Normal.Y > 0.99, "normal.Y > 0.99")
		testEnsure(t, out.TriangleIndex == 0 || out.TriangleIndex == 1, "triIndex 0 or 1")
		testEnsure(t, out.MaterialIndex == 1, "materialIndex == 1")

		up := RayCastInput{
			Origin:      Vec3{0.3, -5.0, 0.25},
			Translation: Vec3{0.0, 10.0, 0.0},
			MaxFraction: 1.0,
		}
		missed := RayCastHeightField(hf, &up)
		testEnsure(t, !missed.Hit, "ray backside culled")

		DestroyHeightField(hf)
	})

	t.Run("RayCastClockwiseWinding", func(t *testing.T) {
		materials := []uint8{1, 0, 0, 0}
		hf := hfMakeFlatField(materials, true)

		up := RayCastInput{
			Origin:      Vec3{0.3, -5.0, 0.25},
			Translation: Vec3{0.0, 10.0, 0.0},
			MaxFraction: 1.0,
		}
		out := RayCastHeightField(hf, &up)
		testEnsure(t, out.Hit, "ray up hit cw")
		testEnsureSmall(t, out.Fraction-0.5, 1e-3, "ray up fraction cw")
		testEnsure(t, out.Normal.Y < -0.99, "normal.Y < -0.99")
		testEnsure(t, out.TriangleIndex == 0 || out.TriangleIndex == 1, "triIndex 0 or 1")
		testEnsure(t, out.MaterialIndex == 1, "materialIndex == 1")

		down := RayCastInput{
			Origin:      Vec3{0.3, 5.0, 0.25},
			Translation: Vec3{0.0, -10.0, 0.0},
			MaxFraction: 1.0,
		}
		missed := RayCastHeightField(hf, &down)
		testEnsure(t, !missed.Hit, "ray down culled cw")

		DestroyHeightField(hf)
	})

	t.Run("HeightFieldNeighborNormals", func(t *testing.T) {
		for pass := 0; pass < 2; pass++ {
			hf := hfMakeBumpyField(pass == 1)
			triangleCount := b3GetHeightFieldTriangleCount(hf)
			interiorCount := 0
			boundaryCount := 0

			for i := 0; i < triangleCount; i++ {
				if b3GetHeightFieldMaterial(hf, i) == int(HeightFieldHole) {
					continue
				}

				tri := b3GetHeightFieldTriangle(hf, i)
				indices := [3]int{tri.I1, tri.I2, tri.I3}

				for k := 0; k < 3; k++ {
					a := indices[k]
					b := indices[(k+1)%3]

					neighbor := NullIndex
					for j := 0; j < triangleCount && neighbor == NullIndex; j++ {
						if j == i || b3GetHeightFieldMaterial(hf, j) == int(HeightFieldHole) {
							continue
						}
						other := b3GetHeightFieldTriangle(hf, j)
						otherIndices := [3]int{other.I1, other.I2, other.I3}
						for m := 0; m < 3; m++ {
							if otherIndices[m] == b && otherIndices[(m+1)%3] == a {
								neighbor = j
							}
						}
					}

					var normal Vec3
					found := b3GetHeightFieldNeighborNormal(hf, i, k, &normal)
					testEnsure(t, found == (neighbor != NullIndex), "found mismatch")
					if !found {
						boundaryCount++
						continue
					}
					interiorCount++
					expected := hfTriangleNormal(b3GetHeightFieldTriangle(hf, neighbor))
					testEnsure(t, Dot(normal, expected) > 0.99999, "neighbor normal dot mismatch")
				}
			}

			testEnsure(t, interiorCount > 0, "interiorCount > 0")
			testEnsure(t, boundaryCount > 0, "boundaryCount > 0")
			DestroyHeightField(hf)
		}
	})

	t.Run("NeighborNormalDispatch", func(t *testing.T) {
		hf := hfMakeBumpyField(false)
		var heightShape b3Shape
		heightShape.shapeType = HeightShape
		heightShape.heightField = hf

		var normal1, normal2 Vec3
		testEnsure(t, b3GetNeighborNormal(&heightShape, 1, 1, &normal1), "heightShape neighbor")
		testEnsure(t, b3GetHeightFieldNeighborNormal(hf, 1, 1, &normal2), "hf neighbor")
		testEnsure(t, normal1 == normal2, "height normal dispatch mismatch")
		DestroyHeightField(hf)

		data := CreateWaveMesh(4, 4, 1.0, 0.5, 0.2, 0.15)
		var meshShape b3Shape
		meshShape.shapeType = MeshShape
		meshShape.mesh = Mesh{Data: data, Scale: Vec3{2.0, 0.5, -1.0}}

		found1 := b3GetNeighborNormal(&meshShape, 5, 1, &normal1)
		found2 := b3GetMeshNeighborNormal(&meshShape.mesh, 5, 1, &normal2)
		testEnsure(t, found1 && found2, "mesh neighbor found")
		testEnsure(t, normal1 == normal2, "mesh normal dispatch mismatch")
		DestroyMesh(data)
	})
}
