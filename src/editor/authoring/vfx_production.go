package authoring

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/vfx"
)

func (v *VFXDraft) production(project *Document, op string, a args) ([]byte, error) {
	d, err := vfxdoc.New(v.Data)
	if err != nil {
		return nil, err
	}
	layer, _ := a["layer"].(string)
	if op == "vfx.recipe" {
		i := slices.IndexFunc(d.Effect().Layers, func(l vfx.Layer) bool { return l.Name == layer })
		name, _ := a["name"].(string)
		switch a["action"] {
		case "create", "update":
			err = d.ShareRecipe(i, name, a["action"] == "update")
		case "detach":
			err = d.DetachRecipe(i)
		default:
			return nil, fmt.Errorf("choose create, update or detach")
		}
	} else {
		group, _ := a["group"].(string)
		n := 0
		for _, key := range []string{"preset", "source", "path"} {
			if _, ok := a[key]; ok {
				n++
			}
		}
		if n != 1 {
			return nil, fmt.Errorf("choose one preset, path or source")
		}
		var data []byte
		if id, ok := a["preset"].(string); ok {
			data, err = vfx.PresetSource(id)
		} else if file, ok := a["path"].(string); ok {
			other, e := openVFX(project, file, "")
			if e != nil {
				return nil, e
			}
			data = other.Data
		} else {
			data, err = vfxSource(a["source"])
		}
		if err != nil {
			return nil, err
		}
		child, e := vfx.Decode(data)
		if e != nil {
			return nil, e
		}
		err = d.Compose(&child, layer, group)
	}
	if err != nil {
		return nil, err
	}
	return d.Data(), nil
}
