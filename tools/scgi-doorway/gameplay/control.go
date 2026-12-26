//go:build !scgi && !android

package gameplay

import "kaijuengine.com/rendering"

func patchSettings(*CameraRoute) rendering.SurfaceGISettings {
	panic("build with -tags=scgi for Surface Cache lighting")
}
