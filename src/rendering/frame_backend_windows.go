//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/coordinates"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/spirv"
	"kaijuengine.com/rendering/vulkan_const"
)

type frameInputs = []d3d12.Input

var _ framePresenter = (*direct3D)(nil)

func (*direct3D) backendName() string                             { return BackendD3D12 }
func (*direct3D) loadProgram(s *Shader, db assets.Database) error { return s.loadFrameProgram(db) }

func (s *Shader) setFrameProgram(v, f []byte) error {
	inputs, err := directInputs(&s.data)
	if err != nil {
		return err
	}
	s.frameProgram = &frameProgram{vertex: v, fragment: f, inputs: inputs}
	return nil
}

type direct3D struct {
	local           directLocalLighting
	rays            directRays
	vertexScratch   []d3d12.Vertex
	texturesBatch   directTextureBatch
	timer           *d3d12.Timer
	timing          *gpuTimer
	writes          directTextureWrites
	textureSlots    [32][32]*d3d12.Texture
	pushData        []byte
	uiActive        []bool
	uiPush          []byte
	particleCamera  d3d12.ParticleCamera
	billboards      billboardPrograms
	particleBatch   d3d12.ParticleBatch
	particleUpdates []d3d12.ParticleUpdate
	particleSteps   []d3d12.ParticleStep
	*d3d12.Device
	shadows          [MaxCascades]*d3d12.Target
	shadowProjection geometryProjection
	shadowCut        staticCasterCut
	pagedPass        uint64
	shadowScroll     d3d12.ShadowScroll
	globals          []byte
	motionData       []byte
	spriteMotion     []directSpriteMotion
	detail           directGeometry
	histories        map[*gpuTemporal]*d3d12.History
	cameras          map[*globalUniformBufferSet]*directCamera
	skylight         directSkylight
	temporal         *gpuTemporal
}

func newD3D12(window RenderingContainer, w, h int32, warp, reversed bool) (frameBackend, error) {
	dev, err := d3d12.NewWithDepth(uintptr(window.PlatformWindow()), int(w), int(h), warp, reversed)
	if err != nil {
		return nil, err
	}
	return &direct3D{Device: dev, globals: make([]byte, viewportUniformLayout.size)}, nil
}

type directMesh struct {
	*d3d12.Mesh
	// A queued vertex-only refresh reuses the original topology.
	indices  []uint32
	unitQuad bool
}

func unitSpriteQuad(vertices []Vertex) bool {
	if len(vertices) != len(meshQuadCenter) {
		return false
	}
	for i := range vertices {
		if vertices[i].Position != meshQuadCenter[i] || vertices[i].UV0 != meshQuadUvs[i] {
			return false
		}
	}
	return true
}

func (b *direct3D) uploadMesh(m *Mesh, verts []Vertex, indices []uint32) error {
	old, _ := m.MeshId.native.(*directMesh)
	if old != nil && len(indices) == 0 {
		if len(verts) == int(m.MeshId.vertexCount) {
			// Staging copies these bytes immediately, even when the upload
			// is submitted later alongside other meshes.
			b.vertexScratch = packDirectVertices(b.vertexScratch, verts)
			if err := b.UpdateVertices(old.Mesh, b.vertexScratch); err != nil {
				return err
			}
			old.unitQuad = unitSpriteQuad(verts)
			m.captureVertexUpdate(verts)
			return nil
		}
		indices = old.indices
	} else {
		indices = slices.Clone(indices)
	}
	vertices := directVertices(verts)
	mesh, err := b.NewMesh(vertices, indices)
	if err != nil {
		return err
	}
	if old != nil {
		old.Close()
	}
	m.MeshId = MeshId{native: &directMesh{Mesh: mesh, indices: indices, unitQuad: unitSpriteQuad(verts)}, vertexCount: uint32(len(vertices)), indexCount: uint32(len(indices))}
	if old == nil {
		m.resetVertexHistory(verts)
	} else {
		m.captureVertexUpdate(verts)
	}
	return nil
}

