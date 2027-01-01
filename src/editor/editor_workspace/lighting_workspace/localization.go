package lighting_workspace

import (
	"slices"
	"strings"

	"kaijuengine.com/localization"
)

// Only editor-owned descriptors pass through this function. Asset labels,
// option values, profile keys and IDs belong to the project.
func lightingLabel(m *localization.Messages, english string) string {
	switch english {
	case "Camera":
		return m.Label("editor.camera", english)
	case "Shaded":
		return m.Label("editor.shaded", english)
	case "Materials":
		return m.Label("editor.tab.material", english)
	case "Pages per frame":
		return m.Label("editor.lighting.pages", english)
	case "Enabled":
		return m.Label("editor.lighting.enabled", english)
	case "Spacing (m)":
		return m.Label("editor.field.spacing", english)
	case "Memory (MiB)":
		return m.Label("editor.field.memory", english)
	case "Samples":
		return m.Label("editor.field.samples", english)
	case "Bounces":
		return m.Label("editor.field.bounces", english)
	case "CPU workers":
		return m.Label("editor.field.cPUWorkers", english)
	case "Seed":
		return m.Label("editor.field.seed", english)
	case "Strength":
		return m.Label("editor.field.strength", english)
	case "Air & fog":
		return m.Label("editor.field.airFog", english)
	case "Atmosphere":
		return m.Label("editor.field.atmosphere", english)
	case "Stage sun":
		return m.Label("editor.field.stageSun", english)
	case "Show World HDR":
		return m.Label("editor.field.showWorldHDR", english)
	case "Air density":
		return m.Label("editor.field.airDensity", english)
	case "Aerosol haze":
		return m.Label("editor.field.aerosolHaze", english)
	case "Sky strength":
		return m.Label("editor.field.skyStrength", english)
	case "Time of day":
		return m.Label("editor.field.timeOfDay", english)
	case "Animate sun":
		return m.Label("editor.field.animateSun", english)
	case "Height fog and light shafts":
		return m.Label("editor.field.heightFogAndLightShafts", english)
	case "Exponential squared":
		return m.Label("editor.field.exponentialSquared", english)
	case "Density (1/m)":
		return m.Label("editor.field.density", english)
	case "Base height (m)":
		return m.Label("editor.field.baseHeight", english)
	case "Height falloff (1/m)":
		return m.Label("editor.field.heightFalloff", english)
	case "Start (m)":
		return m.Label("editor.field.start", english)
	case "Color RGB":
		return m.Label("editor.field.colorRGB", english)
	case "Shaft strength":
		return m.Label("editor.field.shaftStrength", english)
	case "Local fog":
		return m.Label("editor.field.localFog", english)
	case "Center XYZ":
		return m.Label("editor.field.centerXYZ", english)
	case "Radius (m)":
		return m.Label("editor.field.radius", english)
	case "Reflections and surface detail":
		return m.Label("editor.field.reflectionsAndSurfaceDetail", english)
	case "Intensity":
		return m.Label("editor.field.intensity", english)
	case "Normal filter":
		return m.Label("editor.field.normalFilter", english)
	case "Leaf scattering":
		return m.Label("editor.field.leafScattering", english)
	case "World HDR":
		return m.Label("editor.field.worldHDR", english)
	case "Local reflection probes":
		return m.Label("editor.field.localReflectionProbes", english)
	case "Probe HDR":
		return m.Label("editor.field.probeHDR", english)
	case "Bypass all passes":
		return m.Label("editor.field.bypassAllPasses", english)
	case "Exposure and tone mapping":
		return m.Label("editor.field.exposureAndToneMapping", english)
	case "Auto exposure":
		return m.Label("editor.field.autoExposure", english)
	case "Exposure":
		return m.Label("editor.field.exposure", english)
	case "Tone map":
		return m.Label("editor.field.toneMap", english)
	case "Bloom":
		return m.Label("editor.field.bloom", english)
	case "Bloom threshold":
		return m.Label("editor.field.bloomThreshold", english)
	case "Vignette":
		return m.Label("editor.field.vignette", english)
	case "Color grading":
		return m.Label("editor.field.colorGrading", english)
	case "Contrast":
		return m.Label("editor.field.contrast", english)
	case "Saturation":
		return m.Label("editor.field.saturation", english)
	case "Tint RGB":
		return m.Label("editor.field.tintRGB", english)
	case "LUT strength":
		return m.Label("editor.field.lUTStrength", english)
	case "3D grading LUT":
		return m.Label("editor.field.3DGradingLUT", english)
	case "Local camera grades":
		return m.Label("editor.field.localCameraGrades", english)
	case "Rays":
		return m.Label("editor.field.rays", english)
	case "Ray tracing":
		return m.Label("editor.field.rayTracing", english)
	case "Base quality":
		return m.Label("editor.field.baseQuality", english)
	case "View range (m)":
		return m.Label("editor.field.viewRange", english)
	case "Animated meshes":
		return m.Label("editor.field.animatedMeshes", english)
	case "Foliage":
		return m.Label("editor.field.foliage", english)
	case "Reflections":
		return m.Label("editor.field.reflections", english)
	case "Reach (m)":
		return m.Label("editor.field.reach", english)
	case "Max roughness":
		return m.Label("editor.field.maxRoughness", english)
	case "Soft shadows":
		return m.Label("editor.field.softShadows", english)
	case "Directional lights":
		return m.Label("editor.field.directionalLights", english)
	case "Shadow reach (m)":
		return m.Label("editor.field.shadowReach", english)
	case "Sun radius (rad)":
		return m.Label("editor.field.sunRadius", english)
	case "Local lights":
		return m.Label("editor.field.localLights", english)
	case "Max lights (1–8)":
		return m.Label("editor.field.maxLights", english)
	case "Light radius (m)":
		return m.Label("editor.field.lightRadius", english)
	case "Contact and ambient occlusion":
		return m.Label("editor.field.contactAndAmbientOcclusion", english)
	case "Contact shadows":
		return m.Label("editor.field.contactShadows", english)
	case "Contact reach (m)":
		return m.Label("editor.field.contactReach", english)
	case "Ambient occlusion":
		return m.Label("editor.field.ambientOcclusion", english)
	case "AO radius (m)":
		return m.Label("editor.field.aORadius", english)
	case "AO strength":
		return m.Label("editor.field.aOStrength", english)
	case "Filtering":
		return m.Label("editor.field.filtering", english)
	case "Denoise":
		return m.Label("editor.field.denoise", english)
	case "History (0–0.98)":
		return m.Label("editor.field.history", english)
	case "Enable GI":
		return m.Label("editor.field.enableGI", english)
	case "GI quality":
		return m.Label("editor.field.gIQuality", english)
	case "GI reach (m)":
		return m.Label("editor.field.gIReach", english)
	case "GI strength":
		return m.Label("editor.field.gIStrength", english)
	case "Texture filtering":
		return m.Label("editor.field.textureFiltering", english)
	case "Tracing path":
		return m.Label("editor.field.tracingPath", english)
	case "Ray reflections":
		return m.Label("editor.field.rayReflections", english)
	case "Occlusion strength":
		return m.Label("editor.field.occlusionStrength", english)
	case "Distance (m)":
		return m.Label("editor.field.distance", english)
	case "Indoor fill":
		return m.Label("editor.field.indoorFill", english)
	case "Outdoor gain":
		return m.Label("editor.field.outdoorGain", english)
	case "Transmission":
		return m.Label("editor.field.transmission", english)
	case "Red":
		return m.Label("editor.field.red", english)
	case "Green":
		return m.Label("editor.field.green", english)
	case "Blue":
		return m.Label("editor.field.blue", english)
	case "Update interval":
		return m.Label("editor.field.updateInterval", english)
	case "Screen range (m)":
		return m.Label("editor.field.screenRange", english)
	case "Screen strength":
		return m.Label("editor.field.screenStrength", english)
	case "Near range (m)":
		return m.Label("editor.field.nearRange", english)
	case "Shadow distance (m)":
		return m.Label("editor.field.shadowDistance", english)
	case "Shadow detail":
		return m.Label("editor.field.shadowDetail", english)
	case "Far cutoff (texels)":
		return m.Label("editor.field.farCutoff", english)
	case "Atlas target":
		return m.Label("editor.field.atlasTarget", english)
	case "Compressed pool":
		return m.Label("editor.field.compressedPool", english)
	case "Hour (0 to 24)":
		return m.Label("editor.field.hour", english)
	case "Day length (s)":
		return m.Label("editor.field.dayLength", english)
	case "Zero seconds holds the chosen hour. Use Shadows to set the noon angles.":
		return m.Label("editor.field.freeze", english)
	case "Steps (0 or 4–64)":
		return m.Label("editor.field.steps", english)
	case "Rotation (degrees)":
		return m.Label("editor.field.rotation", english)
	case "Import a Radiance panorama. Clear it to use the procedural sky.":
		return m.Label("editor.field.radiance", english)
	case "Base quality keeps GI tuning. Advanced adds reflections.":
		return m.Label("editor.field.qualityHelp", english)
	case "Samples (1–8)":
		return m.Label("editor.field.samples8", english)
	case "Strength (0–4)":
		return m.Label("editor.field.strength4", english)
	case "Samples (1–4)":
		return m.Label("editor.field.samples4", english)
	case "Target FPS (0 auto)":
		return m.Label("editor.field.fps", english)
	case "Advanced settings also affect Rays. Save to apply changes to your game.":
		return m.Label("editor.field.advancedHelp", english)
	case "Transition (0 to 0.4)":
		return m.Label("editor.field.transition", english)
	case "Azimuth (degrees)":
		return m.Label("editor.field.azimuth", english)
	case "Elevation (degrees)":
		return m.Label("editor.field.elevation", english)
	case "All platforms":
		return m.Label("editor.choices.all", english)
	case "Cascades":
		return m.Label("editor.choices.cascades", english)
	case "Contact":
		return m.Label("editor.choices.contact", english)
	case "Off":
		return m.Label("editor.choices.off", english)
	case "Dynamic":
		return m.Label("editor.choices.dynamic", english)
	case "Static":
		return m.Label("editor.choices.static", english)
	case "Baked":
		return m.Label("editor.choices.baked", english)
	case "Sky visibility":
		return m.Label("editor.choices.sky", english)
	case "Bent normals":
		return m.Label("editor.choices.bent", english)
	case "Occlusion":
		return m.Label("editor.choices.occlusion", english)
	case "Low":
		return m.Label("editor.choices.low", english)
	case "Medium":
		return m.Label("editor.choices.medium", english)
	case "High":
		return m.Label("editor.choices.high", english)
	case "Advanced":
		return m.Label("editor.choices.advanced", english)
	case "Custom":
		return m.Label("editor.choices.custom", english)
	case "GI only":
		return m.Label("editor.choices.gi", english)
	case "Coverage":
		return m.Label("editor.choices.coverage", english)
	case "GI off":
		return m.Label("editor.choices.giOff", english)
	case "Device default":
		return m.Label("editor.choices.device", english)
	case "Trilinear":
		return m.Label("editor.choices.trilinear", english)
	case "Ray queries":
		return m.Label("editor.choices.query", english)
	case "Ray pipeline":
		return m.Label("editor.choices.pipeline", english)
	case "Automatic":
		return m.Label("editor.choices.auto", english)
	case "GPU compute":
		return m.Label("editor.choices.compute", english)
	case "Draft":
		return m.Label("editor.choices.draft", english)
	case "Production":
		return m.Label("editor.choices.production", english)
	case "Baked GI only":
		return m.Label("editor.choices.bakedOnly", english)
	case "Per pixel":
		return m.Label("editor.choices.pixel", english)
	case "Per vertex":
		return m.Label("editor.choices.vertex", english)
	case "Fog":
		return m.Label("editor.choices.fog", english)
	case "Probe":
		return m.Label("editor.choices.probe", english)
	case "Grade":
		return m.Label("editor.choices.grade", english)
	case "No active caches":
		return m.Label("editor.choices.noCaches", english)
	case "None":
		return m.Label("editor.none", english)
	case "Neutral":
		return m.Label("editor.choices.neutral", english)

	case "Auto":
		return m.Label("editor.choices.auto", "Automatic")
	case "GPU hardware RT":
		return m.Label("editor.lightDetail.hardware", "GPU hardware RT")
	case "2× anisotropic", "4× anisotropic", "8× anisotropic", "16× anisotropic":
		factor, _, _ := strings.Cut(english, "×")
		return m.FormatLabel("editor.lightDetail.filter", "{factor}× anisotropic", localization.Args{"factor": factor})
	case "Lens distortion":
		return m.Label("editor.lightDetail.camera.lensDistortion", english)
	case "Negative bends lines outward, positive inward. Zoom crops the frame.":
		return m.Label("editor.lightDetail.camera.lensDistortion.help", english)
	case "Bend":
		return m.Label("editor.lightDetail.camera.lensDistortion.amount", english)
	case "Bends straight lines outward at negative values and inward at positive values. Zero keeps lines straight.":
		return m.Label("editor.lightDetail.camera.lensDistortion.amount.help", english)
	case "Zoom":
		return m.Label("editor.lightDetail.camera.lensDistortion.zoom", english)
	case "Magnifies the image around its center. A value of 1 keeps the original framing and higher values crop the edges.":
		return m.Label("editor.lightDetail.camera.lensDistortion.zoom.help", english)
	case "Film grain":
		return m.Label("editor.lightDetail.camera.filmGrain", english)
	case "Monochrome grain. Set rate to zero for a fixed pattern.":
		return m.Label("editor.lightDetail.camera.filmGrain.help", english)
	case "Scales the brightness variation of monochrome grain. It is strongest in the midtones. Zero removes the grain.":
		return m.Label("editor.lightDetail.camera.filmGrain.amount.help", english)
	case "Size (px)":
		return m.Label("editor.lightDetail.camera.filmGrain.size", english)
	case "Sets the width and height of a grain cell in pixels. Larger values produce coarser grain.":
		return m.Label("editor.lightDetail.camera.filmGrain.size.help", english)
	case "Frames/s":
		return m.Label("editor.lightDetail.camera.filmGrain.rate", english)
	case "Sets how many times per second the grain pattern changes. Zero freezes the pattern.":
		return m.Label("editor.lightDetail.camera.filmGrain.rate.help", english)
	case "Selects the starting noise pattern. Use the same seed and time to reproduce the same grain.":
		return m.Label("editor.lightDetail.camera.filmGrain.seed.help", english)
	case "Pixelate":
		return m.Label("editor.lightDetail.camera.pixelate", english)
	case "Sample the center of each square block.":
		return m.Label("editor.lightDetail.camera.pixelate.help", english)
	case "Block (px)":
		return m.Label("editor.lightDetail.camera.pixelate.size", english)
	case "Sets the side length of each square block in pixels. Every pixel in a block takes the color at its center.":
		return m.Label("editor.lightDetail.camera.pixelate.size.help", english)
	case "Soft blur":
		return m.Label("editor.lightDetail.camera.blur", english)
	case "Blend the neighboring pixels into the image.":
		return m.Label("editor.lightDetail.camera.blur.help", english)
	case "Radius (px)":
		return m.Label("editor.lightDetail.camera.blur.radius", english)
	case "Sets the spread of the blur samples in pixels. Larger values soften wider details. Zero keeps the image sharp.":
		return m.Label("editor.lightDetail.camera.blur.radius.help", english)
	case "Mix":
		return m.Label("editor.lightDetail.camera.blur.amount", english)
	case "Blends the blurred image with the input. Zero keeps the input and 1 shows only the blur.":
		return m.Label("editor.lightDetail.camera.blur.amount.help", english)
	case "Sharpen":
		return m.Label("editor.lightDetail.camera.sharpen", english)
	case "Increase contrast at edges.":
		return m.Label("editor.lightDetail.camera.sharpen.help", english)
	case "Boosts the difference between each pixel and its neighbors. Higher values emphasize edges. Zero leaves the image unchanged.":
		return m.Label("editor.lightDetail.camera.sharpen.amount.help", english)
	case "Chromatic aberration":
		return m.Label("editor.lightDetail.camera.chromaticAberration", english)
	case "Separate red and blue toward the frame edges.":
		return m.Label("editor.lightDetail.camera.chromaticAberration.help", english)
	case "Offset (px)":
		return m.Label("editor.lightDetail.camera.chromaticAberration.offset", english)
	case "Shifts red and blue in opposite directions by this many pixels at the corners. Negative values reverse the shift. The center stays aligned.":
		return m.Label("editor.lightDetail.camera.chromaticAberration.offset.help", english)
	case "Camera Effect":
		return m.Label("editor.lightDetail.camera.cameraGraph", english)
	case "A saved Material Studio graph. Mix blends the graph output with its input.":
		return m.Label("editor.lightDetail.camera.cameraGraph.help", english)
	case "Blends the saved graph output with the incoming image. Zero keeps the input and 1 uses only the graph output.":
		return m.Label("editor.lightDetail.camera.cameraGraph.mix.help", english)
	case "Software tracing":
		return m.Label("editor.lightDetail.software", english)
	case "Desktop starting point":
		return m.Label("editor.lightDetail.desktop", english)
	case "Dedicated GPU":
		return m.Label("editor.lightDetail.dedicated", english)
	case "Integrated GPU":
		return m.Label("editor.lightDetail.integrated", english)
	}
	return english
}

