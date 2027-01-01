package vfx_workspace

import (
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/vfx"
)

// Only change the presentation copy, never preset IDs, sources or layer names.
func (w *Workspace) displayPreset(p vfx.Preset) vfx.Preset {
	switch p.ID {
	case "campfire":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.campfire.name", "Windblown campfire")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.campfire.description", "Change wind to bend the flames, sparks and smoke together.")
	case "lantern-glen":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.lanternGlen.name", "Lantern Glen")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.lanternGlen.description", "Fireflies drift through banks of teal mist.")
	case "silver-rain":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.silverRain.name", "Silver Rain")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.silverRain.description", "Falling drops raise rings and fine spray where they land.")
	case "frost-crown":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.frostCrown.name", "Frost Crown")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.frostCrown.description", "A crown of ice crystals bursts from freezing mist.")
	case "magma-vent":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.magmaVent.name", "Magma Vent")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.magmaVent.description", "A pulsing volcanic jet throws hot stones and ash.")
	case "verdant-mend":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.verdantMend.name", "Verdant Mend")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.verdantMend.description", "A mint healing cross rises above a golden spiral.")
	case "relic-beacon":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.relicBeacon.name", "Relic Beacon")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.relicBeacon.description", "A shaft of light suspends an amber gem above treasure.")
	case "double-pulse":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.doublePulse.name", "Double pulse")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.doublePulse.description", "Move the release marker to retime both shockwaves.")
	case "violet-ascension":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.violetAscension.name", "Violet Ascension")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.violetAscension.description", "A spinning seal charges and shatters into obsidian shards.")
	case "helix-conduit":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.helixConduit.name", "Helix Conduit")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.helixConduit.description", "Opposing coils frame a luminous beam and refract the ground.")
	case "skyfall":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.skyfall.name", "Skyfall")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.skyfall.description", "A falling comet breaks into a shower of fiery fragments.")
	case "event-horizon":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.eventHorizon.name", "Event Horizon")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.eventHorizon.description", "A dark star with opposing accretion streams collapses in a flash.")
	case "solar-wind":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.solarWind.name", "Solar Wind")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.solarWind.description", "A dense rotating disk surrounds two polar jets.")
	case "ashen-dawn":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.ashenDawn.name", "Ashen Dawn")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.ashenDawn.description", "A miniature sun lights drifting ash and low fog as flecks of fire rise through its corona.")
	case "arcane-charge":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.arcaneCharge.name", "Arcane Charge")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.arcaneCharge.description", "Adjust charge, tint and drift, then trigger release for a ring and a starburst.")
	case "silkwing":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.silkwing.name", "Silkwing")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.silkwing.description", "Trace luminous wings with splines, mesh surface dust and timed gradients.")
	case "moon-jelly":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.moonJelly.name", "Moon Jelly")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.moonJelly.description", "Translucent streamers drift beneath a glowing bell in deep water.")
	case "rose-gale":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.roseGale.name", "Rose Gale")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.roseGale.description", "A gust carries petals from a flowering tree across a setting sun.")
	case "iris-gate":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.irisGate.name", "Iris Gate")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.irisGate.description", "Counter-rotating gold wheels surround a rippling portal.")
	case "festival-sky":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.festivalSky.name", "Festival Sky")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.festivalSky.description", "Three rising lights bloom into trails and secondary bursts of gold.")
	case "pulse-trace":
		p.Name = w.Host.Messages.Label("editor.vfx.preset.pulseTrace.name", "Pulse Trace")
		p.Description = w.Host.Messages.Label("editor.vfx.preset.pulseTrace.description", "A heartbeat traces a luminous heart above expanding rings.")
	}
	switch p.Category {
	case "Environment":
		p.Category = w.Host.Messages.Label("editor.vfx.category.environment", "Environment")
	case "Elemental":
		p.Category = w.Host.Messages.Label("editor.vfx.category.elemental", "Elemental")
	case "Magic":
		p.Category = w.Host.Messages.Label("editor.vfx.category.magic", "Magic")
	case "Cinematic":
		p.Category = w.Host.Messages.Label("editor.vfx.category.cinematic", "Cinematic")
	case "Gameplay":
		p.Category = w.Host.Messages.Label("editor.vfx.category.gameplay", "Gameplay")
	}
	return p
}

