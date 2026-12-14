//go:build !F64 && !purego

package rendering

import (
	"unsafe"

	"kaijuengine.com/vfx"
)

const (
	spriteStep  = unsafe.Sizeof(vfx.Sprite{})
	spriteAlpha = unsafe.Offsetof(vfx.Sprite{}.Width) - 4
)

//go:noescape
func spriteBoundsSSE2(sprites *vfx.Sprite, n int, out *spriteBounds)

func reduceSpriteBounds(src []vfx.Sprite) (b spriteBounds) {
	spriteBoundsSSE2(&src[0], len(src), &b)
	return b
}
