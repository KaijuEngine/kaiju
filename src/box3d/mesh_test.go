// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"math"
	"testing"
)

// ============================================================================
// Shared ghost collisions harness (ported 1:1 from shared/ghost_collisions.h/.c)
// ============================================================================

const (
	ghostRailHeight     float32 = 0.35
	ghostRailThickness  float32 = 0.08
	ghostBeamSpeed      float32 = 8.0
	ghostPeelPresetCnt          = 4
	ghostMaxProfilePts          = 128
	ghostHalfLength     float32 = 20.0
	ghostHalfWidth      float32 = 3.0
	ghostStartX         float32 = -16.0
	ghostRailHalfLength float32 = 0.5 * ghostHalfLength
	ghostRailHalfWidth  float32 = 2.0 * ghostHalfWidth
	ghostRailStartX     float32 = -5.3
	ghostChamferWidth   float32 = 0.05
	ghostChamferDrop    float32 = ghostChamferWidth / 1.5
	ghostRailSkirt      float32 = 0.4
	ghostBeamCount              = 20
	ghostBeamStartX     float32 = -8.0
	ghostBeamPitch      float32 = 0.75
	ghostBeamWidth      float32 = 0.4
	ghostBeamPitDepth   float32 = 0.8
)

type ghostScene int

const (
	ghostFlat ghostScene = iota
	ghostConcave
	ghostCliff
	ghostCrest
	ghostBumps
	ghostInternal
	ghostChamfer
	ghostRail
	ghostBeams
	ghostSceneCount
)

type ghostBody int

const (
	ghostBox ghostBody = iota
	ghostHCapsule
	ghostVCapsule
	ghostSphere
	ghostCylinder
	ghostBodyCount
)

type peelPreset struct {
	columnCount int
	scaleX      float32
	startZ      float32
}

var sPeelPresets = [ghostPeelPresetCnt]peelPreset{
	{4, 0.1, -55.0},
	{4, 0.1, -54.0},
	{4, 0.01, -55.0},
	{16, 0.01, -54.0},
}

type ghostSettings struct {
	scene         ghostScene
	body          ghostBody
	peelPreset    int
	mirror        bool
	heightField   bool
	cellSize      float32
	speed         float32
	yaw           float32
	friction      float32
	fixedRotation bool
	speculative   bool
}

func getDefaultGhostSettings() ghostSettings {
	return ghostSettings{
		scene:       ghostFlat,
		body:        ghostBox,
		peelPreset:  0,
		mirror:      false,
		heightField: false,
		cellSize:    0.25,
		speed:       6.0,
		yaw:         0.0,
		friction:    0.0,
		speculative: true,
	}
}

type ghostReport struct {
	point      Pos
	normal     Vec3
	separation float32
	impulse    float32
}

type ghostCollisionsData struct {
	settings         ghostSettings
	profile          [ghostMaxProfilePts]Vec2
	profileCount     int
	halfLength       float32
	halfWidth        float32
	meshes           [2]*MeshData
	meshCount        int
	heightFields     [2]*HeightFieldData
	heightBodyIds    [2]BodyId
	heightFieldCount int
	cylinder         *HullData
	peelCylinder     *HullData
	groundId         BodyId
	bodyId           BodyId
	shapeId          ShapeId
	contactBounds    AABB
	runSteps         int
	runCount         int
	runGhostCount    int
	ghostCount       int
}

type ghostMeshBuilder struct {
	vertices []Vec3
	indices  []int32
}

func ghostAddGrid(builder *ghostMeshBuilder, points []Vec2, halfWidth float32, zCount int, alternate, mirror bool) {
	pointCount := len(points)
	sign := float32(1.0)
	if mirror {
		sign = -1.0
	}
	stride := zCount + 1
	base := len(builder.vertices)

	for i := 0; i < pointCount; i++ {
		for j := 0; j <= zCount; j++ {
			z := -halfWidth + 2.0*halfWidth*float32(j)/float32(zCount)
			builder.vertices = append(builder.vertices, Vec3{X: sign * points[i].X, Y: points[i].Y, Z: z})
		}
	}

	for i := 0; i+1 < pointCount; i++ {
		for j := 0; j < zCount; j++ {
			a := int32(base + i*stride + j)
			b := a + 1
			c := a + int32(stride) + 1
			d := a + int32(stride)

			corners := [6]int32{a, b, c, c, d, a}
			if alternate && ((i+j)&1) != 0 {
				corners = [6]int32{a, b, d, b, c, d}
			}

			for k := 0; k < 6; k += 3 {
				builder.indices = append(builder.indices, corners[k])
				if mirror {
					builder.indices = append(builder.indices, corners[k+2], corners[k+1])
				} else {
					builder.indices = append(builder.indices, corners[k+1], corners[k+2])
				}
			}
		}
	}
}

func ghostAddStrip(builder *ghostMeshBuilder, profile []Vec2, cellSize, zCell float32, mirror bool) {
	count := len(profile)
	points := make([]Vec2, 0, 256)
	points = append(points, profile[0])
	for k := 0; k+1 < count; k++ {
		a := profile[k]
		b := profile[k+1]
		length := float32(math.Sqrt(float64((b.X-a.X)*(b.X-a.X) + (b.Y-a.Y)*(b.Y-a.Y))))
		n := MaxInt(1, int(math.Ceil(float64(length/cellSize-0.01))))
		for s := 1; s <= n; s++ {
			t := float32(s) / float32(n)
			points = append(points, Vec2{X: a.X + t*(b.X-a.X), Y: a.Y + t*(b.Y-a.Y)})
		}
	}

	zCount := MaxInt(1, int(math.Ceil(float64(2.0*ghostHalfWidth/zCell-0.01))))
	ghostAddGrid(builder, points, ghostHalfWidth, zCount, true, mirror)
}

func ghostAddRail(builder *ghostMeshBuilder, section []Vec2, halfLength, cellSize float32, mirror bool) {
	count := len(section)
	sign := float32(1.0)
	if mirror {
		sign = -1.0
	}
	xCount := MaxInt(1, int(math.Ceil(float64(2.0*halfLength/cellSize-0.01))))
	stride := xCount + 1

	pointCount := 1
	for k := 0; k+1 < count; k++ {
		dz := section[k+1].X - section[k].X
		dy := section[k+1].Y - section[k].Y
		pointCount += MaxInt(1, int(math.Ceil(math.Sqrt(float64(dz*dz+dy*dy))/float64(cellSize)-0.01)))
	}

	builder.vertices = builder.vertices[:0]
	for k := 0; k < count; k++ {
		n := 1
		if k+1 < count {
			dz := section[k+1].X - section[k].X
			dy := section[k+1].Y - section[k].Y
			n = MaxInt(1, int(math.Ceil(math.Sqrt(float64(dz*dz+dy*dy))/float64(cellSize)-0.01)))
		}

		last := 1
		if k+1 < count {
			last = n
		}
		for s := 0; s < last; s++ {
			var t float32
			if k+1 < count {
				t = float32(s) / float32(n)
			}
			a := section[k]
			b := a
			if k+1 < count {
				b = section[k+1]
			}
			z := a.X + t*(b.X-a.X)
			y := a.Y + t*(b.Y-a.Y)
			for j := 0; j <= xCount; j++ {
				x := -halfLength + 2.0*halfLength*float32(j)/float32(xCount)
				builder.vertices = append(builder.vertices, Vec3{X: sign * x, Y: y, Z: z})
			}
		}
	}

	builder.indices = builder.indices[:0]
	for i := 0; i+1 < pointCount; i++ {
		for j := 0; j < xCount; j++ {
			a := int32(i*stride + j)
			b := a + 1
			c := a + int32(stride) + 1
			d := a + int32(stride)

			corners := [6]int32{a, d, c, c, b, a}
			if ((i + j) & 1) != 0 {
				corners = [6]int32{a, d, b, d, c, b}
			}

			for k := 0; k < 6; k += 3 {
				builder.indices = append(builder.indices, corners[k])
				if mirror {
					builder.indices = append(builder.indices, corners[k+2], corners[k+1])
				} else {
					builder.indices = append(builder.indices, corners[k+1], corners[k+2])
				}
			}
		}
	}
}

func ghostEvaluateRail(z, cellZ float32) float32 {
	if z < -0.5*cellZ {
		return 0.0
	}
	if z < 0.5*cellZ {
		return ghostRailHeight
	}
	return -ghostRailSkirt
}

func ghostAddMesh(data *ghostCollisionsData, builder *ghostMeshBuilder, frictionless bool) {
	meshDef := MeshDef{
		Vertices:      builder.vertices,
		Indices:       builder.indices,
		WeldVertices:  true,
		WeldTolerance: 0.001,
		IdentifyEdges: true,
	}

	mesh := CreateMesh(&meshDef, nil)
	data.meshes[data.meshCount] = mesh
	data.meshCount++

	scale := Vec3One
	if data.settings.mirror {
		scale = Vec3{X: -1.0, Y: 1.0, Z: 1.0}
	}
	shapeDef := DefaultShapeDef()
	if frictionless {
		shapeDef.BaseMaterial.Friction = 0.0
	}
	CreateMeshShape(data.groundId, &shapeDef, mesh, scale)

	builder.vertices = builder.vertices[:0]
	builder.indices = builder.indices[:0]
}

func destroyGhostGroundData(data *ghostCollisionsData) {
	for i := 0; i < data.meshCount; i++ {
		DestroyMesh(data.meshes[i])
		data.meshes[i] = nil
	}
	data.meshCount = 0

	for i := 0; i < data.heightFieldCount; i++ {
		DestroyHeightField(data.heightFields[i])
		data.heightFields[i] = nil
	}
	data.heightFieldCount = 0
}

func ghostPushProfile(data *ghostCollisionsData, x, y float32) {
	if data.profileCount < ghostMaxProfilePts {
		data.profile[data.profileCount] = Vec2{X: x, Y: y}
		data.profileCount++
	}
}

func ghostEvaluateProfile(data *ghostCollisionsData, x float32) float32 {
	profile := data.profile[:data.profileCount]
	for k := 0; k+1 < len(profile); k++ {
		if x <= profile[k+1].X {
			dx := profile[k+1].X - profile[k].X
			t := float32(1.0)
			if dx > 0.0 {
				t = ClampFloat((x-profile[k].X)/dx, 0.0, 1.0)
			}
			return profile[k].Y + t*(profile[k+1].Y-profile[k].Y)
		}
	}
	return profile[len(profile)-1].Y
}

func ghostGetCellCount(length, cellSize float32) int {
	return MaxInt(1, int(math.Ceil(float64(length/cellSize-0.01))))
}

func ghostAddHeightField(worldId WorldId, data *ghostCollisionsData, x0, x1 float32, cellCountX int, halfWidth float32, cellCountZ int, frictionless bool) {
	minHeight := fltMax
	maxHeight := -fltMax
	for k := 0; k < data.profileCount; k++ {
		minHeight = MinFloat(minHeight, data.profile[k].Y)
		maxHeight = MaxFloat(maxHeight, data.profile[k].Y)
	}

	mirror := data.settings.mirror
	countX := cellCountX + 1
	countZ := cellCountZ + 1
	cellX := (x1 - x0) / float32(cellCountX)
	cellZ := 2.0 * halfWidth / float32(cellCountZ)

	rail := data.settings.scene == ghostRail
	heights := make([]float32, countX*countZ)
	for row := 0; row < countZ; row++ {
		var z float32
		if mirror {
			z = halfWidth - cellZ*float32(row)
		} else {
			z = -halfWidth + cellZ*float32(row)
		}
		for column := 0; column < countX; column++ {
			var x float32
			if mirror {
				x = x1 - cellX*float32(column)
			} else {
				x = x0 + cellX*float32(column)
			}
			if rail {
				heights[row*countX+column] = ghostEvaluateRail(z, cellZ)
			} else {
				heights[row*countX+column] = ghostEvaluateProfile(data, x)
			}
		}
	}

	def := HeightFieldDef{
		Heights:             heights,
		Scale:               Vec3{X: cellX, Y: 1.0, Z: cellZ},
		CountX:              countX,
		CountZ:              countZ,
		GlobalMinimumHeight: minHeight,
		GlobalMaximumHeight: maxHeight,
	}
	heightField := CreateHeightField(&def)

	bodyDef := DefaultBodyDef()
	if mirror {
		bodyDef.Position = Pos{X: x1, Y: 0.0, Z: halfWidth}
		bodyDef.Rotation = Quat{V: Vec3{X: 0.0, Y: 1.0, Z: 0.0}, S: 0.0}
	} else {
		bodyDef.Position = Pos{X: x0, Y: 0.0, Z: -halfWidth}
	}

	bodyId := CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	if frictionless {
		shapeDef.BaseMaterial.Friction = 0.0
	}
	CreateHeightFieldShape(bodyId, &shapeDef, heightField)

	data.heightFields[data.heightFieldCount] = heightField
	data.heightBodyIds[data.heightFieldCount] = bodyId
	data.heightFieldCount++
}

