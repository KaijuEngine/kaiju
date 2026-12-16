/******************************************************************************/
/* shader_data.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

// Package paneldata shares the panel instance layout between native UI and runtime drawings.
package paneldata

import (
	"unsafe"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type ShaderData struct {
	rendering.ShaderDataBase
	UVs           matrix.Vec4
	FgColor       matrix.Color
	BgColor       matrix.Color
	Scissor       matrix.Vec4
	Size2D        matrix.Vec4
	BorderRadius  matrix.Vec4
	BorderSize    matrix.Vec4
	BorderColor   [4]matrix.Color
	BorderLen     matrix.Vec2
	OutlineColor  matrix.Color
	OutlineSize   matrix.Vec2
	BgAtlas       bool
	BgPos, BgSize [2]style.BGDim
}

func (ShaderData) Size() int {
	return int(rendering.ShaderBaseDataSize +
		unsafe.Sizeof(ShaderData{}.UVs) +
		unsafe.Sizeof(ShaderData{}.FgColor) +
		unsafe.Sizeof(ShaderData{}.BgColor) +
		unsafe.Sizeof(ShaderData{}.Scissor) +
		unsafe.Sizeof(ShaderData{}.Size2D) +
		unsafe.Sizeof(ShaderData{}.BorderRadius) +
		unsafe.Sizeof(ShaderData{}.BorderSize) +
		unsafe.Sizeof(ShaderData{}.BorderColor) +
		unsafe.Sizeof(ShaderData{}.BorderLen) +
		unsafe.Sizeof(ShaderData{}.OutlineColor) +
		unsafe.Sizeof(ShaderData{}.OutlineSize))
}
