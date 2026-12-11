// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT
//
// 1:1 Go port of src/height_field.c.

package box3d

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

const b3HeightFieldDataHeaderSize = 96 // sizeof(b3HeightFieldData) in C17

/*
	Convention

	index = row * columnCount + column
	height = minHeight + heightScale * compressedHeights[index];

	column = index % columnCount;
	row = index / columnCount;

	x-axis : columns
	z-axis : rows

	The quads exist before the column and row ends: row < rowCount - 1 and column < columnCount - 1
	quadIndex = row * (columnCount - 1) + column

	Triangle index is related to the quad index
	triangleIndex = 2 * quadIndex + (0/1)
	quadIndex = triangleIndex / 2

	The triangle diagonal is fixed.
	triangle0 = {11, 21, 12}
	triangle1 = {22, 12, 21}
*/

func b3GetGridPoint(heights []float32, columnCount int, scale Vec3, row, column int) Vec3 {
	return Mul(scale, Vec3{X: float32(column), Y: heights[row*columnCount+column], Z: float32(row)})
}

func b3GetGridTriangleNormal(heights []float32, columnCount int, scale Vec3, row, column int, odd bool) Vec3 {
	point11 := b3GetGridPoint(heights, columnCount, scale, row, column)
	point12 := b3GetGridPoint(heights, columnCount, scale, row, column+1)
	point21 := b3GetGridPoint(heights, columnCount, scale, row+1, column)
	point22 := b3GetGridPoint(heights, columnCount, scale, row+1, column+1)

	var v1, v2, v3 Vec3
	if odd {
		v1, v2, v3 = point22, point12, point21
	} else {
		v1, v2, v3 = point11, point21, point12
	}
	return Normalize(Cross(Sub(v2, v1), Sub(v3, v1)))
}

// Mark vertices as flat or concave.
func b3MarkGridEdge(vertexFlags []uint8, index1, index2 int, point1, point2, normal1, normal2 Vec3, clockwise bool) {
	outward := Cross(Normalize(Sub(point2, point1)), normal1)
	angle := Atan2(Dot(normal2, outward), Dot(normal2, normal1))

	if clockwise {
		angle = -angle
	}
	quantized := b3QuantizeEdgeAngle(angle)

	if quantized != 0 {
		vertexFlags[index1] &^= uint8(FlatVertex)
		vertexFlags[index2] &^= uint8(FlatVertex)
	}
	if quantized < 0 {
		vertexFlags[index1] |= uint8(ConcaveVertex)
		vertexFlags[index2] |= uint8(ConcaveVertex)
	}
}

func b3MarkGridBoundary(vertexFlags []uint8, index1, index2 int) {
	vertexFlags[index1] &^= uint8(FlatVertex)
	vertexFlags[index2] &^= uint8(FlatVertex)
}

// b3HashHeightFieldData hashes the canonical C17-layout binary representation of HeightFieldData (with hash field zeroed).
func b3HashHeightFieldData(hf *HeightFieldData) uint64 {
	if hf == nil {
		return 1
	}

	columnCount := int(hf.ColumnCount)
	rowCount := int(hf.RowCount)
	heightCount := columnCount * rowCount
	cellCount := (columnCount - 1) * (rowCount - 1)
	triangleCount := 2 * cellCount

	byteCount := b3AlignUp8(b3HeightFieldDataHeaderSize)
	heightsOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(heightCount) * 2)
	materialOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(cellCount))
	flagsOffset := int32(byteCount)
	byteCount += b3AlignUp8(uint64(triangleCount))
	vertexFlagOffset := int32(byteCount)
	vertexBitByteCount := (heightCount + 7) / 8
	byteCount += b3AlignUp8(uint64(vertexBitByteCount))

	buf := make([]byte, byteCount)

	// Header (96 bytes)
	binary.LittleEndian.PutUint64(buf[0:], hf.Version)
	// buf[8:16] = 0 (hash field zeroed)
	binary.LittleEndian.PutUint32(buf[16:], uint32(int32(byteCount)))
	binary.LittleEndian.PutUint32(buf[20:], math.Float32bits(hf.AABB.LowerBound.X))
	binary.LittleEndian.PutUint32(buf[24:], math.Float32bits(hf.AABB.LowerBound.Y))
	binary.LittleEndian.PutUint32(buf[28:], math.Float32bits(hf.AABB.LowerBound.Z))
	binary.LittleEndian.PutUint32(buf[32:], math.Float32bits(hf.AABB.UpperBound.X))
	binary.LittleEndian.PutUint32(buf[36:], math.Float32bits(hf.AABB.UpperBound.Y))
	binary.LittleEndian.PutUint32(buf[40:], math.Float32bits(hf.AABB.UpperBound.Z))
	binary.LittleEndian.PutUint32(buf[44:], math.Float32bits(hf.MinHeight))
	binary.LittleEndian.PutUint32(buf[48:], math.Float32bits(hf.MaxHeight))
	binary.LittleEndian.PutUint32(buf[52:], math.Float32bits(hf.HeightScale))
	binary.LittleEndian.PutUint32(buf[56:], math.Float32bits(hf.Scale.X))
	binary.LittleEndian.PutUint32(buf[60:], math.Float32bits(hf.Scale.Y))
	binary.LittleEndian.PutUint32(buf[64:], math.Float32bits(hf.Scale.Z))
	binary.LittleEndian.PutUint32(buf[68:], uint32(hf.ColumnCount))
	binary.LittleEndian.PutUint32(buf[72:], uint32(hf.RowCount))
	binary.LittleEndian.PutUint32(buf[76:], uint32(heightsOffset))
	binary.LittleEndian.PutUint32(buf[80:], uint32(materialOffset))
	binary.LittleEndian.PutUint32(buf[84:], uint32(flagsOffset))
	binary.LittleEndian.PutUint32(buf[88:], uint32(vertexFlagOffset))
	buf[92] = hf.Clockwise

	// Compressed heights
	off := int(heightsOffset)
	for i := 0; i < heightCount; i++ {
		binary.LittleEndian.PutUint16(buf[off+2*i:], hf.CompressedHeights[i])
	}

	// Material indices & triangle flags
	copy(buf[materialOffset:], hf.MaterialIndices[:cellCount])
	copy(buf[flagsOffset:], hf.Flags[:triangleCount])

	// Vertex convex bits
	off = int(vertexFlagOffset)
	for i := 0; i < vertexBitByteCount; i++ {
		word := hf.VertexFlags[i>>3]
		buf[off+i] = byte(word >> (uint(i&7) * 8))
	}

	return b3Hash64NonZero(buf)
}

