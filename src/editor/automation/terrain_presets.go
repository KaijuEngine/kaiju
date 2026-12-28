package automation

import (
	"errors"
	"fmt"

	mt "kaijuengine.com/editor/mesh_terrain"
)

func terrainPresetEdit(d *Document, s *mt.Session, args Args) error {
	var p struct {
		Action, Preset, Name, Description, Tool string
		Index                                   *int
		Settings                                Args
	}
	if err := materialDecode(args, &p); err != nil {
		return err
	}
	if p.Action == "delete" || p.Action == "up" || p.Action == "down" {
		if len(args) != 2 || p.Preset == "" {
			return errors.New("provide only the action and preset name")
		}
		return s.EditPreset(p.Action, p.Preset, mt.ToolPreset{})
	}
	var entry mt.ToolPreset
	var ok bool
	if p.Action != "add" {
		if entry, ok = s.Doc.Preset(p.Preset); !ok {
			return fmt.Errorf("unknown preset %q", p.Preset)
		}
	}
	if p.Action == "apply" {
		if err := materialOptions("preset", args, "action", "preset", "settings"); err != nil {
			return err
		}
	} else if p.Action == "add" || p.Action == "update" {
		if _, exists := args["name"]; exists {
			entry.Name = p.Name
		}
		if _, exists := args["description"]; exists {
			entry.Description = p.Description
		}
		if p.Index != nil {
			l := s.Layer(s.Active)
			if p.Tool != "" || l == nil || *p.Index < 1 || *p.Index > len(l.Operations) {
				return errors.New("choose a valid active layer operation or a tool")
			}
			entry.Settings = l.Operations[*p.Index-1].CloneSettings()
			entry.Settings.Hidden = false
		} else if p.Tool != "" {
			entry.Settings = mt.DefaultOperation(p.Tool)
		}
	} else {
		return errors.New("preset action must be add, update, up, down, delete or apply")
	}
	if p.Settings != nil {
		op, err := PatchTerrainOperation(d, entry.Settings, p.Settings)
		if err != nil {
			return err
		}
		entry.Settings = op
	}
	if p.Action == "apply" {
		return s.Apply(entry.Settings)
	}
	return s.EditPreset(p.Action, p.Preset, entry)
}

func TerrainPresets(d *mt.Document) []Args {
	entries := make([]Args, len(d.Presets))
	for i, p := range d.Presets {
		entry := terrainInput(i+1, p.Settings)
		entry["name"], entry["description"], entry["tool"] = p.Name, p.Description, p.Settings.Tool
		entries[i] = entry
	}
	return entries
}

// The same input selector works on fresh tools, replacements, partial
// updates and the live inspector. Never marshal a full image into Lua.
func WithPresetInput(doc *mt.Document, op mt.Operation, name string, fields Args) (mt.Operation, error) {
	for _, key := range []string{"source", "mesh", "raster", "texture", "image", "r16Width", "r16Height", "clear"} {
		if _, ok := fields[key]; ok {
			return op, fmt.Errorf("choose inputPreset or %s", key)
		}
	}
	return doc.PresetInput(name, op)
}

func toolWithInput(d *Document, s *mt.Session, a Args) (mt.Operation, error) {
	name, _ := a["inputPreset"].(string)
	delete(a, "inputPreset")
	op, err := terrainTool(d, a)
	if err != nil || name == "" {
		return op, err
	}
	return WithPresetInput(&s.Doc, op, name, a)
}