func createGhostGround(worldId WorldId, data *ghostCollisionsData) {
	if data.groundId.IsNonNull() {
		DestroyBody(data.groundId)
	}

	for i := 0; i < data.heightFieldCount; i++ {
		DestroyBody(data.heightBodyIds[i])
	}

	destroyGhostGroundData(data)

	bodyDef := DefaultBodyDef()
	data.groundId = CreateBody(worldId, &bodyDef)

	settings := &data.settings
	rail := settings.scene == ghostRail
	h := ghostHalfLength
	if rail {
		h = ghostRailHalfLength
	}
	data.profileCount = 0
	data.halfLength = h
	data.halfWidth = ghostHalfWidth
	if rail {
		data.halfWidth = ghostRailHalfWidth
	}

	switch settings.scene {
	case ghostConcave:
		slope := float64(8.0 * PI / 180.0)
		ghostPushProfile(data, -h, h*float32(math.Tan(slope)))
		ghostPushProfile(data, 0.0, 0.0)
		ghostPushProfile(data, h, 0.0)

	case ghostCliff:
		ghostPushProfile(data, -h, 3.0)
		ghostPushProfile(data, 0.0, 3.0)
		if settings.heightField {
			ghostPushProfile(data, settings.cellSize, 0.0)
		} else {
			ghostPushProfile(data, 0.0, 0.0)
		}
		ghostPushProfile(data, h, 0.0)

	case ghostCrest:
		ghostPushProfile(data, -h, 0.0)
		ghostPushProfile(data, -10.0, 0.0)
		ghostPushProfile(data, 0.0, 1.0)
		ghostPushProfile(data, 10.0, 0.0)
		ghostPushProfile(data, h, 0.0)

	case ghostBumps:
		for i := 0; i <= 80; i++ {
			x := -h + 0.5*float32(i)
			y := float32(0.0)
			if x >= -10.0 {
				y = 0.05 * (1.0 - float32(math.Cos(float64(PI*x))))
			}
			ghostPushProfile(data, x, y)
		}

	case ghostInternal:
		for i := 31; i >= 0; i-- {
			ghostPushProfile(data, 62.0-4.0*float32(i), 1.0+0.1*float32(math.Pow(1.25, float64(i))))
		}

	case ghostChamfer:
		ghostPushProfile(data, -h, 0.0)
		for i := 0; i < 30; i++ {
			x := -8.0 + float32(i)
			ghostPushProfile(data, x, 0.0)
			ghostPushProfile(data, x+ghostChamferWidth, -ghostChamferDrop)
			ghostPushProfile(data, x+2.0*ghostChamferWidth, -ghostChamferDrop)
			ghostPushProfile(data, x+3.0*ghostChamferWidth, 0.0)
		}
		ghostPushProfile(data, h, 0.0)

	case ghostRail:
		ghostPushProfile(data, -data.halfWidth, 0.0)
		ghostPushProfile(data, 0.0, 0.0)
		ghostPushProfile(data, 0.0, ghostRailHeight)
		ghostPushProfile(data, ghostRailThickness, ghostRailHeight)
		ghostPushProfile(data, ghostRailThickness, -ghostRailSkirt)

	case ghostBeams:
		wallRun := float32(0.0)
		if settings.heightField {
			wallRun = ghostChamferWidth
		}
		ghostPushProfile(data, -h, 0.0)
		for i := 0; i+1 < ghostBeamCount; i++ {
			pitLeft := ghostBeamStartX + ghostBeamPitch*float32(i) + ghostBeamWidth
			pitRight := ghostBeamStartX + ghostBeamPitch*float32(i+1)
			ghostPushProfile(data, pitLeft-ghostChamferWidth, 0.0)
			ghostPushProfile(data, pitLeft, -ghostChamferDrop)
			ghostPushProfile(data, pitLeft+wallRun, -ghostBeamPitDepth)
			ghostPushProfile(data, pitRight-wallRun, -ghostBeamPitDepth)
			ghostPushProfile(data, pitRight, -ghostChamferDrop)
			ghostPushProfile(data, pitRight+ghostChamferWidth, 0.0)
		}
		ghostPushProfile(data, h, 0.0)

	default:
		ghostPushProfile(data, -h, 0.0)
		ghostPushProfile(data, h, 0.0)
	}

	var builder ghostMeshBuilder
	cellSize := settings.cellSize
	mirror := settings.mirror
	groundHalfWidth := data.halfWidth
	cellCountZ := ghostGetCellCount(2.0*groundHalfWidth, cellSize)

	if settings.heightField {
		if settings.scene == ghostInternal {
			preset := sPeelPresets[settings.peelPreset]
			zCount := preset.columnCount - 1
			data.halfWidth = 20.0 * preset.scaleX * float32(zCount)
			x0 := data.profile[0].X
			x1 := data.profile[data.profileCount-1].X
			ghostAddHeightField(worldId, data, x0, x1, data.profileCount-1, data.halfWidth, zCount, true)

			box := MakeOffsetBoxHull(140.0, 1.0, 30.0, Vec3{X: 65.0, Y: -1.0, Z: 0.0})
			shapeDef := DefaultShapeDef()
			CreateHullShape(data.groundId, &shapeDef, &box.Base)
		} else if settings.scene == ghostChamfer || settings.scene == ghostBeams {
			ghostAddHeightField(worldId, data, -h, h, ghostGetCellCount(2.0*h, ghostChamferWidth), groundHalfWidth, cellCountZ, false)
		} else {
			ghostAddHeightField(worldId, data, -h, h, ghostGetCellCount(2.0*h, cellSize), groundHalfWidth, cellCountZ, false)
		}
	} else if settings.scene == ghostRail {
		ghostAddRail(&builder, data.profile[:data.profileCount], h, cellSize, mirror)
		ghostAddMesh(data, &builder, false)
	} else if settings.scene == ghostInternal {
		preset := sPeelPresets[settings.peelPreset]
		zCount := preset.columnCount - 1
		halfWidth := 20.0 * preset.scaleX * float32(zCount)
		ghostAddGrid(&builder, data.profile[:data.profileCount], halfWidth, zCount, false, mirror)
		data.halfWidth = halfWidth
		ghostAddMesh(data, &builder, true)

		box := MakeOffsetBoxHull(140.0, 1.0, 30.0, Vec3{X: 65.0, Y: -1.0, Z: 0.0})
		shapeDef := DefaultShapeDef()
		CreateHullShape(data.groundId, &shapeDef, &box.Base)
	} else {
		ghostAddStrip(&builder, data.profile[:data.profileCount], cellSize, cellSize, mirror)
		ghostAddMesh(data, &builder, false)
	}
}

func launchGhostBody(worldId WorldId, data *ghostCollisionsData) {
	if data.bodyId.IsNonNull() {
		DestroyBody(data.bodyId)
	}

	settings := &data.settings

	peel := settings.scene == ghostInternal
	boxHalf := float32(0.2)
	capsuleRadius := float32(0.2)
	capsuleHalf := float32(0.4)
	sphereRadius := float32(0.25)
	if peel {
		boxHalf = 1.0
		capsuleRadius = 1.0
		capsuleHalf = 2.0
		sphereRadius = 1.0
	}

	bodyDef := DefaultBodyDef()
	bodyDef.Type = DynamicBody
	bodyDef.EnableContactRecycling = false
	yaw := MakeQuatFromAxisAngle(Vec3AxisY, settings.yaw*PI/180.0)

	if peel {
		bodyDef.Position = Pos{X: sPeelPresets[settings.peelPreset].startZ, Y: 80.0, Z: 0.0}
		bodyDef.Rotation = yaw
	} else if settings.scene == ghostRail {
		pitch := MakeQuatFromAxisAngle(Vec3AxisZ, 60.0*PI/180.0)
		bodyDef.Position = Pos{X: ghostRailStartX, Y: ghostRailHeight + 0.45, Z: -0.15}
		bodyDef.Rotation = MulQuat(pitch, yaw)
		bodyDef.LinearVelocity = Vec3{X: settings.speed, Y: 0.0, Z: 0.0}
	} else {
		segment := 0
		for k := 0; k+1 < data.profileCount; k++ {
			if data.profile[k].X <= ghostStartX && ghostStartX < data.profile[k+1].X {
				segment = k
				break
			}
		}

		a := data.profile[segment]
		b := data.profile[segment+1]
		length := float32(math.Sqrt(float64((b.X-a.X)*(b.X-a.X) + (b.Y-a.Y)*(b.Y-a.Y))))
		d := Vec2{X: (b.X - a.X) / length, Y: (b.Y - a.Y) / length}
		n := Vec2{X: -d.Y, Y: d.X}
		y := a.Y + (ghostStartX-a.X)*d.Y/d.X

		lift := boxHalf
		if settings.body == ghostSphere {
			lift = sphereRadius
		} else if settings.body == ghostVCapsule {
			lift = capsuleHalf + capsuleRadius
		}
		lift += 0.01

		bodyDef.Position = Pos{X: ghostStartX + lift*n.X, Y: y + lift*n.Y, Z: 0.0}
		slope := MakeQuatFromAxisAngle(Vec3AxisZ, float32(math.Atan2(float64(d.Y), float64(d.X))))
		bodyDef.Rotation = MulQuat(slope, yaw)
		bodyDef.LinearVelocity = Vec3{X: settings.speed * d.X, Y: settings.speed * d.Y, Z: 0.0}
	}

	bodyDef.FixedRotation = settings.fixedRotation
	bodyDef.EnableSleep = false
	bodyDef.Name = "slider"
	data.bodyId = CreateBody(worldId, &bodyDef)

	shapeDef := DefaultShapeDef()
	shapeDef.BaseMaterial.Friction = settings.friction
	shapeDef.EnableSpeculativeContact = settings.speculative

	switch settings.body {
	case ghostBox:
		var box BoxHull
		if peel {
			box = MakeBoxHull(1.0, 1.0, 1.0)
		} else {
			box = MakeBoxHull(0.4, 0.2, 0.4)
		}
		data.shapeId = CreateHullShape(data.bodyId, &shapeDef, &box.Base)

	case ghostHCapsule:
		capsule := Capsule{Center1: Vec3{X: 0.0, Y: 0.0, Z: -capsuleHalf}, Center2: Vec3{X: 0.0, Y: 0.0, Z: capsuleHalf}, Radius: capsuleRadius}
		data.shapeId = CreateCapsuleShape(data.bodyId, &shapeDef, &capsule)

	case ghostVCapsule:
		capsule := Capsule{Center1: Vec3{X: 0.0, Y: -capsuleHalf, Z: 0.0}, Center2: Vec3{X: 0.0, Y: capsuleHalf, Z: 0.0}, Radius: capsuleRadius}
		data.shapeId = CreateCapsuleShape(data.bodyId, &shapeDef, &capsule)

	case ghostSphere:
		sphere := Sphere{Center: Vec3Zero, Radius: sphereRadius}
		data.shapeId = CreateSphereShape(data.bodyId, &shapeDef, &sphere)

	default:
		hull := data.cylinder
		if peel {
			hull = data.peelCylinder
		}
		data.shapeId = CreateHullShape(data.bodyId, &shapeDef, hull)
	}

	data.contactBounds = ShapeGetAABB(data.shapeId)
	data.runGhostCount = 0
	data.runSteps = 0
}

func createGhostCollisions(worldId WorldId, settings ghostSettings) ghostCollisionsData {
	var data ghostCollisionsData
	data.settings = settings
	data.cylinder = CreateCylinder(0.4, 0.4, -0.2, 16)
	data.peelCylinder = CreateCylinder(2.0, 1.0, -1.0, 16)

	createGhostGround(worldId, &data)
	launchGhostBody(worldId, &data)
	return data
}

