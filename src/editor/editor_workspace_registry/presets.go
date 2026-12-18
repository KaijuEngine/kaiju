package editor_workspace_registry

import (
	"slices"

	"kaijuengine.com/editor/editor_settings"
)

// Presets are starting layouts. Keep user activation choices and apply each
// layout only to workspaces that are installed when the user selects it.
var layouts = []struct {
	name string
	tabs []string
}{
	{"General", []string{"stage", "content", "ui", "vfx", "material", "lighting", "scripting", "settings"}},
	{"2D", []string{"stage", "sprite", "animation", "content", "material", "ui", "vfx", "settings"}},
	{"Visual Novel", []string{"stage", "sprite", "animation", "dialogue", "ui", "content", "settings"}},
	{"Pixel Art", []string{"stage", "sprite", "animation", "content", "ui", "settings"}},
}

func PresetNames() []string {
	names := make([]string, len(layouts))
	for i, p := range layouts {
		names[i] = p.name
	}
	return names
}

// ApplyPreset only affects the order and visibility of existing tabs.
// General shows all, including plugins. Unlisted tabs retain their relative order.
func ApplyPreset(name string, rows []editor_settings.WorkspaceConfig) bool {
	for _, p := range layouts {
		if name != p.name {
			continue
		}
		rank := func(id string) int {
			i := slices.Index(p.tabs, id)
			if i < 0 {
				return len(p.tabs)
			}
			return i
		}
		for i := range rows {
			rows[i].Hidden = name != "General" && rank(rows[i].ID) == len(p.tabs)
		}
		slices.SortStableFunc(rows, func(a, b editor_settings.WorkspaceConfig) int { return rank(a.ID) - rank(b.ID) })
		return true
	}
	return false
}
