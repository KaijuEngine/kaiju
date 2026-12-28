package material_workspace

import (
	"bytes"
	"encoding/json"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

// StreamingMaterialUpdated accepts only the generated program and its private
// samplers. Retain the in-progress graph, undo history and any unrelated
// on-disk change conflict. A save that is already cooking keeps its old guard.
func (w *Workspace) StreamingMaterialUpdated(id string) error {
	if w.assetID == id && w.cancelSave == nil {
		raw, err := w.read(id)
		if err != nil {
			return err
		}
		if sameStudioSource(w.original, raw) {
			w.original = raw
		}
		w.requestPreview()
	}
	return w.reloadMaterial(id)
}

func sameStudioSource(before, after []byte) bool {
	snapshot := func(raw []byte) []byte {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields["Studio"] == nil {
			return nil
		}
		if _, err := ms.ReadSource(raw); err != nil {
			return nil
		}
		var program struct{ VirtualTextures []json.RawMessage }
		var slots []json.RawMessage
		if json.Unmarshal(fields["Program"], &program) != nil || json.Unmarshal(fields["Textures"], &slots) != nil || len(slots) < 2*len(program.VirtualTextures) {
			return nil
		}
		delete(fields, "Program")
		fields["Textures"], _ = json.Marshal(slots[:len(slots)-2*len(program.VirtualTextures)])
		data, _ := json.Marshal(fields)
		return data
	}
	a := snapshot(before)
	return a != nil && bytes.Equal(a, snapshot(after))
}
