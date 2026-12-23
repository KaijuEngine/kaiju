// Package present draws a borrowed ARGB compute frame through Kaiju's
// opaque pass. This is a transient benchmark display, with no project assets.
package present

import (
	_ "embed"
	"encoding/binary"
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

//go:generate glslc -O image.vert -o image.vert.spv
//go:generate glslc -O image.frag -o image.frag.spv

//go:embed image.vert.spv
var vertex []byte

//go:embed image.frag.spv
var fragment []byte

func program() (rendering.MaterialData, error) {
	const name = "material/kaiju-gi30-present"
	sd := rendering.ShaderData{Name: name, Vertex: "image.vert", Fragment: "image.frag", VertexSpv: name + ".vert.spv", FragmentSpv: name + ".frag.spv", SamplerLabels: []string{"frame"},
		Properties: []rendering.ShaderProperty{{ID: "imageSize", Label: "Image size", Type: "vec4", Location: 12, Parameter: true, Visible: true, Default: []float64{1, 1, 0, 0}}}}
	layout, err := rendering.MaterialRecord(sd.Properties)
	if err != nil {
		return rendering.MaterialData{}, err
	}
	sd.InstanceLayout = layout
	if err = rendering.ReflectShader(&sd, map[string][]byte{"Vertex": vertex, "Fragment": fragment}); err != nil {
		return rendering.MaterialData{}, err
	}
	return rendering.MaterialData{RenderPass: "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline", TwoSided: true,
		Textures: []rendering.MaterialTextureData{{Label: "frame", Texture: assets.TextureSquare, Filter: "Linear"}},
		Program:  &rendering.MaterialProgram{Version: rendering.MaterialProgramVersion, Surface: rendering.MaterialModule{Shader: sd, Vertex: vertex, Fragment: fragment}}}, nil
}

// Bind returns a synchronous upload. Staging and the texture stay in the
// display's ownership. The caller may reuse pixels after upload returns.
func Bind(host *engine.Host, w, h int) (func([]uint32) error, error) {
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil, errors.New("GI30: invalid presentation size")
	}
	data, err := program()
	if err != nil {
		return nil, err
	}
	mat, err := host.MaterialCache().InstallProgram(data)
	if err != nil {
		return nil, err
	}
	instance, err := mat.NewInstance()
	if err != nil {
		return nil, err
	}
	if err = instance.SetVec4("imageSize", matrix.Vec4{matrix.Float(w), matrix.Float(h)}); err != nil {
		instance.Destroy()
		return nil, err
	}
	stage := make([]byte, w*h*4)
	texture, err := host.TextureCache().InsertRawLinearTextureWithPriority("gi30.frame.raw", stage, w, h, textures.TextureFilterLinear, rendering.TextureUploadPriorityNormal)
	if err != nil {
		instance.Destroy()
		return nil, err
	}
	vertices := []rendering.Vertex{
		{Position: matrix.Vec3{-1, -1, 0}, UV0: matrix.Vec2{0, 0}},
		{Position: matrix.Vec3{1, -1, 0}, UV0: matrix.Vec2{1, 0}},
		{Position: matrix.Vec3{1, 1, 0}, UV0: matrix.Vec2{1, 1}},
		{Position: matrix.Vec3{-1, 1, 0}, UV0: matrix.Vec2{0, 1}},
	}
	mesh := host.MeshCache().Mesh("gi30.quad", vertices, []uint32{0, 1, 2, 2, 3, 0})
	entity := engine.NewEntity(host.WorkGroup())
	entity.OnDestroy.Add(instance.Destroy)
	host.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Transform: &entity.Transform, Material: mat.CreateInstance([]*rendering.Texture{texture}), ShaderData: instance})
	region := []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, int32(w), int32(h)}, Pixels: stage}}
	upload := func(device *rendering.GPUDevice) { device.TextureWritePixels(texture, region) }
	return func(pixels []uint32) error {
		if len(pixels) != w*h {
			return errors.New("GI30: incorrect presentation pixel count")
		}
		for i, c := range pixels {
			binary.LittleEndian.PutUint32(stage[i*4:], c)
		}
		host.RunOnRenderThread(upload)
		return nil
	}, nil
}