// CreateHeightField creates a generic compressed height field.
func CreateHeightField(data *HeightFieldDef) *HeightFieldData {
	columnCount := data.CountX
	rowCount := data.CountZ

	heightCount := columnCount * rowCount
	b3Assert(heightCount >= 4, "heightCount >= 4")

	cellCount := (columnCount - 1) * (rowCount - 1)
	triangleCount := 2 * cellCount

	byteCount := b3AlignUp8(b3HeightFieldDataHeaderSize)
	byteCount += b3AlignUp8(uint64(heightCount) * 2)
	byteCount += b3AlignUp8(uint64(cellCount))
	byteCount += b3AlignUp8(uint64(triangleCount))
	byteCount += b3AlignUp8(uint64((heightCount + 7) / 8))

	var clockwise uint8
	if data.ClockwiseWinding {
		clockwise = 1
	}

	hf := &HeightFieldData{
		Version:           HeightFieldVersion,
		ByteCount:         int(byteCount),
		Scale:             data.Scale,
		ColumnCount:       int32(columnCount),
		RowCount:          int32(rowCount),
		Clockwise:         clockwise,
		CompressedHeights: make([]uint16, heightCount),
		MaterialIndices:   make([]uint8, cellCount),
		Flags:             make([]uint8, triangleCount),
		VertexFlags:       make([]uint64, (heightCount+63)/64),
	}

	compressedHeights := hf.CompressedHeights
	materialIndices := hf.MaterialIndices
	flags := hf.Flags

	b3Assert(data.GlobalMinimumHeight <= data.GlobalMaximumHeight, "globalMinimumHeight <= globalMaximumHeight")
	hf.MinHeight = data.GlobalMinimumHeight
	hf.MaxHeight = data.GlobalMaximumHeight

	height := MaxFloat(hf.MaxHeight-hf.MinHeight, LinearSlop())
	hf.HeightScale = height / 65535.0

	lowerHeightBound := hf.MaxHeight
	upperHeightBound := hf.MinHeight

	invHeightScale := float32(1.0) / hf.HeightScale
	for i := 0; i < heightCount; i++ {
		clampedHeight := ClampFloat(data.Heights[i], hf.MinHeight, hf.MaxHeight)
		scaledHeight := (clampedHeight - hf.MinHeight) * invHeightScale
		compressedHeights[i] = uint16(MinFloat(scaledHeight, 65535.0))

		lowerHeightBound = MinFloat(lowerHeightBound, clampedHeight)
		upperHeightBound = MaxFloat(upperHeightBound, clampedHeight)
	}

	// Use decompressed heights for accurate convexity metrics.
	heights := make([]float32, heightCount)
	for i := 0; i < heightCount; i++ {
		heights[i] = hf.MinHeight + float32(hf.HeightScale*float32(compressedHeights[i]))
	}

	if len(data.MaterialIndices) > 0 {
		copy(materialIndices, data.MaterialIndices[:cellCount])
	}

	hf.AABB.LowerBound = Vec3{X: 0.0, Y: hf.Scale.Y * lowerHeightBound, Z: 0.0}
	hf.AABB.UpperBound = Vec3{
		X: hf.Scale.X * float32(hf.ColumnCount-1),
		Y: hf.Scale.Y * upperHeightBound,
		Z: hf.Scale.Z * float32(hf.RowCount-1),
	}

	const cos5Deg float32 = 0.9962
	scale := hf.Scale

	triangleIndex := 0
	for row := 0; row < rowCount-1; row++ {
		for column := 0; column < columnCount-1; column++ {
			triangleIndex1 := triangleIndex
			triangleIndex2 := triangleIndex + 1
			triangleIndex += 2

			cellIndex := row*(columnCount-1) + column
			if materialIndices[cellIndex] == HeightFieldHole {
				continue
			}

			var flags1, flags2 uint8
			var plane1, plane2 Plane

			index11 := row*columnCount + column
			index12 := index11 + 1
			index21 := (row+1)*columnCount + column
			index22 := index21 + 1

			{
				height11 := heights[index11]
				height12 := heights[index12]
				height21 := heights[index21]
				height22 := heights[index22]

				x1 := float32(column)
				x2 := float32(column + 1)
				z1 := float32(row)
				z2 := float32(row + 1)

				// triangle 0 : 11, 21, 12
				vs0 := [3]Vec3{
					Mul(scale, Vec3{x1, height11, z1}),
					Mul(scale, Vec3{x1, height21, z2}),
					Mul(scale, Vec3{x2, height12, z1}),
				}
				plane1 = b3MakePlaneFromPoints(vs0[0], vs0[1], vs0[2])

				// triangle 1 : 22, 12, 21
				vs1 := [3]Vec3{
					Mul(scale, Vec3{x2, height22, z2}),
					Mul(scale, Vec3{x2, height12, z1}),
					Mul(scale, Vec3{x1, height21, z2}),
				}
				plane2 = b3MakePlaneFromPoints(vs1[0], vs1[1], vs1[2])

				separation := b3PlaneSeparation(plane1, vs1[0])
				cosAngle := Dot(plane1.Normal, plane2.Normal)
				if separation > 0.0 || cosAngle > cos5Deg {
					flags1 |= uint8(ConcaveEdge2)
					flags2 |= uint8(ConcaveEdge2)
				}
				if separation < 0.0 || cosAngle > cos5Deg {
					flags1 |= uint8(InverseConcaveEdge2)
					flags2 |= uint8(InverseConcaveEdge2)
				}
			}

			// top
			topCellIndex := (row-1)*(columnCount-1) + column
			if row > 0 && materialIndices[topCellIndex] != HeightFieldHole {
				b3Assert(0 <= topCellIndex && topCellIndex < cellCount, "topCellIndex in range")

				r := row - 1
				c := column

				i11 := r*columnCount + c
				i12 := i11 + 1
				i21 := (r+1)*columnCount + c
				i22 := i21 + 1

				b3Assert(i21 == index11 && i22 == index12, "top indices match")

				h12 := heights[i12]
				h21 := heights[i21]
				h22 := heights[i22]

				x1 := float32(c)
				x2 := float32(c + 1)
				z1 := float32(r)
				z2 := float32(r + 1)

				vs := [3]Vec3{
					Mul(scale, Vec3{x2, h22, z2}),
					Mul(scale, Vec3{x2, h12, z1}),
					Mul(scale, Vec3{x1, h21, z2}),
				}
				n := Normalize(Cross(Sub(vs[1], vs[0]), Sub(vs[2], vs[0])))

				separation := b3PlaneSeparation(plane1, vs[1])
				cosAngle := Dot(plane1.Normal, n)
				if separation > 0.0 || cosAngle > cos5Deg {
					flags1 |= uint8(ConcaveEdge3)
				}
				if separation < 0.0 || cosAngle > cos5Deg {
					flags1 |= uint8(InverseConcaveEdge3)
				}
			}

			// bottom
			bottomCellIndex := (row+1)*(columnCount-1) + column
			if row+1 < rowCount-1 && materialIndices[bottomCellIndex] != HeightFieldHole {
				b3Assert(0 <= bottomCellIndex && bottomCellIndex < cellCount, "bottomCellIndex in range")

				r := row + 1
				c := column

				i11 := r*columnCount + c
				i12 := i11 + 1
				i21 := (r+1)*columnCount + c

				b3Assert(i11 == index21 && i12 == index22, "bottom indices match")

				h11 := heights[i11]
				h12 := heights[i12]
				h21 := heights[i21]

				x1 := float32(c)
				x2 := float32(c + 1)
				z1 := float32(r)
				z2 := float32(r + 1)

				vs := [3]Vec3{
					Mul(scale, Vec3{x1, h11, z1}),
					Mul(scale, Vec3{x1, h21, z2}),
					Mul(scale, Vec3{x2, h12, z1}),
				}
				n := Normalize(Cross(Sub(vs[1], vs[0]), Sub(vs[2], vs[0])))

				separation := b3PlaneSeparation(plane2, vs[1])
				cosAngle := Dot(plane2.Normal, n)
				if separation > 0.0 || cosAngle > cos5Deg {
					flags2 |= uint8(ConcaveEdge3)
				}
				if separation < 0.0 || cosAngle > cos5Deg {
					flags2 |= uint8(InverseConcaveEdge3)
				}
			}

			// left
			leftCellIndex := row*(columnCount-1) + column - 1
			if column-1 >= 0 && materialIndices[leftCellIndex] != HeightFieldHole {
				b3Assert(0 <= leftCellIndex && leftCellIndex < cellCount, "leftCellIndex in range")

				r := row
				c := column - 1

				i11 := r*columnCount + c
				i12 := i11 + 1
				i21 := (r+1)*columnCount + c
				i22 := i21 + 1

				b3Assert(i12 == index11 && i22 == index21, "left indices match")

				h12 := heights[i12]
				h21 := heights[i21]
				h22 := heights[i22]

				x1 := float32(c)
				x2 := float32(c + 1)
				z1 := float32(r)
				z2 := float32(r + 1)

				vs := [3]Vec3{
					Mul(scale, Vec3{x2, h22, z2}),
					Mul(scale, Vec3{x2, h12, z1}),
					Mul(scale, Vec3{x1, h21, z2}),
				}
				n := Normalize(Cross(Sub(vs[1], vs[0]), Sub(vs[2], vs[0])))

				separation := b3PlaneSeparation(plane1, vs[2])
				cosAngle := Dot(plane1.Normal, n)
				if separation > 0.0 || cosAngle > cos5Deg {
					flags1 |= uint8(ConcaveEdge1)
				}
				if separation < 0.0 || cosAngle > cos5Deg {
					flags1 |= uint8(InverseConcaveEdge1)
				}
			}

			// right
			rightCellIndex := row*(columnCount-1) + column + 1
			if column+1 < columnCount-1 && materialIndices[rightCellIndex] != HeightFieldHole {
				b3Assert(0 <= rightCellIndex && rightCellIndex < cellCount, "rightCellIndex in range")

				r := row
				c := column + 1

				i11 := r*columnCount + c
				i12 := i11 + 1
				i21 := (r+1)*columnCount + c

				b3Assert(i11 == index12 && i21 == index22, "right indices match")

				h11 := heights[i11]
				h12 := heights[i12]
				h21 := heights[i21]

				x1 := float32(c)
				x2 := float32(c + 1)
				z1 := float32(r)
				z2 := float32(r + 1)

				vs := [3]Vec3{
					Mul(scale, Vec3{x1, h11, z1}),
					Mul(scale, Vec3{x1, h21, z2}),
					Mul(scale, Vec3{x2, h12, z1}),
				}
				n := Normalize(Cross(Sub(vs[1], vs[0]), Sub(vs[2], vs[0])))

				separation := b3PlaneSeparation(plane2, vs[2])
				cosAngle := Dot(plane2.Normal, n)
				if separation > 0.0 || cosAngle > cos5Deg {
					flags2 |= uint8(ConcaveEdge1)
				}
				if separation < 0.0 || cosAngle > cos5Deg {
					flags2 |= uint8(InverseConcaveEdge1)
				}
			}

			flags[triangleIndex1] = flags1
			flags[triangleIndex2] = flags2
		}
	}

	b3Assert(triangleIndex == triangleCount, "triangleIndex == triangleCount")

	vertexFlags := make([]uint8, heightCount)
	for i := range vertexFlags {
		vertexFlags[i] = uint8(FlatVertex)
	}

	cw := hf.Clockwise != 0
	cellColumnCount := columnCount - 1
	cellRowCount := rowCount - 1

	for row := 0; row < rowCount; row++ {
		for column := 0; column < columnCount; column++ {
			index := row*columnCount + column
			point := b3GetGridPoint(heights, columnCount, scale, row, column)

			if column < cellColumnCount {
				below := row < cellRowCount && materialIndices[row*cellColumnCount+column] != HeightFieldHole
				above := row > 0 && materialIndices[(row-1)*cellColumnCount+column] != HeightFieldHole
				if below && above {
					next := b3GetGridPoint(heights, columnCount, scale, row, column+1)
					normal1 := b3GetGridTriangleNormal(heights, columnCount, scale, row, column, false)
					normal2 := b3GetGridTriangleNormal(heights, columnCount, scale, row-1, column, true)
					b3MarkGridEdge(vertexFlags, index+1, index, next, point, normal1, normal2, cw)
				} else if below || above {
					b3MarkGridBoundary(vertexFlags, index, index+1)
				}
			}

			if row < cellRowCount {
				right := column < cellColumnCount && materialIndices[row*cellColumnCount+column] != HeightFieldHole
				left := column > 0 && materialIndices[row*cellColumnCount+column-1] != HeightFieldHole
				if right && left {
					next := b3GetGridPoint(heights, columnCount, scale, row+1, column)
					normal1 := b3GetGridTriangleNormal(heights, columnCount, scale, row, column, false)
					normal2 := b3GetGridTriangleNormal(heights, columnCount, scale, row, column-1, true)
					b3MarkGridEdge(vertexFlags, index, index+columnCount, point, next, normal1, normal2, cw)
				} else if right || left {
					b3MarkGridBoundary(vertexFlags, index, index+columnCount)
				}
			}

			if row < cellRowCount && column < cellColumnCount &&
				materialIndices[row*cellColumnCount+column] != HeightFieldHole {
				point21 := b3GetGridPoint(heights, columnCount, scale, row+1, column)
				point12 := b3GetGridPoint(heights, columnCount, scale, row, column+1)
				normal1 := b3GetGridTriangleNormal(heights, columnCount, scale, row, column, false)
				normal2 := b3GetGridTriangleNormal(heights, columnCount, scale, row, column, true)
				b3MarkGridEdge(vertexFlags, index+columnCount, index+1, point21, point12, normal1, normal2, cw)
			}
		}
	}

	for i := 0; i < heightCount; i++ {
		if vertexFlags[i] == 0 {
			hf.VertexFlags[i>>6] |= uint64(1) << (uint(i) & 63)
		}
	}

	hf.Hash = 0
	hf.Hash = b3HashHeightFieldData(hf)

	b3TrackAlloc(int64(hf.ByteCount))
	return hf
}

