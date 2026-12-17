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
		return &ShaderDataUnlit{
			ShaderDataBase: rendering.NewShaderDataBase(),
			Color:          matrix.ColorWhite(),
		}
	}, "unlit", "unlit_transparent")
}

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
