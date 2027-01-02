package vulkan

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	vk "kaijuengine.com/rendering/vulkan_const"
)

func TestSurfaceFromPointer(t *testing.T) {
	handle := uint64(0x12345678abcdef01)
	if got := SurfaceFromPointer(unsafe.Pointer(&handle)); got != Surface(handle) {
		t.Fatalf("surface = %#x, want %#x", got, handle)
	}
}

func TestMissingLibrary(t *testing.T) {
	if _, err := dynlib.Open("kaiju-missing-vulkan-driver.unknown"); err == nil {
		t.Fatal("missing library unexpectedly loaded")
	}
}

func TestDispatch(t *testing.T) {
	old, base := resolve, globals.Load()
	defer func() { resolve = old; globals.Store(base) }()
	globals.Store(nil)
	missing := "vkCreateInstance"
	resolve = func(i Instance, name string) uintptr {
		if name == missing || strings.HasSuffix(name, "EXT") {
			return 0
		}
		if i == nil {
			return 1
		}
		return uintptr(i)
	}
	if err := Init(); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatal(err)
	}
	if res := CreateInstance(nil, nil, nil); res != vk.ErrorFeatureNotPresent {
		t.Fatalf("CreateInstance after failed Init returned %v", res)
	}
	missing = "vkQueueSubmit"
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	a, b := Instance(unsafe.Pointer(new(int))), Instance(unsafe.Pointer(new(int)))
	if err := InitInstance(a); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatal(err)
	}
	if dispatchFor(a) != globals.Load() {
		t.Fatal("published incomplete table")
	}
	// The indirect-count extension must remain optional on Vulkan 1.1.
	missing = "vkCmdDrawIndexedIndirectCountKHR"
	for _, i := range []Instance{a, b, a} {
		if err := InitInstance(i); err != nil {
			t.Fatal(err)
		}
		defer bindings.Delete(i)
	}
	if dispatchFor(a)[vkQueueSubmit] != uintptr(a) || dispatchFor(b)[vkQueueSubmit] != uintptr(b) || dispatchFor(a)[vkCreateInstance] != 1 {
		t.Fatal("dispatch tables mixed")
	}
	if dispatchFor(a)[vkCmdDrawIndexedIndirectCountKHR] != 0 {
		t.Fatal("missing indirect-count command unexpectedly loaded")
	}
	if CreateDebugReportCallback(a, nil, nil, nil) != vk.NotReady {
		t.Fatal("missing debug extension")
	}
}

func TestNames(t *testing.T) {
	var info InstanceCreateInfo
	info.SetEnabledExtensionNames([]string{"first", "second\x00"})
	runtime.GC()
	ptrs := unsafe.Slice(info.ppEnabledExtensionNames, info.enabledExtensionCount)
	if string(unsafe.Slice(ptrs[0], 6)) != "first\x00" || string(unsafe.Slice(ptrs[1], 7)) != "second\x00" {
		t.Fatal("invalid names")
	}
	info.SetEnabledExtensionNames(nil)
	if info.ppEnabledExtensionNames != nil || info.enabledExtensionCount != 0 || stringPtr(nil) != nil {
		t.Fatal("empty list")
	}
	info.Free()
}