func directVertices(verts []Vertex) []d3d12.Vertex {
	return packDirectVertices(nil, verts)
}
func packDirectVertices(dst []d3d12.Vertex, verts []Vertex) []d3d12.Vertex {
	vertices := slices.Grow(dst[:0], len(verts))[:len(verts)]
	for i, v := range verts {
		vertices[i] = d3d12.Vertex{
			Normal:       [3]float32{float32(v.Normal[0]), float32(v.Normal[1]), float32(v.Normal[2])},
			MorphTarget:  [3]float32{float32(v.MorphTarget[0]), float32(v.MorphTarget[1]), float32(v.MorphTarget[2])},
			Tangent:      [4]float32{float32(v.Tangent[0]), float32(v.Tangent[1]), float32(v.Tangent[2]), float32(v.Tangent[3])},
			JointWeights: [4]float32{float32(v.JointWeights[0]), float32(v.JointWeights[1]), float32(v.JointWeights[2]), float32(v.JointWeights[3])},
			JointIds:     [4]int32(v.JointIds),
			Position:     [3]float32{float32(v.Position[0]), float32(v.Position[1]), float32(v.Position[2])},
			UV:           [2]float32{float32(v.UV0[0]), float32(v.UV0[1])},
			Color:        [4]float32{float32(v.Color[0]), float32(v.Color[1]), float32(v.Color[2]), float32(v.Color[3])},
		}
	}
	return vertices
}

func (b *direct3D) Close() {
	b.WaitIdle()
	b.closeLocalLighting()
	b.rays.close(b)
	b.shadowScroll.Close()
	b.timer.Close()
	for _, p := range b.skylight.probes {
		p.buffer.Close()
	}
	for _, s := range b.skylight.views {
		s.field.Close()
	}
	for _, h := range b.histories {
		h.Close()
	}
	for _, c := range b.cameras {
		c.chain.Close()
	}
	for _, t := range b.shadows {
		t.Close()
	}
	b.detail.close()
	b.Device.Close()
}

func (b *direct3D) newTarget(w, h int, depth bool) (backendResource, error) {
	return b.NewTarget(w, h, depth)
}

