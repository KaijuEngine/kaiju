package lighting_workspace

import (
	"strings"

	"kaijuengine.com/localization"
)

// Translate profile validation at the UI boundary. The underlying renderer
// errors are also used by the command line and the automation API.
func profileDiagnostic(m *localization.Messages, english string) string {
	if m.Locale() == "" {
		return english
	}
	switch english {
	case "streamingCompressedPoolMiB must be 0 to share the atlas budget or 1 to 4096":
		return m.Label("editor.lightDetail.compressed", english)
	case "lighting values must be finite":
		return m.Label("editor.lightDetail.finite", english)
	case "require 0 < near < distance <= 100000":
		return m.Label("editor.lightDetail.near", english)
	case "choose 32, 64 or 96 MiB of directional depth":
		return m.Label("editor.lightDetail.directional", english)
	case "blend must be 0 to 0.4 and contact 0 to 5 m":
		return m.Label("editor.lightDetail.contact", english)
	case "invalid sun angles":
		return m.Label("editor.lightDetail.sun", english)
	case "baked skylight needs a stage override":
		return m.Label("editor.lightDetail.overrideNeeded", english)
	case "select a quality preset to enable ray tracing":
		return m.Label("editor.lightDetail.selectPreset", english)
	case "reflection and GI distances must be 0.01 to 100000 m":
		return m.Label("editor.lightDetail.distance", english)
	case "maximum reflection roughness must be above 0 and at most 1":
		return m.Label("editor.lightDetail.rough", english)
	case "reflection and GI strengths must be above 0 and at most 4":
		return m.Label("editor.lightDetail.strength", english)
	case "ray tracing samples and maximum lights must each be 1 to 8":
		return m.Label("editor.lightDetail.samples", english)
	case "ray tracing AO strength must be above 0 and at most 1":
		return m.Label("editor.lightDetail.ao", english)
	case "ray tracing sun radius must be 0 to 1 radian and local radius 0 to 100000 m":
		return m.Label("editor.lightDetail.sunRadius", english)
	case "ray tracing distances and AO radius must be 0.01 to 100000 m":
		return m.Label("editor.lightDetail.rayRange", english)
	case "use resolution 16, 24, 32, 40 or 48 and interval 1 to 120":
		return m.Label("editor.lightDetail.resolution", english)
	case "invalid bloom, threshold, contrast, LUT strength or vignette":
		return m.Label("editor.lightDetail.post", english)
	case "exposure must be .01..16, saturation and tint 0..4":
		return m.Label("editor.lightDetail.exposure", english)
	case "reflection intensity must be in [0,64] and rotation in [-360,360]":
		return m.Label("editor.lightDetail.reflectionRange", english)
	case "reflection normalFilter and foliage must be in [0,1]":
		return m.Label("editor.lightDetail.foliage", english)
	case "missing GI bake":
		return m.Label("editor.lightDetail.missingBake", english)
	case "bakedGI.spacing must be 0 for automatic or 0.01 to 1024 metres":
		return m.Label("editor.lightDetail.spacing", english)
	case "atmosphere.daySeconds must be zero or at least one":
		return m.Label("editor.lightDetail.skyDay", english)
	case "atmosphere.samples must be zero or 4 to 64":
		return m.Label("editor.lightDetail.skySamples", english)
	case "giTargetFPS must be 0 for auto or 1 to 1000":
		return automaticRange(m, lightingLabel(m, "Target FPS (0 auto)"), 1000)
	case "streamingPoolMiB must be 0 for auto or 1 to 4096":
		return automaticRange(m, "streamingPoolMiB", 4096)
	case "streamingUploadsPerFrame must be 0 for auto or 1 to 1024":
		return automaticRange(m, "streamingUploadsPerFrame", 1024)
	case "bakedGI.memoryMiB must be 0 for automatic or 1 to 512":
		return automaticRange(m, lightingLabel(m, "Memory (MiB)"), 512)
	}
	if field, bounds, ok := strings.Cut(english, " must be "); ok {
		if min, max, ok := strings.Cut(bounds, " to "); ok {
			switch field {
			case "detail":
				field = lightingLabel(m, "Shadow detail")
			case "minimum radius":
				field = lightingLabel(m, "Far cutoff (texels)")
			case "pages":
				field = lightingLabel(m, "Pages per frame")
			case "indirect samples":
				field = lightingLabel(m, "Samples (1–4)")
			case "ray tracing history weight":
				field = lightingLabel(m, "History (0–0.98)")
			case "bakedGI.samples":
				field = lightingLabel(m, "Samples")
			case "bakedGI.bounces":
				field = lightingLabel(m, "Bounces")
			case "bakedGI.workers":
				field = lightingLabel(m, "CPU workers")
			case "bakedGI.strength":
				field = lightingLabel(m, "Strength")
			case "distance":
				field = lightingLabel(m, "Distance (m)")
			case "intensity":
				field = lightingLabel(m, "Intensity")
			case "strength":
				field = lightingLabel(m, "Occlusion strength")
			case "indoor":
				field = lightingLabel(m, "Indoor fill")
			case "outdoor":
				field = lightingLabel(m, "Outdoor gain")
			case "transmission":
				field = lightingLabel(m, "Transmission")
			case "red":
				field = lightingLabel(m, "Red")
			case "green":
				field = lightingLabel(m, "Green")
			case "blue":
				field = lightingLabel(m, "Blue")
			case "screenRadius":
				field = lightingLabel(m, "Screen range (m)")
			case "screenStrength":
				field = lightingLabel(m, "Screen strength")
			case "atmosphere.fogColor channels":
				field = lightingLabel(m, "Color RGB")

			default:
				if !strings.HasPrefix(field, "atmosphere.") {
					return english
				}
			}
			return m.FormatLabel("editor.lightDetail.range", "{field} must be {min} to {max}", localization.Args{"field": field, "min": min, "max": max})
		}
	}
	return probeLabel(m, english)
}

func automaticRange(m *localization.Messages, field string, max int) string {
	return m.FormatLabel("editor.lightDetail.autoRange", "{field} must be 0 for auto or 1 to {max}", localization.Args{"field": field, "max": max})
}
