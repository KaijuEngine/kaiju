/******************************************************************************/
/* material_shadow_bindings_test.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_embedded_content

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering"
)

func TestOpaquePBRMaterial(t *testing.T) {
	root := filepath.FromSlash("editor_content/renderer")
	var mat rendering.MaterialData
	readJSON(t, filepath.Join(root, "materials", "pbr_opaque.material"), &mat)
	var shader rendering.ShaderData
	var pipeline rendering.ShaderPipelineData
	readJSON(t, filepath.Join(root, "shaders", mat.Shader), &shader)
	readJSON(t, filepath.Join(root, "pipelines", mat.ShaderPipeline), &pipeline)
	if shader.Name != "pbr_opaque" || shader.DrawInstanceData != "pbr" ||
		shader.FragmentFlags != "-O -DKAIJU_OPAQUE" || shader.FragmentSpv != "pbr_opaque.frag.spv" ||
		shader.VertexSpv != "pbr.vert.spv" || !mat.CastsShadows || !mat.ReceivesShadows {
		t.Fatal("expected a distinct opaque shader with shared PBR instance data and shadows")
	}
	if !pipeline.DepthStencil.DepthTestEnable || !pipeline.DepthStencil.DepthWriteEnable ||
		pipeline.DepthStencil.DepthCompareOp != "Less" || pipeline.Rasterization.CullMode != "Back" ||
		len(pipeline.ColorBlendAttachments) != 3 {
		t.Fatal("invalid opaque depth or raster configuration")
	}
	for _, attachment := range pipeline.ColorBlendAttachments {
		if attachment.BlendEnable {
			t.Fatal("blending prevents opaque depth culling")
		}
	}
}

func TestMaskedDepthMaterialBindings(t *testing.T) {
	root := filepath.FromSlash("editor_content/renderer")
	var main rendering.MaterialData
	readJSON(t, filepath.Join(root, "materials", "pbr_masked.material"), &main)
	if !main.CastsShadows || !main.ReceivesShadows {
		t.Fatal("masked material must cast and receive directional shadows")
	}
	for _, pair := range [rendering.MaxCascades][2]string{
		{assets.MaterialDefinitionLightDepth, assets.MaterialDefinitionMaskedDepth},
		{assets.MaterialDefinitionLightDepthCSM1, assets.MaterialDefinitionMaskedDepthCSM1},
		{assets.MaterialDefinitionLightDepthCSM2, assets.MaterialDefinitionMaskedDepthCSM2},
	} {
		var opaque, masked rendering.MaterialData
		readJSON(t, filepath.Join(root, "materials", pair[0]), &opaque)
		readJSON(t, filepath.Join(root, "materials", pair[1]), &masked)
		if opaque.RenderPass != masked.RenderPass || len(masked.Textures) != 1 ||
			masked.CastsShadows || masked.ReceivesShadows || masked.IsLit {
			t.Fatalf("%s must write the shared depth attachment with one alpha texture", pair[1])
		}
		var pipeline rendering.ShaderPipelineData
		readJSON(t, filepath.Join(root, "pipelines", masked.ShaderPipeline), &pipeline)
		if pipeline.Rasterization.CullMode != "None" || !pipeline.DepthStencil.DepthWriteEnable {
			t.Fatalf("%s must write depth from both faces", pair[1])
		}
		var shader rendering.ShaderData
		readJSON(t, filepath.Join(root, "shaders", masked.Shader), &shader)
		if shader.VertexFlags != "-DMASKED" || shader.FragmentFlags != "-DMASKED" ||
			!hasDescriptorBinding(shader.Compile(), 1, "sampler2D", 1) {
			t.Fatalf("%s lacks a masked depth variant or diffuse sampler", pair[1])
		}
	}
}

func TestPBRAmbientIsAppliedBeforeDirectLightFacingGuard(t *testing.T) {
	path := filepath.FromSlash("editor_content/renderer/src/pbr_lighting.glsl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	ambient := strings.Index(source, "ambientLighting += max(light.ambient")
	directGuard := strings.Index(source, "if (attenuation <= 0.0 || nDotL <= 0.0)")
	if ambient < 0 || directGuard < 0 {
		t.Fatalf("shared PBR lighting is missing the ambient accumulation or direct-light guard")
	}
	if ambient > directGuard {
		t.Fatalf("per-light ambient must be accumulated before the NdotL direct-light guard")
	}
}

func TestShadowReceivingMaterialsDeclareShadowBindings(t *testing.T) {
	root := filepath.FromSlash("editor_content/renderer")
	materialsDir := filepath.Join(root, "materials")
	shadersDir := filepath.Join(root, "shaders")
	entries, err := os.ReadDir(materialsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".material" {
			continue
		}
		materialPath := filepath.Join(materialsDir, entry.Name())
		var material rendering.MaterialData
		readJSON(t, materialPath, &material)
		if !material.ReceivesShadows {
			continue
		}
		var shader rendering.ShaderData
		readJSON(t, filepath.Join(shadersDir, material.Shader), &shader)
		compiled := shader.Compile()
		if descriptorArrayCount(compiled, 2, "sampler2D") != rendering.MaxCascades {
			t.Fatalf("%s receives shadows but %s does not declare sampler2D shadowMap binding 2",
				entry.Name(), material.Shader)
		}
		if descriptorArrayCount(compiled, 3, "samplerCube") != rendering.MaxPointShadowMaps {
			t.Fatalf("%s receives shadows but %s does not declare samplerCube shadowCubeMap binding 3",
				entry.Name(), material.Shader)
		}
	}
}

func TestMaterialPipelinesMatchRenderPassColorAttachments(t *testing.T) {
	root := filepath.FromSlash("editor_content/renderer")
	materialsDir := filepath.Join(root, "materials")
	passesDir := filepath.Join(root, "passes")
	pipelinesDir := filepath.Join(root, "pipelines")
	entries, err := os.ReadDir(materialsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".material" {
			continue
		}
		materialPath := filepath.Join(materialsDir, entry.Name())
		var material rendering.MaterialData
		readJSON(t, materialPath, &material)
		if material.RenderPass == "" || material.ShaderPipeline == "" {
			continue
		}
		var renderPass rendering.RenderPassData
		readJSON(t, filepath.Join(passesDir, material.RenderPass), &renderPass)
		var pipeline rendering.ShaderPipelineData
		readJSON(t, filepath.Join(pipelinesDir, material.ShaderPipeline), &pipeline)
		var shader rendering.ShaderData
		readJSON(t, filepath.Join(root, "shaders", material.Shader), &shader)
		compiled := shader.Compile()
		if err := compiled.ValidatePipeline(&pipeline, &renderPass); err != nil {
			t.Errorf("%s: %v", entry.Name(), err)
		}
		// Some stock materials (fonts, UI, combine) supply textures at draw
		// time. Check explicitly populated material slots against the shader.
		if len(material.Textures) > 0 && !hasDescriptorBinding(compiled, 1, "sampler2D", len(material.Textures)) {
			t.Errorf("%s provides %d textures without matching sampler slots", entry.Name(), len(material.Textures))
		}
		subpass := int(pipeline.GraphicsPipeline.Subpass)
		if subpass < 0 || subpass >= len(renderPass.SubpassDescriptions) {
			t.Fatalf("%s uses %s subpass %d, but %s has %d subpasses",
				entry.Name(), material.ShaderPipeline, subpass, material.RenderPass, len(renderPass.SubpassDescriptions))
		}
		want := len(renderPass.SubpassDescriptions[subpass].ColorAttachmentReferences)
		got := len(pipeline.ColorBlendAttachments)
		if got != want {
			t.Fatalf("%s uses %s with %d color blend attachments, but %s subpass %d has %d color attachments",
				entry.Name(), material.ShaderPipeline, got, material.RenderPass, subpass, want)
		}
	}
}

func TestSubpassShaderInterfaces(t *testing.T) {
	root := filepath.FromSlash("editor_content/renderer")
	paths, err := filepath.Glob(filepath.Join(root, "passes", "*.renderpass"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("listing passes: %v", err)
	}
	for _, path := range paths {
		var pass rendering.RenderPassData
		readJSON(t, path, &pass)
		for i, desc := range pass.SubpassDescriptions {
			sub := desc.Subpass
			if sub.Shader == "" && sub.ShaderPipeline == "" {
				continue
			}
			var pipeline rendering.ShaderPipelineData
			var shader rendering.ShaderData
			readJSON(t, filepath.Join(root, "pipelines", sub.ShaderPipeline), &pipeline)
			readJSON(t, filepath.Join(root, "shaders", sub.Shader), &shader)
			if pipeline.GraphicsPipeline.Subpass != uint32(i) {
				t.Errorf("%s subpass %d selects %s targeting subpass %d", path, i, sub.ShaderPipeline, pipeline.GraphicsPipeline.Subpass)
			}
			compiled := shader.Compile()
			if err := compiled.ValidatePipeline(&pipeline, &pass); err != nil {
				t.Errorf("%s: %v", path, err)
			}
		}
	}
}

func readJSON(t *testing.T, path string, out any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func hasDescriptorBinding(shader rendering.ShaderDataCompiled, binding int, shaderType string, count int) bool {
	return descriptorArrayCount(shader, binding, shaderType) >= count
}

func descriptorArrayCount(shader rendering.ShaderDataCompiled, binding int, shaderType string) int {
	largest := 0
	for _, group := range shader.LayoutGroups {
		for _, layout := range group.Layouts {
			if layout.Binding == binding && layout.Type == shaderType {
				largest = max(largest, int(layout.Count))
			}
		}
	}
	return largest
}