func (b *direct3D) render(d *Drawings, device *GPUDevice, views []RenderViewFrame) (result error) {
	defer func() {
		if result != nil {
			b.DiscardView()
			clear(device.passes.shadowCache[:])
			b.local.invalidate()
		}
	}()
	b.rays.active = false
	if r := device.rays; r != nil && !r.pending {
		b.rays.idle(b, r)
	}
	b.resetCameras()
	b.skylight.reset()
	b.retireHistories(device)
	b.local.retire(device)
	b.detail.begin(device, b.FrameSlot(), device.Painter.caches.MeshCache().GeometrySettings())
	defer b.detail.publish(device)
	var first error
	for _, view := range views {
		b.detail.stats = GeometryStats{}
		state := device.globalUniformsForView(view.Key())
		if state == nil {
			continue
		}
		// Select the raster resolve until a compute camera chain has produced
		// its display buffer. Never sample a previous frame's post output.
		globals := (*GlobalShaderData)(state.mapped[0])
		if view.hasSky() {
			b.markPass("sky")
		}
		if err := b.prepareSkyField(view, globals); err != nil {
			return err
		}
		if err := b.prepareProbes(view, globals, state.localSources, device.UsesVertexProbes(view.Options.Lighting.BakedGI)); err != nil {
			slog.Error("disabling baked GI for view", "error", err)
			view.discardFailedProbes()
		}
		globals.Post.Lens[3] = 0
		b.temporal = state.temporal
		if !b.temporal.upscaling() {
			globals.Post.Runtime[0], globals.Post.Runtime[1] = 0, 0
		}
		world := false
		b.SetViewportDisplay(view.Options.viewportDisplay() != nil)
		b.rays.active = false
		if r := device.rays; r != nil && r.pending && r.view == view.Key() && r.target == view.Target() {
			b.rays.prepare(b, device, state, globals)
		}
		resolve := b.temporal.upscaling() || b.rays.active || view.Options.viewportDisplay() != nil || view.hasSky() || slices.ContainsFunc(d.renderPassGroups, func(p RenderPassGroup) bool {
			name := p.renderPass.construction.Name
			return p.activeForView(&view) && (name == "editor_selection" || name == "vfx_distortion" ||
				name == "opaque" && p.hasSelectionOutline(view))
		})
		viewportUniformLayout.pack(unsafe.Pointer(&b.globals[0]), state.mapped[0])
		lights := LightsForRender{Lights: state.lights.values[:state.lights.count]}
		var shadows [MaxCascades]*d3d12.Texture
		var color, depth *d3d12.Target
		b.ResetSceneInputs()
		if err := b.prepareLocalLighting(d, state, view, globals); err != nil {
			return err
		}
		// Shadow targets own their own DSV. Finish them before binding the
		// view, even if the first visible group is an editor or UI pass.
		if lights.directionalShadowLightIndex() >= 0 {
			for _, step := range d.plan {
				if !step.shadow || step.cascade < 0 || step.cascade >= min(view.shadowCascadeCount(), MaxCascades) {
					continue
				}
				pass := &d.renderPassGroups[step.group]
				if !pass.activeForView(&view) {
					continue
				}
				if err := b.drawShadow(device, state, pass, view, lights, step.cascade); err != nil {
					return err
				}
				shadows[step.cascade] = b.shadows[step.cascade].Sample()
			}
		}
		// A ray-only caster can opt out of every raster shadow pass.
		// Sampling a null SRV then gives PCF a zero-sized texture.
		for i, shadow := range shadows {
			if shadow == nil && int32(i) < globals.CascadeCount {
				globals.CascadeCount = int32(i)
				viewportUniformLayout.pack(unsafe.Pointer(&b.globals[0]), state.mapped[0])
				break
			}
		}
		if target := view.Target(); target != nil {
			if err := device.PrepareRenderTarget(target); err != nil {
				return err
			}
			target.mutex.RLock()
			color = target.outputs[RenderTargetOutputColor].native.(*d3d12.Target)
			if t := target.outputs[RenderTargetOutputDepth]; t != nil {
				depth = t.native.(*d3d12.Target)
			} else {
				depth = target.privateDepth.(*d3d12.Target)
			}
			target.mutex.RUnlock()
			if err := b.BeginTarget(color, depth, [4]float32(view.Options.WorldBackground)); err != nil {
				return err
			}
		} else if r := view.GameArea; !r.Empty() {
			if err := b.BeginGameArea(r.Dx(), r.Dy(), [4]float32(view.Options.WorldBackground)); err != nil {
				return err
			}
		}
		// Empty views must also clear stale offscreen pixels.
		if resolve && view.LayerMask()&RenderLayerWorld != 0 {
			if err := b.beginScene(); err != nil {
				return err
			}
			world = true
		}
		for _, step := range d.plan {
			if step.shadow {
				continue
			}
			pass := &d.renderPassGroups[step.group]
			if !pass.activeForView(&view) {
				continue
			}
			if pass.renderPass.construction.Name == "studio-probe" {
				b.markPass(pass.renderPass.construction.Name)
				if err := b.drawStudioProbe(pass, view, shadows); err != nil {
					return err
				}
				continue
			}
			if name := pass.renderPass.construction.Name; isEditorIDPass(name) {
				if name == "editor_selection" && !world {
					if err := b.beginScene(); err != nil {
						return err
					}
					world = true
				}
				b.markPass(name)
				if err := b.drawEditorPass(pass, view); err != nil {
					return err
				}
				continue
			}
			overlay := pass.renderPass.construction.Name == "gizmo_overlay"
			if overlay && !pass.hasVisibleSprites(view, device) {
				continue
			}
			display := overlay || (pass.layers&RenderLayerUI != 0 && pass.layers&^RenderLayerUI == 0)
			if world && display {
				if err := b.finishScene(device, state, shadows); err != nil {
					return err
				}
				world = false
			} else if !world && !display && resolve {
				if err := b.beginScene(); err != nil {
					return err
				}
				world = true
			}
			if overlay {
				b.markPass("gizmo_overlay")
				if err := b.drawOverlay(pass, view, globals); err != nil {
					return err
				}
				continue
			}
			if pass.renderPass.construction.Name == "ui_css" {
				if view.Options.NativeUI {
					b.markPass("ui_target")
				} else {
					b.markPass("ui_css")
				}
				if err := b.drawUI(device, pass, view); err != nil && first == nil {
					first = err
				}
				continue
			}
			// Resolve opaque receivers before the first glass draw samples
			// the world color. Particle motion still follows transparency.
			if world && b.rays.active && pass.renderPass.construction.Name == "transparent" {
				b.markPass("rigid_motion")
				if err := b.prepareRigidMotion(device, state); err != nil {
					return errors.Join(err, b.EndWorld(b.globals))
				}
				if err := b.rays.resolve(b, device, state); err != nil {
					return errors.Join(err, b.EndWorld(b.globals))
				}
			}
			if err := b.prepareParticles(pass, view); err != nil {
				return err
			}
			b.markPass(pass.renderPass.construction.Name)
			if err := b.drawPass(pass, view, shadows, -1); err != nil && first == nil {
				first = err
			}
		}
		if world {
			if err := b.finishScene(device, state, shadows); err != nil {
				return err
			}
		}
		if v := view.Key(); v != nil {
			stats := b.detail.stats
			if b.timing != nil {
				b.timing.active.full += stats.FullCascades
				b.timing.active.pages += stats.ShadowPagesUpdated
				b.timing.active.dispatches += stats.ShadowStaticDispatches
			}
			stats.PoolBytes = b.detail.poolBytes()
			stats.UploadedBytes = b.detail.streaming.UploadedBytes
			stats.Evictions = b.detail.evictions
			v.mutex.Lock()
			v.geometry.stats = stats
			v.geometry.shadows.add(&stats)
			v.mutex.Unlock()
		}
		if color != nil {
			if err := b.EndTarget(color, depth); err != nil {
				return err
			}
			if view.Options.NativeUI {
				view.finishUI()
			}
		} else if r := view.GameArea; !r.Empty() {
			if err := b.EndGameArea(r.Min.X, r.Min.Y); err != nil {
				return err
			}
		} else if err := b.ResolveOIT(); err != nil {
			return err
		}
	}
	return first
}

