//go:build !amd64 || F64 || purego

package rendering

import "kaijuengine.com/vfx"

func reduceSpriteBounds(src []vfx.Sprite) spriteBounds {
	return spriteBoundsScalar(src)
}
