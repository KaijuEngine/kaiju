package rendering

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestRayQueryPrerequisites(t *testing.T) {
	gpu := GPUPhysicalDevice{
		Properties:    GPUPhysicalDeviceProperties{ApiVersion: vulkan_const.ApiVersion12},
		QueueFamilies: []GPUQueueFamily{{IsGraphics: true, IsCompute: true}},
	}
	for _, name := range rayQueryExtensions {
		gpu.Extensions = append(gpu.Extensions, GPUPhysicalDeviceExtension{Name: name})
	}
	if unsafe.Sizeof(gpuVertex{}.Position) != 12 || unsafe.Sizeof(uintptr(0)) != 8 {
		if gpu.supportsRayQueryExtensions() {
			t.Fatal("accepted incompatible vertex or address layout")
		}
		return
	}
	if !gpu.supportsRayQueryExtensions() {
		t.Fatal("complete extension set rejected")
	}
	for i, ext := range gpu.Extensions {
		gpu.Extensions[i].Name = ""
		if gpu.supportsRayQueryExtensions() || gpu.queryRayTracingLimits() != nil {
			t.Fatalf("accepted device without %s", ext.Name)
		}
		gpu.Extensions[i] = ext
	}
	gpu.Properties.ApiVersion = vulkan_const.ApiVersion11
	if gpu.supportsRayQueryExtensions() {
		t.Fatal("Vulkan 1.1 lacks required core address support")
	}
	gpu.Properties.ApiVersion = vulkan_const.ApiVersion12
	gpu.QueueFamilies[0].IsCompute = false
	if gpu.supportsRayQueryExtensions() {
		t.Fatal("graphics queue cannot build acceleration structures")
	}
	var f rayQueryFeatures
	for mask := range 8 {
		f.acceleration.AccelerationStructure = vk.Bool32(mask & 1)
		f.address.BufferDeviceAddress = vk.Bool32((mask >> 1) & 1)
		f.query.RayQuery = vk.Bool32((mask >> 2) & 1)
		if f.supported() != (mask == 7) {
			t.Fatalf("incorrect capability result for mask %03b", mask)
		}
	}
}

func TestRayQueryDeviceCreationFallback(t *testing.T) {
	limits := &rayQueryLimits{MaxInstanceCount: 100}
	for _, tc := range []struct {
		name               string
		limits             *rayQueryLimits
		failRT, failRaster bool
		calls              int
	}{
		{"off", nil, false, false, 1},
		{"enabled", limits, false, false, 1},
		{"retry", limits, true, false, 2},
		{"both fail", limits, true, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gpu := GPULogicalDevice{rayLimits: limits}
			draw := vk.PhysicalDeviceShaderDrawParameterFeatures{ShaderDrawParameters: vulkan_const.True}
			base := &vk.DeviceCreateInfo{PNext: unsafe.Pointer(&draw)}
			calls := 0
			create := func(_ vk.PhysicalDevice, info *vk.DeviceCreateInfo, _ *vk.AllocationCallbacks, _ *vk.Device) vulkan_const.Result {
				calls++
				if calls == 1 && tc.limits != nil {
					address := (*vk.PhysicalDeviceBufferDeviceAddressFeatures)(info.PNext)
					accel := (*vk.PhysicalDeviceAccelerationStructureFeaturesKHR)(address.PNext)
					query := (*vk.PhysicalDeviceRayQueryFeaturesKHR)(accel.PNext)
					if address.SType != vulkan_const.StructureTypePhysicalDeviceBufferDeviceAddressFeatures ||
						accel.SType != vulkan_const.StructureTypePhysicalDeviceAccelerationStructureFeaturesKHR ||
						query.SType != vulkan_const.StructureTypePhysicalDeviceRayQueryFeaturesKHR ||
						address.BufferDeviceAddress == 0 || accel.AccelerationStructure == 0 || query.RayQuery == 0 ||
						address.BufferDeviceAddressCaptureReplay != 0 || accel.AccelerationStructureIndirectBuild != 0 ||
						query.PNext != unsafe.Pointer(&draw) {
						t.Fatal("wrong ray query feature chain")
					}
					if tc.failRT {
						return vulkan_const.ErrorFeatureNotPresent
					}
				} else {
					if info != base || info.PNext != unsafe.Pointer(&draw) {
						t.Fatal("raster feature chain modified")
					}
					if tc.failRaster {
						return vulkan_const.ErrorInitializationFailed
					}
				}
				return vulkan_const.Success
			}
			_, code := gpu.createDevice(nil, base, []string{"VK_KHR_swapchain"}, tc.limits, nil, create)
			enabled := tc.limits != nil && !tc.failRT
			want := vulkan_const.Success
			if tc.failRaster {
				want = vulkan_const.ErrorInitializationFailed
			}
			if calls != tc.calls || gpu.RayQueriesEnabled() != enabled || (gpu.RayTracingLimits().MaxInstanceCount != 0) != enabled ||
				code != want || base.PNext != unsafe.Pointer(&draw) {
				t.Fatalf("calls=%d code=%v enabled=%t", calls, code, gpu.RayQueriesEnabled())
			}
		})
	}
}

