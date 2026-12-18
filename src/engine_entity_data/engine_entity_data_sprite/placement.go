package engine_entity_data_sprite

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func (d SpriteRendererEntityData) DrawOrder(world matrix.Mat4, id string) rendering.DrawOrder {
	order := rendering.DrawOrder{Layer: d.SortingLayer, LayerName: d.LayerName, Order: d.Order, Group: d.SortingGroup, GroupOrder: d.GroupOrder, SortY: d.SortY, SortOrigin: d.SortOrigin, Entity: id}
	order.UpdateY(world)
	return order
}

// DisplayPosition evaluates the visual pivot for a camera. SnapPPU is the
// effective resolution of that view, or zero for continuous positioning.
func (d SpriteRendererEntityData) DisplayPosition(world matrix.Mat4, camera matrix.Vec3, snapPPU matrix.Float) matrix.Vec3 {
	point := world.ExtractPosition()
	for axis := range 2 {
		factor := d.Parallax[axis]
		if d.CameraRelative {
			factor = 0
		}
		point[axis] += (1 - factor) * camera[axis]
		if snapPPU > 0 {
			point[axis] = matrix.Round(point[axis]*snapPPU) / snapPPU
		}
	}
	return point
}

func (d SpriteRendererEntityData) placement(q visual2d.Quad, sourcePPU matrix.Float) rendering.ViewModel {
	return func(world matrix.Mat4, source any, instance rendering.DrawInstance) matrix.Mat4 {
		if container, ok := source.(*cameras.Container); ok && container != nil {
			source = container.Camera
		}
		camera, ok := source.(cameras.Camera)
		if !ok {
			return world
		}
		ppu := cameras.SpritePixelsPerUnit(camera)
		if d.PixelSnap && ppu <= 0 {
			ppu = sourcePPU
		}
		world.SetTranslation(d.DisplayPosition(world, camera.Position(), ppu))
		// A nil instance asks for the authored pivot before tile expansion.
		if instance == nil || !d.RepeatX && !d.RepeatY {
			return world
		}
		model, count := d.repeatModel(world, q, camera)
		if data, ok := instance.(*shader_data_registry.ShaderDataOrderedSprite); ok {
			data.Repeat = matrix.Vec4{count[0], count[1], 0, 0}
		}
		return model
	}
}

// Keep one quad and one draw per background. An odd number of repeats around
// the nearest whole tile keeps the texture phase stable as the camera moves
// or changes aspect. Coverage is evaluated in the local sprite plane.
func (d SpriteRendererEntityData) repeatModel(world matrix.Mat4, q visual2d.Quad, cam cameras.Camera) (matrix.Mat4, matrix.Vec2) {
	count := matrix.Vec2{1, 1}
	proj := cam.Projection()
	viewModel := matrix.Mat4Multiply(world, cam.View())
	depth := viewModel.ExtractPosition()[2]
	span := matrix.Float(1)
	if !cam.IsOrthographic() {
		span = matrix.Abs(depth)
	}
	if proj[0] == 0 || proj[5] == 0 {
		return world, count
	}
	inv := viewModel.Inverted()
	center := inv.TransformPoint(matrix.Vec3{0, 0, depth})
	right := inv.TransformPoint(matrix.Vec3{span / proj[0], 0, depth}).Subtract(center)
	up := inv.TransformPoint(matrix.Vec3{0, span / proj[5], depth}).Subtract(center)
	offset := matrix.Vec3{}
	for i, repeat := range [2]bool{d.RepeatX, d.RepeatY} {
		if !repeat {
			continue
		}
		n := matrix.Ceil((matrix.Abs(right[i]) + matrix.Abs(up[i])) / q.Size[i])
		shift := matrix.Round((center[i] - q.Center[i]) / q.Size[i])
		if matrix.IsNaN(n) || matrix.IsInf(n, 0) || matrix.IsNaN(shift) || matrix.IsInf(shift, 0) {
			return world, matrix.Vec2{1, 1}
		}
		count[i] = 2*n + 3
		offset[i] = shift*q.Size[i] + (1-count[i])*q.Center[i]
	}
	local := matrix.Mat4Identity()
	local.Scale(matrix.Vec3{count[0], count[1], 1})
	local.SetTranslation(offset)
	return matrix.Mat4Multiply(local, world), count
}