// b3GetHeightFieldTriangleCount returns the total number of triangles (including holes) in a height field.
func b3GetHeightFieldTriangleCount(heightField *HeightFieldData) int {
	cellCount := int(heightField.RowCount-1) * int(heightField.ColumnCount-1)
	return 2 * cellCount
}

// Decode the four corner vertices of a height field cell into local space.
// corners[0] = (column, row), corners[1] = (column + 1, row),
// corners[2] = (column, row + 1), corners[3] = (column + 1, row + 1).
func b3GetHeightFieldCellCorners(hf *HeightFieldData, row, column int, corners *[4]Vec3) {
	b3Assert(0 <= row && row < int(hf.RowCount)-1 && 0 <= column && column < int(hf.ColumnCount)-1, "cell in bounds")

	columnCount := int(hf.ColumnCount)
	index11 := row*columnCount + column
	index12 := index11 + 1
	index21 := (row+1)*columnCount + column
	index22 := index21 + 1

	minHeight := hf.MinHeight
	heightScale := hf.HeightScale
	heights := hf.CompressedHeights

	height11 := minHeight + float32(heightScale*float32(heights[index11]))
	height12 := minHeight + float32(heightScale*float32(heights[index12]))
	height21 := minHeight + float32(heightScale*float32(heights[index21]))
	height22 := minHeight + float32(heightScale*float32(heights[index22]))

	x1 := float32(column)
	x2 := float32(column + 1)
	z1 := float32(row)
	z2 := float32(row + 1)

	scale := hf.Scale
	corners[0] = Mul(scale, Vec3{X: x1, Y: height11, Z: z1})
	corners[1] = Mul(scale, Vec3{X: x2, Y: height12, Z: z1})
	corners[2] = Mul(scale, Vec3{X: x1, Y: height21, Z: z2})
	corners[3] = Mul(scale, Vec3{X: x2, Y: height22, Z: z2})
}