// Enable explicitly on machines with a Vulkan driver. No display is required.
func TestDriver(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to test a real driver")
	}
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	check := func(r vk.Result) {
		t.Helper()
		if r != vk.Success {
			t.Fatal(Error(r))
		}
	}
	var n uint32
	check(EnumerateInstanceExtensionProperties(nil, &n, nil))
	props := make([]ExtensionProperties, n)
	check(EnumerateInstanceExtensionProperties(nil, &n, unsafe.SliceData(props)))
	name := "Kaiju ABI test"
	app := ApplicationInfo{SType: vk.StructureTypeApplicationInfo, PApplicationName: stringPtr(&name), ApiVersion: vk.ApiVersion11}
	ci := InstanceCreateInfo{SType: vk.StructureTypeInstanceCreateInfo, PApplicationInfo: &app}
	if runtime.GOOS == "darwin" && os.Getenv("KAIJU_VULKAN_USE_LOADER") != "" {
		ci.Flags = 1
		ci.SetEnabledExtensionNames([]string{"VK_KHR_portability_enumeration"})
	}
	var instance Instance
	check(CreateInstance(&ci, nil, &instance))
	defer DestroyInstance(instance, nil)
	if err := InitInstance(instance); err != nil {
		t.Fatal(err)
	}
	check(EnumeratePhysicalDevices(instance, &n, nil))
	if n == 0 {
		t.Fatal("no devices")
	}
	devices := make([]PhysicalDevice, n)
	check(EnumeratePhysicalDevices(instance, &n, &devices[0]))
	pd := devices[0]
	var properties PhysicalDeviceProperties
	GetPhysicalDeviceProperties(pd, &properties)
	t.Log(ToString(properties.DeviceName[:]))
	if properties.ApiVersion >= vk.ApiVersion11 {
		group := PhysicalDeviceSubgroupProperties{SType: vk.StructureTypePhysicalDeviceSubgroupProperties}
		p := PhysicalDeviceProperties2{SType: vk.StructureTypePhysicalDeviceProperties2, PNext: unsafe.Pointer(&group)}
		if !GetPhysicalDeviceProperties2(pd, &p) || p.Properties.DeviceID != properties.DeviceID || group.SubgroupSize == 0 {
			t.Fatal("Vulkan 1.1 physical device subgroup query failed")
		}
	}
	GetPhysicalDeviceQueueFamilyProperties(pd, &n, nil)
	families := make([]QueueFamilyProperties, n)
	GetPhysicalDeviceQueueFamilyProperties(pd, &n, unsafe.SliceData(families))
	var family uint32
	for family < n && families[family].QueueFlags&QueueFlags(vk.QueueGraphicsBit) == 0 {
		family++
	}
	if family == n {
		t.Fatal("no graphics queue")
	}
	priority := float32(1)
	qci := DeviceQueueCreateInfo{SType: vk.StructureTypeDeviceQueueCreateInfo, QueueCount: 1, QueueFamilyIndex: family, PQueuePriorities: &priority}
	di := DeviceCreateInfo{SType: vk.StructureTypeDeviceCreateInfo, QueueCreateInfoCount: 1, PQueueCreateInfos: &qci}
	if runtime.GOOS == "darwin" {
		di.SetEnabledExtensionNames([]string{"VK_KHR_portability_subset"})
	}
	var device Device
	check(CreateDevice(pd, &di, nil, &device))
	defer DestroyDevice(device, nil)
	var queue Queue
	GetDeviceQueue(device, family, 0, &queue)
	var memProps PhysicalDeviceMemoryProperties
	GetPhysicalDeviceMemoryProperties(pd, &memProps)
	var index uint32
	for index < memProps.MemoryTypeCount && memProps.MemoryTypes[index].PropertyFlags&MemoryPropertyFlags(vk.MemoryPropertyHostVisibleBit) == 0 {
		index++
	}
	if index == memProps.MemoryTypeCount {
		t.Fatal("no host visible memory")
	}
	var memory DeviceMemory
	check(AllocateMemory(device, &MemoryAllocateInfo{SType: vk.StructureTypeMemoryAllocateInfo, AllocationSize: 4096, MemoryTypeIndex: index}, nil, &memory))
	defer FreeMemory(device, memory, nil)
	var mapped unsafe.Pointer
	check(MapMemory(device, memory, 0, 4096, 0, &mapped))
	if mapped == nil {
		t.Fatal("nil mapping")
	}
	*(*uint32)(mapped) = 123
	UnmapMemory(device, memory)
	var pools [2]CommandPool
	for i := range pools {
		check(CreateCommandPool(device, &CommandPoolCreateInfo{SType: vk.StructureTypeCommandPoolCreateInfo, QueueFamilyIndex: family}, nil, &pools[i]))
	}
	defer DestroyCommandPools(device, &pools[0], len(pools), nil)
	var buffers [3]CommandBuffer
	check(AllocateCommandBuffers(device, &CommandBufferAllocateInfo{SType: vk.StructureTypeCommandBufferAllocateInfo, CommandPool: pools[0], CommandBufferCount: 3}, &buffers[0]))
	runtime.GC()
	for _, cb := range buffers {
		if cb == nil {
			t.Fatal("incomplete output array")
		}
		check(BeginCommandBuffer(cb, &CommandBufferBeginInfo{SType: vk.StructureTypeCommandBufferBeginInfo}))
		CmdSetLineWidth(cb, 1)
		CmdSetDepthBias(cb, -1, 0, 1)
		CmdPipelineBarrier(cb, PipelineStageFlags(vk.PipelineStageTopOfPipeBit), PipelineStageFlags(vk.PipelineStageBottomOfPipeBit), 0, 0, nil, 0, nil, 0, nil)
		check(EndCommandBuffer(cb))
	}
	check(QueueSubmit(queue, 1, &SubmitInfo{SType: vk.StructureTypeSubmitInfo, CommandBufferCount: 3, PCommandBuffers: &buffers[0]}, 0))
	check(QueueWaitIdle(queue))
	FreeCommandBuffers(device, pools[0], 3, &buffers[0])
}