type directDraw struct {
	group        *DrawInstanceGroup
	state        *DrawInstanceViewState
	start, count int
	push         []byte
	batch        *directTextureBatch
}

func (b *direct3D) drawPass(pass *RenderPassGroup, view RenderViewFrame, shadows [MaxCascades]*d3d12.Texture, cascade int) error {
	if err := b.preparePaged(pass, view, cascade); err != nil {
		return err
	}
	var first error
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		if len(groups) > 1 && cascade < 0 && pass.renderPass.construction.Name == "opaque" && view.ViewMode() == RenderViewModeNormal && (b.temporal == nil || !b.temporal.active) {
			if call, ok := b.texturesBatch.collect(groups, view); ok {
				if err := b.draw(call, view, shadows, cascade); err != nil && first == nil {
					first = fmt.Errorf("%s: %w", call.group.MaterialInstance.Id, err)
				}
				continue
			}
		}
		for j := range groups {
			group := &groups[j]
			if group.destroyed || !group.MatchesLayer(view.LayerMask()) {
				continue
			}
			state := group.viewStates[view.Key()]
			if state == nil || state.frameData.visibleCount == 0 {
				continue
			}
			if b.local.push != 0 && !state.localShadowVisible(group, b.local.frustum) {
				continue
			}
			call := directDraw{group: group, state: state, count: state.frameData.visibleCount}
			if err := b.draw(call, view, shadows, cascade); err != nil && first == nil {
				first = fmt.Errorf("%s: %w", group.MaterialInstance.Id, err)
			}
		}
	}
	return first
}

