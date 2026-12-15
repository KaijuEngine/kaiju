package shader_data_registry

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() {
	register(func() rendering.DrawInstance {
		return &ShaderDataWorldMarker{ShaderDataBase: rendering.NewShaderDataBase(),
			Color: matrix.ColorWhite(), Style: matrix.Vec4{0, 24, 1, 0}}
	}, "world_marker")
}

// Both passes consume the same record. Style is atlas cell, size in pixels,
// occlusion mode and interaction flags.
type ShaderDataWorldMarker struct {
	rendering.ShaderDataBase `visible:"false"`
	Color                    matrix.Color
	Style                    matrix.Vec4
	PickID                   uint32
}

func (ShaderDataWorldMarker) Size() int {
	return int(rendering.ShaderBaseDataSize + unsafe.Sizeof(matrix.Color{}) +
		unsafe.Sizeof(matrix.Vec4{}) + unsafe.Sizeof(uint32(0)))
}
