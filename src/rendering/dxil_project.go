// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/dxil"
)

// DXILAssetKey identifies a companion to an immutable, reflected SPIR-V stage.
// Pixel shader input registers also depend on the linked vertex signature.
// Bump the version when the translation or native binding contract changes.
func DXILAssetKey(spv, vertex []byte) string {
	digest := sha256.Sum256(spv)
	if len(vertex) != 0 {
		v := sha256.Sum256(vertex)
		digest = sha256.Sum256(append(digest[:], v[:]...))
	}
	return fmt.Sprintf("#dxil/v1/%x", digest)
}

// ReadDXIL uses only cooked data. For a fragment, pass the vertex SPIR-V as
// the last argument, including when the same fragment serves several meshes.
func ReadDXIL(db assets.Database, spv []byte, vertex ...[]byte) ([]byte, error) {
	var owner []byte
	if len(vertex) != 0 {
		owner = vertex[0]
	}
	if data := dxil.Lookup(spv); len(data) != 0 && (len(owner) == 0 || len(dxil.Lookup(owner)) != 0) {
		return data, nil
	}
	key := DXILAssetKey(spv, owner)
	if db == nil {
		return nil, fmt.Errorf("no asset database for D3D12 shader %s", key)
	}
	data, err := db.Read(key)
	if err != nil {
		return nil, fmt.Errorf("load D3D12 shader %s (select D3D12 in Settings → Project → General → Renderer and rebuild): %w", key, err)
	}
	// The DXBC container header includes the total byte length at offset 24.
	if len(data) < 32 || string(data[:4]) != "DXBC" || int(binary.LittleEndian.Uint32(data[24:])) != len(data) {
		return nil, fmt.Errorf("invalid DXIL container for %s", key)
	}
	return data, nil
}
