package authoring

import (
	"encoding/json"
	"errors"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

// InspectMaterial shares the Studio source model with read-only automation.
// Resolve IDs via the project index, never an arbitrary filesystem path.
func (d *Document) InspectMaterial(name string, a args) (args, error) {
	if name == "material.library" {
		var presets, effects []args
		for _, p := range ms.Library() {
			presets = append(presets, args{"id": p.ID, "name": p.Name, "category": p.Category, "description": p.Description, "blend": p.Blend, "pbr": p.PBR})
		}
		for _, e := range ms.Effects() {
			effects = append(effects, args{"id": e.ID, "name": e.Name, "category": e.Category, "description": e.Description})
		}
		return args{"presets": presets, "effects": effects}, nil
	}
	preset, _ := a["preset"].(string)
	id, _ := a["id"].(string)
	if (preset == "") == (id == "") {
		return nil, errors.New("provide exactly one material id or preset")
	}
	var state ms.State
	var err error
	if preset != "" {
		state, err = ms.FromPreset(preset)
	} else {
		cc, e := d.asset(id, "Material")
		if e != nil {
			return nil, e
		}
		if d.Files == nil || cc.Virtual {
			return nil, errors.New("Studio requires a project material")
		}
		data, e := d.Files.ReadFile(cc.ContentPath())
		if e != nil {
			return nil, e
		}
		state, err = ms.ReadSource(data)
	}
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	var source args
	if err = json.Unmarshal(data, &source); err != nil {
		return nil, err
	}
	layers := []args{}
	for _, l := range ms.Layers(state.Doc) {
		layers = append(layers, args{"id": l.ID, "name": l.Name, "function": l.Function, "enabled": l.Enabled, "solo": l.Solo, "blend": l.Blend, "amount": float64(l.Amount), "mask": l.Mask, "local": l.Local})
	}
	return args{"source": source, "layers": layers}, nil
}
