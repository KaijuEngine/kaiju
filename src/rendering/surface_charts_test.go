// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
)

func testChartBlock(_ *GPUDevice, n int, _ gpu_types.BufferUsageFlags) *geometryBlock {
	b := &geometryBlock{capacity: n, mapped: make([]byte, n)}
	b.buffer.Handle = unsafe.Pointer(new(int))
	b.memory.Handle = unsafe.Pointer(new(int))
	return b
}

// Three groups in capture order A B A C A. A and C share a mesh with a
// crease requiring two copied vertices. B keeps its original three vertices.
func testChartScene() *surfaceGPU {
	fold := &skySurface{
		points:  []matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}},
		indices: []uint32{0, 1, 2, 1, 0, 3}, chartVertices: make([]gpuVertex, 4),
	}
	for i := range fold.chartVertices {
		fold.chartVertices[i].Color = matrix.Color{float32(i) / 4, .5, 1, 1}
		fold.chartVertices[i].JointIds[0] = int32(8 + i)
	}
	flat := &skySurface{points: fold.points[:3], indices: fold.indices[:3]}
	a, b, c := new(DrawInstanceViewState), new(DrawInstanceViewState), new(DrawInstanceViewState)
	s := &surfaceGPU{scene: &surfaceSnapshotGI{}, settings: SurfaceGISettings{Mode: SurfaceGILookup, ChartCheck: SurfaceChartPlacement}}
	for i, group := range []*DrawInstanceViewState{a, b, a, c, a} {
		mesh := fold
		if group == b {
			mesh = flat
		}
		instance := &latticeInstance{NewShaderDataBase()}
		model := matrix.Mat4Identity()
		model[12] = matrix.Float(i * 3)
		instance.SetModel(model)
		group.visible = append(group.visible, instance)
		group.visibleCount++
		s.scene.objects = append(s.scene.objects, surfacePlacement{mesh: mesh, model: model, chart: chartPlacementKey{group, instance.Base()}})
	}
	return s
}

// Exercise the actual preparation up to the image upload. A device with no
// Vulkan handle rejects the upload, so no synthetic handle reaches a driver.
func testChartStream(t *testing.T) *surfaceGPU {
	t.Helper()
	g := new(GPUDevice)
	g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment = 64
	s := testChartScene()
	err := s.prepareChartData(g, testChartBlock)
	if err == nil || !strings.Contains(err.Error(), "Vulkan graphics queue") || s.ready || s.chartTexture != nil {
		t.Fatal("expected unpublished atlas on missing graphics device", err)
	}
	if s.chart == nil || s.chart.addresses == nil || len(s.chart.draws) != 3 || len(s.chart.meshes) != 1 {
		t.Fatal("unexpected chart stream before upload")
	}
	return s
}

func TestSurfaceChartsBorrowedVertices(t *testing.T) {
	control := testChartStream(t)
	s := testChartScene()
	m := s.scene.objects[0].mesh
	m.chartSource = make([]Vertex, len(m.points))
	for i := range m.chartSource {
		m.chartSource[i].Color = matrix.Color{float32(i) / 4, .5, 1, 1}
		m.chartSource[i].JointIds[0] = int32(8 + i)
	}
	m.chartVertices = nil
	g := new(GPUDevice)
	g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment = 64
	err := s.prepareChartData(g, testChartBlock)
	if err == nil || !strings.Contains(err.Error(), "Vulkan graphics queue") {
		t.Fatal("unexpected preparation result", err)
	}
	if !bytes.Equal(s.chart.meshes[0].mapped, control.chart.meshes[0].mapped) ||
		!bytes.Equal(s.chart.addresses.mapped, control.chart.addresses.mapped) {
		t.Fatal("borrowing packed source attributes changed uploaded bytes")
	}
	if control.stats.CPUBytes-s.stats.CPUBytes != len(m.points)*geometryStride || s.stats.CPUBytes < chartWidth*chartHeight*8 {
		t.Fatal("source vertex or staging cost missing", control.stats.CPUBytes, s.stats.CPUBytes)
	}
}

