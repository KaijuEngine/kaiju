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

// Bind the markup and edits to the same fields on a temporary profile copy.
// Only the currently selected volume in each tab needs a set of controls.
type field struct {
	ID, Label, Kind, Hint string
	value                 any
}

type form struct {
	ID, Name, SlotLabel string
	Slots               int
	Fields              []field
}

func control(id, label string, value any) field {
	kind := "number"
	switch value.(type) {
	case *bool:
		kind = "check"
	case *string:
		kind = "choice"
	case *matrix.Vec3:
		kind = "vector"
	}
	return field{ID: id, Label: label, Kind: kind, value: value}
}

func (w *Workspace) environmentForms(p *lighting.Profile) [4]form {
	a, r, c := &p.Atmosphere, &p.Reflections, &p.Post
	rt := &p.RayTracing
	fog, probe, grade := &a.Volumes[w.slots[0]], &r.Probes[w.slots[1]], &c.Volumes[w.slots[2]]
	return [4]form{
		{"atmosphere", "Air & fog", "Fog", len(a.Volumes), []field{
			{Kind: "heading", Label: "Atmosphere"},
			control("airEnabled", "Enabled", &a.Enabled),
			control("air", "Air density", &a.Air),
			control("haze", "Aerosol haze", &a.Haze),
			control("airStrength", "Sky strength", &a.Strength),
			{Kind: "heading", Label: "Time of day"},
			control("clock", "Animate sun", &a.Clock),
			control("hour", "Hour (0 to 24)", &a.Hour),
			control("daySeconds", "Day length (s)", &a.DaySeconds),
			{Kind: "help", Label: "Zero seconds holds the chosen hour. Use Shadows to set the noon angles."},
			{Kind: "heading", Label: "Height fog and light shafts"},
			control("fogDensity", "Density (1/m)", &a.FogDensity),
			control("fogHeight", "Base height (m)", &a.FogHeight),
			control("fogFalloff", "Height falloff (1/m)", &a.FogFalloff),
			control("fogStart", "Start (m)", &a.FogStart),
			control("fogColor", "Color RGB", &a.FogColor),
			control("shafts", "Shaft strength", &a.Shafts),
			control("samples", "Steps (0 or 4–64)", &a.Samples),
			{Kind: "slot", Label: "Local fog"},
			control("localFog", "Center XYZ", &fog.Center),
			control("localFogRadius", "Radius (m)", &fog.Radius),
			control("localFogDensity", "Density (1/m)", &fog.Density),
			control("localFogColor", "Color RGB", &fog.Color),
		}},
		{"reflections", "Materials", "Probe", len(r.Probes), []field{
			{Kind: "heading", Label: "Reflections and surface detail"},
			control("reflectionEnabled", "Enabled", &r.Enabled),
			control("reflectionIntensity", "Intensity", &r.Intensity),
			control("reflectionRotation", "Rotation (degrees)", &r.Rotation),
			control("normalFilter", "Normal filter", &r.NormalFilter),
			control("foliage", "Leaf scattering", &r.Foliage),
			{Kind: "asset", ID: "world", Label: "World HDR", Hint: "Content/Sky.hdr", value: &r.Map},
			{Kind: "help", Label: "Import a Radiance panorama. Clear it to use the procedural sky."},
			{Kind: "slot", Label: "Local reflection probes"},
			control("probe", "Center XYZ", &probe.Center),
			control("probeRadius", "Radius (m)", &probe.Radius),
			control("probeIntensity", "Intensity", &probe.Intensity),
			control("probeRotation", "Rotation (degrees)", &probe.Rotation),
			{Kind: "asset", ID: "local", Label: "Probe HDR", Hint: "Content/Interior.hdr", value: &probe.Map},
		}},
		{"post", "Camera", "Grade", len(c.Volumes), []field{
			control("postEnabled", "Enabled", &c.Enabled),
			control("bypassPasses", "Bypass all passes", &c.BypassPasses),
			{Kind: "cameraPasses"},
			{Kind: "heading", Label: "Exposure and tone mapping"},
			control("autoExposure", "Auto exposure", &c.AutoExposure),
			control("exposure", "Exposure", &c.Exposure),
			control("toneMap", "Tone map", &c.ToneMap),
			control("bloom", "Bloom", &c.Bloom),
			control("threshold", "Bloom threshold", &c.Threshold),
			control("vignette", "Vignette", &c.Vignette),
			{Kind: "heading", Label: "Color grading"},
			control("contrast", "Contrast", &c.Contrast),
			control("saturation", "Saturation", &c.Saturation),
			control("tint", "Tint RGB", &c.Tint),
			control("lutStrength", "LUT strength", &c.LUTStrength),
			{Kind: "asset", ID: "grade", Label: "3D grading LUT", Hint: "Content/Warm.cube", value: &c.LUT},
			{Kind: "slot", Label: "Local camera grades"},
			control("localGrade", "Center XYZ", &grade.Center),
			control("localGradeRadius", "Radius (m)", &grade.Radius),
			control("localExposure", "Exposure", &grade.Exposure),
			control("localSaturation", "Saturation", &grade.Saturation),
			control("localTint", "Tint RGB", &grade.Tint),
		}},
		{"rayTracing", "Rays", "", 0, []field{
			{Kind: "heading", Label: "Hardware ray tracing"},
			control("rayEnabled", "Enabled", &rt.Enabled),
			control("rayQuality", "Base quality", &rt.Quality),
			{Kind: "help", Label: "Changing quality resets the values below. Advanced adds reflections and indirect light to Medium. Save and relaunch the game to apply."},
			control("rayMaxDistance", "View range (m)", &rt.MaxDistance),
			control("raySamples", "Samples (1–8)", &rt.Samples),
			control("rayAnimated", "Animated meshes", &rt.Animated),
			control("rayFoliage", "Foliage", &rt.Foliage),
			{Kind: "heading", Label: "Reflections and indirect light"},
			control("rayReflections", "Reflections", &rt.Reflections),
			control("rayReflectionDistance", "Reach (m)", &rt.ReflectionDistance),
			control("rayReflectionStrength", "Strength (0–4)", &rt.ReflectionStrength),
			control("rayMaxRoughness", "Max roughness", &rt.MaxRoughness),
			control("rayGI", "Global illumination", &rt.GlobalIllumination),
			control("rayGIDistance", "GI reach (m)", &rt.GIDistance),
			control("rayGIStrength", "GI strength (0–4)", &rt.GIStrength),
			control("rayIndirectSamples", "Samples (1–4)", &rt.IndirectSamples),
			{Kind: "heading", Label: "Soft shadows"},
			control("rayDirectional", "Directional lights", &rt.DirectionalShadows),
			control("rayShadowDistance", "Shadow reach (m)", &rt.ShadowDistance),
			control("raySunRadius", "Sun radius (rad)", &rt.SunRadius),
			control("rayLocal", "Local lights", &rt.LocalShadows),
			control("rayMaxLights", "Max lights (1–8)", &rt.MaxLights),
			control("rayLocalRadius", "Light radius (m)", &rt.LocalRadius),
			{Kind: "heading", Label: "Contact and ambient occlusion"},
			control("rayContact", "Contact shadows", &rt.ContactShadows),
			control("rayContactDistance", "Contact reach (m)", &rt.ContactDistance),
			control("rayAO", "Ambient occlusion", &rt.AmbientOcclusion),
			control("rayAORadius", "AO radius (m)", &rt.AORadius),
			control("rayAOStrength", "AO strength", &rt.AOStrength),
			{Kind: "heading", Label: "Filtering"},
			control("rayDenoise", "Denoise", &rt.Denoise),
			control("rayHistory", "History (0–0.98)", &rt.HistoryWeight),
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
				w.el(f.ID).UI.ToInput().SetTextWithoutEvent(strconv.Itoa(*v))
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
		n, err := strconv.Atoi(w.el(f.ID).UI.ToInput().Text())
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
