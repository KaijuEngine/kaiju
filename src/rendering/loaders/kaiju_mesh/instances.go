// Copyright (c) 2015-present Brent Farris. MIT License.
package kaiju_mesh

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/rendering/loaders/load_result"
)

func (w *glbWriter) addMeshInstances(node *glbNode, batch *load_result.MeshInstances) error {
	const ext = "EXT_mesh_gpu_instancing"
	n := len(batch.Transforms)
	if n == 0 {
		return fmt.Errorf("%s: empty instance batch", ext)
	}
	if !slices.Contains(w.doc.ExtensionsUsed, ext) {
		w.doc.ExtensionsUsed = append(w.doc.ExtensionsUsed, ext)
		w.doc.ExtensionsRequired = append(w.doc.ExtensionsRequired, ext)
	}
	attrs := map[string]int{}
	for _, name := range []string{"TRANSLATION", "ROTATION", "SCALE"} {
		kind := glbTypeVec3
		if name == "ROTATION" {
			kind = glbTypeVec4
		}
		data := make([]byte, 0, n*16)
		for _, t := range batch.Transforms {
			if name == "ROTATION" {
				q := t.Rotation
				data = appendF32(data, float32(q.X()))
				data = appendF32(data, float32(q.Y()))
				data = appendF32(data, float32(q.Z()))
				data = appendF32(data, float32(q.W()))
			} else {
				v := t.Position
				if name == "SCALE" {
					v = t.Scale
				}
				for _, x := range v {
					data = appendF32(data, float32(x))
				}
			}
		}
		attrs[name] = w.addAccessor(w.addBufferView(data, glbArrayBufferTarget), glbComponentFloat, n, kind, nil, nil)
	}
	for _, name := range slices.Sorted(maps.Keys(batch.Attributes)) {
		attr := batch.Attributes[name]
		if !strings.HasPrefix(name, "_") || len(attr.Data) == 0 || len(attr.Data)%n != 0 {
			return fmt.Errorf("%s: invalid instance attribute %q", ext, name)
		}
		idx := w.addAccessor(w.addBufferView(attr.Data, glbArrayBufferTarget), attr.ComponentType, n, attr.Type, nil, nil)
		w.doc.Accessors[idx].Normalized = attr.Normalized
		attrs[name] = idx
	}
	node.Extensions = map[string]any{ext: map[string]any{"attributes": attrs}}
	return nil
}