// Match the reflected active locations, even when optimization leaves gaps
// in the host record. Matrix columns are flattened by the DXIL compiler.
func directInputs(sd *ShaderDataCompiled) ([]d3d12.Input, error) {
	vertex := sd.SelectLayout("Vertex")
	if vertex == nil {
		return nil, errors.New("missing vertex layout")
	}
	offsets := [baseVertexAttributeCount]uintptr{
		unsafe.Offsetof(d3d12.Vertex{}.Position), unsafe.Offsetof(d3d12.Vertex{}.Normal),
		unsafe.Offsetof(d3d12.Vertex{}.Tangent), unsafe.Offsetof(d3d12.Vertex{}.UV),
		unsafe.Offsetof(d3d12.Vertex{}.Color), unsafe.Offsetof(d3d12.Vertex{}.JointIds),
		unsafe.Offsetof(d3d12.Vertex{}.JointWeights), unsafe.Offsetof(d3d12.Vertex{}.MorphTarget),
	}
	var inputs []d3d12.Input
	for _, l := range vertex.Layouts {
		if l.Source != "in" || l.Location < 0 || l.Location >= len(offsets) {
			continue
		}
		inputs = append(inputs, d3d12.Input{Location: uint32(l.Location), Format: directFormats[defTypes[meshInputTypes[l.Location]].format], Offset: uint32(offsets[l.Location])})
	}
	for _, a := range sd.ToAttributeDescription(baseVertexAttributeCount) {
		format := directFormats[a.Format]
		if format == 0 {
			return nil, fmt.Errorf("unsupported instance input at %d", a.Location)
		}
		inputs = append(inputs, d3d12.Input{Location: a.Location, Slot: 1, Format: format, Offset: a.Offset})
	}
	return inputs, nil
}

// DXGI_FORMAT_R32... for the engine's packed vertex and instance types.
var directFormats = map[vulkan_const.Format]uint32{
	vulkan_const.FormatR32Sfloat: 41, vulkan_const.FormatR32g32Sfloat: 16, vulkan_const.FormatR32g32b32Sfloat: 6, vulkan_const.FormatR32g32b32a32Sfloat: 2,
	vulkan_const.FormatR32Uint: 42, vulkan_const.FormatR32g32Uint: 17, vulkan_const.FormatR32g32b32Uint: 7, vulkan_const.FormatR32g32b32a32Uint: 3,
	vulkan_const.FormatR32Sint: 43, vulkan_const.FormatR32g32Sint: 18, vulkan_const.FormatR32g32b32Sint: 8, vulkan_const.FormatR32g32b32a32Sint: 4,
}

