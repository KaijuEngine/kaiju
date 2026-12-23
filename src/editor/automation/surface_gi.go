package automation

import (
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

// SurfaceGIReport snapshots the most recent field on a particular view.
// A profile request alone cannot establish that the field was published.
func SurfaceGIReport(view *rendering.RenderView) Args {
	if view == nil {
		return Args{"available": false, "active": false, "fallback": "no active Stage view"}
	}
	return surfaceReport(view.SurfaceGIStatus())
}

// SurfaceGIFallback distinguishes a missing field from a successful zero-light scene.
func SurfaceGIFallback(request lighting.SurfaceGI, s rendering.SurfaceGIStats) string {
	if !request.Enabled() {
		return ""
	}
	if request != s.Applied || s.Fallback == "" && (s.Orders != request.Orders || s.Sites == 0 || s.Updates == 0) {
		return "no matching surface field recorded for this view"
	}
	return s.Fallback
}

func surfaceReport(request lighting.SurfaceGI, s rendering.SurfaceGIStats) Args {
	if !request.Enabled() || request != s.Applied {
		s = rendering.SurfaceGIStats{}
	}
	reason := SurfaceGIFallback(request, s)
	return Args{
		"available": true, "requested": request, "active": request.Enabled() && reason == "", "fallback": reason,
		"orders": s.Orders, "sites": s.Sites, "faces": s.Faces, "lights": s.Lights, "donors": s.Donors,
		"skipped": s.Skipped, "updates": s.Updates, "feedbackAge": s.FeedbackAge,
		"cpuBytes": s.CPUBytes, "gpuBytes": s.GPUBytes, "uploadedBytes": s.UploadedBytes,
	}
}