func b3GetHeightFieldTriangle(heightField *HeightFieldData, triangleIndex int) b3Triangle {
	b3Assert(0 <= triangleIndex, "0 <= triangleIndex")
	b3Assert(triangleIndex < 2*int(heightField.ColumnCount-1)*int(heightField.RowCount-1), "triangleIndex in range")

	var triangle b3Triangle
	columnCount := int(heightField.ColumnCount)
	quadIndex := triangleIndex >> 1
	row := quadIndex / (columnCount - 1)
	column := quadIndex - row*(columnCount-1)

	index11 := row*columnCount + column
	index12 := index11 + 1
	index21 := (row+1)*columnCount + column
	index22 := index21 + 1

	cellIndex := row*(columnCount-1) + column
	b3Assert(quadIndex == cellIndex, "quadIndex == cellIndex")
	b3Assert(heightField.MaterialIndices[cellIndex] != HeightFieldHole, "cell is not a hole")

	var corners [4]Vec3
	b3GetHeightFieldCellCorners(heightField, row, column, &corners)

	if (triangleIndex & 1) == 0 {
		triangle.Vertices[0] = corners[0]
		triangle.Vertices[1] = corners[2]
		triangle.Vertices[2] = corners[1]
		triangle.I1 = index11
		triangle.I2 = index21
		triangle.I3 = index12
	} else {
		triangle.Vertices[0] = corners[3]
		triangle.Vertices[1] = corners[1]
		triangle.Vertices[2] = corners[2]
		triangle.I1 = index22
		triangle.I2 = index12
		triangle.I3 = index21
	}

	if heightField.Clockwise != 0 {
		triangle.Vertices[1], triangle.Vertices[2] = triangle.Vertices[2], triangle.Vertices[1]
		triangle.I2, triangle.I3 = triangle.I3, triangle.I2
	}

	return triangle
}

func b3GetHeightFieldMaterial(heightField *HeightFieldData, triangleIndex int) int {
	b3Assert(0 <= triangleIndex, "0 <= triangleIndex")
	b3Assert(triangleIndex < 2*int(heightField.ColumnCount-1)*int(heightField.RowCount-1), "triangleIndex in range")

	cellIndex := triangleIndex >> 1
	return int(heightField.MaterialIndices[cellIndex])
}

func b3GetHeightFieldNeighborNormal(heightField *HeightFieldData, triangleIndex, edgeIndex int, normal *Vec3) bool {
	b3Assert(0 <= triangleIndex && triangleIndex < b3GetHeightFieldTriangleCount(heightField), "triangleIndex in range")
	b3Assert(0 <= edgeIndex && edgeIndex < 3, "edgeIndex in range")

	if heightField.Clockwise != 0 {
		edgeIndex = 2 - edgeIndex
	}

	cellColumnCount := int(heightField.ColumnCount) - 1
	cellRowCount := int(heightField.RowCount) - 1
	cellIndex := triangleIndex >> 1
	row := cellIndex / cellColumnCount
	column := cellIndex - row*cellColumnCount
	odd := (triangleIndex & 1) == 1

	if edgeIndex == 0 {
		if odd {
			column++
		} else {
			column--
		}
	} else if edgeIndex == 2 {
		if odd {
			row++
		} else {
			row--
		}
	}

	if row < 0 || row >= cellRowCount || column < 0 || column >= cellColumnCount {
		return false
	}

	neighborCell := row*cellColumnCount + column
	if heightField.MaterialIndices[neighborCell] == HeightFieldHole {
		return false
	}

	neighborParity := 1
	if odd {
		neighborParity = 0
	}
	neighbor := b3GetHeightFieldTriangle(heightField, 2*neighborCell+neighborParity)
	e1 := Sub(neighbor.Vertices[1], neighbor.Vertices[0])
	e2 := Sub(neighbor.Vertices[2], neighbor.Vertices[0])
	*normal = Normalize(Cross(e1, e2))
	return true
}

func b3IsHeightFieldVertexConvex(heightField *HeightFieldData, triangleIndex, vertexIndex int) bool {
	b3Assert(0 <= triangleIndex && triangleIndex < b3GetHeightFieldTriangleCount(heightField), "triangleIndex in range")
	b3Assert(0 <= vertexIndex && vertexIndex < 3, "vertexIndex in range")

	if len(heightField.VertexFlags) == 0 {
		return false
	}

	if heightField.Clockwise != 0 {
		vertexIndex = (3 - vertexIndex) % 3
	}

	columnCount := int(heightField.ColumnCount)
	cellIndex := triangleIndex >> 1
	row := cellIndex / (columnCount - 1)
	column := cellIndex - row*(columnCount-1)

	offsets := [2][3]int{
		{0, columnCount, 1},
		{columnCount + 1, 1, columnCount},
	}

	index := row*columnCount + column + offsets[triangleIndex&1][vertexIndex]
	return (heightField.VertexFlags[index>>6] & (uint64(1) << (uint(index) & 63))) != 0
}

func b3GetHeightFieldVertexTriangles(heightField *HeightFieldData, vertex int, triangles *[6]int) int {
	columnCount := int(heightField.ColumnCount)
	cellColumnCount := columnCount - 1
	cellRowCount := int(heightField.RowCount) - 1
	row := vertex / columnCount
	column := vertex - row*columnCount

	rowOffsets := [4]int{0, 0, -1, -1}
	columnOffsets := [4]int{0, -1, 0, -1}
	firstParity := [4]int{0, 0, 0, 1}
	lastParity := [4]int{0, 1, 1, 1}

	materialIndices := heightField.MaterialIndices
	count := 0
	for i := 0; i < 4; i++ {
		cellRow := row + rowOffsets[i]
		cellColumn := column + columnOffsets[i]
		if cellRow < 0 || cellRow >= cellRowCount || cellColumn < 0 || cellColumn >= cellColumnCount {
			continue
		}

		cellIndex := cellRow*cellColumnCount + cellColumn
		if materialIndices[cellIndex] == HeightFieldHole {
			continue
		}

		for parity := firstParity[i]; parity <= lastParity[i]; parity++ {
			triangles[count] = 2*cellIndex + parity
			count++
		}
	}

	return count
}