func (b *direct3D) draw(draw directDraw, view RenderViewFrame, shadows [MaxCascades]*d3d12.Texture, cascade int) error {
	group := draw.group
	mat := group.MaterialInstance
	var wireframe bool
	if cascade < 0 && view.ViewMode() != RenderViewModeNormal && !isEditorIDPass(mat.renderPass.construction.Name) {
		selected := ResolveRenderViewModeSelectionForMode(view.ViewMode(), mat, GPUPhysicalDeviceFeatures{FillModeNonSolid: true})
		mat = selected.Material
		wireframe = selected.PipelineOverride == RenderViewPipelineOverrideWireframe
	}
	mesh, _ := group.Mesh.MeshId.native.(*directMesh)
	if mesh == nil {
		return nil
	}
	shader := mat.Shader
	if shader == nil || shader.frameProgram == nil {
		return errors.New("D3D12 shader has no cooked program")
	}
	sd := &shader.data
	name := mat.renderPass.construction.Name
	if t := b.temporal; t != nil && t.active && !t.recorded && cascade < 0 {
		switch name {
		case "opaque":
			t.rigid.capture(group, draw.state, t.push.valid != 0)
		case "transparent", "vfx_reduced":
			t.glass.capture(group, draw.state)
		}
	}
	p := directProgram(mat, wireframe, cascade)
	if b.rays.active && cascade < 0 && name == "opaque" {
		if ps := b.rays.receiver(sd.Fragment); ps != nil {
			p.PS = ps
		}
	}
	f := &draw.state.frameData
	bindings := d3d12.Bindings{Globals: b.globals, Textures: map[uint32][]*d3d12.Texture{}, Cubes: map[uint32]int{}, Buffers: map[uint32][]byte{}}
	if cascade < 0 {
		bindings.MaxAnisotropy = view.materialAnisotropy(mat.renderPass, group)
	}
	bindings.Push = draw.push
	if group.spriteBatch && !group.gpuSprites {
		bindings.InstanceCapacity = cap(f.raw)
	}
	if surface := group.spriteSurface; surface != nil {
		if draw.state.litSurface != nil {
			surface = draw.state.litSurface
		}
		b.pushData = slices.Grow(b.pushData[:0], int(vfxSurfaceLayout.size))[:vfxSurfaceLayout.size]
		bindings.Push = b.pushData
		vfxSurfaceLayout.pack(unsafe.Pointer(&bindings.Push[0]), unsafe.Pointer(surface))
	}
	if cascade >= 0 {
		index := uint32(cascade)
		if b.local.push != 0 {
			index = b.local.push
		}
		b.pushData = binary.LittleEndian.AppendUint32(b.pushData[:0], index)
		bindings.Push = b.pushData
	}
	for _, stage := range sd.LayoutGroups {
		for _, l := range stage.Layouts {
			if l.Binding < 0 || l.Source == "in" || l.Source == "out" {
				continue
			}
			key := uint32(l.Binding)
			if l.Set > 0 {
				return fmt.Errorf("unsupported set %d binding %d", l.Set, key)
			}
			switch l.Kind {
			case spirv.StorageBuffer:
				if l.isLocalLightField() {
					bindings.LocalLights = &b.local.lights
					bindings.Buffers[key] = nil
					continue
				}
				if l.isProbeField() {
					bindings.Probes = b.skylight.activeProbes
					bindings.Buffers[key] = nil
					continue
				}
				if l.isSkyField() || l.isPostField() {
					if l.isSkyField() {
						bindings.Sky = b.skylight.current
					}
					bindings.Buffers[key] = nil
					continue
				}
				if l.Binding >= len(f.bound) || len(f.bound[key]) == 0 {
					return fmt.Errorf("missing buffer at binding %d", key)
				}
				bindings.Buffers[key] = f.bound[key]
			case spirv.CombinedImageSampler:
				if l.Type == "samplerCube" {
					bindings.Cubes[key] = l.Count
					continue
				}
				if l.Count <= 0 || l.Count > 32 {
					return fmt.Errorf("invalid texture count %d", l.Count)
				}
				var textures []*d3d12.Texture
				if key < uint32(len(b.textureSlots)) {
					textures = b.textureSlots[key][:l.Count]
					clear(textures)
				} else {
					textures = make([]*d3d12.Texture, l.Count)
				}
				if l.isLocalShadowAtlas() {
					if group.MaterialInstance.ReceivesShadows {
						textures[0] = b.local.current.Sample()
					}
				} else if (key == 10 || key == 11) && sd.samplesScene {
					input, err := b.SceneInput(key == 11)
					if err != nil {
						return err
					}
					textures[0] = input
				} else if key == 2 {
					copy(textures, shadows[:])
				} else {
					for i := range textures {
						if i >= len(mat.Textures) || mat.Textures[i] == nil {
							return fmt.Errorf("missing texture %d", i)
						}
						switch tex := mat.Textures[i].native.(type) {
						case *d3d12.Texture:
							textures[i] = tex
						case *d3d12.Target:
							textures[i] = tex.Sample()
						default:
							return nil // upload deferred by cache budget
						}
					}
				}
				bindings.Textures[key] = textures
			case spirv.InputAttachment:
				if !directOpaqueDepthInput(mat, l.InputAttachment) {
					return fmt.Errorf("unsupported input attachment %d", l.InputAttachment)
				}
				depth, err := b.SceneInput(true)
				if err != nil {
					return err
				}
				if key >= uint32(len(b.textureSlots)) {
					return fmt.Errorf("invalid depth attachment binding %d", key)
				}
				b.textureSlots[key][0] = depth
				bindings.Textures[key] = b.textureSlots[key][:1]
			}
		}
	}
	t := b.temporal
	motion := group.spriteMotion != nil && group.spriteSurface != nil && cascade < 0 && t != nil && t.active && !t.recorded && t.push.valid != 0
	if group.gpuSprites {
		v := draw.state.vfx
		if v == nil || v.vfxStorage == nil {
			return errors.New("missing particle simulation")
		}
		particles, _ := v.native.(*d3d12.Particles)
		b.billboards.specialize(&p, v)
		if err := b.DrawParticles(&p, mesh.Mesh, particles, uint32(spriteStride), bindings); err != nil {
			return err
		}
		if motion {
			b.captureSpriteMotion(draw, mesh, bindings, nil)
		}
		return nil
	}
	stride := group.instanceSize
	if draw.batch != nil {
		if draw.batch.geometry.Len() > 0 {
			return b.DrawGeometry(&p, &draw.batch.geometry, draw.batch.data, uint32(stride), bindings)
		}
		bindings.Textured = draw.batch.ranges
		return b.DrawProgram(&p, mesh.Mesh, draw.batch.data, uint32(stride), bindings)
	}
	if stride <= 0 || (draw.start+draw.count)*stride > len(f.raw) {
		return errors.New("incomplete captured instance stream")
	}
	data := f.raw[draw.start*stride : (draw.start+draw.count)*stride]
	if motion {
		b.captureSpriteMotion(draw, mesh, bindings, data)
	}
	if field := group.static; field != nil {
		bindings.FirstIndex, bindings.IndexCount = field.firstIndex, field.indexCount
		return b.drawStatic(draw, view, cascade, &p, mesh, bindings, data[:stride])
	}
	if a := group.Mesh.virtual; a != nil && cascade < 0 && group.static == nil && stride >= mat4Size && len(f.bound) == 0 {
		return b.drawDetail(a, mesh.Mesh, view, &p, data, stride, bindings)
	}
	return b.DrawProgram(&p, mesh.Mesh, data, uint32(stride), bindings)
}

