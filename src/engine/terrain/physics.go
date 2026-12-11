/******************************************************************************/
/* physics.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package terrain

import (
	"kaijuengine.com/box3d"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// BindCollision installs a static height field. Render uploads may consume the
// dirty rectangle independently of the revision observed by physics.
func (t *Terrain) BindCollision(entry *engine.StagePhysicsEntry, def box3d.ShapeDef) bool {
	if t == nil || t.HeightField == nil || entry == nil || !box3d.BodyIsValid(entry.Body) || box3d.BodyGetType(entry.Body) != box3d.StaticBody {
		return false
	}
	var current box3d.ShapeId
	var previous *HeightField
	var revision uint64
	var scale matrix.Vec3
	refresh := func() {
		nextScale := entry.Entity.Transform.WorldScale()
		field := t.HeightField
		if field == nil || (current != box3d.NullShapeId && !box3d.ShapeIsValid(current)) {
			return
		}
		if previous == field && revision == field.revision && scale == nextScale {
			return
		}
		if nextScale.X() == 0 || nextScale.Y() == 0 || nextScale.Z() == 0 {
			return
		}
		grid, origin, rotation := t.cookHeightField(nextScale)
		next := box3d.CreateHeightFieldShape(entry.Body, &def, grid)
		if next == box3d.NullShapeId {
			return
		}
		if current != box3d.NullShapeId {
			box3d.DestroyShape(current, false)
		}
		entry.SetStaticBodyFrame(origin, rotation)
		current, previous, revision, scale = next, field, field.revision, nextScale
	}
	refresh()
	if current == box3d.NullShapeId {
		return false
	}
	entry.RefreshShape = refresh
	return true
}

// Box3D divides each cell across the opposite diagonal to Kaiju's terrain mesh.
// A quarter turn with transposed samples aligns both triangulations. Mirroring
// one horizontal axis already switches the diagonal.
func (t *Terrain) cookHeightField(scale matrix.Vec3) (*box3d.HeightFieldData, matrix.Vec3, box3d.Quat) {
	field := t.HeightField
	n := field.Resolution
	step := t.Config.WorldSize.Scale(1 / matrix.Float(n-1))
	spacing := box3d.Vec3{X: float32(step.X() * matrix.Abs(scale.X())), Y: 1, Z: float32(step.Y() * matrix.Abs(scale.Z()))}
	origin := matrix.NewVec3(-t.Config.WorldSize.X()/2, 0, -t.Config.WorldSize.Y()/2)
	rotation := box3d.QuatIdentity
	flipX, flipZ := scale.X() < 0, scale.Z() < 0
	quarterTurn := flipX == flipZ
	if quarterTurn {
		spacing.X, spacing.Z = spacing.Z, spacing.X
		origin[2] = -origin[2]
		rotation = box3d.MakeQuatFromAxisAngle(box3d.Vec3AxisY, box3d.PI/2)
	}
	if flipX {
		origin[0] = -origin[0]
	}
	if flipZ {
		origin[2] = -origin[2]
	}
	heights := make([]float32, len(field.Heights))
	for z := range n {
		for x := range n {
			sx, sz := x, z
			if quarterTurn {
				sx, sz = z, n-1-x
			}
			if flipX {
				sx = n - 1 - sx
			}
			if flipZ {
				sz = n - 1 - sz
			}
			heights[x+z*n] = float32(field.Height(sx, sz) * scale.Y())
		}
	}
	low, high := float32(field.MinHeight*scale.Y()), float32(field.MaxHeight*scale.Y())
	grid := box3d.CreateHeightField(&box3d.HeightFieldDef{
		CountX: n, CountZ: n, Scale: spacing, Heights: heights,
		GlobalMinimumHeight: min(low, high), GlobalMaximumHeight: max(low, high),
	})
	return grid, origin, rotation
}