// ComputeHeightFieldAABB computes the bounding box of a transformed height field.
func ComputeHeightFieldAABB(shape *HeightFieldData, transform Transform) AABB {
	return AABBTransform(transform, shape.AABB)
}

// RayCastHeightField performs a ray cast against a height field in local space.
func RayCastHeightField(heightField *HeightFieldData, input *RayCastInput) CastOutput {
	origin := [1]Vec3{input.Origin}
	shapeCastInput := ShapeCastInput{
		Proxy:       ShapeProxy{Points: origin[:], Radius: 0.0},
		Translation: input.Translation,
		MaxFraction: input.MaxFraction,
	}
	return ShapeCastHeightField(heightField, &shapeCastInput)
}

// ShapeCastHeightField performs a linear shape cast against a height field in local space.
func ShapeCastHeightField(heightField *HeightFieldData, input *ShapeCastInput) CastOutput {
	shapeBounds := MakeAABB(input.Proxy.Points, input.Proxy.Radius)
	shapeTranslation := input.Translation
	scale := heightField.Scale

	shapeStart := AABBCenter(shapeBounds)
	shapeDelta := MulSV(input.MaxFraction, shapeTranslation)
	shapeEnd := Add(shapeStart, shapeDelta)

	var result CastOutput

	shapeExtents := AABBExtents(shapeBounds)
	maxMargin := MaxAABBMargin()
	margin := Vec3{X: maxMargin, Y: maxMargin, Z: maxMargin}
	combinedBounds := AABB{
		LowerBound: Sub(Sub(heightField.AABB.LowerBound, shapeExtents), margin),
		UpperBound: Add(Add(heightField.AABB.UpperBound, shapeExtents), margin),
	}

	var minFraction, maxFraction float32
	if !b3RayCastAABB(combinedBounds, shapeStart, shapeEnd, &minFraction, &maxFraction) {
		return result
	}

	clampedStart := MulAdd(shapeStart, minFraction, shapeDelta)
	clampedDelta := MulSV(maxFraction-minFraction, shapeDelta)
	clampedEnd := Add(clampedStart, clampedDelta)

	centerStart := clampedStart
	centerEnd := clampedEnd

	var signX, signZ float32
	if shapeTranslation.X >= 0.0 {
		clampedStart.X += shapeExtents.X
		signX = 1.0
	} else {
		clampedStart.X -= shapeExtents.X
		signX = -1.0
	}

	if shapeTranslation.Z >= 0.0 {
		clampedStart.Z += shapeExtents.Z
		signZ = 1.0
	} else {
		clampedStart.Z -= shapeExtents.Z
		signZ = -1.0
	}

	clampedEnd = Add(clampedStart, clampedDelta)

	columnStart := int(math.Floor(float64(clampedStart.X / scale.X)))
	columnEnd := int(math.Floor(float64(clampedEnd.X / scale.X)))
	rowStart := int(math.Floor(float64(clampedStart.Z / scale.Z)))
	rowEnd := int(math.Floor(float64(clampedEnd.Z / scale.Z)))

	absClampedDelta := Abs(clampedDelta)

	var deltaAlphaX, nextFractionX float32
	var deltaColumn int
	if columnStart < columnEnd {
		b3Assert(absClampedDelta.X > 0.0, "absClampedDelta.X > 0")
		deltaAlphaX = scale.X / absClampedDelta.X
		nextFractionX = (float32(scale.X*float32(columnStart+1)) - clampedStart.X) / absClampedDelta.X
		deltaColumn = 1
	} else if columnEnd < columnStart {
		b3Assert(absClampedDelta.X > 0.0, "absClampedDelta.X > 0")
		deltaAlphaX = scale.X / absClampedDelta.X
		nextFractionX = (clampedStart.X - float32(scale.X*float32(columnStart))) / absClampedDelta.X
		deltaColumn = -1
	} else {
		deltaAlphaX = 0.0
		nextFractionX = fltMax
		deltaColumn = 0
	}

	var deltaAlphaZ, nextFractionZ float32
	var deltaRow int
	if rowStart < rowEnd {
		b3Assert(absClampedDelta.Z > 0.0, "absClampedDelta.Z > 0")
		deltaAlphaZ = scale.Z / absClampedDelta.Z
		nextFractionZ = (float32(scale.Z*float32(rowStart+1)) - clampedStart.Z) / absClampedDelta.Z
		deltaRow = 1
	} else if rowEnd < rowStart {
		b3Assert(absClampedDelta.Z > 0.0, "absClampedDelta.Z > 0")
		deltaAlphaZ = scale.Z / absClampedDelta.Z
		nextFractionZ = (clampedStart.Z - float32(scale.Z*float32(rowStart))) / absClampedDelta.Z
		deltaRow = -1
	} else {
		deltaAlphaZ = 0.0
		nextFractionZ = fltMax
		deltaRow = 0
	}

	boxColumnHead := columnStart
	boxRowHead := rowStart
	tailOffsetX := float32(2.0 * signX * shapeExtents.X)
	tailOffsetZ := float32(2.0 * signZ * shapeExtents.Z)
	boxColumnTail := int(math.Floor(float64((clampedStart.X - tailOffsetX) / scale.X)))
	boxRowTail := int(math.Floor(float64((clampedStart.Z - tailOffsetZ) / scale.Z)))

	bestFraction := input.MaxFraction

	gridFractionScale := input.MaxFraction * (maxFraction - minFraction)
	gridFractionOffset := float32(input.MaxFraction * minFraction)

	rowCount := int(heightField.RowCount)
	columnCount := int(heightField.ColumnCount)
	cellCount := (rowCount - 1) * (columnCount - 1)

	pairInput := ShapeCastPairInput{
		ProxyB:       input.Proxy,
		Transform:    TransformIdentity,
		TranslationB: input.Translation,
		CanEncroach:  input.CanEncroach,
	}

	castBounds := AABB{
		LowerBound: Sub(Min(centerStart, centerEnd), shapeExtents),
		UpperBound: Add(Max(centerStart, centerEnd), shapeExtents),
	}

	rayOrigin := shapeStart
	rayTranslation := shapeTranslation
	clockwise := heightField.Clockwise != 0
	isRay := len(input.Proxy.Points) == 1 && input.Proxy.Radius == 0.0

	for {
		var column1, column2 int
		if boxColumnTail < boxColumnHead {
			column1, column2 = boxColumnTail, boxColumnHead
		} else {
			column1, column2 = boxColumnHead, boxColumnTail
		}

		var row1, row2 int
		if boxRowTail < boxRowHead {
			row1, row2 = boxRowTail, boxRowHead
		} else {
			row1, row2 = boxRowHead, boxRowTail
		}

		for row := row1; row <= row2; row++ {
			if row < 0 || rowCount-1 <= row {
				continue
			}

			for column := column1; column <= column2; column++ {
				if column < 0 || columnCount-1 <= column {
					continue
				}

				cellIndex := row*(columnCount-1) + column
				b3Assert(cellIndex < cellCount, "cellIndex < cellCount")

				materialIndex := heightField.MaterialIndices[cellIndex]
				if materialIndex == HeightFieldHole {
					continue
				}

				var corners [4]Vec3
				b3GetHeightFieldCellCorners(heightField, row, column, &corners)
				point11 := corners[0]
				point12 := corners[1]
				point21 := corners[2]
				point22 := corners[3]

				if clockwise {
					point12, point21 = point21, point12
				}

				bounds := AABB{
					LowerBound: Min(Min(point11, point12), Min(point21, point22)),
					UpperBound: Max(Max(point11, point12), Max(point21, point22)),
				}

				if !AABBOverlaps(castBounds, bounds) {
					continue
				}

				quadIndex := row*(columnCount-1) + column
				triangleIndex1 := 2 * quadIndex
				triangleIndex2 := triangleIndex1 + 1

				if isRay {
					// Ray cast triangle 1
					{
						alpha := b3IntersectRayTriangle(rayOrigin, rayTranslation, point11, point21, point12)
						b3Assert(0.0 <= alpha && alpha <= 1.0, "0 <= alpha <= 1")

						if alpha < bestFraction {
							edge1 := Sub(point21, point11)
							edge2 := Sub(point12, point11)
							normal := Cross(edge1, edge2)

							result.Point = MulAdd(shapeStart, alpha, shapeTranslation)
							result.Normal = Normalize(normal)
							result.Fraction = alpha
							result.TriangleIndex = triangleIndex1
							result.MaterialIndex = int(materialIndex)
							result.Hit = true
							bestFraction = alpha
						}
					}

					// Ray cast triangle 2
					{
						alpha := b3IntersectRayTriangle(rayOrigin, rayTranslation, point22, point12, point21)
						b3Assert(0.0 <= alpha && alpha <= 1.0, "0 <= alpha <= 1")

						if alpha < bestFraction {
							edge1 := Sub(point22, point21)
							edge2 := Sub(point12, point21)
							normal := Cross(edge1, edge2)

							result.Point = MulAdd(shapeStart, alpha, shapeTranslation)
							result.Normal = Normalize(normal)
							result.Fraction = alpha
							result.TriangleIndex = triangleIndex2
							result.MaterialIndex = int(materialIndex)
							result.Hit = true
							bestFraction = alpha
						}
					}
				} else {
					// Shape cast triangle 1
					if b3SignedVolume(point11, point21, point12, shapeStart) >= 0.0 {
						origin := point11
						triangleVertices := [3]Vec3{Vec3Zero, Sub(point21, origin), Sub(point12, origin)}
						pairInput.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
						pairInput.MaxFraction = bestFraction
						pairInput.Transform.P = Neg(origin)

						pairOutput := ShapeCast(&pairInput)
						if pairOutput.Hit {
							bestFraction = pairOutput.Fraction
							result = pairOutput
							result.Point = Add(result.Point, origin)
							result.TriangleIndex = triangleIndex1
							result.MaterialIndex = int(materialIndex)
						}
					}

					// Shape cast triangle 2
					if b3SignedVolume(point21, point22, point12, shapeStart) >= 0.0 {
						origin := point21
						triangleVertices := [3]Vec3{Vec3Zero, Sub(point22, origin), Sub(point12, origin)}
						pairInput.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
						pairInput.MaxFraction = bestFraction
						pairInput.Transform.P = Neg(origin)

						pairOutput := ShapeCast(&pairInput)
						if pairOutput.Hit {
							bestFraction = pairOutput.Fraction
							result = pairOutput
							result.Point = Add(result.Point, origin)
							result.TriangleIndex = triangleIndex2
							result.MaterialIndex = int(materialIndex)
						}
					}
				}
			}
		}

		inputFractionX := fltMax
		if nextFractionX != fltMax {
			inputFractionX = gridFractionOffset + float32(nextFractionX*gridFractionScale)
		}
		inputFractionZ := fltMax
		if nextFractionZ != fltMax {
			inputFractionZ = gridFractionOffset + float32(nextFractionZ*gridFractionScale)
		}
		if inputFractionX > bestFraction && inputFractionZ > bestFraction {
			break
		}

		if nextFractionX <= nextFractionZ {
			if boxColumnHead == columnEnd {
				break
			}
			boxColumnHead += deltaColumn
			boxColumnTail = boxColumnHead
			if shapeExtents.Z == 0.0 {
				boxRowTail = boxRowHead
			} else {
				rowIntercept := clampedStart.Z + float32(nextFractionX*clampedDelta.Z)
				boxRowTail = int(math.Floor(float64((rowIntercept - tailOffsetZ) / scale.Z)))
			}
			nextFractionX += deltaAlphaX
		} else {
			if boxRowHead == rowEnd {
				break
			}
			boxRowHead += deltaRow
			boxRowTail = boxRowHead
			if shapeExtents.X == 0.0 {
				boxColumnTail = boxColumnHead
			} else {
				columnIntercept := clampedStart.X + float32(nextFractionZ*clampedDelta.X)
				boxColumnTail = int(math.Floor(float64((columnIntercept - tailOffsetX) / scale.X)))
			}
			nextFractionZ += deltaAlphaZ
		}
	}

	return result
}