func localizedNumbers(m *localization.Messages, fields []numberField) []numberField {
	fields = slices.Clone(fields)
	for i := range fields {
		fields[i].Label = lightingLabel(m, fields[i].Label)
		fields[i].Help = lightingFieldHelp(m, fields[i].ID, fields[i].Help)
	}
	return fields
}

func lightingFieldHelp(m *localization.Messages, id, english string) string {
	switch id {
	case "bakeSpacing":
		return m.Label("editor.lighthelp.field.bakeSpacing", english)
	case "bakeMemory":
		return m.Label("editor.lighthelp.field.bakeMemory", english)
	case "bakeSamples":
		return m.Label("editor.lighthelp.field.bakeSamples", english)
	case "bakeBounces":
		return m.Label("editor.lighthelp.field.bakeBounces", english)
	case "bakeWorkers":
		return m.Label("editor.lighthelp.field.bakeWorkers", english)
	case "bakeSeed":
		return m.Label("editor.lighthelp.field.bakeSeed", english)
	case "bakeStrength":
		return m.Label("editor.lighthelp.field.bakeStrength", english)
	case "skyIntensity":
		return m.Label("editor.lighthelp.field.skyIntensity", english)
	case "skyStrength":
		return m.Label("editor.lighthelp.field.skyStrength", english)
	case "skyDistance":
		return m.Label("editor.lighthelp.field.skyDistance", english)
	case "skyIndoor":
		return m.Label("editor.lighthelp.field.skyIndoor", english)
	case "skyOutdoor":
		return m.Label("editor.lighthelp.field.skyOutdoor", english)
	case "skyThin":
		return m.Label("editor.lighthelp.field.skyThin", english)
	case "skyR":
		return m.Label("editor.lighthelp.field.skyR", english)
	case "skyG":
		return m.Label("editor.lighthelp.field.skyG", english)
	case "skyB":
		return m.Label("editor.lighthelp.field.skyB", english)
	case "skyInterval":
		return m.Label("editor.lighthelp.field.skyInterval", english)
	case "skyRadius":
		return m.Label("editor.lighthelp.field.skyRadius", english)
	case "skySSAO":
		return m.Label("editor.lighthelp.field.skySSAO", english)
	case "near":
		return m.Label("editor.lighthelp.field.near", english)
	case "distance":
		return m.Label("editor.lighthelp.field.distance", english)
	case "blend":
		return m.Label("editor.lighthelp.field.blend", english)
	case "contact":
		return m.Label("editor.lighthelp.field.contact", english)
	case "detail":
		return m.Label("editor.lighthelp.field.detail", english)
	case "radius":
		return m.Label("editor.lighthelp.field.radius", english)
	case "pages":
		return m.Label("editor.lighthelp.field.pages", english)
	case "azimuth":
		return m.Label("editor.lighthelp.field.azimuth", english)
	case "elevation":
		return m.Label("editor.lighthelp.field.elevation", english)
	case "airEnabled":
		return m.Label("editor.lighthelp.field.airEnabled", english)
	case "stageSun":
		return m.Label("editor.lighthelp.field.stageSun", english)
	case "worldSky":
		return m.Label("editor.lighthelp.field.worldSky", english)
	case "air":
		return m.Label("editor.lighthelp.field.air", english)
	case "haze":
		return m.Label("editor.lighthelp.field.haze", english)
	case "airStrength":
		return m.Label("editor.lighthelp.field.airStrength", english)
	case "clock":
		return m.Label("editor.lighthelp.field.clock", english)
	case "hour":
		return m.Label("editor.lighthelp.field.hour", english)
	case "daySeconds":
		return m.Label("editor.lighthelp.field.daySeconds", english)
	case "fogSquared":
		return m.Label("editor.lighthelp.field.fogSquared", english)
	case "fogDensity":
		return m.Label("editor.lighthelp.field.fogDensity", english)
	case "fogHeight":
		return m.Label("editor.lighthelp.field.fogHeight", english)
	case "fogFalloff":
		return m.Label("editor.lighthelp.field.fogFalloff", english)
	case "fogStart":
		return m.Label("editor.lighthelp.field.fogStart", english)
	case "fogColor":
		return m.Label("editor.lighthelp.field.fogColor", english)
	case "shafts":
		return m.Label("editor.lighthelp.field.shafts", english)
	case "samples":
		return m.Label("editor.lighthelp.field.samples", english)
	case "slot.atmosphere":
		return m.Label("editor.lighthelp.slot.atmosphere", english)
	case "localFog":
		return m.Label("editor.lighthelp.field.localFog", english)
	case "localFogRadius":
		return m.Label("editor.lighthelp.field.localFogRadius", english)
	case "localFogDensity":
		return m.Label("editor.lighthelp.field.localFogDensity", english)
	case "localFogColor":
		return m.Label("editor.lighthelp.field.localFogColor", english)
	case "reflectionEnabled":
		return m.Label("editor.lighthelp.field.reflectionEnabled", english)
	case "reflectionIntensity":
		return m.Label("editor.lighthelp.field.reflectionIntensity", english)
	case "reflectionRotation":
		return m.Label("editor.lighthelp.field.reflectionRotation", english)
	case "normalFilter":
		return m.Label("editor.lighthelp.field.normalFilter", english)
	case "foliage":
		return m.Label("editor.lighthelp.field.foliage", english)
	case "world":
		return m.Label("editor.lighthelp.field.world", english)
	case "slot.reflections":
		return m.Label("editor.lighthelp.slot.reflections", english)
	case "probe":
		return m.Label("editor.lighthelp.field.probe", english)
	case "probeRadius":
		return m.Label("editor.lighthelp.field.probeRadius", english)
	case "probeIntensity":
		return m.Label("editor.lighthelp.field.probeIntensity", english)
	case "probeRotation":
		return m.Label("editor.lighthelp.field.probeRotation", english)
	case "local":
		return m.Label("editor.lighthelp.field.local", english)
	case "postEnabled":
		return m.Label("editor.lighthelp.field.postEnabled", english)
	case "bypassPasses":
		return m.Label("editor.lighthelp.field.bypassPasses", english)
	case "autoExposure":
		return m.Label("editor.lighthelp.field.autoExposure", english)
	case "exposure":
		return m.Label("editor.lighthelp.field.exposure", english)
	case "toneMap":
		return m.Label("editor.lighthelp.field.toneMap", english)
	case "bloom":
		return m.Label("editor.lighthelp.field.bloom", english)
	case "threshold":
		return m.Label("editor.lighthelp.field.threshold", english)
	case "vignette":
		return m.Label("editor.lighthelp.field.vignette", english)
	case "contrast":
		return m.Label("editor.lighthelp.field.contrast", english)
	case "saturation":
		return m.Label("editor.lighthelp.field.saturation", english)
	case "tint":
		return m.Label("editor.lighthelp.field.tint", english)
	case "lutStrength":
		return m.Label("editor.lighthelp.field.lutStrength", english)
	case "grade":
		return m.Label("editor.lighthelp.field.grade", english)
	case "slot.post":
		return m.Label("editor.lighthelp.slot.post", english)
	case "localGrade":
		return m.Label("editor.lighthelp.field.localGrade", english)
	case "localGradeRadius":
		return m.Label("editor.lighthelp.field.localGradeRadius", english)
	case "localExposure":
		return m.Label("editor.lighthelp.field.localExposure", english)
	case "localSaturation":
		return m.Label("editor.lighthelp.field.localSaturation", english)
	case "localTint":
		return m.Label("editor.lighthelp.field.localTint", english)
	case "rayEnabled":
		return m.Label("editor.lighthelp.field.rayEnabled", english)
	case "rayQuality":
		return m.Label("editor.lighthelp.field.rayQuality", english)
	case "rayMaxDistance":
		return m.Label("editor.lighthelp.field.rayMaxDistance", english)
	case "raySamples":
		return m.Label("editor.lighthelp.field.raySamples", english)
	case "rayAnimated":
		return m.Label("editor.lighthelp.field.rayAnimated", english)
	case "rayFoliage":
		return m.Label("editor.lighthelp.field.rayFoliage", english)
	case "rayReflections":
		return m.Label("editor.lighthelp.field.rayReflections", english)
	case "rayReflectionDistance":
		return m.Label("editor.lighthelp.field.rayReflectionDistance", english)
	case "rayReflectionStrength":
		return m.Label("editor.lighthelp.field.rayReflectionStrength", english)
	case "rayMaxRoughness":
		return m.Label("editor.lighthelp.field.rayMaxRoughness", english)
	case "rayReflectionSamples":
		return m.Label("editor.lighthelp.field.rayReflectionSamples", english)
	case "rayDirectional":
		return m.Label("editor.lighthelp.field.rayDirectional", english)
	case "rayShadowDistance":
		return m.Label("editor.lighthelp.field.rayShadowDistance", english)
	case "raySunRadius":
		return m.Label("editor.lighthelp.field.raySunRadius", english)
	case "rayLocal":
		return m.Label("editor.lighthelp.field.rayLocal", english)
	case "rayMaxLights":
		return m.Label("editor.lighthelp.field.rayMaxLights", english)
	case "rayLocalRadius":
		return m.Label("editor.lighthelp.field.rayLocalRadius", english)
	case "rayContact":
		return m.Label("editor.lighthelp.field.rayContact", english)
	case "rayContactDistance":
		return m.Label("editor.lighthelp.field.rayContactDistance", english)
	case "rayAO":
		return m.Label("editor.lighthelp.field.rayAO", english)
	case "rayAORadius":
		return m.Label("editor.lighthelp.field.rayAORadius", english)
	case "rayAOStrength":
		return m.Label("editor.lighthelp.field.rayAOStrength", english)
	case "rayDenoise":
		return m.Label("editor.lighthelp.field.rayDenoise", english)
	case "rayHistory":
		return m.Label("editor.lighthelp.field.rayHistory", english)
	case "rayGI":
		return m.Label("editor.lighthelp.field.rayGI", english)
	case "rayGIQuality":
		return m.Label("editor.lighthelp.field.rayGIQuality", english)
	case "rayIndirectSamples":
		return m.Label("editor.lighthelp.field.rayIndirectSamples", english)
	case "rayGIDistance":
		return m.Label("editor.lighthelp.field.rayGIDistance", english)
	case "rayGIStrength":
		return m.Label("editor.lighthelp.field.rayGIStrength", english)
	case "giTargetFPS":
		return m.Label("editor.lighthelp.field.giTargetFPS", english)
	case "giFiltering":
		return m.Label("editor.lighthelp.field.giFiltering", english)
	case "giBackend":
		return m.Label("editor.lighthelp.field.giBackend", english)
	case "giRange":
		return m.Label("editor.lighthelp.field.giRange", english)
	case "giDenoise":
		return m.Label("editor.lighthelp.field.giDenoise", english)
	case "giHistory":
		return m.Label("editor.lighthelp.field.giHistory", english)
	case "giReflections":
		return m.Label("editor.lighthelp.field.giReflections", english)
	}
	return english
}

func giQualityLabel(m *localization.Messages, quality string) string {
	if m.Locale() == "" {
		return quality
	}
	switch quality {
	case "low":
		return lightingLabel(m, "Low")
	case "medium":
		return lightingLabel(m, "Medium")
	case "high":
		return lightingLabel(m, "High")
	case "custom":
		return lightingLabel(m, "Custom")
	case "ultra":
		return "Ultra"
	}
	return quality
}
