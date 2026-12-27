package rendering

import (
	"bytes"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/lighting"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type rayPipelineTestCaches struct {
	RenderCaches
	db assets.Database
}

func (c rayPipelineTestCaches) AssetDatabase() assets.Database { return c.db }

// Exercise the actual SPIR-V, descriptor and push constant layouts and all
// shader groups. Supply a hardware ray renderer and slots without a window.
func testRayPipelineDriver(t *testing.T, g *GPUDevice, db assets.Database) {
	previous := g.rays
	g.rays = &rayRenderer{}
	g.Painter.caches = rayPipelineTestCaches{db: db}
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 2)
	defer func() {
		g.rays = previous
		g.Painter.caches = nil
		g.LogicalDevice.SwapChain.Images = nil
	}()
	var pass rayIndirect
	if err := pass.initIndirect(g, 4096, rayPipelineStages|vk.ShaderStageFlags(vc.ShaderStageComputeBit)); err != nil {
		t.Fatal(err)
	}
	defer pass.destroy(g)
	p := &pass.pipeline
	if pass.selectPipeline(g, lighting.RayBackendQuery, 64, 8) || p.handle != nil {
		t.Fatal("forced query created a dedicated pipeline")
	}
	if !pass.selectPipeline(g, lighting.RayBackendPipeline, 64, 8) ||
		pass.selectPipeline(g, lighting.RayBackendQuery, 64, 8) ||
		!pass.selectPipeline(g, lighting.RayBackendAuto, 64, 8) {
		t.Fatal("could not switch between dedicated and query backends")
	}
	if !p.supports(64, 8) || p.sbt.mapped == nil || pass.id.computePipeline.Handle == nil {
		t.Fatal("failed to create dedicated or fallback pipeline")
	}
	props := g.LogicalDevice.rayPipelineLimits
	n := int(props.ShaderGroupHandleSize)
	raw := make([]byte, 3*n)
	if res := vk.GetRayTracingShaderGroupHandlesKHR(vk.Device(g.LogicalDevice.Handle), p.handle, 0, 3, uintptr(len(raw)), unsafe.Pointer(&raw[0])); res != vc.Success {
		t.Fatal(vk.Error(res))
	}
	table := unsafe.Slice((*byte)(p.sbt.mapped), int(p.sbt.size))
	for i, r := range [...]vk.StridedDeviceAddressRegionKHR{p.regions.gen, p.regions.miss, p.regions.hit} {
		start := int(r.DeviceAddress - p.sbt.address)
		if r.DeviceAddress%uint64(props.ShaderGroupBaseAlignment) != 0 || r.Size != r.Stride || !bytes.Equal(table[start:start+n], raw[i*n:(i+1)*n]) {
			t.Fatalf("unexpected record %d: %+v", i, r)
		}
	}
}

func TestRayPipelineFallback(t *testing.T) {
	limits := &rayQueryLimits{}
	pipeline := &rayPipelineLimits{}
	for _, tc := range []struct {
		name     string
		limits   *rayQueryLimits
		pipeline *rayPipelineLimits
		fail     int
		want     string
	}{
		{"off", nil, nil, 0, "R"},
		{"no queries", nil, pipeline, 0, "R"},
		{"no pipeline", limits, nil, 0, "Q"},
		{"enabled", limits, pipeline, 0, "P"},
		{"query fallback", limits, pipeline, 1, "PQ"},
		{"raster fallback", limits, pipeline, 2, "PQR"},
		{"all unavailable", limits, pipeline, 3, "PQR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var chain string
			sentinel := unsafe.Pointer(new(int))
			base := vk.DeviceCreateInfo{PNext: sentinel}
			g := GPULogicalDevice{rayLimits: limits, rayPipelineLimits: pipeline}
			create := func(_ vk.PhysicalDevice, info *vk.DeviceCreateInfo, _ *vk.AllocationCallbacks, _ *vk.Device) vc.Result {
				if info == &base {
					chain += "R"
				} else {
					address := (*vk.PhysicalDeviceBufferDeviceAddressFeatures)(info.PNext)
					accel := (*vk.PhysicalDeviceAccelerationStructureFeaturesKHR)(address.PNext)
					query := (*vk.PhysicalDeviceRayQueryFeaturesKHR)(accel.PNext)
					if address.BufferDeviceAddress == 0 || accel.AccelerationStructure == 0 || query.RayQuery == 0 {
						t.Fatal("incomplete ray prerequisites")
					}
					if query.PNext == sentinel {
						chain += "Q"
					} else {
						p := (*vk.PhysicalDeviceRayTracingPipelineFeaturesKHR)(query.PNext)
						want := vk.PhysicalDeviceRayTracingPipelineFeaturesKHR{SType: vc.StructureTypePhysicalDeviceRayTracingPipelineFeaturesKHR, PNext: sentinel, RayTracingPipeline: vc.True}
						if *p != want {
							t.Fatalf("pipeline chain %+v", p)
						}
						chain += "P"
					}
				}
				if len(chain) <= tc.fail {
					return vc.ErrorFeatureNotPresent
				}
				return vc.Success
			}
			_, code := g.createDevice(nil, &base, nil, tc.limits, tc.pipeline, create)
			if chain != tc.want || base.PNext != sentinel || (code == vc.Success) != (tc.fail < len(chain)) || g.RayPipelineEnabled() != (chain == "P") || g.RayQueriesEnabled() != (chain[len(chain)-1] != 'R') {
				t.Fatalf("calls %s code %d query %t pipeline %t", chain, code, g.RayQueriesEnabled(), g.RayPipelineEnabled())
			}
		})
	}
}