// OverlapHeightField tests whether a shape proxy overlaps a height field.
func OverlapHeightField(shape *HeightFieldData, shapeTransform Transform, proxy *ShapeProxy) bool {
	var buffer [MaxShapeCastPoints]Vec3
	localProxy := b3MakeLocalProxyBuf(proxy, shapeTransform, buffer[:])
	aabb := b3ComputeLocalProxyAABB(&localProxy)

	scale := shape.Scale
	minRow := int(math.Floor(float64(aabb.LowerBound.Z / scale.Z)))
	maxRow := int(math.Floor(float64(aabb.UpperBound.Z / scale.Z)))
	minCol := int(math.Floor(float64(aabb.LowerBound.X / scale.X)))
	maxCol := int(math.Floor(float64(aabb.UpperBound.X / scale.X)))

	boundsCenter := b3MulV(b3HalfVConst, b3AddV(aabb.LowerBound, aabb.UpperBound))
	boundsExtent := b3SubV(aabb.UpperBound, boundsCenter)

	input := DistanceInput{
		ProxyB:    localProxy,
		Transform: TransformIdentity,
		UseRadii:  true,
	}

	var cache SimplexCache
	tolerance := 0.1 * LinearSlop()
	rowCount := int(shape.RowCount)
	columnCount := int(shape.ColumnCount)

	for row := minRow; row <= maxRow; row++ {
		if row < 0 || rowCount-1 <= row {
			continue
		}

		for column := minCol; column <= maxCol; column++ {
			if column < 0 || columnCount-1 <= column {
				continue
			}

			cellIndex := row*(columnCount-1) + column
			b3Assert(cellIndex < (rowCount-1)*(columnCount-1), "cellIndex in range")
			if shape.MaterialIndices[cellIndex] == HeightFieldHole {
				continue
			}

			var corners [4]Vec3
			b3GetHeightFieldCellCorners(shape, row, column, &corners)
			point11 := corners[0]
			point12 := corners[1]
			point21 := corners[2]
			point22 := corners[3]

			if b3TestBoundsTriangleOverlap(boundsCenter, boundsExtent, point11, point21, point12) {
				triangleVertices := [3]Vec3{point11, point21, point12}
				input.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
				cache.Count = 0

				output := ShapeDistance(&input, &cache, nil)
				if output.Distance < tolerance {
					return true
				}
			}

			if b3TestBoundsTriangleOverlap(boundsCenter, boundsExtent, point21, point22, point12) {
				triangleVertices := [3]Vec3{point22, point12, point21}
				input.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
				cache.Count = 0

				output := ShapeDistance(&input, &cache, nil)
				if output.Distance < tolerance {
					return true
				}
			}
		}
	}

	return false
}

