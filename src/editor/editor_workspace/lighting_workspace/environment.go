package lighting_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

var toneMaps = []string{"aces", "reinhard", "neutral"}
var rayQualities = []string{"low", "medium", "high", "advanced"}
var surfaceOrders = []string{"0", "1", "16"}

// Bind the markup and edits to the same fields on a temporary profile copy.
// Only the currently selected volume in each tab needs a set of controls.
type field struct {
	ID, Label, Kind, Hint, Help string
	value                       any
}

type form struct {
	ID, Name, SlotLabel string
	Slots               int
	Fields              []field
}

func control(id, label string, value any, help string) field {
	kind := "number"
	switch value.(type) {
	case *bool:
		kind = "check"
	case *string:
		kind = "choice"
	case *matrix.Vec3:
		kind = "vector"
	}
	return field{ID: id, Label: label, Kind: kind, value: value, Help: help}
}

func (w *Workspace) environmentForms(p *lighting.Profile) [4]form {
	a, r, c := &p.Atmosphere, &p.Reflections, &p.Post
	rt := &p.RayTracing
	gi := &p.SurfaceGI
	fog, probe, grade := &a.Volumes[w.slots[0]], &r.Probes[w.slots[1]], &c.Volumes[w.slots[2]]
	return [4]form{
		{"atmosphere", "Air & fog", "Fog", len(a.Volumes), []field{
			{Kind: "heading", Label: "Atmosphere"},
			control("airEnabled", "Enabled", &a.Enabled,
				"Enables the sky, fog and light shafts. Use Stage sun to keep the directional light's authored color and intensity."),
			control("stageSun", "Stage sun", &a.StageSun,
				"Keep the Stage directional light's color and intensity while using atmospheric effects."),
			control("worldSky", "Show World HDR", &a.WorldSky,
				"Show the filtered World HDR from Materials as the sky. Uses its rotation and intensity and leaves the backdrop clear of height fog. Falls back to procedural sky without an active map."),
			control("air", "Air density", &a.Air,
				"Scales how strongly air molecules scatter sunlight. More scattering makes the sky bluer and low sunlight warmer."),
			control("haze", "Aerosol haze", &a.Haze,
				"Scales scattering by airborne particles. Raise it for more distant haze and a brighter glow around the sun."),
			control("airStrength", "Sky strength", &a.Strength,
				"Multiplies the brightness of the atmospheric sky and the sunlight it supplies."),
			{Kind: "heading", Label: "Time of day"},
			control("clock", "Animate sun", &a.Clock,
				"Drives the sun from the time of day. The azimuth and elevation in Shadows define its direction at noon."),
			control("hour", "Hour (0 to 24)", &a.Hour,
				"Sets the starting time for the animated sun on a 24-hour clock. Noon is 12 and midnight is 0 or 24."),
			control("daySeconds", "Day length (s)", &a.DaySeconds,
				"Sets how many real seconds a full sun cycle takes. Zero holds the sun at the selected hour."),
			{Kind: "help", Label: "Zero seconds holds the chosen hour. Use Shadows to set the noon angles."},
			{Kind: "heading", Label: "Height fog and light shafts"},
			control("fogSquared", "Exponential squared", &a.FogSquared,
				"Squares the optical depth of height fog. Keeps nearby objects clearer and obscures distant objects more quickly."),
			control("fogDensity", "Density (1/m)", &a.FogDensity,
				"Sets how much light height fog blocks per meter at or below its base. Higher density hides distant objects sooner."),
			control("fogHeight", "Base height (m)", &a.FogHeight,
				"Sets the world Y coordinate where height fog begins to thin. Density stays constant below this height."),
			control("fogFalloff", "Height falloff (1/m)", &a.FogFalloff,
				"Sets how quickly fog thins above its base. Higher values keep it closer to the ground. Zero keeps density constant."),
			control("fogStart", "Start (m)", &a.FogStart,
				"Leaves this many meters in front of the camera free of height fog. Local fog can still appear there."),
			control("fogColor", "Color RGB", &a.FogColor,
				"Sets the linear red, green and blue values of light scattered by height fog."),
			control("shafts", "Shaft strength", &a.Shafts,
				"Scales the brightness of sunlight streaming through fog. Use a shadow-casting sun and nonzero steps. Zero skips shaft tracing."),
			control("samples", "Steps (0 or 4–64)", &a.Samples,
				"Sets how many samples trace each light shaft. More steps smooth the result at a higher GPU cost. Zero disables shafts."),
			{Kind: "slot", Label: "Local fog", Help: "Select a fog sphere to edit. Place at camera moves its center to the camera and gives an unused sphere an 8 m radius."},
			control("localFog", "Center XYZ", &fog.Center,
				"Sets the world X, Y and Z coordinates of the selected fog sphere's center in meters."),
			control("localFogRadius", "Radius (m)", &fog.Radius,
				"Sets how far the fog extends from its center. Density falls to zero at the edge. A radius of 0 disables this sphere."),
			control("localFogDensity", "Density (1/m)", &fog.Density,
				"Sets how much light this fog sphere blocks per meter at its center. Higher values make the fog thicker."),
			control("localFogColor", "Color RGB", &fog.Color,
				"Sets the linear red, green and blue values of light scattered inside this fog sphere."),
		}},
		{"reflections", "Materials", "Probe", len(r.Probes), []field{
			{Kind: "heading", Label: "Direct lighting"},
			control("clustered", "Clustered lighting", &p.Clustered,
				"Select lights per screen region and depth. Keeps local lights visible when more than four lights compete for the camera's nearest slots. Supports up to 20 lights per view."),
			{Kind: "heading", Label: "Surface GI (experimental)"},
			{ID: "surfaceOrders", Label: "Diffuse bounce", Kind: "choice", value: &gi.Orders,
				Help: "Choose a single bounce or propagate indirect light through 16 orders. Off clears all surface GI options."},
			control("surfaceTemporal", "Reuse propagation", &gi.Temporal,
				"Reuse earlier lighting between small changes. Available with 16 orders. Turn off to recompute all orders each update."),
			control("surfaceGuide", "Guide openings", &gi.GuideOpenings,
				"Focus samples through gaps between parallel opaque surfaces to help light reach adjoining areas."),
			control("surfaceIndirect", "Indirect only", &gi.IndirectOnly,
				"Inspect just the bounced light on participating materials. Clear this diagnostic before saving a normal shaded view."),
			{Kind: "help", Label: "Save and relaunch to reserve resources. Check the result on supported materials."},
			{Kind: "heading", Label: "Reflections and surface detail"},
			control("reflectionEnabled", "Enabled", &r.Enabled,
				"Enables environment lighting from the sky or imported maps, local reflection probes, normal filtering and leaf scattering."),
			control("reflectionIntensity", "Intensity", &r.Intensity,
				"Multiplies diffuse light and reflections from the environment, including local probes. A value of 1 preserves their brightness."),
			control("reflectionRotation", "Rotation (degrees)", &r.Rotation,
				"Rotates the imported world panorama, including the backdrop when Show World HDR is enabled."),
			control("normalFilter", "Normal filter", &r.NormalFilter,
				"Increases roughness where surface normals vary sharply. Raise it to reduce sparkling highlights on fine details."),
			control("foliage", "Leaf scattering", &r.Foliage,
				"Controls how strongly light shines through backlit leaves. Raise it to brighten foliage when looking toward the light."),
			{Kind: "asset", ID: "world", Label: "World HDR", Hint: "Content/Sky.hdr", Help: "Enter a Radiance .hdr path under Content/ to light surfaces. Enable Show World HDR in Air & fog to display it.", value: &r.Map},
			{Kind: "help", Label: "Import a Radiance panorama. Clear it to use the procedural sky."},
			{Kind: "slot", Label: "Local reflection probes", Help: "Select a probe to edit. Place at camera centers it here and gives an unused probe an 8 m radius. Import a Probe HDR to light nearby surfaces."},
			control("probe", "Center XYZ", &probe.Center,
				"Sets the world X, Y and Z coordinates of the selected reflection probe's center in meters."),
			control("probeRadius", "Radius (m)", &probe.Radius,
				"Sets which surfaces use this probe's HDR map. Its influence fades across the outer half of the sphere. Zero disables the probe."),
			control("probeIntensity", "Intensity", &probe.Intensity,
				"Scales this probe's lighting relative to the world intensity. A value of 2 doubles its contribution."),
			control("probeRotation", "Rotation (degrees)", &probe.Rotation,
				"Rotates this probe's imported panorama around the vertical axis independently of the world map."),
			{Kind: "asset", ID: "local", Label: "Probe HDR", Hint: "Content/Interior.hdr", Help: "Enter a Radiance .hdr path under Content/ for the panorama that lights surfaces inside this probe.", value: &probe.Map},
		}},
		{"post", "Camera", "Grade", len(c.Volumes), []field{
			control("postEnabled", "Enabled", &c.Enabled,
				"Enables exposure, tone mapping controls, grading, bloom, vignette and the camera pass stack. Off uses the default ACES display transform."),
			control("bypassPasses", "Bypass all passes", &c.BypassPasses,
				"Skips all full-screen passes while keeping exposure, grading and other camera settings active. Each pass retains its own enabled state."),
			{Kind: "cameraPasses"},
			{Kind: "heading", Label: "Exposure and tone mapping"},
			control("autoExposure", "Auto exposure", &c.AutoExposure,
				"Adjusts brightness over time using the measured scene luminance. Exposure still multiplies the result."),
			control("exposure", "Exposure", &c.Exposure,
				"Multiplies scene brightness before tone mapping. A value of 2 doubles it and 0.5 halves it, including with auto exposure."),
			control("toneMap", "Tone map", &c.ToneMap,
				"Chooses how bright scene colors fit the display. ACES adds film-like contrast, Reinhard compresses each channel, and Neutral preserves midtones."),
			control("bloom", "Bloom", &c.Bloom,
				"Scales the glow around bright areas of the image. Zero turns off bloom."),
			control("threshold", "Bloom threshold", &c.Threshold,
				"Sets the scene brightness where highlights begin to glow. Raise it to restrict bloom to brighter areas."),
			control("vignette", "Vignette", &c.Vignette,
				"Darkens the image toward the corners. Zero leaves the edges unchanged and 1 gives the strongest falloff."),
			{Kind: "heading", Label: "Color grading"},
			control("contrast", "Contrast", &c.Contrast,
				"Scales the difference between each display color channel and mid-gray. A value of 1 is unchanged. Higher values deepen contrast."),
			control("saturation", "Saturation", &c.Saturation,
				"Controls color intensity after tone mapping. Zero makes the image grayscale, 1 preserves color and higher values intensify it."),
			control("tint", "Tint RGB", &c.Tint,
				"Multiplies linear red, green and blue channels before tone mapping. Use 1, 1, 1 for a neutral tint."),
			control("lutStrength", "LUT strength", &c.LUTStrength,
				"Blends in the imported color lookup table after grading. At 0 it has no effect. At 1 it fully remaps the colors."),
			{Kind: "asset", ID: "grade", Label: "3D grading LUT", Hint: "Content/Warm.cube", Help: "Enter a .cube path under Content/ for a 3D lookup table that remaps the graded image colors.", value: &c.LUT},
			{Kind: "slot", Label: "Local camera grades", Help: "Select a camera grade to edit. Place at camera centers it here and starts an unused grade with an 8 m radius and the current global settings."},
			control("localGrade", "Center XYZ", &grade.Center,
				"Sets the world X, Y and Z coordinates of the selected grading sphere's center in meters."),
			control("localGradeRadius", "Radius (m)", &grade.Radius,
				"Blends in this grade as the camera moves from the sphere's edge to its center. Zero disables this grade."),
			control("localExposure", "Exposure", &grade.Exposure,
				"Sets the exposure multiplier at the sphere's center. The camera blends toward this brightness as it moves inward."),
			control("localSaturation", "Saturation", &grade.Saturation,
				"Sets color intensity at the sphere's center. Zero gives grayscale and 1 preserves the original colors."),
			control("localTint", "Tint RGB", &grade.Tint,
				"Sets the linear red, green and blue multipliers at the sphere's center. The tint fades toward its edge."),
		}},
		{"rayTracing", "Rays", "", 0, []field{
			{Kind: "heading", Label: "Hardware ray tracing"},
			control("rayEnabled", "Enabled", &rt.Enabled,
				"Requests hardware ray tracing for this profile. Save and relaunch the game to apply. Unsupported devices keep raster lighting."),
			control("rayQuality", "Base quality", &rt.Quality,
				"Replaces the ray settings below with a preset. Advanced adds reflections and one bounce of diffuse light to Medium."),
			{Kind: "help", Label: "Changing quality resets the values below. Advanced adds reflections and indirect light to Medium. Save and relaunch the game to apply."},
			control("rayMaxDistance", "View range (m)", &rt.MaxDistance,
				"Sets how far from the camera surfaces receive ray-traced effects. The effects fade over the last 10% of this range."),
			control("raySamples", "Samples (1–8)", &rt.Samples,
				"Sets the sample count for soft shadows. More samples reduce noise at the cost of more rays per shaded pixel."),
			control("rayAnimated", "Animated meshes", &rt.Animated,
				"Includes skinned meshes and meshes with changing vertices in the geometry rays can hit. Updating their shapes adds GPU work."),
			control("rayFoliage", "Foliage", &rt.Foliage,
				"Includes alpha-masked foliage in ray tracing. Rays pass through cutout gaps between leaves."),
			{Kind: "heading", Label: "Reflections and indirect light"},
			control("rayReflections", "Reflections", &rt.Reflections,
				"Traces reflections against scene geometry, including objects outside the camera view, on surfaces within the roughness limit."),
			control("rayReflectionDistance", "Reach (m)", &rt.ReflectionDistance,
				"Limits how far a reflection ray can travel from the reflecting surface to find an object."),
			control("rayReflectionStrength", "Strength (0–4)", &rt.ReflectionStrength,
				"Multiplies the brightness of traced reflections. Use 1 for the original brightness or clear Reflections to turn them off."),
			control("rayMaxRoughness", "Max roughness", &rt.MaxRoughness,
				"Skips traced reflections on surfaces rougher than this value. Lower it to restrict reflections to glossier materials."),
			control("rayGI", "Global illumination", &rt.GlobalIllumination,
				"Traces one bounce of diffuse light so nearby surfaces can light and tint each other."),
			control("rayGIDistance", "GI reach (m)", &rt.GIDistance,
				"Limits how far a diffuse bounce ray can travel from a surface to gather indirect light."),
			control("rayGIStrength", "GI strength (0–4)", &rt.GIStrength,
				"Multiplies the brightness of bounced diffuse light. Use 1 for the original brightness or clear Global illumination to turn it off."),
			control("rayIndirectSamples", "Samples (1–4)", &rt.IndirectSamples,
				"Sets rays per pixel for each enabled indirect effect. Reflections and global illumination each use this many samples."),
			{Kind: "heading", Label: "Soft shadows"},
			control("rayDirectional", "Directional lights", &rt.DirectionalShadows,
				"Traces shadows toward the first shadow-casting directional light. Within range, these replace its shorter contact rays."),
			control("rayShadowDistance", "Shadow reach (m)", &rt.ShadowDistance,
				"Sets how far rays travel from a surface toward the sun to find a shadow caster. More distant blockers are ignored."),
			control("raySunRadius", "Sun radius (rad)", &rt.SunRadius,
				"Sets the apparent angular radius of the sun in radians. Larger values soften shadow edges. Zero gives sharp shadows."),
			control("rayLocal", "Local lights", &rt.LocalShadows,
				"Traces shadows for eligible point and spot lights that cast shadows and have no raster shadow map."),
			control("rayMaxLights", "Max lights (1–8)", &rt.MaxLights,
				"Limits how many eligible point and spot lights cast ray-traced shadows. The first eligible lights take priority."),
			control("rayLocalRadius", "Light radius (m)", &rt.LocalRadius,
				"Sets the emitting radius of point and spot lights in meters for shadow tracing. Larger sources soften edges. Zero gives sharp shadows."),
			{Kind: "heading", Label: "Contact and ambient occlusion"},
			control("rayContact", "Contact shadows", &rt.ContactShadows,
				"Checks for nearby blockers toward the sun to darken contact points. Full directional ray-traced shadows take priority."),
			control("rayContactDistance", "Contact reach (m)", &rt.ContactDistance,
				"Sets how far contact rays travel toward the sun. Shorter distances restrict shadows to blockers close to the surface."),
			control("rayAO", "Ambient occlusion", &rt.AmbientOcclusion,
				"Traces rays around each surface to reduce ambient light in creases and near other geometry."),
			control("rayAORadius", "AO radius (m)", &rt.AORadius,
				"Sets how far ambient occlusion rays search for nearby geometry. Larger radii include more distant blockers."),
			control("rayAOStrength", "AO strength", &rt.AOStrength,
				"Sets how strongly blocked rays darken ambient light. A value of 1 applies full occlusion. Clear Ambient occlusion to disable it."),
			{Kind: "heading", Label: "Filtering"},
			control("rayDenoise", "Denoise", &rt.Denoise,
				"Combines nearby samples and matching pixels from earlier frames to reduce noise in traced lighting."),
			control("rayHistory", "History (0–0.98)", &rt.HistoryWeight,
				"Sets the weight of previous frames when denoising. Higher values smooth noise but respond more slowly to changes. Zero uses only this frame."),
		}},
	}
}