func TestSurfaceChartsVisibleOrder(t *testing.T) {
	s := testChartStream(t)
	a := s.chart
	objs := s.scene.objects
	const stride = 3 * 64
	const start = maxFramesInFlight * stride
	data := a.addresses.mapped
	// Independent counts from the fixture in capture order, in words.
	bases := []int{0, 24, 36, 60, 84}
	counts := []int{6, 3, 6, 6, 6}
	if a.stride != stride || len(data) != start+4*108 || s.stats.Faces != 9 || s.stats.Sites != 9*25 {
		t.Fatal("wrong alignment, placement coverage or size", a.stride, len(data), s.stats)
	}
	original := bytes.Clone(data[start:])
	word := func(at int) int { return int(binary.LittleEndian.Uint32(data[at:])) }
	owners := map[int]int{}
	instances := make(map[*ShaderDataBase]DrawInstance)
	for _, o := range objs {
		for _, v := range o.chart.group.visible {
			instances[v.Base()] = v
		}
	}
	bind := func(frame, group int, visible ...int) {
		t.Helper()
		o := objs[visible[0]]
		state := o.chart.group
		state.visible = nil
		for _, p := range visible {
			if objs[p].chart.group != state {
				t.Fatal("bad fixture")
			}
			// Use the captured object itself, regardless of current order.
			state.visible = append(state.visible, instances[objs[p].chart.item])
		}
		state.visibleCount = len(visible)
		before := bytes.Clone(data)
		d, off, ok := a.bind(state, o.mesh, frame)
		if !ok || d != a.draws[state] || off != frame*stride+64*group ||
			word(off) != int(SurfaceGILookup) || word(off+4) != len(visible) || word(off+8) != 0x43485254 || word(off+12) != counts[visible[0]] {
			t.Fatal("invalid chart descriptor header", frame, group, off, ok)
		}
		end := off + 4*(4+d.capacity)
		if !bytes.Equal(data[:off], before[:off]) || !bytes.Equal(data[end:], before[end:]) {
			t.Fatal("bind modified another group, slot or stream")
		}
		for i, p := range visible {
			// Mirror gl_InstanceIndex and gl_VertexIndex from the actual
			// descriptor start. Every address must reach the correct chart.
			base := off + 4*word(off+4*(4+i))
			if base != start+4*bases[p] {
				t.Fatal("wrong instance base", frame, i, p, base)
			}
			for j := range counts[p] {
				at := base + 16*j
				lo, hi := word(at+8), word(at+12)
				if prev, ok := owners[lo]; ok && prev != p {
					t.Fatal("shared lighting address", p, prev)
				}
				owners[lo] = p
				for axis := range 2 {
					shift := axis * 16
					v := math.Float32frombits(uint32(word(at + axis*4)))
					if !(v >= float32((lo>>shift)&65535)+.5 && v <= float32((hi>>shift)&65535)+.5) {
						t.Fatal("vertex outside chart", p, j, v)
					}
				}
			}
		}
	}
	for frame := range maxFramesInFlight {
		bind(frame, 1, 1)
		bind(frame, 2, 3)
		switch frame % 3 {
		case 0:
			bind(frame, 0, 4, 0, 2)
		case 1:
			bind(frame, 0, 2)
		case 2:
			bind(frame, 0, 0, 4)
		}
	}
	if len(owners) != 9 || !bytes.Equal(original, data[start:]) {
		t.Fatal("lost chart coverage or overwritten addresses")
	}
}

func TestSurfaceChartsSeam(t *testing.T) {
	s := testChartStream(t)
	a := s.chart
	for i, o := range s.scene.objects {
		d := a.draws[o.chart.group]
		if i == 1 {
			if d.replacement != nil || d.count != 3 || d.vertices != 3 {
				t.Fatal("unnecessary mesh replacement")
			}
			continue
		}
		if d.replacement != a.meshes[0] || d.vertices != 6 || int(d.first)*4 != 6*geometryStride || d.count != 6 {
			t.Fatal("split mesh missing or allocated twice")
		}
		data := d.replacement.mapped
		verts := unsafe.Slice((*gpuVertex)(unsafe.Pointer(&data[0])), d.vertices)
		for j, source := range o.mesh.indices {
			idx := binary.LittleEndian.Uint32(data[4*(int(d.first)+j):])
			if idx >= uint32(d.vertices) || verts[idx] != o.mesh.chartVertices[source] {
				t.Fatal("seam changed vertex attributes or index order", i, j)
			}
		}
	}
}

