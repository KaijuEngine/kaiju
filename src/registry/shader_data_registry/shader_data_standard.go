/******************************************************************************/
/* shader_data_standard.go                                                    */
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
		return &ShaderDataStandard{
			ShaderDataBase: rendering.NewShaderDataBase(),
			Color:          matrix.ColorWhite(),
		}
	}, fallback)
}

type ShaderDataStandard struct {
	rendering.ShaderDataBase `visible:"false"`

	Color matrix.Color            `tip:"Multiply the surface color by this RGBA tint. White preserves the original color."`
	Flags StandardShaderDataFlags `visible:"false"`
}

// Basic has a single diffuse texture. Match the nonmetallic surface used
// for indirect receivers in basic.frag.
func (s *ShaderDataStandard) RayPBRFactors() (matrix.Color, matrix.Vec4) {
	return s.Color, matrix.Vec4{0, .5, 0, 1}
}

func (ShaderDataStandard) Size() int {
	return int(rendering.ShaderBaseDataSize +
		unsafe.Sizeof(ShaderDataStandard{}.Color) +
		unsafe.Sizeof(ShaderDataStandard{}.Flags))
}