// QueryHeightField queries a height field for triangles overlapping a bounding box in local space.
func QueryHeightField(heightField *HeightFieldData, bounds AABB, fcn MeshQueryFcn, context any) {
	scale := heightField.Scale

	minRow := int(math.Floor(float64(bounds.LowerBound.Z / scale.Z)))
	maxRow := int(math.Floor(float64(bounds.UpperBound.Z / scale.Z)))
	minCol := int(math.Floor(float64(bounds.LowerBound.X / scale.X)))
	maxCol := int(math.Floor(float64(bounds.UpperBound.X / scale.X)))

	rowCount := int(heightField.RowCount)
	columnCount := int(heightField.ColumnCount)

	for row := minRow; row <= maxRow; row++ {
		if row < 0 || rowCount-1 <= row {
			continue
		}

		for column := minCol; column <= maxCol; column++ {
			if column < 0 || columnCount-1 <= column {
				continue
			}

			cellIndex := row*(columnCount-1) + column
			b3Assert(cellIndex < (rowCount-1)*(columnCount-1), "cellIndex in range")
			if heightField.MaterialIndices[cellIndex] == HeightFieldHole {
				continue
			}

			var corners [4]Vec3
			b3GetHeightFieldCellCorners(heightField, row, column, &corners)
			point11 := corners[0]
			point12 := corners[1]
			point21 := corners[2]
			point22 := corners[3]

			cellBound := AABB{
				LowerBound: Min(Min(point11, point12), Min(point21, point22)),
				UpperBound: Max(Max(point11, point12), Max(point21, point22)),
			}

			if AABBOverlaps(bounds, cellBound) {
				quadIndex := row*(columnCount-1) + column
				triangleIndex := 2 * quadIndex

				if heightField.Clockwise != 0 {
					fcn(point11, point12, point21, triangleIndex, context)
					fcn(point22, point21, point12, triangleIndex+1, context)
				} else {
					fcn(point11, point21, point12, triangleIndex, context)
					fcn(point22, point12, point21, triangleIndex+1, context)
				}
			}
		}
	}
}

func b3CollideMoverAndHeightField(planes []PlaneResult, shape *HeightFieldData, mover *Capsule) int {
	capacity := len(planes)
	if capacity == 0 {
		return 0
	}

	moverPoints := [2]Vec3{mover.Center1, mover.Center2}
	distanceInput := DistanceInput{
		ProxyB:    ShapeProxy{Points: moverPoints[:], Radius: 0.0},
		Transform: TransformIdentity,
		UseRadii:  false,
	}

	var cache SimplexCache

	radius := mover.Radius
	center := Lerp(mover.Center1, mover.Center2, 0.5)
	r := b3SplatV(radius)
	boundsMin := b3SubV(b3MinV(mover.Center1, mover.Center2), r)
	boundsMax := b3AddV(b3MaxV(mover.Center1, mover.Center2), r)
	boundsCenter := b3MulV(b3HalfVConst, b3AddV(boundsMin, boundsMax))
	boundsExtent := b3SubV(boundsMax, boundsCenter)

	scale := shape.Scale
	minRow := int(math.Floor(float64(boundsMin.Z / scale.Z)))
	maxRow := int(math.Floor(float64(boundsMax.Z / scale.Z)))
	minCol := int(math.Floor(float64(boundsMin.X / scale.X)))
	maxCol := int(math.Floor(float64(boundsMax.X / scale.X)))

	clockWise := shape.Clockwise != 0
	rowCount := int(shape.RowCount)
	columnCount := int(shape.ColumnCount)

	planeCount := 0
	for row := minRow; row <= maxRow; row++ {
		if row < 0 || rowCount-1 <= row {
			continue
		}

		for column := minCol; column <= maxCol; column++ {
			if column < 0 || columnCount-1 <= column {
				continue
			}

			cellIndex := row*(columnCount-1) + column
			b3Assert(cellIndex < (rowCount-1)*(columnCount-1), "cellIndex in range")
			material := shape.MaterialIndices[cellIndex]
			if material == HeightFieldHole {
				continue
			}

			var corners [4]Vec3
			b3GetHeightFieldCellCorners(shape, row, column, &corners)
			point11 := corners[0]
			point12 := corners[1]
			point21 := corners[2]
			point22 := corners[3]

			if clockWise {
				point12, point21 = point21, point12
			}

			if b3TestBoundsTriangleOverlap(boundsCenter, boundsExtent, point11, point21, point12) {
				if b3SignedVolume(point11, point21, point12, center) >= 0.0 {
					triangleVertices := [3]Vec3{point11, point21, point12}
					distanceInput.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
					cache.Count = 0

					distanceOutput := ShapeDistance(&distanceInput, &cache, nil)
					if distanceOutput.Distance == 0.0 {
						// deep overlap
					} else if distanceOutput.Distance <= mover.Radius {
						triangleIndex := 2 * cellIndex
						plane := Plane{Normal: distanceOutput.Normal, Offset: mover.Radius - distanceOutput.Distance}
						planes[planeCount] = PlaneResult{
							Plane:         plane,
							Point:         distanceOutput.PointA,
							TriangleIndex: triangleIndex,
							ChildIndex:    0,
							MaterialIndex: int(material),
						}
						planeCount++
						if planeCount == capacity {
							return planeCount
						}
					}
				}
			}

			if b3TestBoundsTriangleOverlap(boundsCenter, boundsExtent, point21, point22, point12) {
				if b3SignedVolume(point22, point12, point21, center) >= 0.0 {
					triangleVertices := [3]Vec3{point22, point12, point21}
					distanceInput.ProxyA = ShapeProxy{Points: triangleVertices[:], Radius: 0.0}
					cache.Count = 0

					distanceOutput := ShapeDistance(&distanceInput, &cache, nil)
					if distanceOutput.Distance == 0.0 {
						// deep overlap
					} else if distanceOutput.Distance <= mover.Radius {
						triangleIndex := 2*cellIndex + 1
						plane := Plane{Normal: distanceOutput.Normal, Offset: mover.Radius - distanceOutput.Distance}
						planes[planeCount] = PlaneResult{
							Plane:         plane,
							Point:         distanceOutput.PointA,
							TriangleIndex: triangleIndex,
							ChildIndex:    0,
							MaterialIndex: int(material),
						}
						planeCount++
						if planeCount == capacity {
							return planeCount
						}
					}
				}
			}
		}
	}

	return planeCount
}