// Check feature negotiation and the BLAS/TLAS lifecycle without a surface,
// swapchain, project or editor. Exercise every eligible adapter.
func TestRayQueryDriver(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to test a real driver")
	}
	if err := vk.Init(); err != nil {
		t.Fatal(err)
	}
	if !vk.LoaderSupports12() {
		t.Skip("Vulkan 1.2 unavailable")
	}
	check := func(code vulkan_const.Result) {
		t.Helper()
		if code != vulkan_const.Success {
			t.Fatal(vk.Error(code))
		}
	}
	app := vk.ApplicationInfo{SType: vulkan_const.StructureTypeApplicationInfo, ApiVersion: vulkan_const.ApiVersion12}
	ci := vk.InstanceCreateInfo{SType: vulkan_const.StructureTypeInstanceCreateInfo, PApplicationInfo: &app}
	if runtime.GOOS == "darwin" && os.Getenv("KAIJU_VULKAN_USE_LOADER") != "" {
		ci.Flags = 1
		ci.SetEnabledExtensionNames([]string{"VK_KHR_portability_enumeration"})
	}
	var instance vk.Instance
	check(vk.CreateInstance(&ci, nil, &instance))
	defer vk.DestroyInstance(instance, nil)
	if err := vk.InitInstanceWithRayTracing(instance, true, true); err != nil {
		t.Fatal(err)
	}
	var count uint32
	check(vk.EnumeratePhysicalDevices(instance, &count, nil))
	devices := make([]vk.PhysicalDevice, count)
	check(vk.EnumeratePhysicalDevices(instance, &count, unsafe.SliceData(devices)))
	tested := 0
	for _, pd := range devices {
		var props vk.PhysicalDeviceProperties
		vk.GetPhysicalDeviceProperties(pd, &props)
		gpu := GPUPhysicalDevice{handle: unsafe.Pointer(pd), Properties: mapPhysicalDeviceProperties(props)}
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &count, nil)
		families := make([]vk.QueueFamilyProperties, count)
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &count, unsafe.SliceData(families))
		for i, f := range families {
			gpu.QueueFamilies = append(gpu.QueueFamilies, mapQueueFamily(f, i))
		}
		check(vk.EnumerateDeviceExtensionProperties(pd, nil, &count, nil))
		extensions := make([]vk.ExtensionProperties, count)
		check(vk.EnumerateDeviceExtensionProperties(pd, nil, &count, unsafe.SliceData(extensions)))
		for _, e := range extensions {
			gpu.Extensions = append(gpu.Extensions, GPUPhysicalDeviceExtension{Name: vk.ToString(e.ExtensionName[:])})
		}
		if !gpu.supportsRayQueryExtensions() {
			continue
		}
		if !vk.HasRayQueryCommands(pd) {
			t.Fatal("advertised extensions but missing driver commands")
		}
		limits := gpu.queryRayTracingLimits()
		if limits == nil {
			continue
		}
		priority := float32(1)
		queue := vk.DeviceQueueCreateInfo{
			SType:            vulkan_const.StructureTypeDeviceQueueCreateInfo,
			QueueFamilyIndex: uint32(gpu.FindGraphicsFamiliy().Index),
			QueueCount:       1, PQueuePriorities: &priority,
		}
		info := vk.DeviceCreateInfo{
			SType:                vulkan_const.StructureTypeDeviceCreateInfo,
			QueueCreateInfoCount: 1, PQueueCreateInfos: &queue,
		}
		g := &GPUDevice{PhysicalDevice: gpu}
		pipeline := gpu.queryRayPipelineLimits()
		dev, code := g.LogicalDevice.createDevice(pd, &info, nil, limits, pipeline, vk.CreateDevice)
		check(code)
		defer vk.DestroyDevice(dev, nil)
		if !g.LogicalDevice.RayQueriesEnabled() {
			t.Fatal("device unexpectedly fell back to raster")
		}
		g.LogicalDevice.Handle = unsafe.Pointer(dev)
		t.Run(vk.ToString(props.DeviceName[:]), func(t *testing.T) {
			if pipeline != nil && !g.LogicalDevice.RayPipelineEnabled() {
				t.Fatal("advertised pipeline device failed creation")
			}
			if pipeline != nil {
				t.Logf("dedicated ray pipeline properties: %+v", *pipeline)
			}
			testRayQueryBuilds(t, g, queue.QueueFamilyIndex)
		})
		tested++
	}
	if tested == 0 {
		t.Skip("no compatible adapters")
	}
}