// Show editable defaults without opting in or dirtying a legacy profile.
func editableRays(r lighting.RayTracing) lighting.RayTracing {
	if r == (lighting.RayTracing{}) {
		r, _ = lighting.RayTracingPreset("off")
	}
	if r.Quality == "off" {
		r.Quality = "medium"
	}
	return r.WithIndirectDefaults()
}

func (w *Workspace) refreshEnvironment(p lighting.Profile) {
	p.RayTracing = editableRays(p.RayTracing)
	w.el("surfaceTemporal").UI.SetDisabled(p.SurfaceGI.Orders != 16)
	w.el("surfaceGuide").UI.SetDisabled(!p.SurfaceGI.Enabled())
	w.el("surfaceIndirect").UI.SetDisabled(!p.SurfaceGI.Enabled())
	if p.Post == (lighting.Post{}) {
		p.Post = lighting.PostPreset("off")
	}
	set := func(id string, x matrix.Float) {
		w.el(id).UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(x), 'f', -1, 32))
	}
	for _, panel := range w.environmentForms(&p) {
		for _, f := range panel.Fields {
			switch v := f.value.(type) {
			case *matrix.Float:
				set(f.ID, *v)
			case *int:
				if f.ID == "surfaceOrders" {
					w.el(f.ID).UI.ToSelect().PickOptionWithoutEvent(slices.Index(surfaceOrders, strconv.Itoa(*v)))
				} else {
					w.el(f.ID).UI.ToInput().SetTextWithoutEvent(strconv.Itoa(*v))
				}
			case *matrix.Vec3:
				for i, x := range v {
					set(f.ID+strconv.Itoa(i), x)
				}
			case *bool:
				w.el(f.ID).UI.ToCheckbox().SetCheckedWithoutEvent(*v)
			case *string:
				if f.Kind == "asset" {
					state := "empty"
					if *v != "" {
						state = "baked"
					}
					w.el(f.ID + "State").InnerLabel().SetText(f.Label + " · " + state)
				} else if f.ID == "rayQuality" {
					w.el(f.ID).UI.ToSelect().PickOptionWithoutEvent(slices.Index(rayQualities, *v))
				} else {
					w.el(f.ID).UI.ToSelect().PickOptionWithoutEvent(slices.Index(toneMaps, *v))
				}
			}
		}
	}
}