func TestRayPipelineGroups(t *testing.T) {
	g := rayShaderGroups()
	for i, group := range g {
		if group.SType != vc.StructureTypeRayTracingShaderGroupCreateInfoKHR || group.IntersectionShader != vc.ShaderUnusedKHR {
			t.Fatal(group)
		}
		if i < 2 {
			if group.Type != vc.RayTracingShaderGroupTypeGeneralKHR || group.GeneralShader != uint32(i) || group.ClosestHitShader != vc.ShaderUnusedKHR || group.AnyHitShader != vc.ShaderUnusedKHR {
				t.Fatal(group)
			}
		} else if group.Type != vc.RayTracingShaderGroupTypeTrianglesHitGroupKHR || group.GeneralShader != vc.ShaderUnusedKHR || group.ClosestHitShader != 2 || group.AnyHitShader != 3 {
			t.Fatal(group)
		}
	}
	if rayPipelineModules[0].stage != vc.ShaderStageRaygenBitKHR || rayPipelineModules[1].stage != vc.ShaderStageMissBitKHR || rayPipelineModules[2].stage != vc.ShaderStageClosestHitBitKHR || rayPipelineModules[3].stage != vc.ShaderStageAnyHitBitKHR {
		t.Fatal("stage order changed")
	}
}

func TestRayPipelineBindingTable(t *testing.T) {
	for _, test := range [][3]uint32{{32, 32, 64}, {24, 32, 256}, {48, 16, 32}, {32, 64, 64}} {
		l, ok := rayBindingLayoutFor(&rayPipelineLimits{ShaderGroupHandleSize: test[0], ShaderGroupHandleAlignment: test[1], ShaderGroupBaseAlignment: test[2], MaxShaderGroupStride: 4096})
		if !ok {
			t.Fatal(test)
		}
		in := make([]byte, 3*l.handle)
		for i := range in {
			in[i] = byte(i + 1)
		}
		for i := range l.alignment {
			base := uint64(1<<42) + i
			dst := make([]byte, l.bytes())
			r, err := l.write(base, dst, in)
			if err != nil || r.callable != (vk.StridedDeviceAddressRegionKHR{}) {
				t.Fatal(r, err)
			}
			end := base
			for j, b := range [...]vk.StridedDeviceAddressRegionKHR{r.gen, r.miss, r.hit} {
				start := b.DeviceAddress - base
				if b.DeviceAddress%l.alignment != 0 || b.DeviceAddress < end || uint64(b.Stride)%uint64(test[1]) != 0 || b.Size != b.Stride || uint64(b.Size) < l.handle ||
					!bytes.Equal(dst[start:start+l.handle], in[uint64(j)*l.handle:uint64(j+1)*l.handle]) {
					t.Fatalf("input %v base %#x bad region %d %+v", test, base, j, b)
				}
				end = b.DeviceAddress + uint64(b.Size)
			}
			if end > base+l.bytes() {
				t.Fatal("record out of bounds")
			}
		}
	}
}

func TestRayPipelineInvalidBindingTable(t *testing.T) {
	for _, test := range [][3]uint32{{0, 32, 64}, {32, 0, 64}, {32, 32, 0}, {32, 31, 64}, {32, 32, 66}, {65, 32, 64}} {
		if _, ok := rayBindingLayoutFor(&rayPipelineLimits{ShaderGroupHandleSize: test[0], ShaderGroupHandleAlignment: test[1], ShaderGroupBaseAlignment: test[2], MaxShaderGroupStride: 64}); ok {
			t.Fatal("accepted", test)
		}
	}
	l := rayBindingLayout{32, 32, 64, 64}
	dst := make([]byte, l.bytes())
	handles := make([]byte, 96)
	if _, err := l.write(1, dst[:len(dst)-1], handles); err == nil {
		t.Fatal("short allocation")
	}
	if _, err := l.write(1, dst, handles[:95]); err == nil {
		t.Fatal("short handles")
	}
	if _, err := l.write(^uint64(0), dst, handles); err == nil {
		t.Fatal("overflowing address")
	}
}

func TestRayPipelineDispatchLimits(t *testing.T) {
	p := rayPipeline{maxX: 4096, maxY: 2048, maxInvocations: 4096 * 1024}
	if p.supports(1, 1) {
		t.Fatal("uninitialized pipeline")
	}
	p.handle = vk.Pipeline(unsafe.Pointer(new(int)))
	if !p.supports(4096, 1024) || !p.supports(2048, 2048) || p.supports(4097, 1) || p.supports(1, 2049) || p.supports(4096, 1025) || p.supports(0, 1) || p.supports(1, 0) {
		t.Fatal("incorrect dispatch limit")
	}
	p.maxX, p.maxY = 1<<32, 1<<32
	if p.supports(65536, 65536) {
		t.Fatal("32-bit wrap")
	}
}

func BenchmarkRayPipelineBindingTable(b *testing.B) {
	l := rayBindingLayout{32, 32, 64, 64}
	dst, handles := make([]byte, l.bytes()), make([]byte, 96)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = l.write(0x12345678, dst, handles)
	}
}
