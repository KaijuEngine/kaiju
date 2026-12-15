package vulkan

import (
	"testing"
	"unsafe"
)

// Layouts from Vulkan SDK 1.4.335.0, 64-bit ABI.
func TestRayPipelineLayouts(t *testing.T) {
	checkLayout[PhysicalDeviceRayTracingPipelineFeaturesKHR](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[PhysicalDeviceRayTracingPipelinePropertiesKHR](t, 48, 8, 0, 8, 16, 20, 24, 28, 32, 36, 40, 44)
	checkLayout[RayTracingShaderGroupCreateInfoKHR](t, 48, 8, 0, 8, 16, 20, 24, 28, 32, 40)
	checkLayout[RayTracingPipelineCreateInfoKHR](t, 104, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96)
	checkLayout[StridedDeviceAddressRegionKHR](t, 24, 8, 0, 8, 16)
}

func TestRayPipelineDispatchOptIn(t *testing.T) {
	old, base := resolve, globals.Load()
	defer func() { resolve = old; globals.Store(base) }()
	globals.Store(nil)
	var missing string
	var lookups int
	resolve = func(instance Instance, name string) uintptr {
		switch name {
		case "vkCreateRayTracingPipelinesKHR", "vkCmdTraceRaysKHR", "vkGetRayTracingShaderGroupHandlesKHR":
			lookups++
		}
		if name == missing {
			return 0
		}
		return 1
	}
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	probe := func(query, pipe bool) bool {
		t.Helper()
		instance := Instance(unsafe.Pointer(new(int)))
		if err := InitInstanceWithRayTracing(instance, query, pipe); err != nil {
			t.Fatal(err)
		}
		table := dispatchFor(instance)
		pd := PhysicalDevice(unsafe.Pointer(new(int)))
		bind(pd, table, nil, nil)
		defer release(table, nil, nil)
		if HasRayQueryCommands(pd) != query {
			t.Fatal("pipeline lookup changed query availability")
		}
		return HasRayPipelineCommands(pd)
	}
	if probe(false, false) || probe(false, true) || probe(true, false) || lookups != 0 {
		t.Fatal("unrequested pipeline lookups")
	}
	if !probe(true, true) || lookups != 3 {
		t.Fatal("missing pipeline entry points")
	}
	for _, cmd := range commands {
		if cmd.kind == rayPipeline {
			missing = cmd.name
			if probe(true, true) {
				t.Fatal("accepted missing", missing)
			}
		}
	}
}