func ghostSegmentAngle(data *ghostCollisionsData, k int) float32 {
	a := data.profile[k]
	b := data.profile[k+1]
	return float32(math.Atan2(float64(b.X-a.X), float64(a.Y-b.Y)))
}

func isGhostNormal(data *ghostCollisionsData, normal Vec3, xMin, xMax, zMin, zMax float32) bool {
	tolerance := 5.0 * PI / 180.0
	sinTolerance := float32(math.Sin(float64(tolerance)))
	if AbsFloat(normal.Z) > sinTolerance {
		const margin float32 = 0.05
		var atSide bool
		if normal.Z < 0.0 {
			atSide = zMin < -data.halfWidth+margin
		} else {
			atSide = zMax > data.halfWidth-margin
		}
		if !atSide {
			return true
		}
	}

	planarLength := float32(math.Sqrt(float64(normal.X*normal.X + normal.Y*normal.Y)))
	if planarLength < sinTolerance {
		return false
	}

	body := data.settings.body
	chamferScene := data.settings.scene == ghostChamfer || data.settings.scene == ghostBeams
	chamferHull := chamferScene && (body == ghostBox || body == ghostCylinder)

	lower := PI
	upper := -PI
	segmentCount := data.profileCount - 1
	for k := 0; k < segmentCount; k++ {
		x0 := MinFloat(data.profile[k].X, data.profile[k+1].X)
		x1 := MaxFloat(data.profile[k].X, data.profile[k+1].X)
		if x1 < xMin || xMax < x0 {
			continue
		}

		if chamferHull && (data.profile[k].Y < 0.0 || data.profile[k+1].Y < 0.0) {
			continue
		}

		angle := ghostSegmentAngle(data, k)
		lower = MinFloat(lower, angle)
		upper = MaxFloat(upper, angle)
	}

	angle := float32(math.Atan2(float64(normal.Y), float64(normal.X)))
	deviation := MaxFloat(lower-angle, angle-upper)
	if deviation <= 0.0 {
		return false
	}

	return deviation > 0.5*PI || planarLength*float32(math.Sin(float64(deviation))) > sinTolerance
}

func updateGhostCollisions(worldId WorldId, data *ghostCollisionsData, reports []ghostReport) int {
	center := BodyGetWorldCenter(data.bodyId)
	done := center.X > data.halfLength-1.0 || center.Y < -3.0
	if data.settings.scene == ghostInternal {
		done = center.X > 100.0 || center.Y < -3.0 || data.runSteps > 900
	}

	if done {
		data.runCount++
		launchGhostBody(worldId, data)
		center = BodyGetWorldCenter(data.bodyId)
	}

	data.runSteps++

	bounds := data.contactBounds
	xMin := bounds.LowerBound.X - 0.1
	xMax := bounds.UpperBound.X + 0.1
	data.contactBounds = ShapeGetAABB(data.shapeId)

	ghostCount := 0
	var contacts [8]ContactData
	contactCount := BodyGetContactData(data.bodyId, contacts[:])
	for i := 0; i < contactCount; i++ {
		bodyIsA := contacts[i].ShapeIdA == data.shapeId
		otherId := contacts[i].ShapeIdA
		if bodyIsA {
			otherId = contacts[i].ShapeIdB
		}
		otherType := ShapeGetType(otherId)
		if otherType != MeshShape && otherType != HeightShape {
			continue
		}

		for j := 0; j < len(contacts[i].Manifolds); j++ {
			manifold := &contacts[i].Manifolds[j]

			var impulse float32
			for k := 0; k < manifold.PointCount; k++ {
				impulse += manifold.Points[k].TotalNormalImpulse
			}

			if manifold.PointCount == 0 || impulse <= 0.0 {
				continue
			}

			zMin := fltMax
			zMax := -fltMax
			for k := 0; k < manifold.PointCount; k++ {
				anchor := manifold.Points[k].AnchorB
				if bodyIsA {
					anchor = manifold.Points[k].AnchorA
				}
				z := center.Z + anchor.Z
				zMin = MinFloat(zMin, z)
				zMax = MaxFloat(zMax, z)
			}

			normal := manifold.Normal
			if bodyIsA {
				normal = Neg(manifold.Normal)
			}
			if data.settings.scene == ghostRail {
				if AbsFloat(normal.X) <= float32(math.Sin(float64(5.0*PI/180.0))) {
					continue
				}
			} else if !isGhostNormal(data, normal, xMin, xMax, zMin, zMax) {
				continue
			}

			if ghostCount < len(reports) {
				anchor := manifold.Points[0].AnchorB
				if bodyIsA {
					anchor = manifold.Points[0].AnchorA
				}
				reports[ghostCount] = ghostReport{
					point:      OffsetPos(center, anchor),
					normal:     normal,
					separation: manifold.Points[0].Separation,
					impulse:    impulse,
				}
			}

			ghostCount++
		}
	}

	data.runGhostCount += ghostCount
	data.ghostCount += ghostCount
	return ghostCount
}

func destroyGhostCollisions(data *ghostCollisionsData) {
	destroyGhostGroundData(data)
	DestroyHull(data.cylinder)
	DestroyHull(data.peelCylinder)
	data.cylinder = nil
	data.peelCylinder = nil
}

// ============================================================================
// Shared ghost oracle harness (ported 1:1 from shared/ghost_oracle.h/.c)
// ============================================================================

type oracleScene int

const (
	oracleFlat oracleScene = iota
	oracleFan
	oracleCrest
	oracleValley
	oracleRidge
	oracleSaddleRidge
	oracleRail
	oracleWave
	oracleSceneCount
)

var gOracleSceneNames = [oracleSceneCount]string{
	"flat", "fan", "crest", "valley", "ridge", "saddle ridge", "rail", "wave",
}

const (
	oracleMaxTriangles = 256
	oracleMaxPoints    = 128
	oracleScanPoses    = 500
	oracleMaxVertices  = 256
	oracleMaxIndices   = 3 * 512
	oracleMaxManifolds = 128
)

type oracleVerdict int

const (
	oracleVerdictFace oracleVerdict = iota
	oracleVerdictFeature
	oracleVerdictShared
	oracleVerdictGhost
)

type oraclePair struct {
	triangleIndex int
	vertices      [3]Vec3
	faceNormal    Vec3
	meshPoint     Vec3
	hullPoint     Vec3
	normal        Vec3
	distance      float32
	owned         bool
	dominatedBy   int
}

type oracleReference struct {
	distance         float32
	closestMeshPoint Vec3
	closestHullPoint Vec3
	pairs            [oracleMaxTriangles]oraclePair
	pairCount        int
}

type oraclePoint struct {
	point         Vec3
	meshPoint     Vec3
	normal        Vec3
	separation    float32
	triangleIndex int
	verdict       oracleVerdict
}

type oracleResult struct {
	points     [oracleMaxPoints]oraclePoint
	pointCount int
	ghostCount int
	missed     bool
}

type oraclePose struct {
	box       BoxHull
	transform Transform
	reference oracleReference
	raw       oracleResult
	handled   oracleResult
}

type oracleScan struct {
	validCount    int
	rawGhostPoses int
	ghostPoses    int
	missedPoses   int
	firstGhost    int
	firstMissed   int
}

type oracleBuilder struct {
	vertices    [oracleMaxVertices]Vec3
	indices     [oracleMaxIndices]int32
	vertexCount int
	indexCount  int
}

func oracleAddVertex(builder *oracleBuilder, vertex Vec3) int {
	b3Assert(builder.vertexCount < oracleMaxVertices, "builder.vertexCount < oracleMaxVertices")
	if builder.vertexCount == oracleMaxVertices {
		return 0
	}
	builder.vertices[builder.vertexCount] = vertex
	idx := builder.vertexCount
	builder.vertexCount++
	return idx
}

func oracleAddTriangle(builder *oracleBuilder, a, b, c int, facing Vec3) {
	b3Assert(builder.indexCount+3 <= oracleMaxIndices, "builder.indexCount+3 <= oracleMaxIndices")
	if builder.indexCount+3 > oracleMaxIndices {
		return
	}
	va := builder.vertices[a]
	normal := Cross(Sub(builder.vertices[b], va), Sub(builder.vertices[c], va))
	if Dot(normal, facing) < 0.0 {
		b, c = c, b
	}
	builder.indices[builder.indexCount] = int32(a)
	builder.indices[builder.indexCount+1] = int32(b)
	builder.indices[builder.indexCount+2] = int32(c)
	builder.indexCount += 3
}

func oracleBuildGrid(builder *oracleBuilder, countX, countZ int, cellSize float32, height func(x, z float32) float32) {
	x0 := -0.5 * cellSize * float32(countX)
	z0 := -0.5 * cellSize * float32(countZ)
	base := builder.vertexCount
	for k := 0; k <= countZ; k++ {
		for i := 0; i <= countX; i++ {
			x := x0 + cellSize*float32(i)
			z := z0 + cellSize*float32(k)
			oracleAddVertex(builder, Vec3{X: x, Y: height(x, z), Z: z})
		}
	}

	stride := countX + 1
	for k := 0; k < countZ; k++ {
		for i := 0; i < countX; i++ {
			a := base + k*stride + i
			b := a + 1
			c := a + stride + 1
			d := a + stride
			if ((i + k) & 1) != 0 {
				oracleAddTriangle(builder, a, d, b, Vec3AxisY)
				oracleAddTriangle(builder, b, d, c, Vec3AxisY)
			} else {
				oracleAddTriangle(builder, a, d, c, Vec3AxisY)
				oracleAddTriangle(builder, a, c, b, Vec3AxisY)
			}
		}
	}
}

func oracleFlatHeight(_, _ float32) float32  { return 0.0 }
func oracleCrestHeight(x, _ float32) float32 { return -0.26795 * AbsFloat(x) }
func oracleValleyHeight(x, _ float32) float32 {
	return 0.26795 * AbsFloat(x)
}
func oracleRidgeHeight(x, _ float32) float32 { return -AbsFloat(x) }
func oracleWaveHeight(x, z float32) float32 {
	s1 := ComputeCosSin(2.3*x + 0.4).Sine
	c1 := ComputeCosSin(1.7 * z).Cosine
	s2 := ComputeCosSin(4.1*z - 1.3*x).Sine
	return 0.12*s1*c1 + 0.05*s2
}

func oracleBuildFan(builder *oracleBuilder) {
	center := oracleAddVertex(builder, Vec3Zero)
	for i := 0; i < 6; i++ {
		cs := ComputeCosSin((float32(i) + 0.5) * PI / 3.0)
		oracleAddVertex(builder, Vec3{X: 2.0 * cs.Cosine, Y: 0.0, Z: 2.0 * cs.Sine})
	}
	for i := 0; i < 6; i++ {
		oracleAddTriangle(builder, center, 1+i, 1+(i+1)%6, Vec3AxisY)
	}
}

func oracleBuildSaddleRidge(builder *oracleBuilder) {
	xs := [3]float32{-2.0, 0.0, 1.0}
	crests := [3]float32{-0.004, 0.0, 0.3}
	sides := [3]float32{-0.7, -0.7, -0.4}
	for i := 0; i < 3; i++ {
		oracleAddVertex(builder, Vec3{X: xs[i], Y: sides[i], Z: -1.0})
		oracleAddVertex(builder, Vec3{X: xs[i], Y: crests[i], Z: 0.0})
		oracleAddVertex(builder, Vec3{X: xs[i], Y: sides[i], Z: 1.0})
	}
	for i := 0; i < 2; i++ {
		for k := 0; k < 2; k++ {
			a := 3*i + k
			oracleAddTriangle(builder, a, a+1, a+3, Vec3AxisY)
			oracleAddTriangle(builder, a+3, a+1, a+4, Vec3AxisY)
		}
	}
}