func TestSurfaceChartsRejectedBind(t *testing.T) {
	s := testChartStream(t)
	o := s.scene.objects[0]
	state := o.chart.group
	original := state.visible
	a := s.chart
	d := a.draws[state]
	if _, _, ok := a.bind(state, o.mesh, 0); !ok {
		t.Fatal("control bind failed")
	}
	storage := a.addresses.mapped
	before := bytes.Clone(storage)
	reject := func(gpu *chartGPU, state *DrawInstanceViewState, mesh *skySurface, frame int) {
		t.Helper()
		if got, off, ok := gpu.bind(state, mesh, frame); ok || got != nil || off != 0 || !bytes.Equal(before, storage) {
			t.Fatal("rejected bind changed a live header or exposed a descriptor")
		}
	}
	reject(nil, state, o.mesh, 0)
	reject(a, nil, o.mesh, 0)
	reject(a, new(DrawInstanceViewState), o.mesh, 0)
	reject(a, state, nil, 0)
	reject(a, state, new(skySurface), 0)
	reject(a, state, o.mesh, -1)
	reject(a, state, o.mesh, maxFramesInFlight)
	state.visibleCount = 1
	reject(a, state, o.mesh, 0)
	for _, bad := range [][]DrawInstance{
		nil, {nil}, {(*latticeInstance)(nil)}, {original[2], &latticeInstance{}},
		{original[1], original[1]}, {original[0], original[1], original[2], original[0]},
	} {
		state.visible, state.visibleCount = bad, len(bad)
		reject(a, state, o.mesh, 0)
	}
	state.visible, state.visibleCount = original, len(original)
	first := d.bases[o.chart.item]
	d.bases[o.chart.item] = math.MaxUint32
	reject(a, state, o.mesh, 0)
	d.bases[o.chart.item] = first
	for field, bad := range map[*int][]int{
		&a.stride: {0, 1, math.MaxInt}, &d.vertices: {0, math.MaxInt}, &d.capacity: {0, 4097},
		&d.offset: {-4, 1, a.stride, a.stride - 4, math.MaxInt},
	} {
		value := *field
		for _, n := range bad {
			*field = n
			reject(a, state, o.mesh, 0)
		}
		*field = value
	}
	block := a.addresses
	for _, b := range []*geometryBlock{nil, {}, {mapped: storage[:maxFramesInFlight*a.stride]}, {mapped: storage, capacity: len(storage) + 4}} {
		a.addresses = b
		reject(a, state, o.mesh, 0)
	}
	a.addresses = block
	if _, _, ok := a.bind(state, o.mesh, 0); !ok || !bytes.Equal(before, storage) {
		t.Fatal("failed bind poisoned the next valid placement list")
	}
}

func TestSurfaceChartsCapture(t *testing.T) {
	tex := &Texture{rayImage: newRayImage(1, 1, []byte{255, 255, 255, 255})}
	group := DrawInstanceGroup{
		Mesh:             &Mesh{sky: testChartScene().scene.objects[0].mesh},
		MaterialInstance: &Material{Textures: []*Texture{tex, tex, tex}, shaderInfo: ShaderDataCompiled{surfaceGI: true, surfaceGIVertex: true, surfaceGIAtlas: true}},
		Instances:        []DrawInstance{&latticeInstance{}, &latticeInstance{}, &latticeInstance{}, &latticeInstance{}},
	}
	group.Instances[1].Base().deactivated = true
	group.Instances[2].Base().destroyed = true
	v := newRenderView(RenderViewOptions{}, 0)
	state := group.viewStateForView(v)
	// Offscreen instances remain in the capture despite camera culling.
	state.visible = group.Instances[:1]
	state.visibleCount = 1
	var c surfaceCapture
	capture := func(view *RenderView) *surfaceSnapshotGI {
		c.begin()
		c.addCharts(&group, view)
		return c.snapshot()
	}
	first := capture(v)
	if first.failure != "" || len(first.objects) != 2 || first.objects[0].chart != (chartPlacementKey{state, group.Instances[0].Base()}) ||
		first.objects[1].chart != (chartPlacementKey{state, group.Instances[3].Base()}) || first != capture(v) {
		t.Fatal("incorrect chart membership or unstable cache", first)
	}
	group.Instances[0], group.Instances[3] = group.Instances[3], group.Instances[0]
	second := capture(v)
	if second == first || second.objects[0].chart != first.objects[1].chart || second.objects[1].chart != first.objects[0].chart {
		t.Fatal("placement identity reshuffle reused or mutated prior capture")
	}
	other := capture(newRenderView(RenderViewOptions{}, 0))
	if other == second || other.objects[0].chart.group == state {
		t.Fatal("cross-view key reuse")
	}
	group.Mesh.virtual = &virtualMesh{}
	group.Mesh.key = "virtual"
	if capture(v).failure == "" {
		t.Fatal("captured root proxy instead of full source")
	}
	v.SetGeometryView(GeometryOriginal)
	full := capture(v)
	if full.failure != "" || len(full.objects) != 2 || full.objects[1].source != group.Mesh.virtual || full.objects[1].sourceKey != group.Mesh.key {
		t.Fatal("lost original mesh identity")
	}
	group.Mesh.virtual = nil
	group.MaterialInstance.shaderInfo.surfaceGIAtlas = false
	if capture(v).failure == "" {
		t.Fatal("captured unsupported shader")
	}
}