func (b *direct3D) retireHistories(device *GPUDevice) {
	for t, h := range b.histories {
		state := device.globalUniformsForView(t.key.view)
		if state == nil || state.temporal != t || !t.active {
			h.Close()
			delete(b.histories, t)
		}
	}
}

func (b *direct3D) resolveHistory(t *gpuTemporal, historyOnly bool) error {
	if t == nil || !t.active || t.recorded {
		return nil
	}
	if b.histories == nil {
		b.histories = make(map[*gpuTemporal]*d3d12.History)
	}
	h := b.histories[t]
	if h == nil {
		h = new(d3d12.History)
		b.histories[t] = h
		t.push.valid = 0
	}
	var push [temporalPushBytes]byte
	params := t.push
	params.valid |= b.MotionFlags()
	temporalPushLayout.pack(unsafe.Pointer(&push), unsafe.Pointer(&params))
	if err := b.Temporal(h, t.dst, push[:], historyOnly); err != nil {
		return err
	}
	t.recorded = true
	return nil
}

// VFX and markers read the same scene depth, even though markers write
// their own depth. Resolve the attachment through the selected subpass.
func directOpaqueDepthInput(mat *Material, index int) bool {
	pass := &mat.renderPass.construction
	subpass := mat.pipelineInfo.GraphicsPipeline.Subpass
	if subpass >= uint32(len(pass.SubpassDescriptions)) {
		return false
	}
	inputs := pass.SubpassDescriptions[subpass].InputAttachmentReferences
	if index < 0 || index >= len(inputs) {
		return false
	}
	ref := inputs[index]
	return ref.Attachment < uint32(len(pass.AttachmentDescriptions)) &&
		pass.AttachmentDescriptions[ref.Attachment].Image.ExistingImage == "opaque.depth"
}