func oracleBuildRail(builder *oracleBuilder) {
	sectionZ := [4]float32{0.0, 0.0, ghostRailThickness, ghostRailThickness}
	sectionY := [4]float32{0.0, ghostRailHeight, ghostRailHeight, 0.0}
	const columns = 5
	for row := 0; row < 4; row++ {
		for col := 0; col < columns; col++ {
			oracleAddVertex(builder, Vec3{X: -0.5 + 0.25*float32(col), Y: sectionY[row], Z: sectionZ[row]})
		}
	}

	facings := [3]Vec3{{X: 0.0, Y: 0.0, Z: -1.0}, Vec3AxisY, Vec3AxisZ}
	for row := 0; row < 3; row++ {
		for col := 0; col < columns-1; col++ {
			a := columns*row + col
			b := a + 1
			c := a + columns + 1
			d := a + columns
			if ((row + col) & 1) != 0 {
				oracleAddTriangle(builder, a, d, b, facings[row])
				oracleAddTriangle(builder, d, c, b, facings[row])
			} else {
				oracleAddTriangle(builder, a, d, c, facings[row])
				oracleAddTriangle(builder, c, b, a, facings[row])
			}
		}
	}
}

func createOracleMesh(scene oracleScene) *MeshData {
	var builder oracleBuilder
	switch scene {
	case oracleFlat:
		oracleBuildGrid(&builder, 6, 6, 0.5, oracleFlatHeight)
	case oracleFan:
		oracleBuildFan(&builder)
	case oracleCrest:
		oracleBuildGrid(&builder, 8, 4, 0.5, oracleCrestHeight)
	case oracleValley:
		oracleBuildGrid(&builder, 8, 4, 0.5, oracleValleyHeight)
	case oracleRidge:
		oracleBuildGrid(&builder, 6, 4, 0.5, oracleRidgeHeight)
	case oracleSaddleRidge:
		oracleBuildSaddleRidge(&builder)
	case oracleRail:
		oracleBuildRail(&builder)
	case oracleWave:
		oracleBuildGrid(&builder, 12, 12, 0.25, oracleWaveHeight)
	default:
		return nil
	}

	def := MeshDef{
		Vertices:      builder.vertices[:builder.vertexCount],
		Indices:       builder.indices[:builder.indexCount],
		WeldVertices:  true,
		WeldTolerance: 0.001,
		IdentifyEdges: true,
	}
	return CreateMesh(&def, nil)
}

type oracleRandom struct {
	state uint32
}

func (r *oracleRandom) unit() float32 {
	x := r.state
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	r.state = x
	return float32(x>>8) / 16777216.0
}

func (r *oracleRandom) rangeFloat(lower, upper float32) float32 {
	return lower + (upper-lower)*r.unit()
}

func (r *oracleRandom) direction() Vec3 {
	for i := 0; i < 16; i++ {
		v := Vec3{X: r.rangeFloat(-1.0, 1.0), Y: r.rangeFloat(-1.0, 1.0), Z: r.rangeFloat(-1.0, 1.0)}
		lengthSquared := LengthSquared(v)
		if 0.01 < lengthSquared && lengthSquared <= 1.0 {
			return MulSV(1.0/float32(math.Sqrt(float64(lengthSquared))), v)
		}
	}
	return Vec3AxisY
}

func (r *oracleRandom) tilt(axis Vec3, maxAngle float32) Vec3 {
	perp := Cross(axis, r.direction())
	length := Length(perp)
	if length < 1.0e-4 {
		return axis
	}
	perp = MulSV(1.0/length, perp)
	cs := ComputeCosSin(r.rangeFloat(0.0, maxAngle))
	return Add(MulSV(cs.Cosine, axis), MulSV(cs.Sine, perp))
}

func oracleCollectPair(a, b, c Vec3, triangleIndex int, context any) bool {
	reference := context.(*oracleReference)
	b3Assert(reference.pairCount < oracleMaxTriangles, "reference.pairCount < oracleMaxTriangles")
	if reference.pairCount == oracleMaxTriangles {
		return false
	}

	pair := &reference.pairs[reference.pairCount]
	*pair = oraclePair{
		triangleIndex: triangleIndex,
		vertices:      [3]Vec3{a, b, c},
		faceNormal:    Normalize(Cross(Sub(b, a), Sub(c, a))),
		owned:         true,
		dominatedBy:   -1,
	}
	reference.pairCount++
	return true
}

// From Real-time Collision Detection, p141
func oracleClosestPointOnTriangle(p, a, b, c Vec3) Vec3 {
	ab := Sub(b, a)
	ac := Sub(c, a)
	ap := Sub(p, a)
	d1 := Dot(ab, ap)
	d2 := Dot(ac, ap)
	if d1 <= 0.0 && d2 <= 0.0 {
		return a
	}

	bp := Sub(p, b)
	d3 := Dot(ab, bp)
	d4 := Dot(ac, bp)
	if d3 >= 0.0 && d4 <= d3 {
		return b
	}

	vc := d1*d4 - d3*d2
	if vc <= 0.0 && d1 >= 0.0 && d3 <= 0.0 {
		return MulAdd(a, d1/(d1-d3), ab)
	}

	cp := Sub(p, c)
	d5 := Dot(ab, cp)
	d6 := Dot(ac, cp)
	if d6 >= 0.0 && d5 <= d6 {
		return c
	}

	vb := d5*d2 - d1*d6
	if vb <= 0.0 && d2 >= 0.0 && d6 <= 0.0 {
		return MulAdd(a, d2/(d2-d6), ac)
	}

	va := d3*d6 - d5*d4
	if va <= 0.0 && (d4-d3) >= 0.0 && (d5-d6) >= 0.0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return MulAdd(b, w, Sub(c, b))
	}

	denom := 1.0 / (va + vb + vc)
	v := vb * denom
	w := vc * denom
	return Add(a, Add(MulSV(v, ab), MulSV(w, ac)))
}

func oracleComputePairs(reference *oracleReference, mesh *MeshData, hull *HullData, transform Transform) float32 {
	reference.pairCount = 0

	bounds := ComputeHullAABB(hull, transform)
	const margin float32 = 0.25
	bounds.LowerBound = Sub(bounds.LowerBound, Vec3{X: margin, Y: margin, Z: margin})
	bounds.UpperBound = Add(bounds.UpperBound, Vec3{X: margin, Y: margin, Z: margin})

	meshShape := Mesh{Data: mesh, Scale: Vec3One}
	QueryMesh(&meshShape, bounds, oracleCollectPair, reference)

	minDistance := fltMax
	hullPoints := GetHullPoints(hull)
	for i := 0; i < reference.pairCount; i++ {
		pair := &reference.pairs[i]
		input := DistanceInput{
			ProxyA:    ShapeProxy{Points: pair.vertices[:], Radius: 0.0},
			ProxyB:    ShapeProxy{Points: hullPoints, Radius: 0.0},
			Transform: transform,
			UseRadii:  false,
		}
		var cache SimplexCache
		output := ShapeDistance(&input, &cache, nil)
		pair.meshPoint = output.PointA
		pair.hullPoint = output.PointB
		pair.normal = output.Normal
		pair.distance = output.Distance

		if output.Distance < minDistance {
			minDistance = output.Distance
			reference.closestMeshPoint = output.PointA
			reference.closestHullPoint = output.PointB
		}
	}

	reference.distance = minDistance
	return minDistance
}

const oracleContainTolerance float32 = 1.0e-4

func oracleTriangleContains(pair *oraclePair, point Vec3) bool {
	closest := oracleClosestPointOnTriangle(point, pair.vertices[0], pair.vertices[1], pair.vertices[2])
	return DistanceSquared(closest, point) < oracleContainTolerance*oracleContainTolerance
}

func oracleComputeOwnership(reference *oracleReference) {
	tieTolerance := 0.02 * LinearSlop()

	for i := 0; i < reference.pairCount; i++ {
		pair := &reference.pairs[i]
		pair.owned = true
		pair.dominatedBy = -1
		for j := 0; j < reference.pairCount; j++ {
			other := &reference.pairs[j]
			if j == i || other.distance >= pair.distance-tieTolerance {
				continue
			}

			if oracleTriangleContains(other, pair.meshPoint) {
				pair.owned = false
				pair.dominatedBy = other.triangleIndex
				break
			}
		}
	}
}

func oracleMinDistance() float32 {
	return 0.1 * LinearSlop()
}

func makeOraclePose(reference *oracleReference, mesh *MeshData, scene oracleScene, index int, box *BoxHull, transform *Transform) bool {
	random := oracleRandom{state: 0x9E3779B9 ^ (2654435761 * uint32(index+1)) ^ (40503 * uint32(scene))}
	for i := 0; i < 4; i++ {
		random.unit()
	}

	vertices := GetMeshVertices(mesh)
	triangles := GetMeshTriangles(mesh)
	triangleIndex := int(random.unit() * float32(mesh.TriangleCount))
	if triangleIndex >= int(mesh.TriangleCount) {
		triangleIndex = int(mesh.TriangleCount) - 1
	}
	a := vertices[triangles[triangleIndex].Index1]
	b := vertices[triangles[triangleIndex].Index2]
	c := vertices[triangles[triangleIndex].Index3]
	faceNormal := Normalize(Cross(Sub(b, a), Sub(c, a)))

	u := random.unit()
	v := random.unit()
	if u+v > 1.0 {
		u = 1.0 - u
		v = 1.0 - v
	}

	target := Add(a, Add(MulSV(u, Sub(b, a)), MulSV(v, Sub(c, a))))

	hx := random.rangeFloat(0.05, 0.4)
	hy := random.rangeFloat(0.05, 0.4)
	hz := random.rangeFloat(0.05, 0.4)
	*box = MakeBoxHull(hx, hy, hz)

	var rotation Quat
	if random.unit() < 0.5 {
		up := random.tilt(faceNormal, 0.2)
		align := ComputeQuatBetweenUnitVectors(Vec3AxisY, up)
		yaw := MakeQuatFromAxisAngle(Vec3AxisY, random.rangeFloat(-PI, PI))
		rotation = MulQuat(align, yaw)
	} else {
		axis := random.direction()
		rotation = MakeQuatFromAxisAngle(axis, random.rangeFloat(-PI, PI))
	}

	approach := random.tilt(faceNormal, 1.0)

	hullPoints := GetHullPoints(&box.Base)
	localDirection := InvRotateVector(rotation, Neg(approach))
	support := hullPoints[0]
	for i := 1; i < int(box.Base.VertexCount); i++ {
		if Dot(hullPoints[i], localDirection) > Dot(support, localDirection) {
			support = hullPoints[i]
		}
	}

	linearSlop := LinearSlop()
	gap := linearSlop * (0.2 + 3.4*random.unit()*random.unit())
	pose := Transform{P: Sub(target, RotateVector(rotation, support)), Q: rotation}
	pose.P = MulAdd(pose.P, gap, approach)

	for iteration := 0; iteration < 20; iteration++ {
		*transform = pose

		distance := oracleComputePairs(reference, mesh, &box.Base, pose)
		if reference.pairCount == 0 {
			return false
		}

		if distance <= 0.0 {
			pose.P = MulAdd(pose.P, 2.0*linearSlop, approach)
			continue
		}

		if AbsFloat(distance-gap) < 0.05*linearSlop {
			return true
		}

		direction := Normalize(Sub(reference.closestHullPoint, reference.closestMeshPoint))
		pose.P = MulAdd(pose.P, gap-distance, direction)
	}

	*transform = pose
	distance := oracleComputePairs(reference, mesh, &box.Base, pose)
	return reference.pairCount > 0 && oracleMinDistance() <= distance && distance <= SpeculativeDistance()
}

func oracleFacingSineSquared(reference *oracleReference, meshPoint, normal Vec3) float32 {
	best := fltMax
	for i := 0; i < reference.pairCount; i++ {
		pair := &reference.pairs[i]
		if Dot(pair.faceNormal, normal) <= 0.0 || !oracleTriangleContains(pair, meshPoint) {
			continue
		}
		best = MinFloat(best, LengthSquared(Cross(pair.faceNormal, normal)))
	}
	return best
}

func oracleIsProximalNormal(reference *oracleReference, meshPoint, normal Vec3, sinTolerance float32) bool {
	const probeDistance float32 = 0.01
	probe := MulAdd(meshPoint, probeDistance, normal)
	bestDistanceSquared := fltMax
	best := meshPoint
	for i := 0; i < reference.pairCount; i++ {
		pair := &reference.pairs[i]
		closest := oracleClosestPointOnTriangle(probe, pair.vertices[0], pair.vertices[1], pair.vertices[2])
		distanceSquared := DistanceSquared(closest, probe)
		if distanceSquared < bestDistanceSquared {
			bestDistanceSquared = distanceSquared
			best = closest
		}
	}

	offset := sinTolerance * probeDistance
	return DistanceSquared(best, meshPoint) < offset*offset
}