func b3HeightFieldTimeOfImpact(heightField *HeightFieldData, proxyB ShapeProxy, localCentroidB Vec3, fallbackRadius float32, isSensor bool, sweepA, sweepB Sweep, localBounds AABB, maxFraction float32) TOIOutput {
	xfA := Transform{
		P: Sub(sweepA.C1, RotateVector(sweepA.Q1, sweepA.LocalCenter)),
		Q: sweepA.Q1,
	}
	xfB1 := Transform{
		P: Sub(sweepB.C1, RotateVector(sweepB.Q1, sweepB.LocalCenter)),
		Q: sweepB.Q1,
	}
	xfB2 := Transform{
		P: Sub(sweepB.C2, RotateVector(sweepB.Q2, sweepB.LocalCenter)),
		Q: sweepB.Q2,
	}

	ctx := b3MeshImpactContext{
		toiInput: TOIInput{
			ProxyB:      proxyB,
			SweepA:      sweepA,
			SweepB:      sweepB,
			MaxFraction: maxFraction,
		},
		localCentroidB:      localCentroidB,
		meshLocalCentroidB1: InvTransformPoint(xfA, TransformPoint(xfB1, localCentroidB)),
		meshLocalCentroidB2: InvTransformPoint(xfA, TransformPoint(xfB2, localCentroidB)),
		fallbackRadius:      fallbackRadius,
		isSensor:            isSensor,
	}

	QueryHeightField(heightField, localBounds, b3MeshTimeOfImpactCallback, &ctx)
	return ctx.toiOutput
}

// CreateGrid creates a flat grid as a height field.
func CreateGrid(rowCount, columnCount int, scale Vec3, makeHoles bool) *HeightFieldData {
	heightCount := rowCount * columnCount
	heights := make([]float32, heightCount)

	cellCount := (rowCount - 1) * (columnCount - 1)
	materialIndices := make([]uint8, cellCount)

	for i := 0; i < rowCount-1; i++ {
		for j := 0; j < columnCount-1; j++ {
			k := i*(columnCount-1) + j
			if makeHoles && k > 0 && k%16 == 0 {
				materialIndices[k] = HeightFieldHole
			} else {
				materialIndices[k] = 0
			}
		}
	}

	data := HeightFieldDef{
		Heights:             heights,
		MaterialIndices:     materialIndices,
		Scale:               scale,
		CountX:              columnCount,
		CountZ:              rowCount,
		GlobalMinimumHeight: -256.0,
		GlobalMaximumHeight: 256.0,
		ClockwiseWinding:    false,
	}

	return CreateHeightField(&data)
}

// CreateWave creates a sinusoidal wave grid as a height field.
func CreateWave(rowCount, columnCount int, scale Vec3, rowFrequency, columnFrequency float32, makeHoles bool) *HeightFieldData {
	heightCount := rowCount * columnCount
	heights := make([]float32, heightCount)

	omegaZ := 2.0 * PI * rowFrequency
	omegaX := 2.0 * PI * columnFrequency

	for i := 0; i < rowCount; i++ {
		cs := ComputeCosSin(omegaZ * float32(i))
		rowHeight := cs.Sine

		for j := 0; j < columnCount; j++ {
			k := i*columnCount + j
			cs = ComputeCosSin(omegaX * float32(j))
			columnHeight := cs.Sine
			heights[k] = rowHeight * columnHeight
		}
	}

	cellCount := (rowCount - 1) * (columnCount - 1)
	materialIndices := make([]uint8, cellCount)

	for i := 0; i < rowCount-1; i++ {
		for j := 0; j < columnCount-1; j++ {
			k := i*(columnCount-1) + j
			if makeHoles && k > 0 && k%16 == 0 {
				materialIndices[k] = HeightFieldHole
			} else {
				materialIndices[k] = 0
			}
		}
	}

	data := HeightFieldDef{
		Heights:             heights,
		MaterialIndices:     materialIndices,
		Scale:               scale,
		CountX:              columnCount,
		CountZ:              rowCount,
		GlobalMinimumHeight: -256.0,
		GlobalMaximumHeight: 256.0,
		ClockwiseWinding:    false,
	}

	return CreateHeightField(&data)
}

// DestroyHeightField releases tracked memory for a height field.
func DestroyHeightField(heightField *HeightFieldData) {
	if heightField == nil {
		return
	}
	b3TrackFree(int64(heightField.ByteCount))
}

// DumpHeightData saves input height field definition data to a text file.
func DumpHeightData(data *HeightFieldDef, fileName string) {
	file, err := os.Create(fileName)
	if err != nil {
		return
	}
	defer file.Close()

	w := bufio.NewWriter(file)
	cw := 0
	if data.ClockwiseWinding {
		cw = 1
	}

	fmt.Fprintf(w, "%d %d\n", data.CountX, data.CountZ)
	fmt.Fprintf(w, "%.9f %.9f %.9f\n", data.Scale.X, data.Scale.Y, data.Scale.Z)
	fmt.Fprintf(w, "%.9f %.9f\n", data.GlobalMinimumHeight, data.GlobalMaximumHeight)
	fmt.Fprintf(w, "%d\n", cw)

	heightCount := data.CountX * data.CountZ
	for i := 0; i < heightCount; i++ {
		fmt.Fprintf(w, "%.9f\n", data.Heights[i])
	}

	materialCount := (data.CountX - 1) * (data.CountZ - 1)
	for i := 0; i < materialCount; i++ {
		fmt.Fprintf(w, "%d\n", data.MaterialIndices[i])
	}

	w.Flush()
}

// LoadHeightField creates a height field by loading previously saved height data.
func LoadHeightField(fileName string) *HeightFieldData {
	file, err := os.Open(fileName)
	if err != nil {
		return nil
	}
	defer file.Close()

	r := bufio.NewReader(file)
	var data HeightFieldDef

	if n, err := fmt.Fscan(r, &data.CountX, &data.CountZ); err != nil || n != 2 {
		return nil
	}
	if n, err := fmt.Fscan(r, &data.Scale.X, &data.Scale.Y, &data.Scale.Z); err != nil || n != 3 {
		return nil
	}
	if n, err := fmt.Fscan(r, &data.GlobalMinimumHeight, &data.GlobalMaximumHeight); err != nil || n != 2 {
		return nil
	}

	var clockwise int
	if n, err := fmt.Fscan(r, &clockwise); err != nil || n != 1 {
		return nil
	}
	data.ClockwiseWinding = clockwise != 0

	heightCount := data.CountX * data.CountZ
	data.Heights = make([]float32, heightCount)
	for i := 0; i < heightCount; i++ {
		if n, err := fmt.Fscan(r, &data.Heights[i]); err != nil || n != 1 {
			return nil
		}
	}

	materialCount := (data.CountX - 1) * (data.CountZ - 1)
	data.MaterialIndices = make([]uint8, materialCount)
	for i := 0; i < materialCount; i++ {
		var materialIndex int
		if n, err := fmt.Fscan(r, &materialIndex); err != nil || n != 1 {
			return nil
		}
		data.MaterialIndices[i] = uint8(materialIndex)
	}

	return CreateHeightField(&data)
}