func directProgram(mat *Material, wireframe bool, cascade int) d3d12.Program {
	shader := mat.Shader
	name := mat.renderPass.construction.Name
	inputs := shader.frameProgram.inputs
	pipe := &mat.pipelineInfo
	raster := pipe.Rasterization
	ccw := coordinates.Direct3DFrontCCW(raster.FrontFace == gpu_enums.FrontFaceCounterClockwise, raster.CullMode == gpu_enums.CullModeFrontBit)
	oit := name == "transparent" || name == "ui_transparent" || name == "vfx_reduced"
	uiBlend := d3d12.UIOver
	if name == "ui_css" && len(pipe.ColorBlendAttachments) == 1 {
		a := pipe.ColorBlendAttachments[0]
		switch {
		case a.SrcColorBlendFactor == gpu_enums.BlendFactorSrcAlpha && a.DstColorBlendFactor == gpu_enums.BlendFactorOne:
			uiBlend = d3d12.UIAdd
		case a.SrcColorBlendFactor == gpu_enums.BlendFactorDstColor && a.DstColorBlendFactor == gpu_enums.BlendFactorOneMinusSrcAlpha:
			uiBlend = d3d12.UIMultiply
		}
	}
	return d3d12.Program{VS: shader.frameProgram.vertex, PS: shader.frameProgram.fragment, Inputs: inputs,
		UIBlend:  uiBlend,
		Additive: name == "vfx_additive", Distortion: name == "vfx_distortion", Integer: isEditorIDPass(name),
		Wireframe:    wireframe || raster.PolygonMode == gpu_enums.PolygonModeLine,
		Points:       pipe.InputAssembly.Topology == gpu_enums.PrimitiveTopologyPointList,
		Lines:        pipe.InputAssembly.Topology == gpu_enums.PrimitiveTopologyLineList,
		DepthCompare: uint32(pipe.DepthStencil.DepthCompareOp) + 1,
		Cull:         !wireframe && raster.CullMode != gpu_enums.CullModeNone, FrontCCW: ccw,
		NoDepthTest: !pipe.DepthStencil.DepthTestEnable, NoDepthWrite: !pipe.DepthStencil.DepthWriteEnable,
		// D3D12 draws the overlay directly onto the resolved display color.
		DepthOnly: cascade >= 0, OIT: oit, Blend: name == "gizmo_overlay" || (!oit && mat.IsTransparent())}
}

// Prepare the normal world variant when a translucent shader is loaded.
// Reflected descriptor counts determine the PSO key. No actual textures,
// live particles or command-list recording are needed to populate the cache.
func (b *direct3D) prepareTranslucent(s *Shader) error {
	pass := s.renderPass.Value()
	if pass == nil || s.pipelineInfo == nil || s.frameProgram == nil {
		return nil
	}
	switch pass.construction.Name {
	case "transparent", "vfx_additive":
	default:
		return nil
	}
	mat := Material{Shader: s, renderPass: pass, pipelineInfo: *s.pipelineInfo}
	p := directProgram(&mat, false, -1)
	bindings := d3d12.Bindings{Textures: map[uint32][]*d3d12.Texture{}, Cubes: map[uint32]int{}, Buffers: map[uint32][]byte{}}
	for _, stage := range s.data.LayoutGroups {
		for _, l := range stage.Layouts {
			if l.Binding < 0 || l.Source == "in" || l.Source == "out" {
				continue
			}
			key := uint32(l.Binding)
			switch l.Kind {
			case spirv.InputAttachment:
				bindings.Textures[key] = make([]*d3d12.Texture, 1)
			case spirv.StorageBuffer:
				bindings.Buffers[key] = nil
			case spirv.CombinedImageSampler:
				if l.Count <= 0 || l.Count > 32 {
					return nil
				}
				if l.Type == "samplerCube" {
					bindings.Cubes[key] = l.Count
				} else {
					bindings.Textures[key] = make([]*d3d12.Texture, l.Count)
				}
			}
		}
	}
	return b.PrepareWorldProgram(&p, bindings)
}
