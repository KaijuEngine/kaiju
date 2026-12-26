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
	if err != nil || len(paths) != 37 {
		t.Fatalf("expected 37 embedded compute variants, found %d: %v", len(paths), err)
	}
	paths = append(paths, "gi/firsthit/transfer_device.spv", "gi/firsthit/packet_transfer.spv", "gi/firsthit/compressed_transfer.spv", "gi/firsthit/interval_transfer.spv", "gi/firsthit/runtime_hit.spv", "gi/firsthit/balance.spv", "gi/firsthit/cubature.spv", "gi/firsthit/pool.spv", "gi/firsthit/flexible.spv", "gi/firsthit/fresh.spv", "gi/firsthit/strata.spv")
	paths = append(paths, "gi/patches/bounce.spv", "gi/patches/feedback.spv")
	for _, path := range paths {
		file := filepath.Base(path)
		switch file {
		case "bounce.spv", "feedback.spv":
			file = patchShader
		case "transfer_device.spv":
			file = "transfer_device.comp.spv"
		case "fresh.spv", "strata.spv":
			file = "fresh.comp.spv"
		case "flexible.spv":
			file = "flexible.comp.spv"
		case "pool.spv":
			file = "pool.comp.spv"
		case "cubature.spv":
			file = "cubature.comp.spv"
		case "balance.spv":
			file = "balance.comp.spv"
		case "runtime_hit.spv":
			file = "runtime_hit.comp.spv"
		case "interval_transfer.spv":
			file = "interval_transfer.comp.spv"
		case "compressed_transfer.spv":
			file = "compressed_transfer.comp.spv"
		case "packet_transfer.spv":
			file = "packet_transfer.comp.spv"
		}
		t.Run(file, func(t *testing.T) {
			code, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Ray queries use private acceleration-structure descriptors.
			switch file {
			case rayIndirectShader:
				checkRayIndirectLayout(t, code, spirv.Compute, 0, 10)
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
			if file == "transfer_device.comp.spv" || file == "packet_transfer.comp.spv" || file == "compressed_transfer.comp.spv" || file == "interval_transfer.comp.spv" || file == "runtime_hit.comp.spv" || file == "balance.comp.spv" || file == "cubature.comp.spv" || file == "pool.comp.spv" || file == "flexible.comp.spv" || file == "fresh.comp.spv" {
				// These transfers push 16 words. The lamp fields occupy words
				// 0 through 13. The final two reserved words are always zero.
				if block == nil || block.Start != 0 || block.End != 56 || push.Size != 64 ||
					push.StageFlags != gpu_enums.ShaderStageComputeBit {
					t.Fatalf("unexpected transfer push layout %+v host %+v", block, push)
				}
				return
			}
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
