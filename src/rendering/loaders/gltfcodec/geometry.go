// Copyright (c) 2015-present Brent Farris. MIT License.
package gltfcodec

func IsMeshopt(name string) bool {
	return name == extMeshopt || name == khrMeshopt
}

func IsGeometryCodec(name string) bool {
	return IsMeshopt(name) || name == dracoExtension
}

// DecodeGeometry converts compressed buffer views and primitives to ordinary
// accessors. Meshopt must run first because it operates on buffer views.
// The editor keeps the original encoding in its product and decodes a private
// copy for inspection, just like the runtime.
func DecodeGeometry(doc map[string]any, buffers *[][]byte) error {
	if err := DecodeMeshopt(doc, buffers); err != nil {
		return err
	}
	if err := DecodeDraco(doc, buffers); err != nil {
		return err
	}
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		names, ok := doc[key].([]any)
		if !ok {
			continue
		}
		keep := names[:0]
		for _, raw := range names {
			name, _ := raw.(string)
			if !IsGeometryCodec(name) {
				keep = append(keep, raw)
			}
		}
		if len(keep) == 0 {
			delete(doc, key)
		} else {
			doc[key] = keep
		}
	}
	return nil
}