func (w *Workspace) textureLabel(tex vfx.TextureInfo) string {
	switch tex.ID {
	case "builtin/vfx/soft_glow":
		return w.Host.Messages.Label("editor.vfx.texture.softGlow", "Soft glow")
	case "builtin/vfx/spark":
		return w.Host.Messages.Label("editor.vfx.spark", "Spark")
	case "builtin/vfx/orb":
		return w.Host.Messages.Label("editor.vfx.texture.glassOrb", "Glass orb")
	case "builtin/vfx/smoke_dense":
		return w.Host.Messages.Label("editor.vfx.texture.denseSmoke", "Dense smoke")
	case "builtin/vfx/flame_turbulent":
		return w.Host.Messages.Label("editor.vfx.texture.flame", "Turbulent flame")
	case "builtin/vfx/noise_curl":
		return w.Host.Messages.Label("editor.vfx.curlNoise", "Curl noise")
	case "builtin/vfx/noise_voronoi":
		return w.Host.Messages.Label("editor.vfx.texture.voronoi", "Voronoi noise")
	case "builtin/vfx/energy_arc":
		return w.Host.Messages.Label("editor.vfx.texture.arc", "Energy arc")
	case "builtin/vfx/shockwave":
		return w.Host.Messages.Label("editor.vfx.shockwave", "Shockwave")
	case "builtin/vfx/rune_circle":
		return w.Host.Messages.Label("editor.vfx.texture.rune", "Rune circle")
	}
	return tex.Name
}

func (w *Workspace) motionLabel(kind string) string {
	switch kind {
	case "drag":
		return w.Host.Messages.Label("editor.vfx.drag", "Drag")
	case "vortex":
		return w.Host.Messages.Label("editor.vfx.vortex", "Vortex")
	case "turbulence":
		return w.Host.Messages.Label("editor.vfx.turbulence", "Turbulence")
	case "attract":
		return w.Host.Messages.Label("editor.vfx.attract", "Attract")
	case "repel":
		return w.Host.Messages.Label("editor.vfx.repel", "Repel")
	case "oscillate":
		return w.Host.Messages.Label("editor.vfx.oscillate", "Oscillate")
	case "curl":
		return w.Host.Messages.Label("editor.vfx.curlNoise", "Curl noise")
	case "spline":
		return w.Host.Messages.Label("editor.vfx.followSpline", "Follow spline")
	case "morph":
		return w.Host.Messages.Label("editor.vfx.morphToPoints", "Morph to points")
	case "field":
		return w.Host.Messages.Label("editor.vfx.vectorField", "Vector field")
	case "flock":
		return w.Host.Messages.Label("editor.vfx.flock", "Flock")
	}
	return kind
}

func (w *Workspace) recipeLabel(id string) string {
	if w.Host.Messages == nil {
		return strings.TrimPrefix(id, "builtin/")
	}
	switch id {
	case "builtin/sparks":
		return w.Host.Messages.Label("editor.vfx.recipe.sparks", "Sparks")
	case "builtin/smoke":
		return w.Host.Messages.Label("editor.vfx.smoke", "Smoke")
	case "builtin/spiral":
		return w.Host.Messages.Label("editor.vfx.recipe.spiral", "Spiral")
	case "builtin/shockwave":
		return w.Host.Messages.Label("editor.vfx.shockwave", "Shockwave")
	case "builtin/beam":
		return w.Host.Messages.Label("editor.vfx.beam", "Beam")
	case "builtin/ribbon":
		return w.Host.Messages.Label("editor.vfx.ribbon", "Ribbon")
	case "builtin/mesh":
		return w.Host.Messages.Label("editor.vfx.mesh", "Mesh")
	case "builtin/decal":
		return w.Host.Messages.Label("editor.vfx.decal", "Decal")
	case "builtin/distortion":
		return w.Host.Messages.Label("editor.vfx.distortion", "Distortion")
	case "builtin/light":
		return w.Host.Messages.Label("editor.vfx.light", "Light")
	}
	return id
}
func (w *Workspace) recipeDescription(id string) string {
	if strings.HasPrefix(id, "builtin/") && w.Host.Messages != nil {
		return w.Host.Messages.FormatLabel("editor.vfx.status.builtin", "Built-in · {name}", localization.Args{"name": w.recipeLabel(id)})
	}
	return id
}