func (w *Workspace) pickSlot(id string) {
	i := slices.Index([]string{"atmosphere", "reflections", "post"}, id)
	w.slots[i], _ = strconv.Atoi(w.el(id + "Slot").UI.ToSelect().Value())
	if id == "reflections" {
		w.el("localPath").UI.ToInput().SetTextWithoutEvent("")
	}
	w.refresh()
}

func (w *Workspace) readField(f field) error {
	read := func(id string, dst *matrix.Float) error {
		x, err := strconv.ParseFloat(w.el(id).UI.ToInput().Text(), 32)
		if err != nil {
			return fmt.Errorf("enter a number for %s", f.Label)
		}
		*dst = matrix.Float(x)
		return nil
	}
	switch v := f.value.(type) {
	case *matrix.Float:
		return read(f.ID, v)
	case *int:
		var text string
		if f.Kind == "choice" {
			text = w.el(f.ID).UI.ToSelect().Value()
		} else {
			text = w.el(f.ID).UI.ToInput().Text()
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			return fmt.Errorf("enter a whole number for %s", f.Label)
		}
		*v = n
	case *matrix.Vec3:
		for i := range v {
			if err := read(f.ID+strconv.Itoa(i), &v[i]); err != nil {
				return err
			}
		}
	case *bool:
		*v = w.el(f.ID).UI.ToCheckbox().IsChecked()
	case *string:
		if f.Kind == "choice" {
			*v = w.el(f.ID).UI.ToSelect().Value()
		}
	}
	return nil
}