func oracleJudgeCollision(result *oracleResult, reference *oracleReference, mesh *MeshData, hull *HullData, transform Transform, handleGhosts bool) {
	result.pointCount = 0
	result.ghostCount = 0
	result.missed = false

	var manifolds [oracleMaxManifolds]Manifold
	meshShape := Mesh{Data: mesh, Scale: Vec3One}
	manifoldCount := CollideMeshAndHull(manifolds[:], oracleMaxManifolds, &meshShape, hull, transform, true, handleGhosts)
	b3Assert(manifoldCount < oracleMaxManifolds, "manifoldCount < oracleMaxManifolds")

	const sinTolerance float32 = 0.1
	minSeparation := fltMax
	restOffset := MeshRestOffset()
	linearSlop := LinearSlop()

	for i := 0; i < manifoldCount; i++ {
		manifold := &manifolds[i]
		firstPoint := result.pointCount
		for j := 0; j < manifold.PointCount; j++ {
			b3Assert(result.pointCount < oracleMaxPoints, "result.pointCount < oracleMaxPoints")
			if result.pointCount == oracleMaxPoints {
				break
			}

			manifoldPoint := &manifold.Points[j]
			point := &result.points[result.pointCount]
			point.point = manifoldPoint.AnchorA
			point.meshPoint = manifoldPoint.AnchorA
			point.normal = manifold.Normal
			point.separation = manifoldPoint.Separation + restOffset
			point.triangleIndex = int(manifoldPoint.TriangleIndex)
			point.verdict = oracleVerdictGhost
			result.pointCount++

			minSeparation = MinFloat(minSeparation, point.separation)

			var pair *oraclePair
			for k := 0; k < reference.pairCount; k++ {
				if reference.pairs[k].triangleIndex == point.triangleIndex {
					pair = &reference.pairs[k]
					break
				}
			}

			b3Assert(pair != nil, "pair != nil")
			if pair == nil {
				continue
			}

			meshPoint := oracleClosestPointOnTriangle(point.point, pair.vertices[0], pair.vertices[1], pair.vertices[2])
			point.meshPoint = meshPoint

			sineSquared := oracleFacingSineSquared(reference, meshPoint, point.normal)
			if sineSquared < sinTolerance*sinTolerance {
				point.verdict = oracleVerdictFace
			} else if sineSquared < fltMax && oracleIsProximalNormal(reference, meshPoint, point.normal, sinTolerance) {
				point.verdict = oracleVerdictFeature
			}
		}

		deepest := fltMax
		for j := firstPoint; j < result.pointCount; j++ {
			deepest = MinFloat(deepest, result.points[j].separation)
		}

		valid := false
		for j := firstPoint; j < result.pointCount; j++ {
			point := &result.points[j]
			if point.separation <= deepest+linearSlop && point.verdict != oracleVerdictGhost {
				valid = true
				break
			}
		}

		for j := firstPoint; j < result.pointCount && valid; j++ {
			point := &result.points[j]
			if point.verdict == oracleVerdictGhost {
				point.verdict = oracleVerdictShared
			}
		}

		if !valid && result.pointCount > firstPoint {
			result.ghostCount++
		}
	}

	distance := reference.distance
	if distance < SpeculativeDistance()-linearSlop && minSeparation > distance+linearSlop {
		result.missed = true
	}
}

func evaluateOraclePose(pose *oraclePose, mesh *MeshData, scene oracleScene, index int) bool {
	if !makeOraclePose(&pose.reference, mesh, scene, index, &pose.box, &pose.transform) {
		return false
	}

	b3Assert(pose.reference.distance >= oracleMinDistance(), "pose.reference.distance >= oracleMinDistance()")
	oracleComputeOwnership(&pose.reference)

	hull := &pose.box.Base
	oracleJudgeCollision(&pose.raw, &pose.reference, mesh, hull, pose.transform, false)
	oracleJudgeCollision(&pose.handled, &pose.reference, mesh, hull, pose.transform, true)
	return true
}

func isOracleCullingMiss(pose *oraclePose) bool {
	return pose.handled.missed && !pose.raw.missed
}

func scanGhostOracle(mesh *MeshData, scene oracleScene, poseCount int) oracleScan {
	var pose oraclePose
	scan := oracleScan{
		firstGhost:  -1,
		firstMissed: -1,
	}

	for i := 0; i < poseCount; i++ {
		if !evaluateOraclePose(&pose, mesh, scene, i) {
			continue
		}

		scan.validCount++
		if pose.raw.ghostCount > 0 {
			scan.rawGhostPoses++
		}

		if pose.handled.ghostCount > 0 {
			scan.ghostPoses++
			if scan.firstGhost < 0 {
				scan.firstGhost = i
			}
		}

		if isOracleCullingMiss(&pose) {
			scan.missedPoses++
			if scan.firstMissed < 0 {
				scan.firstMissed = i
			}
		}
	}

	return scan
}

// ============================================================================
// Unit tests (ported 1:1 from test/test_mesh.c)
// ============================================================================

const (
	valleyVertexCount   = 6
	valleyTriangleCount = 4
)

func makeValley() ([]Vec3, []int32) {
	v := []Vec3{
		{X: -1.0, Y: 1.0, Z: -1.0}, {X: 0.0, Y: 0.0, Z: -1.0}, {X: 1.0, Y: 1.0, Z: -1.0},
		{X: -1.0, Y: 1.0, Z: 1.0}, {X: 0.0, Y: 0.0, Z: 1.0}, {X: 1.0, Y: 1.0, Z: 1.0},
	}
	idx := []int32{
		0, 3, 1, // left quad
		3, 4, 1,
		1, 4, 2, // right quad
		4, 5, 2,
	}
	return v, idx
}

// A vertex laid out the way a renderer would hand it over. In Go MeshDef takes
// []Vec3 directly rather than a byte stride.
type fatVertex struct {
	weight   float32
	position Vec3
	uv       [2]float32
}

func makeFatVertices(vertices []Vec3) []fatVertex {
	fat := make([]fatVertex, len(vertices))
	for i, v := range vertices {
		fat[i].weight = 1000.0 + float32(i)
		fat[i].position = v
		fat[i].uv = [2]float32{-1000.0, -2000.0}
	}
	return fat
}

func extractFatPositions(fat []fatVertex) []Vec3 {
	pos := make([]Vec3, len(fat))
	for i := range fat {
		pos[i] = fat[i].position
	}
	return pos
}

func reverseMeshWinding(indices []int32, triangleCount int) {
	for i := 0; i < triangleCount; i++ {
		indices[3*i+1], indices[3*i+2] = indices[3*i+2], indices[3*i+1]
	}
}

func meshesMatch(mesh1, mesh2 *MeshData) bool {
	return mesh1.ByteCount == mesh2.ByteCount && mesh1.Hash == mesh2.Hash
}

func meshVerticesMatch(mesh *MeshData, expected []Vec3) bool {
	if int(mesh.VertexCount) != len(expected) {
		return false
	}
	vertices := GetMeshVertices(mesh)
	for i := range expected {
		if DistanceSquared(vertices[i], expected[i]) > fltEps {
			return false
		}
	}
	return true
}

func meshFacesUp(mesh *MeshData) bool {
	vertices := GetMeshVertices(mesh)
	triangles := GetMeshTriangles(mesh)
	for i := 0; i < int(mesh.TriangleCount); i++ {
		v1 := vertices[triangles[i].Index1]
		v2 := vertices[triangles[i].Index2]
		v3 := vertices[triangles[i].Index3]
		normal := Cross(Sub(v2, v1), Sub(v3, v1))
		if normal.Y <= 0.0 {
			return false
		}
	}
	return true
}

func meshHasConcaveEdge(mesh *MeshData) bool {
	flags := GetMeshFlags(mesh)
	for i := 0; i < int(mesh.TriangleCount); i++ {
		if (flags[i] & uint8(AllConcaveEdges)) != 0 {
			return true
		}
	}
	return false
}

func makeValleyDef(vertices []Vec3, indices []int32) MeshDef {
	return MeshDef{
		Vertices:      vertices,
		Indices:       indices,
		IdentifyEdges: true,
	}
}

func meshDenseStride(t *testing.T) {
	vertices, indices := makeValley()
	def := makeValleyDef(vertices, indices)
	mesh := CreateMesh(&def, nil)
	testEnsure(t, mesh != nil, "mesh != nil")

	testEnsure(t, mesh.VertexCount == valleyVertexCount, "VertexCount == 6")
	testEnsure(t, mesh.TriangleCount == valleyTriangleCount, "TriangleCount == 4")
	testEnsure(t, mesh.DegenerateCount == 0, "DegenerateCount == 0")
	testEnsure(t, meshVerticesMatch(mesh, vertices), "meshVerticesMatch")
	testEnsure(t, meshFacesUp(mesh), "meshFacesUp")
	testEnsure(t, meshHasConcaveEdge(mesh), "meshHasConcaveEdge")

	DestroyMesh(mesh)
}

func meshFatStride(t *testing.T) {
	vertices, indices := makeValley()
	denseDef := makeValleyDef(vertices, indices)
	denseMesh := CreateMesh(&denseDef, nil)
	testEnsure(t, denseMesh != nil, "denseMesh != nil")

	fat := makeFatVertices(vertices)
	fatPositions := extractFatPositions(fat)
	fatDef := makeValleyDef(fatPositions, indices)
	fatMesh := CreateMesh(&fatDef, nil)
	testEnsure(t, fatMesh != nil, "fatMesh != nil")

	testEnsure(t, meshVerticesMatch(fatMesh, vertices), "meshVerticesMatch")
	testEnsure(t, meshFacesUp(fatMesh), "meshFacesUp")
	testEnsure(t, meshesMatch(denseMesh, fatMesh), "meshesMatch")

	DestroyMesh(fatMesh)
	DestroyMesh(denseMesh)
}

func meshStrideWeld(t *testing.T) {
	vertices, indices := makeValley()

	splitVertices := make([]Vec3, 8)
	copy(splitVertices, vertices)
	splitVertices[6] = vertices[1]
	splitVertices[7] = vertices[4]

	splitIndices := append([]int32(nil), indices...)
	splitIndices[6] = 6
	splitIndices[7] = 7
	splitIndices[9] = 7

	fat := makeFatVertices(splitVertices)
	def := makeValleyDef(extractFatPositions(fat), splitIndices)
	def.WeldVertices = true
	def.WeldTolerance = 0.01

	mesh := CreateMesh(&def, nil)
	testEnsure(t, mesh != nil, "mesh != nil")

	testEnsure(t, mesh.VertexCount == valleyVertexCount, "VertexCount == 6")
	testEnsure(t, mesh.TriangleCount == valleyTriangleCount, "TriangleCount == 4")
	testEnsure(t, meshVerticesMatch(mesh, vertices), "meshVerticesMatch")
	testEnsure(t, meshFacesUp(mesh), "meshFacesUp")
	testEnsure(t, meshHasConcaveEdge(mesh), "meshHasConcaveEdge")

	DestroyMesh(mesh)
}

func meshClockWise(t *testing.T) {
	vertices, indices := makeValley()
	ccwDef := makeValleyDef(vertices, indices)
	ccwMesh := CreateMesh(&ccwDef, nil)
	testEnsure(t, ccwMesh != nil, "ccwMesh != nil")

	reversed := append([]int32(nil), indices...)
	reverseMeshWinding(reversed, valleyTriangleCount)

	cwDef := makeValleyDef(vertices, reversed)
	cwDef.ClockWiseWinding = true
	cwMesh := CreateMesh(&cwDef, nil)
	testEnsure(t, cwMesh != nil, "cwMesh != nil")

	testEnsure(t, meshFacesUp(cwMesh), "meshFacesUp(cwMesh)")
	testEnsure(t, meshHasConcaveEdge(cwMesh), "meshHasConcaveEdge(cwMesh)")
	testEnsure(t, meshesMatch(ccwMesh, cwMesh), "meshesMatch(ccwMesh, cwMesh)")

	DestroyMesh(cwMesh)
	DestroyMesh(ccwMesh)
}

