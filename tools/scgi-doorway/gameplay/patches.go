//go:build scgi || android

package gameplay

import "kaijuengine.com/rendering"

func patchSettings(c *CameraRoute) rendering.SurfaceGISettings {
	return rendering.SurfaceGISettings{Mode: rendering.SurfaceGILive, PatchSize: c.PatchSize, Directions: c.Rays}
}
