package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() { tests["shader-reflection"] = testShaderReflection }

// Both skinned draws share a mesh, material and identity model. Only joint
// buffer binding 4 can separate them. Their colors at byte 64 must survive
// optimization of the unused model input in the skinned PBR vertex stage.
func testShaderReflection(host *engine.Host) {
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	material := func(name string) *rendering.Material {
		m, err := host.MaterialCache().Material(name + ".material")
		if err != nil {
			panic(err)
		}
		return m.CreateInstance(m.Textures)
	}
	ordinary := material("pbr")
	skin := material("pbr_skinned")
	if ordinary.Shader == skin.Shader || skin.Shader.DrawInstanceDataName() != "pbr_skinned" {
		panic("skinned PBR did not resolve its own shader and draw type")
	}
	verts, indices := rendering.MeshQuadData()
	for i := range verts {
		verts[i].JointWeights[0] = 1
	}
	mesh := host.MeshCache().Mesh("reflection-weighted-quad", verts, indices)
	draw := func(m *rendering.Material, data rendering.DrawInstance) {
		e := engine.NewEntity(host.WorkGroup())
		e.OnDestroy.Add(data.Destroy)
		host.Drawings.AddDrawing(rendering.Drawing{
			Mesh: mesh, Material: m, ShaderData: data,
			Transform: &e.Transform, ViewCuller: &host.Cameras.Primary,
		})
	}
	var bones [2]*rendering.BoneTransform
	for i, tint := range []matrix.Color{matrix.ColorRed(), matrix.ColorBlue()} {
		data := shader_data_registry.Create(skin.Shader.DrawInstanceDataName()).(*shader_data_registry.ShaderDataPbrSkinned)
		data.VertColors = tint
		data.CreateBones([]int32{0})
		bones[i] = data.BoneByIndex(0)
		bones[i].Skin = matrix.Mat4Identity()
		bones[i].Transform.SetupRawTransform()
		bones[i].Transform.SetPosition(matrix.Vec3{matrix.Float(2*i-1) * 1.2, 0, 0})
		draw(skin, data)
	}
	leaf := material("foliage")
	draw(leaf, shader_data_registry.Create(leaf.Shader.DrawInstanceDataName()))
	check := func(swapped bool) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		w, y := img.Bounds().Dx(), img.Bounds().Dy()/2
		center := img.RGBAAt(w/2, y)
		if center.G <= center.R || center.G <= center.B {
			panic(fmt.Sprintf("missing center foliage: %v", center))
		}
		var red, blue int
		for x := 0; x < w; x++ {
			p := img.RGBAAt(x, y)
			if (x < w/2) != swapped {
				if p.R > 20 && p.G < p.R/2 && p.B < p.R/2 {
					red++
				}
			} else if p.B > 20 && p.G < p.B/2 && p.R < p.B/2 {
				blue++
			}
		}
		if min(red, blue) < w/50 {
			panic(fmt.Sprintf("missing skinned quads, swapped=%t, red=%d blue=%d width=%d", swapped, red, blue, w))
		}
	}
	host.RunAfterFrames(20, func() {
		check(false)
		// Exercise the live cache replacement on the same two draws. Both
		// the descriptor sets and the instance storage must be recreated.
		raw, err := host.AssetDatabase().Read("pbr_skinned.shader")
		if err != nil {
			panic(err)
		}
		var d rendering.ShaderData
		if err := json.Unmarshal(raw, &d); err != nil {
			panic(err)
		}
		next := d.Compile()
		cache := host.ShaderCache()
		if err := cache.ValidateReload(next); err != nil {
			panic(err)
		}
		host.RunOnRenderThread(func(*rendering.GPUDevice) {
			old := skin.Shader.RenderId
			cache.ReloadShader(next)
			cache.CreatePending()
			if !skin.Shader.RenderId.IsValid() || old == skin.Shader.RenderId {
				panic("live skinned shader was not replaced")
			}
		})
		for i, b := range bones {
			b.Transform.SetPosition(matrix.Vec3{matrix.Float(1-2*i) * 1.2, 0, 0})
		}
		host.RunAfterFrames(10, func() {
			check(true)
			fmt.Println("Shader reflection passed with skinned PBR, live reload, independent joint uploads and foliage")
			os.Exit(0)
		})
	})
}