func meshClockWiseIgnored(t *testing.T) {
	vertices, indices := makeValley()
	reverseMeshWinding(indices, valleyTriangleCount)

	def := makeValleyDef(vertices, indices)
	mesh := CreateMesh(&def, nil)
	testEnsure(t, mesh != nil, "mesh != nil")

	testEnsure(t, !meshFacesUp(mesh), "!meshFacesUp(mesh)")

	DestroyMesh(mesh)
}

func meshClockWiseStrideWeld(t *testing.T) {
	vertices, indices := makeValley()

	ccwDef := makeValleyDef(vertices, indices)
	ccwDef.WeldVertices = true
	ccwDef.WeldTolerance = 0.01
	ccwMesh := CreateMesh(&ccwDef, nil)
	testEnsure(t, ccwMesh != nil, "ccwMesh != nil")

	reversed := append([]int32(nil), indices...)
	reverseMeshWinding(reversed, valleyTriangleCount)

	fat := makeFatVertices(vertices)
	cwDef := makeValleyDef(extractFatPositions(fat), reversed)
	cwDef.ClockWiseWinding = true
	cwDef.WeldVertices = true
	cwDef.WeldTolerance = 0.01
	cwMesh := CreateMesh(&cwDef, nil)
	testEnsure(t, cwMesh != nil, "cwMesh != nil")

	testEnsure(t, meshFacesUp(cwMesh), "meshFacesUp(cwMesh)")
	testEnsure(t, meshesMatch(ccwMesh, cwMesh), "meshesMatch(ccwMesh, cwMesh)")

	DestroyMesh(cwMesh)
	DestroyMesh(ccwMesh)
}

func meshCreators(t *testing.T) {
	center := Vec3{X: 1.0, Y: 2.0, Z: 3.0}
	extent := Vec3{X: 0.5, Y: 1.0, Z: 1.5}

	meshes := []*MeshData{
		CreateGridMesh(4, 4, 1.0, 2, true),
		CreateWaveMesh(4, 4, 1.0, 0.5, 1.0, 1.0),
		CreateTorusMesh(8, 6, 2.0, 0.5),
		CreateBoxMesh(center, extent, true),
		CreateHollowBoxMesh(center, extent),
		CreatePlatformMesh(center, 2.0, 1.0, 2.0),
	}

	for _, m := range meshes {
		testEnsure(t, m != nil, "mesh != nil")
		testEnsure(t, m.VertexCount >= 3, "VertexCount >= 3")
		testEnsure(t, m.TriangleCount >= 1, "TriangleCount >= 1")
		testEnsure(t, IsSaneAABB(m.Bounds), "IsSaneAABB")
		DestroyMesh(m)
	}
}

func findMeshNeighbor(mesh *Mesh, triangleIndex, a, b int, edgeIndex *int) int {
	for i := 0; i < int(mesh.Data.TriangleCount); i++ {
		if i == triangleIndex {
			continue
		}
		triangle := b3GetMeshTriangle(mesh, i)
		indices := [3]int{triangle.I1, triangle.I2, triangle.I3}
		for j := 0; j < 3; j++ {
			if indices[j] == b && indices[(j+1)%3] == a {
				*edgeIndex = j
				return i
			}
		}
	}
	return NullIndex
}

func edgeAnglesAreSymmetric(data *MeshData, boundaryCount *int) bool {
	mesh := Mesh{Data: data, Scale: Vec3One}
	edgeAngles := GetMeshEdgeAngles(data)
	*boundaryCount = 0

	for i := 0; i < int(data.TriangleCount); i++ {
		triangle := b3GetMeshTriangle(&mesh, i)
		indices := [3]int{triangle.I1, triangle.I2, triangle.I3}

		for k := 0; k < 3; k++ {
			angle := edgeAngles[3*i+k]
			if angle == BoundaryEdgeAngle {
				*boundaryCount++
				continue
			}

			edgeIndex := -1
			neighbor := findMeshNeighbor(&mesh, i, indices[k], indices[(k+1)%3], &edgeIndex)
			if neighbor == NullIndex || edgeAngles[3*neighbor+edgeIndex] != angle {
				return false
			}
		}
	}
	return true
}

func neighborNormalsMatch(data *MeshData, scale Vec3) bool {
	mesh := Mesh{Data: data, Scale: scale}

	s := Abs(scale)
	spread := MaxFloat(s.X, MaxFloat(s.Y, s.Z)) / MinFloat(s.X, MinFloat(s.Y, s.Z))
	tolerance := 0.8 * spread * PI / 180.0
	cosTolerance := float32(math.Cos(float64(tolerance)))

	for i := 0; i < int(data.TriangleCount); i++ {
		triangle := b3GetMeshTriangle(&mesh, i)
		indices := [3]int{triangle.I1, triangle.I2, triangle.I3}

		for k := 0; k < 3; k++ {
			edgeIndex := -1
			neighbor := findMeshNeighbor(&mesh, i, indices[k], indices[(k+1)%3], &edgeIndex)

			var rebuilt Vec3
			found := b3GetMeshNeighborNormal(&mesh, i, k, &rebuilt)
			if found != (neighbor != NullIndex) {
				return false
			}
			if !found {
				continue
			}

			other := b3GetMeshTriangle(&mesh, neighbor)
			e1 := Sub(other.Vertices[1], other.Vertices[0])
			e2 := Sub(other.Vertices[2], other.Vertices[0])
			actual := Normalize(Cross(e1, e2))
			if Dot(rebuilt, actual) < cosTolerance {
				return false
			}
		}
	}
	return true
}

func meshHasRightAngle(data *MeshData, sign int) bool {
	edgeAngles := GetMeshEdgeAngles(data)
	for i := 0; i < 3*int(data.TriangleCount); i++ {
		angle := sign * int(edgeAngles[i])
		if angle == 63 || angle == 64 {
			return true
		}
	}
	return false
}

func meshEdgeAngles(t *testing.T) {
	{
		grid := CreateGridMesh(4, 4, 1.0, 0, true)
		testEnsure(t, GetMeshEdgeAngles(grid) != nil, "GetMeshEdgeAngles != nil")

		boundaryCount := 0
		testEnsure(t, edgeAnglesAreSymmetric(grid, &boundaryCount), "edgeAnglesAreSymmetric")
		testEnsure(t, boundaryCount == 16, "boundaryCount == 16")

		edgeAngles := GetMeshEdgeAngles(grid)
		for i := 0; i < 3*int(grid.TriangleCount); i++ {
			testEnsure(t, edgeAngles[i] == 0 || edgeAngles[i] == BoundaryEdgeAngle, "flat or boundary edge angle")
		}

		DestroyMesh(grid)
	}

	{
		grid := CreateGridMesh(4, 4, 1.0, 0, false)
		testEnsure(t, GetMeshEdgeAngles(grid) == nil, "GetMeshEdgeAngles == nil")
		DestroyMesh(grid)
	}

	vertices, indices := makeValley()
	def := makeValleyDef(vertices, indices)

	meshes := []*MeshData{
		CreateMesh(&def, nil),
		CreateBoxMesh(Vec3Zero, Vec3{X: 1.0, Y: 2.0, Z: 3.0}, true),
		CreateWaveMesh(8, 8, 1.0, 0.5, 0.2, 0.15),
		CreateTorusMesh(8, 6, 2.0, 0.5),
	}

	valley := meshes[0]
	box := meshes[1]
	testEnsure(t, meshHasRightAngle(valley, -1), "valley has concave right angle")
	testEnsure(t, meshHasRightAngle(box, 1), "box has convex right angle")

	boundaryCount := 0
	testEnsure(t, edgeAnglesAreSymmetric(box, &boundaryCount), "box edgeAnglesAreSymmetric")
	testEnsure(t, boundaryCount == 0, "box boundaryCount == 0")

	scales := []Vec3{
		{X: 1.0, Y: 1.0, Z: 1.0}, {X: 3.0, Y: 3.0, Z: 3.0}, {X: -1.0, Y: 1.0, Z: 1.0},
		{X: 2.0, Y: 0.5, Z: 1.5}, {X: 0.5, Y: -2.0, Z: 1.0}, {X: -1.0, Y: -1.0, Z: -1.0},
	}

	for _, m := range meshes {
		testEnsure(t, m != nil, "m != nil")
		testEnsure(t, edgeAnglesAreSymmetric(m, &boundaryCount), "edgeAnglesAreSymmetric")

		for _, s := range scales {
			testEnsure(t, neighborNormalsMatch(m, s), "neighborNormalsMatch")
		}

		DestroyMesh(m)
	}

	{
		finVertices := []Vec3{
			{X: 0.0, Y: 0.0, Z: 0.0}, {X: 1.0, Y: 0.0, Z: 0.0}, {X: 0.0, Y: 0.0, Z: 1.0}, {X: 0.0, Y: 0.0, Z: -1.0},
			{X: 0.0, Y: 1.0, Z: 0.0}, {X: 5.0, Y: 0.0, Z: 0.0}, {X: 5.0, Y: 0.0, Z: 1.0}, {X: 5.0, Y: 1.0, Z: 0.0},
		}
		finIndices := []int32{
			0, 1, 2, 1, 0, 3, 0, 1, 4, 5, 6, 7, 5, 6, 2,
		}

		finDef := MeshDef{
			Vertices:      finVertices,
			Indices:       finIndices,
			IdentifyEdges: true,
		}
		fin := CreateMesh(&finDef, nil)
		testEnsure(t, fin != nil, "fin != nil")

		testEnsure(t, edgeAnglesAreSymmetric(fin, &boundaryCount), "fin edgeAnglesAreSymmetric")
		testEnsure(t, boundaryCount == 15, "fin boundaryCount == 15")
		DestroyMesh(fin)
	}
}

func wideHullSlide(t *testing.T, meshScale Vec3) {
	t.Helper()
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	mesh := CreateGridMesh(120, 40, 0.25, 0, true)
	testEnsure(t, mesh != nil, "mesh != nil")

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	CreateMeshShape(groundId, &shapeDef, mesh, meshScale)

	const speed float32 = 4.0
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: -10.0, Y: 0.5, Z: 0.0}
	bodyDef.LinearVelocity = Vec3{X: speed, Y: 0.0, Z: 0.0}
	boxId := CreateBody(worldId, &bodyDef)

	box := MakeBoxHull(1.25, 0.5, 1.25)
	shapeDef.BaseMaterial.Friction = 0.0
	CreateHullShape(boxId, &shapeDef, &box.Base)

	ghostCount := 0
	for step := 0; step < 120; step++ {
		WorldStep(worldId, 1.0/60.0, 4)

		var contacts [4]ContactData
		contactCount := BodyGetContactData(boxId, contacts[:])
		for i := 0; i < contactCount; i++ {
			for j := 0; j < len(contacts[i].Manifolds); j++ {
				if AbsFloat(contacts[i].Manifolds[j].Normal.Y) < 0.99 {
					ghostCount++
				}
			}
		}
	}

	velocity := BodyGetLinearVelocity(boxId)

	testEnsure(t, ghostCount == 0, "ghostCount == 0")
	testEnsure(t, velocity.X > 0.99*speed, "velocity.X > 0.99*speed")
	testEnsure(t, AbsFloat(velocity.Y) < 0.01, "AbsFloat(velocity.Y) < 0.01")

	DestroyWorld(worldId)
	DestroyMesh(mesh)
}

func meshManyTriangles(t *testing.T) {
	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	mesh := CreateGridMesh(40, 40, 0.25, 0, true)
	testEnsure(t, mesh != nil, "mesh != nil")

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	CreateMeshShape(groundId, &shapeDef, mesh, Vec3One)

	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: 0.0, Y: 0.5, Z: 0.0}
	boxId := CreateBody(worldId, &bodyDef)

	box := MakeBoxHull(3.0, 0.5, 3.0)
	boxShapeId := CreateHullShape(boxId, &shapeDef, &box.Base)

	for step := 0; step < 30; step++ {
		WorldStep(worldId, 1.0/60.0, 4)
	}

	position := BodyGetPosition(boxId)
	rotation := BodyGetRotation(boxId)

	testEnsure(t, AbsFloat(position.Y-0.5) < 0.02, "position.Y ~ 0.5")
	testEnsure(t, AbsFloat(rotation.V.X) < 0.001, "rotation.V.X ~ 0")
	testEnsure(t, AbsFloat(rotation.V.Z) < 0.001, "rotation.V.Z ~ 0")

	lower := Vec3{X: fltMax, Y: fltMax, Z: fltMax}
	upper := Vec3{X: -fltMax, Y: -fltMax, Z: -fltMax}

	var contacts [4]ContactData
	contactCount := BodyGetContactData(boxId, contacts[:])
	for i := 0; i < contactCount; i++ {
		boxIsA := contacts[i].ShapeIdA == boxShapeId
		for j := 0; j < len(contacts[i].Manifolds); j++ {
			manifold := &contacts[i].Manifolds[j]
			for k := 0; k < manifold.PointCount; k++ {
				anchor := manifold.Points[k].AnchorB
				if boxIsA {
					anchor = manifold.Points[k].AnchorA
				}
				lower = Min(lower, anchor)
				upper = Max(upper, anchor)
			}
		}
	}

	testEnsure(t, lower.X < -2.5 && upper.X > 2.5, "contact footprint X")
	testEnsure(t, lower.Z < -2.5 && upper.Z > 2.5, "contact footprint Z")

	DestroyWorld(worldId)
	DestroyMesh(mesh)
}

