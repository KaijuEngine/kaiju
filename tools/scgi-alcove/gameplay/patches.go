package gameplay

import "kaijuengine.com/rendering"

func patchSettings(c *CameraRoute) rendering.SurfaceGISettings {
	if run.Variant == "low" {
		return rendering.SurfaceCacheLow()
	}
	s := rendering.SurfaceCacheMedium()
	s.PatchSize, s.Directions = c.PatchSize, c.Rays
	s.MultiBounce = run.Variant != "one" && run.Variant != "filter"
	s.SpatialFilter = run.Variant != "one" && run.Variant != "raw"
	return s
}
