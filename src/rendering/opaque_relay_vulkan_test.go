// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestIncidentBarrierRequirements(t *testing.T) {
	d := RenderPassSubpassDependencyCompiled{
		SrcStageMask: gpu_types.PipelineStageFragmentShaderBit, DstStageMask: gpu_types.PipelineStageFragmentShaderBit,
		SrcAccessMask: gpu_types.AccessShaderWriteBit, DstAccessMask: gpu_types.AccessShaderReadBit, DependencyFlags: 1,
	}
	if uint32(d.DependencyFlags) != uint32(vc.DependencyByRegionBit) || !relayDependency([]RenderPassSubpassDependencyCompiled{d}) {
		t.Fatal("missing framebuffer-local dependency")
	}
	for j := range 7 {
		b := d
		switch j {
		case 0:
			b.SrcSubpass = 1
		case 1:
			b.DstSubpass = 1
		case 2:
			b.SrcStageMask = 0
		case 3:
			b.DstStageMask = 0
		case 4:
			b.SrcAccessMask = 0
		case 5:
			b.DstAccessMask = 0
		case 6:
			b.DependencyFlags = 0
		}
		if relayDependency([]RenderPassSubpassDependencyCompiled{b}) {
			t.Fatal(j)
		}
	}
}

func TestIncidentFencedActivation(t *testing.T) {
	s := testChartStream(t)
	o := s.scene.objects[0]
	a, state := s.chart, o.chart.group
	d := a.draws[state]
	state.chart = d
	a.fixed = true
	a.relayShape = 32 | 32<<16
	a.relayStart = len(a.addresses.mapped) + a.stride
	a.addresses = testChartBlock(nil, a.relayStart+32*32*4, 0)
	fixedAt := a.stride*maxFramesInFlight + d.offset
	n := state.visibleCount
	fixed := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[fixedAt])), 4+n)
	fixed[0], fixed[1], fixed[2], fixed[3] = a.relayShape, uint32(n), relayTag, uint32(d.vertices)
	for i, v := range state.visible {
		fixed[4+i] = d.bases[v.Base()] + uint32((a.stride-d.offset)/4)
	}
	for frame := range maxFramesInFlight {
		_, off, ok := a.bind(state, o.mesh, frame)
		if !ok || off == fixedAt {
			t.Fatal("unsafe bind")
		}
		state.stationaryOffset = off
		row := a.relayRow(state, frame)
		if row == nil || row[0] != 0 || a.relayCanonical(state, frame) {
			t.Fatal("relay active without dedicated producer")
		}
		row[0] = a.relayShape
		if !a.relayCanonical(state, frame) {
			t.Fatal("cannot prove immutable source")
		}
		row[4]++
		if a.relayCanonical(state, frame) {
			t.Fatal("accepted changed base")
		}
		_, _, ok = a.bind(state, o.mesh, frame)
		if !ok || row[0] != 0 {
			t.Fatal("stale activation")
		}
	}
	d.bases[state.visible[0].Base()] = uint32((a.relayStart - (maxFramesInFlight+1)*a.stride) / 4)
	if _, _, ok := a.bind(state, o.mesh, 0); ok {
		t.Fatal("vertex may reach the pixel scratch")
	}
}