func meshWideHullSlide(t *testing.T) {
	wideHullSlide(t, Vec3One)
	wideHullSlide(t, Vec3{X: -1.0, Y: 1.0, Z: 1.0})
}

func meshHasVertex(mesh *MeshData, triangleIndex int, point Vec3) bool {
	triangle := GetMeshTriangles(mesh)[triangleIndex]
	vertices := GetMeshVertices(mesh)
	indices := [3]int32{triangle.Index1, triangle.Index2, triangle.Index3}
	for i := 0; i < 3; i++ {
		if DistanceSquared(vertices[indices[i]], point) < 1.0e-8 {
			return true
		}
	}
	return false
}

func meshHullOnSaddleRidge(t *testing.T) {
	ridgeStart := Vec3{X: -2.0, Y: -0.004, Z: 0.0}
	saddle := Vec3{X: 0.0, Y: 0.0, Z: 0.0}

	vertices := []Vec3{
		{X: -2.0, Y: -0.7, Z: -1.0},
		ridgeStart,
		{X: -2.0, Y: -0.7, Z: 1.0},
		{X: 0.0, Y: -0.7, Z: -1.0},
		saddle,
		{X: 0.0, Y: -0.7, Z: 1.0},
		{X: 1.0, Y: -0.4, Z: -1.0},
		{X: 1.0, Y: 0.3, Z: 0.0},
		{X: 1.0, Y: -0.4, Z: 1.0},
	}

	indices := []int32{
		0, 1, 3, 3, 1, 4, 1, 2, 4, 4, 2, 5, 3, 4, 6, 6, 4, 7, 4, 5, 7, 7, 5, 8,
	}

	def := MeshDef{
		Vertices:      vertices,
		Indices:       indices,
		IdentifyEdges: true,
	}
	meshData := CreateMesh(&def, nil)
	testEnsure(t, meshData != nil, "meshData != nil")

	const hy float32 = 0.1
	box := MakeBoxHull(0.46, hy, 0.5)
	transform := Transform{P: Vec3{X: -0.44, Y: hy - 0.004, Z: 0.0}, Q: QuatIdentity}

	mesh := Mesh{Data: meshData, Scale: Vec3One}
	var manifolds [16]Manifold
	manifoldCount := CollideMeshAndHull(manifolds[:], len(manifolds), &mesh, &box.Base, transform, true, true)

	ridgePointCount := 0
	for i := 0; i < manifoldCount; i++ {
		manifold := &manifolds[i]
		for j := 0; j < manifold.PointCount; j++ {
			triangleIndex := int(manifold.Points[j].TriangleIndex)
			if meshHasVertex(meshData, triangleIndex, ridgeStart) && meshHasVertex(meshData, triangleIndex, saddle) {
				ridgePointCount++
				testEnsure(t, manifold.Normal.Y > 0.999, "ridge normal.Y > 0.999")
			}
		}
	}

	testEnsure(t, ridgePointCount > 0, "ridgePointCount > 0")

	DestroyMesh(meshData)
}

func meshSphereOnRidge(t *testing.T) {
	vertices := []Vec3{
		{X: -2.0, Y: -0.7, Z: -1.0}, {X: 0.0, Y: 0.0, Z: -1.0}, {X: 2.0, Y: -0.7, Z: -1.0},
		{X: -2.0, Y: -0.7, Z: 1.0}, {X: 0.0, Y: 0.0, Z: 1.0}, {X: 2.0, Y: -0.7, Z: 1.0},
	}
	indices := []int32{
		0, 3, 1, 3, 4, 1, 1, 4, 2, 4, 5, 2,
	}

	def := MeshDef{
		Vertices:      vertices,
		Indices:       indices,
		IdentifyEdges: true,
	}
	mesh := CreateMesh(&def, nil)
	testEnsure(t, mesh != nil, "mesh != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	CreateMeshShape(groundId, &shapeDef, mesh, Vec3One)

	const radius float32 = 0.25
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: 0.0, Y: radius, Z: 0.0}
	sphereId := CreateBody(worldId, &bodyDef)
	sphere := Sphere{Center: Vec3Zero, Radius: radius}
	CreateSphereShape(sphereId, &shapeDef, &sphere)

	for step := 0; step < 30; step++ {
		WorldStep(worldId, 1.0/60.0, 4)

		var contacts [4]ContactData
		contactCount := BodyGetContactData(sphereId, contacts[:])
		testEnsure(t, contactCount == 1, "contactCount == 1")
		testEnsure(t, len(contacts[0].Manifolds) >= 1, "manifoldCount >= 1")

		for j := 0; j < len(contacts[0].Manifolds); j++ {
			testEnsure(t, AbsFloat(contacts[0].Manifolds[j].Normal.Y) > 0.99, "normal.Y > 0.99")
		}
	}

	position := BodyGetPosition(sphereId)
	testEnsure(t, position.Y > 0.9*radius, "position.Y > 0.9*radius")

	DestroyWorld(worldId)
	DestroyMesh(mesh)
}

func isProfileGhost(profile []Vec2, normal Vec3, xMin, xMax float32) bool {
	tolerance := 5.0 * PI / 180.0
	if AbsFloat(normal.Z) > float32(math.Sin(float64(tolerance))) {
		return true
	}

	lower := PI
	upper := -PI
	for k := 0; k+1 < len(profile); k++ {
		if profile[k+1].X < xMin || xMax < profile[k].X {
			continue
		}
		a := profile[k]
		b := profile[k+1]
		angle := float32(math.Atan2(float64(b.X-a.X), float64(a.Y-b.Y)))
		lower = MinFloat(lower, angle)
		upper = MaxFloat(upper, angle)
	}

	angle := float32(math.Atan2(float64(normal.Y), float64(normal.X)))
	return angle < lower-tolerance || upper+tolerance < angle
}

func capsuleOverCrest(t *testing.T, mirror bool) {
	t.Helper()
	profile := []Vec2{{X: -20.0, Y: 0.0}, {X: -10.0, Y: 0.0}, {X: 0.0, Y: 1.0}, {X: 10.0, Y: 0.0}, {X: 20.0, Y: 0.0}}

	const cellSize float32 = 0.25
	points := make([]Vec2, 0, 256)
	points = append(points, profile[0])
	for k := 0; k+1 < len(profile); k++ {
		a := profile[k]
		b := profile[k+1]
		length := float32(math.Sqrt(float64((b.X-a.X)*(b.X-a.X) + (b.Y-a.Y)*(b.Y-a.Y))))
		n := int(math.Ceil(float64(length/cellSize - 0.01)))
		for s := 1; s <= n; s++ {
			tVal := float32(s) / float32(n)
			points = append(points, Vec2{X: a.X + tVal*(b.X-a.X), Y: a.Y + tVal*(b.Y-a.Y)})
		}
	}

	const halfWidth float32 = 3.0
	const zCount = 24
	const stride = zCount + 1
	sign := float32(1.0)
	if mirror {
		sign = -1.0
	}

	pointCount := len(points)
	vertices := make([]Vec3, pointCount*stride)
	for i := 0; i < pointCount; i++ {
		for j := 0; j <= zCount; j++ {
			z := -halfWidth + 2.0*halfWidth*float32(j)/float32(zCount)
			vertices[i*stride+j] = Vec3{X: sign * points[i].X, Y: points[i].Y, Z: z}
		}
	}

	triangleCount := 2 * (pointCount - 1) * zCount
	indices := make([]int32, 0, 3*triangleCount)
	for i := 0; i+1 < pointCount; i++ {
		for j := 0; j < zCount; j++ {
			a := int32(i*stride + j)
			b := a + 1
			c := a + int32(stride) + 1
			d := a + int32(stride)

			corners := [6]int32{a, b, c, c, d, a}
			if ((i + j) & 1) != 0 {
				corners = [6]int32{a, b, d, b, c, d}
			}

			for k := 0; k < 6; k += 3 {
				indices = append(indices, corners[k])
				if mirror {
					indices = append(indices, corners[k+2], corners[k+1])
				} else {
					indices = append(indices, corners[k+1], corners[k+2])
				}
			}
		}
	}

	def := MeshDef{
		Vertices:      vertices,
		Indices:       indices,
		IdentifyEdges: true,
	}
	mesh := CreateMesh(&def, nil)
	testEnsure(t, mesh != nil, "mesh != nil")

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	scale := Vec3One
	if mirror {
		scale = Vec3{X: -1.0, Y: 1.0, Z: 1.0}
	}
	CreateMeshShape(groundId, &shapeDef, mesh, scale)

	const radius float32 = 0.2
	bodyDef.Type = DynamicBody
	bodyDef.Position = Pos{X: -16.0, Y: radius + 0.01, Z: 0.0}
	bodyDef.LinearVelocity = Vec3{X: 6.0, Y: 0.0, Z: 0.0}
	bodyDef.EnableSleep = false
	capsuleId := CreateBody(worldId, &bodyDef)

	capsule := Capsule{Center1: Vec3{X: 0.0, Y: 0.0, Z: -0.4}, Center2: Vec3{X: 0.0, Y: 0.0, Z: 0.4}, Radius: radius}
	shapeDef.BaseMaterial.Friction = 0.0
	capsuleShapeId := CreateCapsuleShape(capsuleId, &shapeDef, &capsule)

	ghostCount := 0
	for step := 0; step < 600 && BodyGetPosition(capsuleId).X < 15.0; step++ {
		WorldStep(worldId, 1.0/60.0, 4)

		bounds := ShapeGetAABB(capsuleShapeId)
		xMin := bounds.LowerBound.X - 0.1
		xMax := bounds.UpperBound.X + 0.1

		var contacts [4]ContactData
		contactCount := BodyGetContactData(capsuleId, contacts[:])
		for i := 0; i < contactCount; i++ {
			capsuleIsA := contacts[i].ShapeIdA == capsuleShapeId
			for j := 0; j < len(contacts[i].Manifolds); j++ {
				manifold := &contacts[i].Manifolds[j]

				var impulse float32
				for k := 0; k < manifold.PointCount; k++ {
					impulse += manifold.Points[k].TotalNormalImpulse
				}

				normal := manifold.Normal
				if capsuleIsA {
					normal = Neg(manifold.Normal)
				}
				if impulse > 0.0 && isProfileGhost(profile, normal, xMin, xMax) {
					ghostCount++
				}
			}
		}
	}

	testEnsure(t, ghostCount == 0, "ghostCount == 0")
	testEnsure(t, BodyGetPosition(capsuleId).X >= 15.0, "capsule crossed crest")

	DestroyWorld(worldId)
	DestroyMesh(mesh)
}

func meshCapsuleOverCrest(t *testing.T) {
	capsuleOverCrest(t, false)
	capsuleOverCrest(t, true)
}

