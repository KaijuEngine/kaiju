package vulkan

import (
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan_const"
)

// 64-bit Vulkan SDK 1.4.335 layouts. Include the packed instance bitfields
// and the geometry union, which are passed to the driver without repacking.
func TestRayQueryLayouts(t *testing.T) {
	checkLayout[PhysicalDeviceBufferDeviceAddressFeatures](t, 32, 8, 0, 8, 16, 20, 24)
	checkLayout[PhysicalDeviceAccelerationStructureFeaturesKHR](t, 40, 8, 0, 8, 16, 20, 24, 28, 32)
	checkLayout[PhysicalDeviceRayQueryFeaturesKHR](t, 24, 8, 0, 8, 16)
	checkLayout[PhysicalDeviceAccelerationStructurePropertiesKHR](t, 64, 8, 0, 8, 16, 24, 32, 40, 44, 48, 52, 56)
	checkLayout[BufferDeviceAddressInfo](t, 24, 8, 0, 8, 16)
	checkLayout[WriteDescriptorSetAccelerationStructureKHR](t, 32, 8, 0, 8, 16, 24)
	checkLayout[AccelerationStructureCreateInfoKHR](t, 64, 8, 0, 8, 16, 24, 32, 40, 48, 56)
	checkLayout[AccelerationStructureDeviceAddressInfoKHR](t, 24, 8, 0, 8, 16)
	checkLayout[AccelerationStructureGeometryTrianglesDataKHR](t, 64, 8, 0, 8, 16, 24, 32, 40, 44, 48, 56)
	checkLayout[AccelerationStructureGeometryInstancesDataKHR](t, 32, 8, 0, 8, 16, 24)
	checkLayout[AccelerationStructureGeometryDataKHR](t, 64, 8, 0)
	checkLayout[AccelerationStructureGeometryKHR](t, 96, 8, 0, 8, 16, 24, 88)
	checkLayout[AccelerationStructureInstanceKHR](t, 64, 8, 0, 48, 52, 56)
	checkLayout[AccelerationStructureBuildGeometryInfoKHR](t, 80, 8, 0, 8, 16, 20, 24, 32, 40, 48, 56, 64, 72)
	checkLayout[AccelerationStructureBuildRangeInfoKHR](t, 16, 4, 0, 4, 8, 12)
	checkLayout[AccelerationStructureBuildSizesInfoKHR](t, 40, 8, 0, 8, 16, 24, 32)
	checkLayout[CopyAccelerationStructureInfoKHR](t, 40, 8, 0, 8, 16, 24, 32)
	if vk.StructureTypeCopyAccelerationStructureInfoKHR != 1000150010 ||
		vk.QueryTypeAccelerationStructureCompactedSizeKHR != 1000150000 ||
		vk.BuildAccelerationStructureAllowCompactionBitKHR != 2 || vk.CopyAccelerationStructureModeCompactKHR != 1 {
		t.Fatal("incorrect VK_KHR_acceleration_structure compaction constants")
	}
	instances := AccelerationStructureGeometryInstancesDataKHR{
		SType:           vk.StructureTypeAccelerationStructureGeometryInstancesDataKHR,
		ArrayOfPointers: vk.True,
		Data:            DeviceOrHostAddressConstKHR{DeviceAddress: 0x12345678deadbeef},
	}
	packed := InstancesGeometryData(instances)
	if packed.Triangles.SType != instances.SType || packed.Triangles.VertexData != instances.Data ||
		packed.Triangles.VertexFormat != 1 || packed.Triangles.TransformData.DeviceAddress != 0 {
		t.Fatal("geometry union corrupted")
	}
}

func TestRayQueryDispatchOptIn(t *testing.T) {
	old, base := resolve, globals.Load()
	defer func() { resolve = old; globals.Store(base) }()
	globals.Store(nil)
	var missing string
	var queryLookups, compactionLookups int
	resolve = func(instance Instance, name string) uintptr {
		if name == "vkCmdWriteAccelerationStructuresPropertiesKHR" || name == "vkCmdCopyAccelerationStructureKHR" {
			compactionLookups++
		}
		if name == "vkEnumerateInstanceVersion" || name == missing {
			return 0
		}
		if name == "vkGetBufferDeviceAddress" || name == "vkCmdBuildAccelerationStructuresKHR" {
			queryLookups++
		}
		return 1
	}
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	if LoaderSupports12() {
		t.Fatal("accepted loader without version query")
	}
	probe := func(requested, compact bool) bool {
		t.Helper()
		instance := Instance(unsafe.Pointer(new(int)))
		if err := InitInstanceWithRayQueries(instance, requested); err != nil {
			t.Fatal(err)
		}
		pd := PhysicalDevice(unsafe.Pointer(new(int)))
		table := dispatchFor(instance)
		bind(pd, table, nil, nil)
		defer release(table, nil, nil)
		if HasRayCompactionCommands(pd) != compact {
			t.Fatalf("unexpected compaction availability, ray queries requested=%t, missing=%q", requested, missing)
		}
		return HasRayQueryCommands(pd)
	}
	if probe(false, false) || queryLookups != 0 || compactionLookups != 0 {
		t.Fatal("raster-only startup looked up ray query procedures")
	}
	if !probe(true, true) || compactionLookups != 2 {
		t.Fatal("complete table rejected")
	}
	for i, cmd := range commands {
		if cmd.kind == rayCompaction {
			missing = cmd.name
			if !probe(true, false) {
				t.Errorf("missing optional %s disabled ray queries", missing)
			}
		}
		if cmd.kind == rayQuery || i == vkGetPhysicalDeviceProperties2 {
			missing = cmd.name
			if probe(true, true) {
				t.Errorf("accepted table missing %s", missing)
			}
		}
	}
}
