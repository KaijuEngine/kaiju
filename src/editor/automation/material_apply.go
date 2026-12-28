package automation

import (
	"encoding/json"
	"errors"
	"fmt"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
)

// Apply is a normal stage edit. Reuse the stage transaction's lock checks,
// override reset and undo history rather than writing to a live entity.
func materialApply(b *batch, _ string, a Args) (any, error) {
	for key := range a {
		switch key {
		case "entity", "path", "id", "revision":
		default:
			return nil, fmt.Errorf("unexpected material.apply option %q", key)
		}
	}
	entity, _ := a["entity"].(string)
	if entity == "" || (a["id"] == nil) == (a["path"] == nil) {
		return nil, errors.New("provide an entity and a saved material path or id")
	}
	key, _ := a["path"].(string)
	if a["id"] != nil {
		key, _ = a["id"].(string)
	}
	raw, id, _, err := b.doc.StudioSource(key)
	if err != nil {
		return nil, err
	}
	state, err := ms.ReadSource(raw)
	if err != nil {
		return nil, err
	}
	if a["revision"] != nil && a["revision"] != ms.Revision(state) {
		return nil, errors.New("saved material revision changed")
	}
	if state.Doc.Domain == materials.DomainCamera {
		return nil, errors.New("use render.configure with effect=cameraEffect and the saved asset ID to bind this graph")
	}
	var data rendering.MaterialData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if err := data.ValidateProgram(); err != nil {
		return nil, err
	}
	for _, slot := range data.Textures[:data.PublicTextureCount()] {
		if err := checkStudioTexture(b.doc, slot.Texture); err != nil {
			return nil, err
		}
	}
	info, err := b.doc.Call("stage.get", Args{"id": entity})
	if err != nil {
		return nil, err
	}
	if info.(Args)["mesh"] == "" {
		return nil, errors.New("material.apply requires a mesh entity")
	}
	return b.doc.Call("stage.set", Args{"id": entity, "material": id})
}