func apexImpact(mesh *MeshData, direction Vec3, useCapsule bool) float32 {
	worldDef := DefaultWorldDef()
	worldDef.Gravity = Vec3Zero
	worldId := CreateWorld(&worldDef)

	bodyDef := DefaultBodyDef()
	groundId := CreateBody(worldId, &bodyDef)
	shapeDef := DefaultShapeDef()
	CreateMeshShape(groundId, &shapeDef, mesh, Vec3One)

	const radius float32 = 0.25
	bodyDef.Type = DynamicBody
	bodyDef.Position = ToPos(MulSV(radius+0.1, direction))
	bodyDef.LinearVelocity = MulSV(-2.0, direction)
	bodyId := CreateBody(worldId, &bodyDef)

	tip := MulSV(0.5, direction)
	if useCapsule {
		capsule := Capsule{Center1: Vec3Zero, Center2: tip, Radius: radius}
		CreateCapsuleShape(bodyId, &shapeDef, &capsule)
	} else {
		sphere := Sphere{Center: Vec3Zero, Radius: radius}
		CreateSphereShape(bodyId, &shapeDef, &sphere)
	}

	minSeparation := fltMax
	for step := 0; step < 60; step++ {
		WorldStep(worldId, 1.0/60.0, 4)

		p1 := BodyGetWorldPoint(bodyId, Vec3Zero)
		localP2 := Vec3Zero
		if useCapsule {
			localP2 = tip
		}
		p2 := BodyGetWorldPoint(bodyId, localP2)
		a := ToVec3(p1)
		segment := Sub(ToVec3(p2), a)
		lengthSquared := LengthSquared(segment)
		var tVal float32
		if lengthSquared > 0.0 {
			tVal = ClampFloat(-Dot(a, segment)/lengthSquared, 0.0, 1.0)
		}
		distance := Length(MulAdd(a, tVal, segment))
		minSeparation = MinFloat(minSeparation, distance-radius)
	}

	DestroyWorld(worldId)
	return minSeparation
}

func meshApexContact(t *testing.T) {
	vertices := []Vec3{
		{X: 0.0, Y: 0.0, Z: 0.0}, {X: 1.08, Y: -1.9, Z: -0.45}, {X: -1.1, Y: -0.89, Z: -0.35}, {X: -1.73, Y: -1.91, Z: -0.06},
		{X: -0.8, Y: -1.45, Z: 0.27}, {X: 0.35, Y: -1.63, Z: 0.35}, {X: 0.79, Y: -1.96, Z: 0.07},
	}
	indices := []int32{
		0, 1, 2, 0, 2, 3, 0, 3, 4, 0, 4, 5, 0, 5, 6, 0, 6, 1,
	}

	def := MeshDef{
		Vertices:      vertices,
		Indices:       indices,
		IdentifyEdges: true,
	}
	mesh := CreateMesh(&def, nil)
	testEnsure(t, mesh != nil, "mesh != nil")

	directions := []Vec3{
		{X: -0.5703, Y: 0.7369, Z: 0.3629},
		{X: 0.8019, Y: 0.4956, Z: 0.3337},
	}

	for _, d := range directions {
		direction := Normalize(d)
		testEnsure(t, apexImpact(mesh, direction, false) > -LinearSlop(), "sphere apex impact")
		testEnsure(t, apexImpact(mesh, direction, true) > -LinearSlop(), "capsule apex impact")
	}

	DestroyMesh(mesh)
}

func countCylinderGhosts(scene ghostScene, peelPreset int, mirror bool) (ghostCount, runCount int) {
	settings := getDefaultGhostSettings()
	settings.scene = scene
	settings.peelPreset = peelPreset
	settings.body = ghostCylinder
	settings.mirror = mirror

	worldDef := DefaultWorldDef()
	worldId := CreateWorld(&worldDef)
	data := createGhostCollisions(worldId, settings)

	for step := 0; step < 900; step++ {
		WorldStep(worldId, 1.0/60.0, 4)
		updateGhostCollisions(worldId, &data, nil)
	}

	runCount = data.runCount
	ghostCount = data.ghostCount

	DestroyWorld(worldId)
	destroyGhostCollisions(&data)
	return ghostCount, runCount
}

func meshPeelCylinder(t *testing.T) {
	ghostCount, runCount := countCylinderGhosts(ghostInternal, 2, false)
	testEnsure(t, ghostCount == 0, "ghostCount == 0")
	testEnsure(t, runCount >= 1, "runCount >= 1")
}

func exactVertexLean(mesh *Mesh, vertex int, normal Vec3) float32 {
	lean := -fltMax
	for i := 0; i < int(mesh.Data.TriangleCount); i++ {
		triangle := b3GetMeshTriangle(mesh, i)
		indices := [3]int{triangle.I1, triangle.I2, triangle.I3}
		k := -1
		if indices[0] == vertex {
			k = 0
		} else if indices[1] == vertex {
			k = 1
		} else if indices[2] == vertex {
			k = 2
		}
		if k < 0 {
			continue
		}

		next := (k + 1) % 3
		previous := (k + 2) % 3
		edges := [2]Vec3{
			Sub(triangle.Vertices[next], triangle.Vertices[k]),
			Sub(triangle.Vertices[previous], triangle.Vertices[k]),
		}
		edgeIndices := [2]int{k, previous}
		faceNormal := b3MakeNormalFromPoints(triangle.Vertices[0], triangle.Vertices[1], triangle.Vertices[2])

		for j := 0; j < 2; j++ {
			lean = MaxFloat(lean, Dot(normal, Normalize(edges[j])))

			var neighborNormal Vec3
			if !b3GetMeshNeighborNormal(mesh, i, edgeIndices[j], &neighborNormal) {
				lean = MaxFloat(lean, -Dot(normal, faceNormal))
			}
		}
	}
	return lean
}

func meshNextRandom(state *uint32) uint32 {
	*state = *state*1664525 + 1013904223
	return *state
}

func meshRandomFloat(state *uint32) float32 {
	return float32(meshNextRandom(state)>>8)/float32(1<<24)*2.0 - 1.0
}

func vertexRingMatches(data *MeshData, scale Vec3, insideCount, outsideCount *int) bool {
	mesh := Mesh{Data: data, Scale: scale}

	s := Abs(scale)
	spread := MaxFloat(s.X, MaxFloat(s.Y, s.Z)) / MinFloat(s.X, MinFloat(s.Y, s.Z))
	const tolerance float32 = 0.0175
	margin := 0.025 * spread
	var state uint32 = 12345

	for i := 0; i < int(data.TriangleCount); i++ {
		triangle := b3GetMeshTriangle(&mesh, i)
		indices := [3]int{triangle.I1, triangle.I2, triangle.I3}
		faceNormal := b3MakeNormalFromPoints(triangle.Vertices[0], triangle.Vertices[1], triangle.Vertices[2])

		for k := 0; k < 3; k++ {
			var samples [24]Vec3
			sampleCount := 0
			samples[sampleCount] = faceNormal
			sampleCount++

			for j := 0; j < int(data.TriangleCount) && sampleCount < 12; j++ {
				other := b3GetMeshTriangle(&mesh, j)
				if j == i || (other.I1 != indices[k] && other.I2 != indices[k] && other.I3 != indices[k]) {
					continue
				}
				otherNormal := b3MakeNormalFromPoints(other.Vertices[0], other.Vertices[1], other.Vertices[2])
				samples[sampleCount] = otherNormal
				sampleCount++
				samples[sampleCount] = Normalize(Add(faceNormal, otherNormal))
				sampleCount++
			}

			for sampleCount < 24 {
				tilt := Vec3{X: meshRandomFloat(&state), Y: meshRandomFloat(&state), Z: meshRandomFloat(&state)}
				amount := float32(1.0)
				if sampleCount%2 == 0 {
					amount = 0.1
				}
				samples[sampleCount] = Normalize(MulAdd(faceNormal, amount, tilt))
				sampleCount++
			}

			for j := 0; j < sampleCount; j++ {
				normal := samples[j]
				lean := exactVertexLean(&mesh, indices[k], normal)
				admit := b3IsInMeshVertexRing(&mesh, i, k, normal, tolerance)

				if lean <= tolerance-margin {
					*insideCount++
					if !admit {
						return false
					}
				} else if lean > tolerance+margin {
					*outsideCount++
					if admit {
						return false
					}
				}
			}
		}
	}
	return true
}

func meshVertexRing(t *testing.T) {
	vertices, indices := makeValley()
	def := makeValleyDef(vertices, indices)

	meshes := []*MeshData{
		CreateMesh(&def, nil),
		CreateBoxMesh(Vec3Zero, Vec3{X: 1.0, Y: 2.0, Z: 3.0}, true),
		CreateWaveMesh(8, 8, 1.0, 0.5, 0.2, 0.15),
		CreateTorusMesh(8, 6, 2.0, 0.5),
		CreateGridMesh(4, 4, 1.0, 0, true),
	}

	scales := []Vec3{
		{X: 1.0, Y: 1.0, Z: 1.0}, {X: 3.0, Y: 3.0, Z: 3.0}, {X: -1.0, Y: 1.0, Z: 1.0},
		{X: 2.0, Y: 0.5, Z: 1.5}, {X: 0.5, Y: -2.0, Z: 1.0}, {X: -1.0, Y: -1.0, Z: -1.0},
	}

	for _, m := range meshes {
		testEnsure(t, m != nil, "m != nil")
		for _, s := range scales {
			insideCount := 0
			outsideCount := 0
			testEnsure(t, vertexRingMatches(m, s, &insideCount, &outsideCount), "vertexRingMatches")
			testEnsure(t, insideCount > 0 && outsideCount > 0, "insideCount > 0 && outsideCount > 0")
		}
		DestroyMesh(m)
	}

	bare := CreateGridMesh(4, 4, 1.0, 0, false)
	mesh := Mesh{Data: bare, Scale: Vec3One}
	testEnsure(t, b3IsInMeshVertexRing(&mesh, 0, 0, Vec3{X: 1.0, Y: 0.0, Z: 0.0}, 0.0175), "bare mesh admits every normal")
	DestroyMesh(bare)
}

func meshGhostOracle(t *testing.T) {
	ghostBudget := [oracleSceneCount]int{0, 0, 0, 0, 0, 0, 0, 1}
	missedBudget := [oracleSceneCount]int{0, 0, 0, 0, 0, 0, 0, 0}

	for scene := oracleScene(0); scene < oracleSceneCount; scene++ {
		mesh := createOracleMesh(scene)
		testEnsure(t, mesh != nil, "oracle mesh != nil")

		scan := scanGhostOracle(mesh, scene, oracleScanPoses)
		DestroyMesh(mesh)

		if scan.validCount <= oracleScanPoses/2 || scan.rawGhostPoses == 0 || scan.ghostPoses != ghostBudget[scene] ||
			scan.missedPoses != missedBudget[scene] {
			t.Logf("oracle %s: valid %d, unhandled ghosts %d, ghosts %d of %d (first pose %d), missed %d of %d (first pose %d)",
				gOracleSceneNames[scene], scan.validCount, scan.rawGhostPoses, scan.ghostPoses, ghostBudget[scene],
				scan.firstGhost, scan.missedPoses, missedBudget[scene], scan.firstMissed)
		}

		testEnsure(t, scan.validCount > oracleScanPoses/2, "scan.validCount > oracleScanPoses/2")
		testEnsure(t, scan.rawGhostPoses > 0, "scan.rawGhostPoses > 0")
		testEnsure(t, scan.ghostPoses <= ghostBudget[scene], "scan.ghostPoses <= ghostBudget[scene]")
		testEnsure(t, scan.missedPoses <= missedBudget[scene], "scan.missedPoses <= missedBudget[scene]")
	}
}

func TestMesh(t *testing.T) {
	t.Run("MeshDenseStride", meshDenseStride)
	t.Run("MeshFatStride", meshFatStride)
	t.Run("MeshStrideWeld", meshStrideWeld)
	t.Run("MeshClockWise", meshClockWise)
	t.Run("MeshClockWiseIgnored", meshClockWiseIgnored)
	t.Run("MeshClockWiseStrideWeld", meshClockWiseStrideWeld)
	t.Run("MeshCreators", meshCreators)
	t.Run("MeshWideHullSlide", meshWideHullSlide)
	t.Run("MeshManyTriangles", meshManyTriangles)
	t.Run("MeshEdgeAngles", meshEdgeAngles)
	t.Run("MeshVertexRing", meshVertexRing)
	t.Run("MeshSphereOnRidge", meshSphereOnRidge)
	t.Run("MeshHullOnSaddleRidge", meshHullOnSaddleRidge)
	t.Run("MeshCapsuleOverCrest", meshCapsuleOverCrest)
	t.Run("MeshApexContact", meshApexContact)
	t.Run("MeshPeelCylinder", meshPeelCylinder)
	t.Run("MeshGhostOracle", meshGhostOracle)
}