func TestSurfaceChartsInvalidCapture(t *testing.T) {
	for name, change := range map[string]func(*surfaceGPU){
		"missing":          func(s *surfaceGPU) { s.scene = nil },
		"missing original": func(s *surfaceGPU) { s.scene.objects[0].source = &virtualMesh{} },
		"skipped":          func(s *surfaceGPU) { s.scene.skipped = 1 },
		"mode":             func(s *surfaceGPU) { s.settings.Mode = SurfaceGILive },
		"lattice":          func(s *surfaceGPU) { s.settings.VertexLattice = true },
		"diagnostic":       func(s *surfaceGPU) { s.settings.ChartCheck = 99 },
		"count":            func(s *surfaceGPU) { s.scene.objects = make([]surfacePlacement, 4097) },
		"faces":            func(s *surfaceGPU) { s.scene.objects[0].mesh.indices = make([]uint32, 3*65537) },
		"vertices":         func(s *surfaceGPU) { s.scene.objects[0].mesh.points = make([]matrix.Vec3, 3*65536+1) },
		"triangle":         func(s *surfaceGPU) { s.scene.objects[0].mesh.indices = []uint32{0, 1, 7} },
		"seam":             func(s *surfaceGPU) { s.scene.objects[0].mesh.chartVertices = nil },
		"group":            func(s *surfaceGPU) { s.scene.objects[0].chart.group = nil },
		"item":             func(s *surfaceGPU) { s.scene.objects[0].chart.item = nil },
		"duplicate":        func(s *surfaceGPU) { s.scene.objects[2].chart = s.scene.objects[0].chart },
		"conflicting_mesh": func(s *surfaceGPU) { s.scene.objects[2].mesh = s.scene.objects[1].mesh },
	} {
		t.Run(name, func(t *testing.T) {
			s := testChartScene()
			change(s)
			alloc := func(g *GPUDevice, n int, usage gpu_types.BufferUsageFlags) *geometryBlock {
				if usage&gpu_types.BufferUsageStorageBufferBit != 0 {
					t.Fatal("published address buffer from invalid capture")
				}
				return testChartBlock(g, n, usage)
			}
			if err := s.prepareChartData(&GPUDevice{}, alloc); err == nil || s.ready || s.chartTexture != nil {
				t.Fatal("published invalid scene", err)
			}
		})
	}
}

func TestSurfaceChartsAddressBudget(t *testing.T) {
	for _, alignment := range []int{24, 4096, 8192} {
		g := new(GPUDevice)
		g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment = uintptr(alignment)
		s := testChartScene()
		part := s.scene.objects[1]
		s.scene.objects = nil
		// At the legal upper alignment the fenced headers alone exceed
		// 4 MiB. No individual mesh needs splitting or atlas overflow.
		for range (4<<20)/(4096*maxFramesInFlight) + 1 {
			part.chart.group = new(DrawInstanceViewState)
			s.scene.objects = append(s.scene.objects, part)
		}
		err := s.prepareChartData(g, func(*GPUDevice, int, gpu_types.BufferUsageFlags) *geometryBlock {
			t.Fatal("allocation before budget rejection")
			return nil
		})
		want := "alignment"
		if alignment == 4096 {
			want = "address budget"
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal("wrong rejection", alignment, err)
		}
	}
}

func TestSurfaceChartsFallbackLifetime(t *testing.T) {
	g := new(GPUDevice)
	state := &globalUniformBufferSet{}
	recorder := &recordingBufferTrashReleaser{}
	g.LogicalDevice.bufferTrash.releaser = recorder
	s := testChartScene()
	view := RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), surface: s.scene}
	view.Options.surfaceGI = s.settings
	// Repeated failure must neither require scene edits nor retain stale
	// mapped data. Fail seam allocation, then address allocation, then atlas.
	for fail := range 3 {
		var blocks []*geometryBlock
		alloc := func(g *GPUDevice, n int, usage gpu_types.BufferUsageFlags) *geometryBlock {
			if len(blocks) == fail {
				return nil
			}
			b := testChartBlock(g, n, usage)
			blocks = append(blocks, b)
			return b
		}
		g.prepareSurfaceBlocks(state, view, LightsForRender{}, alloc)
		stats := view.View.SurfaceGIStats()
		if stats.Fallback == "" || len(blocks) != fail || state.surface != nil || stats.Updates != 0 {
			t.Fatal("failure silently published", fail, stats)
		}
		for _, b := range blocks {
			if b.mapped != nil || b.buffer.IsValid() || b.memory.IsValid() {
				t.Fatal("retired block still reachable")
			}
		}
		for range maxFramesInFlight - 1 {
			g.LogicalDevice.bufferTrash.Cycle()
		}
		if len(recorder.events) != 0 {
			t.Fatal("release before frame fences", recorder.events)
		}
		g.LogicalDevice.bufferTrash.Cycle()
		frees := 0
		for _, event := range recorder.events {
			if event == "free-memory" {
				frees++
			}
		}
		if frees != fail {
			t.Fatal("missing or duplicate retirement", fail, recorder.events)
		}
		recorder.events = nil
	}
}
