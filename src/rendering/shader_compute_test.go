package rendering

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestBuiltinComputeLayouts(t *testing.T) {
	const dir = "../editor/editor_embedded_content/editor_content/renderer/spv"
	paths, err := filepath.Glob(filepath.Join(dir, "*.comp.spv"))
	if err != nil || len(paths) != 33 {
		t.Fatalf("expected 33 embedded compute variants, found %d: %v", len(paths), err)
	}
	for _, path := range paths {
		file := filepath.Base(path)
		t.Run(file, func(t *testing.T) {
			code, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Ray queries use private acceleration-structure descriptors.
			switch file {
			case rayResolveShader:
				checkRayIndirectLayout(t, code, spirv.Compute, 0, 6, false)
				return
			case rayIndirectShader:
				checkRayIndirectLayout(t, code, spirv.Compute, 0, 8, false)
				return
			case raySoftwareShader:
				checkRayIndirectLayout(t, code, spirv.Compute, 0, 9, true)
				return
			case rayEffectsShader:
				checkRayEffectsLayout(t, code)
				return
			}
			host := newBuiltinComputeShader(file)
			data := ShaderData{Name: host.data.Name, ComputeSpv: file}
			if err := ReflectShader(&data, map[string][]byte{"Compute": code}); err != nil {
				t.Fatal(err)
			}
			reflected := data.Compile()
			if err := reflected.validateInterface(); err != nil {
				t.Fatal(err)
			}
			want := reflected.ToDescriptorSetLayoutStructure().Types
			// The scheduler shares the following simulation dispatch's set.
			// The ribbon pass also uses the common three-buffer writer. Neither
			// reads simulation state, so the compiler omits binding 2.
			if file == vfxModules[vfxSchedule] || file == vfxModules[vfxRibbon] {
				want = append(slices.Clone(want), DescriptorSetLayoutStructureType{
					Binding: 2, Count: 1, Type: vc.DescriptorTypeStorageBuffer, Flags: vc.ShaderStageComputeBit,
				})
			}
			host.DriverData.setup(&host.data)
			if got := host.DriverData.DescriptorSetLayoutStructure.Types; !slices.Equal(got, want) {
				t.Errorf("driver bindings %+v, reflected %+v", got, want)
			}
			if got, want := host.data.WorkGroups(), reflected.WorkGroups(); got != want {
				t.Errorf("driver local size %v, reflected %v", got, want)
			}
			var push ShaderPipelinePushConstantCompiled
			if host.pipelineInfo != nil {
				push = host.pipelineInfo.PushConstant
			}
			block := reflected.SelectLayout("Compute").PushConstant
			if block == nil {
				if push.Size != 0 {
					t.Errorf("driver reserves %d push bytes, module has no push constant", push.Size)
				}
			} else if block.Start != 0 || block.End != uint64(push.Size) || push.StageFlags != gpu_enums.ShaderStageComputeBit {
				t.Errorf("driver push range %+v, reflected [%d,%d)", push, block.Start, block.End)
			}
		})
	}
}
