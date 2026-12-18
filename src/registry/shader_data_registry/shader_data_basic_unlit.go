/******************************************************************************/
/* shader_data_basic_unlit.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package shader_data_registry

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	register(func() rendering.DrawInstance {
		return &ShaderDataOrderedSprite{ShaderDataBase: rendering.NewShaderDataBase(), Repeat: matrix.Vec4{1, 1, 0, 0}}
	}, "sprite_ordered")
	register(func() rendering.DrawInstance {
		return &ShaderDataUnlit{
			ShaderDataBase: rendering.NewShaderDataBase(),
			Color:          matrix.ColorWhite(),
		}
	}, "unlit", "unlit_transparent")
}

// The ordered variant uses vertex color for tint. The unlit instance color
// slot instead carries per-view tile counts for the repeating background.
type ShaderDataOrderedSprite struct {
	rendering.ShaderDataBase
	Repeat matrix.Vec4
	UVs    matrix.Vec4
	Flags  StandardShaderDataFlags
}

func (ShaderDataOrderedSprite) Size() int { return ShaderDataUnlit{}.Size() }

type ShaderDataUnlit struct {
	rendering.ShaderDataBase `visible:"false"`

	Color matrix.Color            `tip:"Multiply the surface color by this RGBA tint. White preserves the original color."`
	UVs   matrix.Vec4             `default:"0,0,1,1" tip:"Set the texture region as a U and V offset followed by its width and height in normalized texture coordinates."`
	Flags StandardShaderDataFlags `visible:"false"`
}

func (ShaderDataUnlit) Size() int {
	return int(rendering.ShaderBaseDataSize +
		unsafe.Sizeof(ShaderDataUnlit{}.Color) +
		unsafe.Sizeof(ShaderDataUnlit{}.UVs) +
		unsafe.Sizeof(ShaderDataUnlit{}.Flags))
}