func (w *Workspace) editEnvironment(id string) {
	w.invalid = true
	p := w.config.Resolve(w.scope())
	if id == "rayTracing" {
		r := editableRays(p.RayTracing)
		if quality := w.el("rayQuality").UI.ToSelect().Value(); quality != r.Quality {
			preset, err := lighting.RayTracingPreset(quality)
			if err != nil {
				w.status(err.Error())
				return
			}
			preset.Enabled = r.Enabled
			p.RayTracing = preset
			w.change(p, false)
			return
		}
	}
	for _, panel := range w.environmentForms(&p) {
		if id != panel.ID {
			continue
		}
		for _, f := range panel.Fields {
			if err := w.readField(f); err != nil {
				w.status(err.Error())
				return
			}
		}
	}
	if id == "reflections" {
		p.SurfaceGI = p.SurfaceGI.WithOrders(p.SurfaceGI.Orders)
	}
	if err := p.Validate(); err != nil {
		w.status(err.Error())
		return
	}
	w.change(p, false)
}

func (w *Workspace) centerVolume(id string) {
	if w.invalid {
		w.status("Fix invalid settings before placing a volume.")
		return
	}
	p := w.config.Resolve(w.scope())
	pos := w.ed.StageView().Camera().Camera().Position()
	switch id {
	case "atmosphere":
		v := &p.Atmosphere.Volumes[w.slots[0]]
		v.Center = pos
		if v.Radius == 0 {
			v.Radius, v.Density = 8, .06
		}
	case "reflections":
		v := &p.Reflections.Probes[w.slots[1]]
		v.Center = pos
		if v.Radius == 0 {
			v.Radius = 8
		}
	case "post":
		v := &p.Post.Volumes[w.slots[2]]
		v.Center = pos
		if v.Radius == 0 {
			v.Radius, v.Exposure, v.Tint, v.Saturation = 8, p.Post.Exposure, p.Post.Tint, p.Post.Saturation
		}
	}
	if err := p.Validate(); err != nil {
		w.status(err.Error())
		return
	}
	w.change(p, false)
}

func (w *Workspace) asset(id string, clear bool) {
	if w.invalid {
		w.status("Fix invalid settings before changing assets.")
		return
	}
	a := authoring.LightingAsset{Remove: clear}
	input := w.el(id + "Path").UI.ToInput()
	if !clear {
		a.Path = strings.ReplaceAll(strings.TrimSpace(input.Text()), "\\", "/")
	}
	if id == "local" {
		a.Probe = w.slots[1] + 1
	}
	d := authoring.Document{Files: w.ed.ProjectFileSystem()}
	p, err := d.ImportLighting(w.config.Resolve(w.scope()), a, id == "grade")
	if err != nil {
		w.status(err.Error())
		return
	}
	input.SetTextWithoutEvent("")
	w.change(p, false)
}
