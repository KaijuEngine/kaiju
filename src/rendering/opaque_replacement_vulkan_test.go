// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func opaqueReplacementFixture(t *testing.T) (*ShaderPipelineDataCompiled, *RenderPass, []vk.PipelineShaderStageCreateInfo) {
	t.Helper()
	data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/pipelines/basic.shaderpipeline")
	if err != nil {
		t.Fatal(err)
	}
	var pipeline ShaderPipelineData
	if err := json.Unmarshal(data, &pipeline); err != nil {
		t.Fatal(err)
	}
	s := pipeline.Compile(&GPUPhysicalDevice{})
	return &s, selectionPassFixture(t, "opaque"), []vk.PipelineShaderStageCreateInfo{
		{Stage: vc.ShaderStageVertexBit}, {Stage: vc.ShaderStageFragmentBit},
	}
}

func TestOpaqueReplacement(t *testing.T) {
	var device GPUDevice
	if device.opaqueReplacement || device.OpaqueReplacementCount() != 0 {
		t.Fatal("unexpected opt-in")
	}
	device.EnableOpaqueReplacement()
	if !device.opaqueReplacement || device.OpaqueReplacementCount() != 0 {
		t.Fatal("opt-in alone cannot count any pipelines")
	}
	s, pass, stages := opaqueReplacementFixture(t)
	native, v, f, _ := stockSelectionFixture(t)
	if !opaqueReplacementEligible(s, pass, stages, f) || !s.ColorBlendAttachments[0].BlendEnable {
		t.Fatal("did not prove HDR source-over or modified the original pipeline")
	}
	if opaqueReplacementEligible(native.pipelineInfo, pass, stages, f) ||
		opaqueReplacementEligible(s, pass, stages, v) || opaqueReplacementEligible(s, pass, stages, nil) ||
		opaqueReplacementEligible(s, pass, stages[:1], f) || opaqueReplacementEligible(s, nil, stages, f) {
		t.Fatal("changed an unblended or unproven pipeline")
	}
	for name, change := range map[string]func(*ShaderPipelineDataCompiled){
		"source color": func(s *ShaderPipelineDataCompiled) {
			s.ColorBlendAttachments[0].SrcColorBlendFactor = gpu_enums.BlendFactorZero
		},
		"destination color": func(s *ShaderPipelineDataCompiled) {
			s.ColorBlendAttachments[0].DstColorBlendFactor = gpu_enums.BlendFactorOne
		},
		"source alpha": func(s *ShaderPipelineDataCompiled) {
			s.ColorBlendAttachments[0].SrcAlphaBlendFactor = gpu_enums.BlendFactorZero
		},
		"destination alpha": func(s *ShaderPipelineDataCompiled) {
			s.ColorBlendAttachments[0].DstAlphaBlendFactor = gpu_enums.BlendFactorOne
		},
		"operation":       func(s *ShaderPipelineDataCompiled) { s.ColorBlendAttachments[0].ColorBlendOp++ },
		"alpha operation": func(s *ShaderPipelineDataCompiled) { s.ColorBlendAttachments[0].AlphaBlendOp++ },
		"write alpha": func(s *ShaderPipelineDataCompiled) {
			s.ColorBlendAttachments[0].ColorWriteMask &^= gpu_enums.ColorComponentABit
		},
		"other mask":   func(s *ShaderPipelineDataCompiled) { s.ColorBlendAttachments[1].ColorWriteMask = 0 },
		"other blend":  func(s *ShaderPipelineDataCompiled) { s.ColorBlendAttachments[2].BlendEnable = true },
		"logic":        func(s *ShaderPipelineDataCompiled) { s.ColorBlend.LogicOpEnable = true },
		"coverage":     func(s *ShaderPipelineDataCompiled) { s.Multisample.AlphaToCoverageEnable = true },
		"alpha to one": func(s *ShaderPipelineDataCompiled) { s.Multisample.AlphaToOneEnable = true },
		"depth test":   func(s *ShaderPipelineDataCompiled) { s.DepthStencil.DepthTestEnable = false },
		"depth write":  func(s *ShaderPipelineDataCompiled) { s.DepthStencil.DepthWriteEnable = false },
		"depth op":     func(s *ShaderPipelineDataCompiled) { s.DepthStencil.DepthCompareOp++ },
		"subpass":      func(s *ShaderPipelineDataCompiled) { s.GraphicsPipeline.Subpass++ },
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := opaqueReplacementFixture(t)
			change(s)
			if opaqueReplacementEligible(s, pass, stages, f) {
				t.Fatal("accepted altered pipeline state")
			}
		})
	}
	pass.construction.AttachmentDescriptions[0].Format = gpu_types.FormatR32g32b32a32Sfloat
	pass.textures[0].Format = gpu_types.FormatR32g32b32a32Sfloat
	if opaqueReplacementEligible(s, pass, stages, f) {
		t.Fatal("accepted different HDR format")
	}
}

