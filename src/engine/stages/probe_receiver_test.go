// Copyright (c) 2015-present Brent Farris. MIT License.

package stages_test

import (
	"runtime"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestProbeReceiverStageLoad(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("WebGPU uses live lighting")
	}
	field, err := lighting.NewProbeField([]lighting.ProbeGrid{{Spacing: 1, Size: [3]int{3, 3, 3}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := field.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	digest := lighting.GIDigest(raw)
	bake := &lighting.GIBake{Version: lighting.GIBakeVersion, Fingerprint: digest, Digest: digest, Regions: 1, Probes: 27, Bytes: len(raw)}
	for _, sampling := range []string{"pixel", "vertex"} {
		t.Run(sampling, func(t *testing.T) {
			db := assets.NewMockDB(map[string][]byte{bake.AssetKey(): raw})
			host := engine.NewHost("probe", nil, db)
			*host.MeshCache() = rendering.NewMeshCache(&rendering.GPUDevice{}, db)
			*host.MaterialCache() = rendering.NewMaterialCache(nil, db)
			host.MaterialCache().AddMaterial(&rendering.Material{Id: "surface", IsLit: true, Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "pbr"}), Textures: []*rendering.Texture{{Key: "solid"}}})
			p, _ := lighting.Preset("performance")
			p.BakedGI = lighting.BakedGI{Enabled: true, Sampling: sampling, Spacing: 1}
			host.LightingProfiles = lighting.Config{Default: p}.WithGI("room", runtime.GOOS, bake)
			stage := stages.Stage{Id: "room", Entities: []stages.EntityDescription{{
				Id: "root", Scale: matrix.NewVec3XYZ(2),
				Children: []stages.EntityDescription{
					{Id: "floor", Mesh: "plane", Material: "surface", Scale: matrix.Vec3{4, 1, 4}},
					{Id: "wall", Mesh: "cube", Material: "surface", Scale: matrix.Vec3{4, 2, .2}},
				},
			}}}
			stage.Load(host)
			for _, key := range []string{"plane", "cube"} {
				if _, ok := host.MeshCache().FindMesh(key); !ok {
					t.Fatal("missing original", key)
				}
				if _, ok := host.MeshCache().FindMesh("\x00probe/3/" + key); ok != (sampling == "vertex") {
					t.Fatal("unexpected receiver", key, ok)
				}
			}
		})
	}
}
