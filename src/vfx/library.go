package vfx

import (
	"embed"
	"slices"

	"kaijuengine.com/localization"
)

// Preset describes a complete effect. ID is stable across display-name
// changes. PreviewTime is a suggested sample in seconds from a fresh start.
type Preset struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	PreviewTime float64 `json:"previewTime"`
}

//go:embed library/*.vfx
var presetFiles embed.FS

var presets = []Preset{
	{"campfire", "Windblown campfire", "Environment", "Change wind to bend the flames, sparks and smoke together.", 3},
	{"lantern-glen", "Lantern Glen", "Environment", "Fireflies drift through banks of teal mist.", 3.3},
	{"silver-rain", "Silver Rain", "Environment", "Falling drops raise rings and fine spray where they land.", 2.5},
	{"frost-crown", "Frost Crown", "Elemental", "A crown of ice crystals bursts from freezing mist.", 0.62},
	{"magma-vent", "Magma Vent", "Elemental", "A pulsing volcanic jet throws hot stones and ash.", 1.25},
	{"verdant-mend", "Verdant Mend", "Gameplay", "A mint healing cross rises above a golden spiral.", 1.05},
	{"relic-beacon", "Relic Beacon", "Gameplay", "A shaft of light suspends an amber gem above treasure.", 2.3},
	{"double-pulse", "Double pulse", "Magic", "Move the release marker to retime both shockwaves.", 0.88},
	{"violet-ascension", "Violet Ascension", "Magic", "A spinning seal charges and shatters into obsidian shards.", 1.9},
	{"helix-conduit", "Helix Conduit", "Magic", "Opposing coils frame a luminous beam and refract the ground.", 1},
	{"skyfall", "Skyfall", "Cinematic", "A falling comet breaks into a shower of fiery fragments.", 1.04},
	{"event-horizon", "Event Horizon", "Cinematic", "A dark star with opposing accretion streams collapses in a flash.", 2.2},
	{"solar-wind", "Solar Wind", "Cinematic", "A dense rotating disk surrounds two polar jets.", 3},
	{"ashen-dawn", "Ashen Dawn", "Cinematic", "A miniature sun lights drifting ash and low fog as flecks of fire rise through its corona.", 2.35},
	{"arcane-charge", "Arcane Charge", "Gameplay", "Adjust charge, tint and drift, then trigger release for a ring and a starburst.", 2.25},
	{"silkwing", "Silkwing", "Magic", "Trace luminous wings with splines, mesh surface dust and timed gradients.", 2.5},
	{"moon-jelly", "Moon Jelly", "Environment", "Translucent streamers drift beneath a glowing bell in deep water.", 3.4},
	{"rose-gale", "Rose Gale", "Environment", "A gust carries petals from a flowering tree across a setting sun.", 3.1},
	{"iris-gate", "Iris Gate", "Magic", "Counter-rotating gold wheels surround a rippling portal.", 2.35},
	{"festival-sky", "Festival Sky", "Cinematic", "Three rising lights bloom into trails and secondary bursts of gold.", 1.63},
	{"pulse-trace", "Pulse Trace", "Gameplay", "A heartbeat traces a luminous heart above expanding rings.", 2.75},
}

// Library returns the built-in effects in gallery order. Unlike Recipes,
// these are complete compositions with their own markers and random seeds.
func Library() []Preset { return slices.Clone(presets) }

// PresetSource returns an independent, editable .vfx document by library ID.
// It needs neither a project nor a GPU and preserves recipe overrides.
func PresetSource(id string) ([]byte, error) {
	if id == "campfire" {
		return CampfireSource(), nil
	}
	for _, p := range presets {
		if p.ID == id {
			return presetFiles.ReadFile("library/" + id + ".vfx")
		}
	}
	return nil, localization.Errorf("unknown VFX preset %q", id)
}

// CompilePreset compiles a built-in effect at load time. Share the resulting
// plan across plays and reserve a pool before starting simulation.
func CompilePreset(id string) (*Plan, error) {
	source, err := PresetSource(id)
	if err != nil {
		return nil, err
	}
	return Parse(source)
}
