// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "testing"

var ncBodyNames = []string{
	"crate",
	"barrel",
	"crate",
	"a_very_long_body_name_that_exceeds_any_inline_name_buffer",
}

var ncShapeNames = []string{
	"box_hull",
	"box_hull",
	"crate",
	"a_very_long_shape_name_that_never_fit_the_old_inline_buffer",
}

func ncBuildNamedScene(worldId WorldId) {
	WorldSetGravity(worldId, Vec3{0.0, -10.0, 0.0})

	groundDef := DefaultBodyDef()
	groundDef.Type = StaticBody
	groundId := CreateBody(worldId, &groundDef)
	groundBox := MakeBoxHull(20.0, 1.0, 20.0)
	groundShape := DefaultShapeDef()
	CreateHullShape(groundId, &groundShape, &groundBox.Base)

	boxShape := DefaultShapeDef()
	boxShape.Density = 1.0
	for i := range ncBodyNames {
		box := MakeBoxHull(0.5, 0.5, 0.5)
		bodyDef := DefaultBodyDef()
		bodyDef.Type = DynamicBody
		bodyDef.Position = Pos{0.0, 1.0 + 1.1*float32(i), 0.0}
		bodyDef.Name = ncBodyNames[i]
		bodyId := CreateBody(worldId, &bodyDef)
		boxShape.Name = ncShapeNames[i]
		CreateHullShape(bodyId, &boxShape, &box.Base)
	}
}

func ncCheckReplayNames(t *testing.T, player *RecPlayer) {
	t.Helper()
	for i := range ncBodyNames {
		id := RecPlayerGetBodyId(player, 1+i)
		testEnsure(t, BodyIsValid(id), "BodyIsValid(id)")
		name := BodyGetName(id)
		testEnsure(t, name == ncBodyNames[i], "body name mismatch")

		var shapes [1]ShapeId
		testEnsure(t, BodyGetShapes(id, shapes[:]) == 1, "BodyGetShapes == 1")
		shapeName := ShapeGetName(shapes[0])
		testEnsure(t, shapeName == ncShapeNames[i], "shape name mismatch")
	}
}

func TestNameCacheWorld(t *testing.T) {
	t.Run("NameRoundTrip", func(t *testing.T) {
		rec := CreateRecording(0)
		testEnsure(t, rec != nil, "rec != nil")

		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		ncBuildNamedScene(worldId)

		WorldStartRecording(worldId, rec)
		for i := 0; i < 20; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}
		WorldStopRecording(worldId)
		DestroyWorld(worldId)

		testEnsure(t, ValidateReplay(RecordingGetData(rec), 1), "ValidateReplay")

		player := CreatePlayer(RecordingGetData(rec), 1)
		testEnsure(t, player != nil, "player != nil")

		RecPlayerSeekFrame(player, 20)
		testEnsure(t, !RecPlayerHasDiverged(player), "!HasDiverged")
		ncCheckReplayNames(t, player)

		DestroyPlayer(player)
		DestroyRecording(rec)
	})

	t.Run("RollbackNames", func(t *testing.T) {
		base := GetByteCount()

		rec := CreateRecording(0)
		testEnsure(t, rec != nil, "rec != nil")

		worldDef := DefaultWorldDef()
		worldId := CreateWorld(&worldDef)
		ncBuildNamedScene(worldId)

		for i := 0; i < 10; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}
		WorldStartRecording(worldId, rec)
		const totalFrames = 80
		for i := 0; i < totalFrames; i++ {
			WorldStep(worldId, 1.0/60.0, 4)
		}
		WorldStopRecording(worldId)
		DestroyWorld(worldId)

		player := CreatePlayer(RecordingGetData(rec), 1)
		testEnsure(t, player != nil, "player != nil")

		RecPlayerSeekFrame(player, totalFrames)
		testEnsure(t, !RecPlayerHasDiverged(player), "!HasDiverged")

		targets := []int{10, 60, 5, 70, 1, 40}
		for _, target := range targets {
			RecPlayerSeekFrame(player, target)
			testEnsure(t, RecPlayerGetFrame(player) == target, "frame match")
			testEnsure(t, !RecPlayerHasDiverged(player), "!HasDiverged")
			ncCheckReplayNames(t, player)
		}

		DestroyPlayer(player)
		DestroyRecording(rec)

		testEnsure(t, GetByteCount() == base, "byte count returned to baseline")
	})
}
