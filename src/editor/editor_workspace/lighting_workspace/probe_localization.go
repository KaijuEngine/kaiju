package lighting_workspace

import (
	"strings"

	"kaijuengine.com/localization"
)

// Job states and saved bake reports are also read by automation. Translate
// only known display strings here, leaving the underlying report untouched.
func probeLabel(m *localization.Messages, english string) string {
	if m.Locale() == "" {
		return english
	}
	switch english {
	case "static":
		return lightingLabel(m, "Static")
	case "dynamic":
		return lightingLabel(m, "Dynamic")
	case "auto":
		return lightingLabel(m, "Automatic")
	case "hardware":
		return lightingLabel(m, "GPU hardware RT")
	case "compute":
		return lightingLabel(m, "GPU compute")
	case "cpu":
		return "CPU"
	case "running":
		return m.Label("editor.lightDetail.running", english)
	case "complete":
		return m.Label("editor.lightDetail.complete", english)
	case "cancelled":
		return m.Label("editor.lightDetail.cancelled", english)
	case "failed":
		return m.Label("editor.lightDetail.failed", english)
	case "disabled":
		return m.Label("editor.lightDetail.off", english)
	case "fixed geometry":
		return m.Label("editor.lightDetail.fixed", english)
	case "moving parent":
		return m.Label("editor.lightDetail.parent", english)
	case "transform animation target":
		return m.Label("editor.lightDetail.animationTarget", english)
	case "moving physics body":
		return m.Label("editor.lightDetail.body", english)
	case "transform animation":
		return m.Label("editor.lightDetail.transform", english)
	case "animated mesh":
		return m.Label("editor.lightDetail.mesh", english)
	case "GI Contribution override":
		return m.Label("editor.lightDetail.contribution", english)
	case "Coarser base spacing":
		return m.Label("editor.lightDetail.coarse", english)
	case "Local detail exceeds budget":
		return m.Label("editor.lightDetail.detailLimit", english)
	case "Overlapping volumes":
		return m.Label("editor.lightDetail.overlap", english)
	case "Light exceeds coverage":
		return m.Label("editor.lightDetail.exceeds", english)
	case "all GI probes are excluded":
		return m.Label("editor.lightDetail.allExcluded", english)
	case "GI memory or region budget limited automatic local detail.":
		return m.Label("editor.lightDetail.limited", english)
	case "ray tracing disabled by KAIJU_RAY_TRACING":
		return m.Label("editor.lightDetail.rayOff", english)
	case "ray tracing not requested at startup":
		return m.Label("editor.lightDetail.rayStartup", english)
	case "DXR tier 1.1 and shader model 6.5 required":
		return m.Label("editor.lightDetail.dxr", english)
	case "Vulkan 1.2 instance unavailable":
		return m.Label("editor.lightDetail.noVulkan", english)
	case "required Vulkan ray query extensions unavailable":
		return m.Label("editor.lightDetail.noRayExt", english)
	case "ray query features, commands or limits unavailable":
		return m.Label("editor.lightDetail.noRayFeatures", english)
	case "driver rejected ray query device creation":
		return m.Label("editor.lightDetail.rayDriver", english)
	case "no ray renderer configured":
		return m.Label("editor.lightDetail.noRenderer", english)
	case "no ray dispatch recorded":
		return m.Label("editor.lightDetail.noDispatch", english)
	case "dedicated pipeline disabled by KAIJU_RAY_PIPELINE":
		return m.Label("editor.lightDetail.pipeOff", english)
	case "dedicated pipeline not requested at startup":
		return m.Label("editor.lightDetail.pipeStartup", english)
	case "dedicated pipeline extension unavailable":
		return m.Label("editor.lightDetail.noPipeExt", english)
	case "dedicated pipeline features, commands or limits unavailable":
		return m.Label("editor.lightDetail.noPipeFeatures", english)
	case "driver rejected dedicated pipeline device creation":
		return m.Label("editor.lightDetail.pipeDriver", english)
	}
	if count, ok := strings.CutSuffix(english, " excluded probes"); ok {
		return m.FormatLabel("editor.lightDetail.excluded", "{count} excluded probes", localization.Args{"count": count})
	}
	if count, ok := strings.CutSuffix(english, " excluded probes. Check GI coverage at exclusion boundaries."); ok {
		return m.FormatLabel("editor.lightDetail.boundaries", "{count} excluded probes. Check GI coverage at exclusion boundaries.", localization.Args{"count": count})
	}
	if rest, ok := strings.CutPrefix(english, "GI memory budget increased base spacing to "); ok {
		if spacing, ok := strings.CutSuffix(rest, " m. Check coverage near walls."); ok {
			return m.FormatLabel("editor.lightDetail.larger", "GI memory budget increased base spacing to {spacing} m. Check coverage near walls.", localization.Args{"spacing": spacing})
		}
	}
	if rest, ok := strings.CutPrefix(english, "GI coverage ends within range of "); ok {
		if count, _, ok := strings.Cut(rest, " Baked light"); ok {
			return m.FormatLabel("editor.lightDetail.gaps", "Baked lights outside GI coverage: {count}. Check coverage or extend it with an Include volume.", localization.Args{"count": count})
		}
	}
	return english
}