func testRayQueryBuilds(t *testing.T, g *GPUDevice, family uint32) {
	check := func(code vulkan_const.Result) {
		t.Helper()
		if code != vulkan_const.Success {
			t.Fatal(vk.Error(code))
		}
	}
	dev := vk.Device(g.LogicalDevice.Handle)
	var queue vk.Queue
	vk.GetDeviceQueue(dev, family, 0, &queue)
	var pool vk.CommandPool
	check(vk.CreateCommandPool(dev, &vk.CommandPoolCreateInfo{
		SType: vulkan_const.StructureTypeCommandPoolCreateInfo, QueueFamilyIndex: family,
	}, nil, &pool))
	defer vk.DestroyCommandPool(dev, pool, nil)
	var cmd vk.CommandBuffer
	check(vk.AllocateCommandBuffers(dev, &vk.CommandBufferAllocateInfo{
		SType: vulkan_const.StructureTypeCommandBufferAllocateInfo, CommandPool: pool,
		Level: vulkan_const.CommandBufferLevelPrimary, CommandBufferCount: 1,
	}, &cmd))

	var verts, indices rayBuffer
	usage := vk.BufferUsageFlags(vulkan_const.BufferUsageTransferSrcBit)
	if err := verts.ensure(g, 3*rayVertexSize, usage, true); err != nil {
		t.Fatal(err)
	}
	defer verts.free(dev)
	if err := indices.ensure(g, 12, usage, true); err != nil {
		t.Fatal(err)
	}
	defer indices.free(dev)
	*(*[3]gpuVertex)(verts.mapped) = [3]gpuVertex{{}, {Position: [3]float32{1, 0, 0}}, {Position: [3]float32{0, 1, 0}}}
	*(*[3]uint32)(indices.mapped) = [3]uint32{0, 1, 2}
	mesh := &Mesh{MeshId: MeshId{vertexCount: 3, indexCount: 3}}
	mesh.MeshId.vertexBuffer.Handle = unsafe.Pointer(verts.handle)
	mesh.MeshId.indexBuffer.Handle = unsafe.Pointer(indices.handle)
	scene := []rayInstance{{mesh: mesh, model: matrix.Mat4Identity()}, {mesh: mesh, model: matrix.Mat4Identity()}}
	scene[1].model[12] = 1
	var accel rayAccel
	defer accel.destroy(g)
	slot := 0
	record := func(instances []rayInstance, blas, tlas int) {
		t.Helper()
		check(vk.ResetCommandPool(dev, pool, 0))
		check(vk.BeginCommandBuffer(cmd, &vk.CommandBufferBeginInfo{SType: vulkan_const.StructureTypeCommandBufferBeginInfo}))
		top, err := accel.build(g, cmd, slot, instances)
		if err != nil {
			t.Fatal(err)
		}
		if accel.frames[slot].staging.mapped != nil {
			accel.frames[slot].sync(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit|vulkan_const.PipelineStageTransferBit),
				vk.PipelineStageFlags(vulkan_const.PipelineStageHostBit), vk.AccessFlags(vulkan_const.AccessShaderWriteBit|vulkan_const.AccessTransferWriteBit), vk.AccessFlags(vulkan_const.AccessHostReadBit))
		}
		check(vk.EndCommandBuffer(cmd))
		check(vk.QueueSubmit(queue, 1, &vk.SubmitInfo{SType: vulkan_const.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd}, nil))
		accel.retirement.submitted()
		check(vk.QueueWaitIdle(queue))
		if (top == nil) != (len(instances) == 0) || accel.stats.Instances != len(instances) || accel.stats.BLASBuilds != blas || accel.stats.TLASBuilds != tlas {
			t.Fatalf("expected %d BLAS, %d TLAS builds for %d instances, got %+v", blas, tlas, len(instances), accel.stats)
		}
	}
	record(scene, 1, 2) // one shared BLAS, initial TLAS and one priming refit
	record(scene, 0, 0)
	scene[1].model[12] = 2
	record(scene, 0, 1) // rigid motion refits the TLAS
	record(scene[:1], 0, 1)
	opaque := accel.cache[scene[0].meshKey(slot)]
	if opaque == nil || opaque.structure.handle == nil {
		t.Fatal("missing opaque BLAS")
	}
	scene[1].mask = 7
	record(scene, 1, 1) // masked and opaque need distinct geometry flags
	scene[1].mask = 9
	record(scene, 0, 1)
	masked := accel.cache[scene[1].meshKey(slot)]
	if masked == nil || masked == opaque || masked.structure.handle == nil {
		t.Fatal("missing masked BLAS")
	}

	// Visit an area with no nearby geometry long enough to retire every
	// slot. Preserve the two immutable BLAS, but draw nothing while away.
	slot = maxFramesInFlight - 1
	record(scene, 0, 1)
	for i := range maxFramesInFlight {
		slot = i
		record(nil, 0, 0)
	}
	if opaque.slots != 0 || masked.slots != 0 || opaque.structure.handle == nil || masked.structure.handle == nil {
		t.Fatal("static geometry did not survive the cut independently of slot ownership")
	}
	if want := uint64(opaque.structure.backing.allocated + masked.structure.backing.allocated); want == 0 || accel.stats.WarmBytes != want {
		t.Fatalf("idle BLAS bytes = %d, want %d", accel.stats.WarmBytes, want)
	}
	record(nil, 0, 0)
	if f := &accel.frames[slot]; f.top.handle != nil || f.input.handle != nil || f.scratch.handle != nil {
		t.Fatal("empty slot retained its TLAS after the grace period")
	}
	worker := accel.retirement.worker
	if worker == nil || accel.stats.RetirementBytes > accel.stats.Bytes-accel.stats.WarmBytes {
		t.Fatal("missing or miscounted asynchronous retirement", accel.stats)
	}
	slot = 0
	scene[0].model[12] = -1
	record(scene, 0, 1)
	if accel.stats.WarmHits != 2 || accel.stats.WarmBytes != 0 {
		t.Fatalf("expected both immutable structures to leave the idle cache, got %+v", accel.stats)
	}
	if accel.packed[0].AccelerationStructureReference != opaque.address || accel.packed[1].AccelerationStructureReference != masked.address {
		t.Fatal("returning instances lost their original BLAS references")
	}
	record(scene, 0, 0)
	record(nil, 0, 0)

	// A vertex edit while away must invalidate both opacity classes even
	// when the original mesh and backing Vulkan buffers are reused.
	vertices := (*[3]gpuVertex)(verts.mapped)
	vertices[1].Position[0] = 1.5
	mesh.geometryRevision++
	record(scene, 2, 1)
	if accel.stats.WarmHits != 0 {
		t.Fatal("stale warm geometry reused after an edit")
	}
	record(scene, 0, 0)
	edited := accel.cache[scene[0].meshKey(slot)]
	if edited == nil || edited.meshRevision != mesh.rayRevision() {
		t.Fatal("edited geometry was not built at the new revision")
	}
	record(nil, 0, 0)
	accel.destroy(g)
	select {
	case <-worker.done:
		if worker.pending.Load() != 0 {
			t.Fatal("detached Vulkan allocations survived device reset")
		}
	default:
		t.Fatal("device reset did not join the retirement worker")
	}
	if accel.bytes() != 0 || opaque.structure.handle != nil || masked.structure.handle != nil || edited.structure.handle != nil {
		t.Fatal("device reset leaked retained acceleration structures")
	}

	// A cold cut builds a full batch and a short tail in one command
	// buffer. Distinct mesh identities share the test input buffers.
	// Reserve an oversized TLAS to exercise a quick return between the
	// two stages of retirement without requiring a huge test scene.
	frame := &accel.frames[slot]
	if err := frame.top.ensure(g, rayCompactBudget, vulkan_const.AccelerationStructureTypeTopLevelKHR); err != nil {
		t.Fatal(err)
	}
	reserved := frame.top.handle
	batch := make([]rayInstance, rayBLASBatchLimit+3)
	for i := range batch {
		batch[i] = rayInstance{mesh: &Mesh{MeshId: mesh.MeshId}, model: matrix.Mat4Identity()}
		batch[i].model[12] = matrix.Float(i)
	}
	// Each fresh acceleration cache primes its first top-level update.
	record(batch, len(batch), 2)
	record(batch, 0, 0)
	record(nil, 0, 0)
	if frame.top.handle != reserved || frame.input.handle != nil || frame.scratch.handle != nil {
		t.Fatal("expected only the large TLAS to survive the first empty visit")
	}
	batch[0].model[12] = -1
	record(batch, 0, 1)
	if frame.top.handle != reserved || frame.input.mapped == nil || frame.scratch.address == 0 {
		t.Fatal("return did not repopulate TLAS build buffers")
	}
	if accel.stats.WarmHits != len(batch) {
		t.Fatalf("expected all %d batched structures on return, got %+v", len(batch), accel.stats)
	}
	accel.destroy(g)

	// Exercise real size queries and a return in a different slot before
	// the copying slot is reused. The driver chooses the compact size.
	if vk.HasRayCompactionCommands(vk.PhysicalDevice(g.PhysicalDevice.handle)) {
		const n = 4096
		var v, idx rayBuffer
		if err := v.ensure(g, 3*n*rayVertexSize, usage, true); err != nil {
			t.Fatal(err)
		}
		defer v.free(dev)
		if err := idx.ensure(g, 12*n, usage, true); err != nil {
			t.Fatal(err)
		}
		defer idx.free(dev)
		points := unsafe.Slice((*gpuVertex)(v.mapped), 3*n)
		order := unsafe.Slice((*uint32)(idx.mapped), 3*n)
		for i := range n {
			x, y := float32(i%64), float32(i/64)
			points[i*3].Position = [3]float32{x, y, 0}
			points[i*3+1].Position = [3]float32{x + .75, y, 0}
			points[i*3+2].Position = [3]float32{x, y + .75, 0}
			for j := range 3 {
				order[i*3+j] = uint32(i*3 + j)
			}
		}
		m := &Mesh{MeshId: MeshId{vertexCount: 3 * n, indexCount: 3 * n}}
		m.MeshId.vertexBuffer.Handle, m.MeshId.indexBuffer.Handle = unsafe.Pointer(v.handle), unsafe.Pointer(idx.handle)
		large := []rayInstance{{mesh: m, model: matrix.Mat4Identity()}}
		record(large, 1, 2)
		b := accel.cache[large[0].meshKey(slot)]
		initial := b.structure.backing.allocated
		if c := accel.frames[slot].compaction; c == nil || c.queries != 1 {
			t.Fatal("missing compaction query")
		}
		record(large, 0, 0)
		queried := b.compactSize
		record(nil, 0, 0)
		t.Logf("idle BLAS %d -> %d bytes, compact size %d, copies %d", initial, b.structure.backing.allocated, queried, accel.stats.BLASCompactions)
		if accel.stats.BLASCompactions != 0 {
			if b.structure.backing.allocated >= initial || accel.stats.CompactionBytes != uint64(initial) || b.copying == nil {
				t.Fatal("invalid compacted storage", accel.stats)
			}
		} else if queried != 0 && queried+65536 < initial {
			t.Fatal("large compaction opportunity missed")
		}
		slot = 1
		record(large, 0, 1)
		if accel.stats.WarmHits != 1 || accel.packed[0].AccelerationStructureReference != b.address {
			t.Fatal("compacted BLAS was not reusable on immediate return")
		}
		slot = 0
		record(nil, 0, 0)
		if accel.stats.CompactionBytes != 0 || b.copying != nil || b.structure.handle == nil {
			t.Fatal("incorrect release after copy fence", accel.stats)
		}
		accel.destroy(g)

		// Retire more than a submission's worth of candidates at once. New
		// builds take priority. Interrupt the first copy batch with a cut
		// back to both copied and still queued meshes.
		// Keep the entire batch within the smaller idle cache on integrated
		// GPUs. Use just the first quarter of the same triangle buffer.
		small := m.MeshId
		small.vertexCount, small.indexCount = 3*n/4, 3*n/4
		many := make([]rayInstance, rayCompactCopies+3)
		for i := range many {
			many[i] = rayInstance{mesh: &Mesh{MeshId: small}, model: matrix.Mat4Identity()}
		}
		record(many, len(many), 2)
		record(scene, 2, 1)
		if accel.stats.BLASCompactions != 0 {
			t.Fatal("compaction overlapped new BLAS builds")
		}
		record(nil, 0, 0)
		if accel.stats.BLASCompactions > rayCompactCopies || accel.stats.CompactionBytes > accel.stats.Bytes {
			t.Fatal("exceeded copy budget or lost source bytes", accel.stats)
		}
		var destinations vk.DeviceSize
		c := accel.frames[slot].compaction
		for _, copy := range c.copies[:c.count] {
			destinations += copy.target.structure.backing.allocated
		}
		if destinations > rayCompactBudget {
			t.Fatal("exceeded destination budget", destinations)
		}
		slot = 1
		record(many, 0, 1)
		if accel.stats.WarmHits != len(many) {
			t.Fatal("cut during compaction lost geometry", accel.stats)
		}
		// Release cached and active structures with copy records still
		// attached. The test queue has completed every submission.
		accel.destroy(g)
		slot = 0
	}

	// Host-visible staging lets the test inspect exactly the vertex data
	// consumed by each build, without changing the renderer's buffers.
	f := &accel.frames[slot]
	if err := f.staging.ensure(g, 3*rayVertexSize+12, rayInput|vk.BufferUsageFlags(vulkan_const.BufferUsageTransferDstBit), true); err != nil {
		t.Fatal(err)
	}
	scene = scene[:1]
	mesh.dynamic = true
	record(scene, 1, 2)
	vertices[1].Position[0] = 2
	mesh.geometryRevision++
	record(scene, 0, 1)
	if accel.stats.BLASRefits != 1 || (*[3]gpuVertex)(f.staging.mapped)[1].Position[0] != 2 {
		t.Fatal("dynamic BLAS did not refit with new vertex data")
	}
	record(scene, 0, 0)

	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/renderer/spv")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if g.LogicalDevice.RayPipelineEnabled() && g.PhysicalDevice.Properties.Limits.MaxPerStageDescriptorStorageBuffers >= 7 {
		t.Run("DedicatedPipeline", func(t *testing.T) { testRayPipelineDriver(t, g, db) })
	}
	accel.skin = newBuiltinComputeShader(raySkinShader)
	if err := g.CreateShader(accel.skin, db); err != nil {
		t.Fatal(err)
	}
	mesh.dynamic = false
	for i := range vertices {
		vertices[i].JointIds = matrix.Vec4i{0, 1, -1, 2}
		vertices[i].JointWeights = [4]float32{.5, .25, .125, .125}
	}
	pose := &rayPose{world: []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}}
	pose.world[0][12], pose.world[1][13] = 8, 4
	scene[0].pose = pose
	record(scene, 1, 1)
	if got := (*[3]gpuVertex)(f.staging.mapped)[1].Position; got != ([3]float32{6, 1, 0}) {
		t.Fatalf("GPU world pose %v", got)
	}
	record(scene, 0, 0)
	slot = maxFramesInFlight - 1
	record(scene, 1, 1)
	slot = 0
	pose.world[1][14] = 12
	pose.revision++
	record(scene, 0, 1)
	if got := (*[3]gpuVertex)(f.staging.mapped)[1].Position; got != ([3]float32{6, 1, 3}) || accel.stats.BLASRefits != 1 {
		t.Fatalf("GPU pose refit %v, %+v", got, accel.stats)
	}
	if vertices[1].Position != ([3]float32{2, 0, 0}) {
		t.Fatal("skinning modified raster vertex data")
	}
	record(nil, 0, 0)
	if len(accel.cache) != 1 || f.palette.handle != nil {
		t.Fatal("wrong lifetime after first slot retired")
	}
	slot = maxFramesInFlight - 1
	record(nil, 0, 0)
	if len(accel.cache) != 0 {
		t.Fatal("last slot retained animated geometry")
	}
}