func TestOpaqueReplacementFallback(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replace bool
		results []vc.Result
	}{
		{"disabled", false, []vc.Result{vc.Success}},
		{"ordinary error", false, []vc.Result{vc.ErrorInitializationFailed}},
		{"replacement", true, []vc.Result{vc.Success}},
		{"retry", true, []vc.Result{vc.ErrorInitializationFailed, vc.Success}},
		{"both failed", true, []vc.Result{vc.ErrorInitializationFailed, vc.ErrorOutOfHostMemory}},
		{"device lost", true, []vc.Result{vc.ErrorDeviceLost}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := [3]vk.PipelineColorBlendAttachmentState{
				{BlendEnable: vc.True, ColorWriteMask: 15, SrcAlphaBlendFactor: vc.BlendFactorOne},
				{ColorWriteMask: 15}, {ColorWriteMask: 15},
			}
			colors := original
			calls := 0
			result, replaced := createOpaquePipeline(tc.replace, colors[:], func() vc.Result {
				expected := original
				if tc.replace && calls == 0 {
					expected[0].BlendEnable = vc.False
				}
				if colors != expected || calls >= len(tc.results) {
					t.Fatal("incorrect state or extra creation attempt")
				}
				calls++
				return tc.results[calls-1]
			})
			if calls != len(tc.results) || result != tc.results[calls-1] || replaced != (tc.replace && tc.results[0] == vc.Success) {
				t.Fatalf("calls=%d result=%v replaced=%t", calls, result, replaced)
			}
			if replaced {
				original[0].BlendEnable = vc.False
			}
			if colors != original {
				t.Fatal("incorrect state inherited by static variants")
			}
		})
	}
}

func TestOpaqueReplacementStudio(t *testing.T) {
	dirs := filepath.SplitList(os.Getenv("KAIJU_OPAQUE_MATERIALS"))
	if len(dirs) == 0 {
		t.Skip("set KAIJU_OPAQUE_MATERIALS to opaque Studio material directories")
	}
	s, pass, stages := opaqueReplacementFixture(t)
	for _, dir := range dirs {
		count := 0
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".material" {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var mat struct {
				ShaderPipeline, RenderPass string
				Program                    struct{ Surface struct{ Fragment []byte } }
			}
			if err = json.Unmarshal(b, &mat); err != nil {
				return err
			}
			if mat.ShaderPipeline != "basic.shaderpipeline" || mat.RenderPass != "opaque.renderpass" ||
				!opaqueReplacementEligible(s, pass, stages, mat.Program.Surface.Fragment) {
				t.Errorf("unsupported %s (%s, %s)", path, mat.ShaderPipeline, mat.RenderPass)
			}
			count++
			return nil
		})
		if err != nil || count == 0 {
			t.Fatalf("%s: %v, %d materials", dir, err, count)
		}
		t.Logf("%d Studio materials in %s", count, dir)
	}
}