func TestIncidentStreamActivation(t *testing.T) {
	for _, tile := range []bool{false, true} {
		name := "storage"
		if tile {
			name = "tile"
		}
		t.Run(name, func(t *testing.T) {
			p := selectionPassFixture(t, "opaque")
			s := testChartStream(t)
			s.ready = true
			a := s.chart
			a.fixed = true
			a.relayStart = len(a.addresses.mapped) + a.stride
			ext := vk.Extent2D{Width: 32, Height: 32}
			tag, extra := uint32(relayTag), 32*32*4
			s.settings.ChartCheck = SurfaceChartRelayZero
			a.relayShape = ext.Width | ext.Height<<16
			if tile {
				tilePassOptions(t)
				p = tilePassFixture(t)
				tag, extra = tileTag, 0
				s.settings.ChartCheck = SurfaceChartTile
				a.relayShape = 1
				ext = vk.Extent2D{Width: 1280, Height: 720}
			}
			a.addresses = testChartBlock(nil, a.relayStart+extra, 0)
			view := RenderViewFrame{View: new(RenderView)}
			view.Options.surfaceGI = s.settings
			g := new(GPUDevice)
			g.EnableStationaryProof()
			g.globalUniforms = map[*RenderView]*globalUniformBufferSet{view.Key(): {surface: s}}
			draws := make([]ShaderDraw, 2)
			mats := make([]*Material, len(draws))
			active := []bool{true, true}
			for i := range draws {
				state := s.scene.objects[i].chart.group
				state.chart = a.draws[state]
				d := state.chart
				start := maxFramesInFlight*a.stride + d.offset
				row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[start])), 4+state.visibleCount)
				row[0], row[1], row[2], row[3] = a.relayShape, uint32(state.visibleCount), tag, uint32(d.vertices)
				for j, v := range state.visible {
					row[4+j] = d.bases[v.Base()] + uint32((a.stride-d.offset)/4)
				}
				draws[i].instanceGroups = []DrawInstanceGroup{{Layer: RenderLayerWorld, viewStates: map[*RenderView]*DrawInstanceViewState{view.Key(): state}}}
				mats[i] = &Material{Shader: new(Shader)}
				id := &mats[i].Shader.RenderId
				id.tileReader = tile
				id.depthIncident.Handle = unsafe.Pointer(new(int))
			}
			bind := func(frame int) [][]uint32 {
				t.Helper()
				g.Painter.currentFrame = frame
				rows := make([][]uint32, len(draws))
				for i := range draws {
					o := s.scene.objects[i]
					state := o.chart.group
					_, off, ok := a.bind(state, o.mesh, frame)
					if !ok {
						t.Fatal("bind", frame, i)
					}
					state.stationaryOffset = off
					rows[i] = a.relayRow(state, frame)
					if rows[i] == nil || rows[i][0] != 0 || rows[i][2] != tag || a.relayCanonical(state, frame) {
						t.Fatal("active before validation", frame, i, rows[i])
					}
				}
				return rows
			}
			activate := func(depth bool) bool {
				return g.activateRelay(p, view, RenderLayerWorld, draws, mats, active, ext, depth)
			}
			// A bad second draw must leave even the first draw disabled.
			rows := bind(0)
			reject := func(reason string, depth bool) {
				t.Helper()
				if activate(depth) || rows[0][0] != 0 || rows[1][0] != 0 || view.Key().SurfaceGIStats().Fallback == "" {
					t.Fatal("partial or unreported activation", reason, rows)
				}
			}
			reject("no depth proof", false)
			id := &mats[1].Shader.RenderId
			pipeline := id.depthIncident
			id.depthIncident = gpu_types.Pipeline{}
			reject("missing writer", true)
			id.depthIncident = pipeline
			id.tileReader = !tile
			reject("wrong reader", true)
			id.tileReader = tile
			rows[1][2] ^= 1
			reject("stale tag", true)
			rows[1][2] = tag
			deps := p.construction.SubpassDependencies
			p.construction.SubpassDependencies = nil
			reject("missing regional dependency", true)
			p.construction.SubpassDependencies = deps
			active[0], active[1] = false, false
			reject("empty stream", true)
			active[0] = true
			if !activate(true) || rows[0][0] != a.relayShape || rows[1][0] != 0 {
				t.Fatal("inactive draw was touched", rows)
			}
			active[1] = true
			for frame := range maxFramesInFlight {
				rows = bind(frame)
				if !activate(true) {
					t.Fatal("valid stream rejected", frame)
				}
				for i, row := range rows {
					if row[0] != a.relayShape || !a.relayCanonical(s.scene.objects[i].chart.group, frame) {
						t.Fatal("missing canonical activation", frame, i, row)
					}
				}
			}
		})
	}
}
