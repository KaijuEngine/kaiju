package bench

import (
	"fmt"

	"kaijuengine.com/rendering"
)

// The first two runs differ only in surface sampling. The third restores
// every direct light, as a development build would with an invalid bake.
func init() {
	modes = []mode{{"no-sample", probeMode(true, true)}, {"baked", probeMode(true, false)}, {"live", probeMode(false, false)}}
	probes = func(v *rendering.RenderView) (any, int) { p := v.ProbeStats(); return p, p.UploadedBytes }
	validateRun = func(s sample) error {
		p := s.Probes.(rendering.ProbeStats)
		if ((s.Mode == "vertex" || s.Mode == "auto") && !p.VertexSampling) || (s.Mode == "pixel" && p.VertexSampling) {
			return fmt.Errorf("unexpected sampling path for %s", s.Mode)
		}
		if (s.Mode != "live") != (p.Regions > 0 && p.BufferBytes > 0) {
			return fmt.Errorf("unexpected probe residency during %s: %+v", s.Mode, p)
		}
		if s.RayDispatch || s.UploadPeakBytes != 0 {
			return fmt.Errorf("unexpected ray dispatch or probe upload after warmup during %s", s.Mode)
		}
		return nil
	}
}

func webSampling(mode string) func(*rendering.RenderView) error {
	return func(v *rendering.RenderView) error {
		p := v.Lighting()
		p.BakedGI.Enabled = true
		p.BakedGI.Sampling = mode
		v.SetProbeSamplingDisabled(false)
		return v.SetLighting(p)
	}
}

func probeMode(enabled, disableSampling bool) func(*rendering.RenderView) error {
	return func(v *rendering.RenderView) error {
		p := v.Lighting()
		p.BakedGI.Enabled = enabled
		v.SetProbeSamplingDisabled(disableSampling)
		return v.SetLighting(p)
	}
}
