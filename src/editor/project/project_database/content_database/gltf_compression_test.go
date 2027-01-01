// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Keep compressed views in the product even when a .gltf with several
// buffers becomes a single GLB. Use the same compressed data as an instance
// attribute to exercise layout's independent read of the original source.
func TestMeshoptInstancingProduct(t *testing.T) {
	raw, err := os.ReadFile("../../../../rendering/loaders/gltfcodec/testdata/meshopt.gltf")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"EXT_meshopt_compression", "KHR_meshopt_compression"} {
		t.Run(name, func(t *testing.T) {
			doc, err := meshFastDecodeJSON(bytes.ReplaceAll(raw, []byte("EXT_meshopt_compression"), []byte(name)))
			if err != nil {
				t.Fatal(err)
			}
			doc["extensionsUsed"] = append(meshFastArrayField(doc, "extensionsUsed"), "EXT_mesh_gpu_instancing")
			gltfObject(doc, "nodes", 0)["extensions"] = map[string]any{
				"EXT_mesh_gpu_instancing": map[string]any{"attributes": map[string]int{"TRANSLATION": 0}},
			}
			// A prefix exercises remapping of the compressed ranges.
			source := gltfObject(doc, "buffers", 0)
			bin, err := meshFastDecodeDataURI(source["uri"].(string))
			if err != nil {
				t.Fatal(err)
			}
			delete(source, "uri")
			source["byteLength"] = len(bin) + 4
			for i := range meshFastArrayField(doc, "bufferViews") {
				ext := gltfExtension(gltfObject(doc, "bufferViews", i), name)
				off, _ := meshFastIntField(ext, "byteOffset")
				ext["byteOffset"] = off + 4
			}
			src, err := meshFastEncodeGLB(doc, append([]byte{9, 8, 7, 6}, bin...))
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "model.glb")
			if err = os.WriteFile(path, src, 0600); err != nil {
				t.Fatal(err)
			}
			proc, err := meshFastImportGLTF(path)
			if err != nil {
				t.Fatal(err)
			}
			product := proc.Variants[0].Data
			packed, data, err := meshFastGLBChunks(product)
			if err != nil {
				t.Fatal(err)
			}
			if !meshFastCompressed(packed) || !bytes.HasPrefix(data, bin[:67]) || !bytes.Contains(data, bin[67:]) {
				t.Fatal("lost compressed streams during repack")
			}
			mesh, err := km.Deserialize(product)
			if err != nil {
				t.Fatal(err)
			}
			if len(mesh.Indexes) != 6 || mesh.Verts[2].Position != (matrix.Vec3{1, 1, 0}) ||
				mesh.Node.Instances == nil || len(mesh.Node.Instances.Transforms) != 4 ||
				mesh.Node.Instances.Transforms[3].Position != (matrix.Vec3{0, 1, 0}) {
				t.Fatal("incorrect geometry or instance transforms")
			}
			layout, err := modelLayout(t.Context(), src, path, nil, true, false)
			if err != nil || len(layout) != 1 || len(layout[0].Children) != 4 {
				t.Fatalf("layout: %+v, %v", layout, err)
			}
			// Invalid compressed bytes must fail import before publication.
			src[bytes.Index(src, bin)] = 0
			if err = os.WriteFile(path, src, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := meshFastImportGLTF(path); err == nil {
				t.Fatal("accepted invalid compressed stream")
			}
		})
	}
}
