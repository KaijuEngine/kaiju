// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Share the editor's viewport target and resize management, but isolate every
// studio drawing, the turntable and its illumination from the active stage.
type studioPreview struct {
	ed                        editor_workspace.WorkspaceEditorInterface
	panel                     *ui.UI
	previous                  editor_stage_view.StageViewportKind
	view                      *rendering.RenderView
	previousMode              rendering.RenderViewMode
	previousGeometry          rendering.GeometryViewMode
	camera                    *cameras.TurntableCamera
	shape                     *rendering.Mesh
	floor                     rendering.DrawInstance
	live, pinned              *previewSample
	cancel                    context.CancelFunc
	pending                   <-chan previewResult
	pendingSince              time.Time
	status                    string
	rig                       int
	exposure, azimuth         matrix.Float
	spin, orbit, dragging     bool
	environmentPath, panorama string
}

type previewSample struct {
	key   [32]byte
	slot  int
	mat   *rendering.Material
	data  *rendering.PropertyDrawInstance
	attrs []materials.RendererAttribute
}

func (s *previewSample) destroy() {
	if s != nil && s.data != nil {
		s.data.Destroy()
		s.data = nil
	}
}

func (s *previewSample) parameters(attrs []materials.RendererAttribute) error {
	for _, a := range attrs {
		if err := s.data.SetProperty(a.Name, a.Default); err != nil {
			return err
		}
	}
	s.attrs = attrs
	return nil
}

func (p *studioPreview) open(ed editor_workspace.WorkspaceEditorInterface, panel *ui.UI) {
	p.ed, p.panel = ed, panel
	view := ed.StageView()
	p.previous, _ = view.ActiveViewportKind()
	view.SetViewportUI(panel)
	view.FocusViewportKind(editor_stage_view.StageViewportPerspective)
	view.Open()
	p.camera = cameras.ToTurntable(cameras.NewStandardCamera(1, 1, 1, 1, matrix.Vec3{0, 0, 3}))
	p.camera.SetFOV(40)
	if p.exposure == 0 {
		p.exposure = 1
	}
	p.frame()
	if p.shape == nil {
		p.shape = rendering.NewMeshSphere(ed.Host().MeshCache(), 1, 64, 96)
	}
	if err := p.createFloor(); err != nil {
		p.status = err.Error()
	}
	p.update(0, false)
}

func (p *studioPreview) close() {
	p.stopBuild()
	if p.ed == nil {
		return
	}
	p.live.destroy()
	p.pinned.destroy()
	p.live, p.pinned = nil, nil
	if p.floor != nil {
		p.floor.Destroy()
		p.floor = nil
	}
	view := p.ed.StageView()
	// Stage saves these modes between render target activations.
	if p.view != nil {
		p.view.SetViewMode(p.previousMode)
		p.view.SetGeometryView(p.previousGeometry)
		p.view = nil
	}
	view.Close()
	view.SetViewportUI(nil)
	view.FocusViewportKind(p.previous)
	p.camera, p.ed, p.panel = nil, nil, nil
	p.dragging = false
}

func (p *studioPreview) frame() {
	if p.camera == nil {
		return
	}
	p.camera.SetYawPitchZoom(0, -10, 3.85)
	p.camera.SetLookAt(matrix.Vec3Zero())
}

func (p *studioPreview) compare() error {
	if p.pinned != nil {
		p.pinned.destroy()
		p.pinned = nil
	} else {
		if p.live == nil || p.pending != nil {
			return fmt.Errorf("wait for preview before pinning")
		}
		pin := *p.live
		pin.data = nil
		if err := p.draw(&pin); err != nil {
			return err
		}
		p.pinned = &pin
	}
	p.frame()
	p.position()
	return nil
}

func (p *studioPreview) mesh(id string) error {
	host := p.ed.Host()
	cache := host.MeshCache()
	var mesh *rendering.Mesh
	switch id {
	case "sphere":
		mesh = rendering.NewMeshSphere(cache, 1, 64, 96)
	case "cube":
		mesh = rendering.NewMeshTexturableCube(cache)
	case "plane":
		mesh = rendering.NewMeshQuad(cache)
	case "capsule":
		mesh = rendering.NewMeshCapsule(cache, .55, 1, 48, 24)
	case "selected":
		man := p.ed.StageView().Manager()
		if man.HasSelection() {
			mesh = man.LastSelected().StageData.Mesh
		}
		if mesh == nil {
			return fmt.Errorf("select a mesh in Stage first")
		}
	default:
		src, err := kaiju_mesh.ReadMesh(id, host)
		if err != nil {
			return err
		}
		mesh = cache.MeshWithGeometry(id, src.Verts, src.Indexes, src.VirtualizedGeometry)
	}
	if mesh.Bounds().Extent.Length() == 0 {
		return fmt.Errorf("empty preview mesh")
	}
	p.shape = mesh
	for _, sample := range []*previewSample{p.live, p.pinned} {
		if sample != nil {
			if err := p.draw(sample); err != nil {
				return err
			}
		}
	}
	p.frame()
	p.position()
	return nil
}

func (p *studioPreview) draw(s *previewSample) error {
	data, err := s.mat.NewInstance()
	if err != nil {
		return err
	}
	old := s.data
	s.data = data
	if err := s.parameters(s.attrs); err != nil {
		data.Destroy()
		s.data = old
		return err
	}
	if old != nil {
		old.Destroy()
	}
	p.ed.Host().Drawings.AddDrawing(rendering.Drawing{
		Mesh: p.shape, Material: s.mat, ShaderData: data,
		Layer: rendering.RenderLayerMaterialPreview, SkipShadows: true,
	})
	return nil
}

// Imported meshes can have an arbitrary pivot and units. Centre the actual
// bounds and fit the longest axis, without modifying source mesh geometry.
func sampleModel(mesh *rendering.Mesh, offset matrix.Vec3, size matrix.Float) matrix.Mat4 {
	bounds := mesh.Bounds()
	scale := size / max(1e-7, bounds.Extent[0], bounds.Extent[1], bounds.Extent[2])
	m := matrix.Mat4Identity()
	m.Scale(matrix.Vec3One().Scale(scale))
	m.SetTranslation(offset.Subtract(bounds.Center.Scale(scale)))
	return m
}

func (p *studioPreview) position() {
	if p.live == nil {
		return
	}
	aspect := p.camera.Width() / max(1, p.camera.Height())
	size := min(1, aspect)
	if p.pinned == nil {
		p.live.data.SetModel(sampleModel(p.shape, matrix.Vec3Zero(), size))
		return
	}
	// Keep the two objects side by side even as the camera orbits.
	size = min(1, aspect*.53)
	right := p.camera.Position().Subtract(p.camera.LookAt()).Cross(matrix.Vec3Up()).Normal().Negative()
	offset := right.Scale(size * 1.16)
	p.live.data.SetModel(sampleModel(p.shape, offset, size))
	p.pinned.data.SetModel(sampleModel(p.shape, offset.Negative(), size))
}

func (p *studioPreview) lighting(rig int, exposure matrix.Float) {
	if p.rig != rig {
		p.azimuth = 0
	}
	p.rig = min(max(rig, 0), len(previewRigs))
	p.exposure = max(.01, min(exposure, 16))
}

// Bake the temporary reflection environment through the same project-rooted
// importer as Lighting. A failed import leaves the previous map in place.
func (p *studioPreview) environment(path string) error {
	path = strings.TrimSpace(path)
	doc := authoring.Document{Files: p.ed.ProjectFileSystem()}
	profile, err := doc.ImportLighting(previewProfile, authoring.LightingAsset{Path: path, Remove: path == ""}, false)
	if err != nil {
		return err
	}
	p.environmentPath, p.panorama = path, profile.Reflections.Map
	return nil
}

var previewProfile = func() lighting.Profile {
	profile, _ := lighting.Preset("off")
	profile.Reflections = lighting.ReflectionPreset("balanced")
	return profile
}()

var previewRigs = [...]rendering.SkyEnvironment{
	{Zenith: matrix.Vec3{.38, .40, .45}, Horizon: matrix.Vec3{.18, .19, .225}, Ground: matrix.Vec3{.062, .063, .070},
		SunDirection: matrix.Vec3{-.62, .5, .61}, SunRadiance: matrix.Vec3{3.5, 3.3, 3.05}},
	{Zenith: matrix.Vec3{.08, .26, .65}, Horizon: matrix.Vec3{.68, .81, 1}, Ground: matrix.Vec3{.18, .16, .12},
		SunDirection: matrix.Vec3{.61, .75, .29}, SunRadiance: matrix.Vec3{4.5, 4.1, 3.6}},
	{Zenith: matrix.Vec3{.009, .012, .05}, Horizon: matrix.Vec3{.038, .054, .11}, Ground: matrix.Vec3{.012, .014, .037},
		SunDirection: matrix.Vec3{-.74, .59, -.3}, SunRadiance: matrix.Vec3{.58, 1.06, 2.5}},
}

func previewEnvironment(rig int, exposure, angle matrix.Float) rendering.SkyEnvironment {
	env := previewRigs[rig]
	env.Exposure = exposure
	v := env.SunDirection
	c, s := matrix.Cos(angle), matrix.Sin(angle)
	env.SunDirection = matrix.Vec3{v[0]*c + v[2]*s, v[1], v[2]*c - v[0]*s}.Normal()
	return env
}

func (p *studioPreview) update(dt float64, allowCamera bool) {
	if p.ed == nil {
		return
	}
	p.poll()
	stage := p.ed.StageView()
	stage.SyncStageViewport()
	view := stage.ViewportRenderView(editor_stage_view.StageViewportPerspective)
	if view == nil {
		return
	}
	if view != p.view {
		p.view = view
		p.previousMode, p.previousGeometry = view.ViewMode(), view.GeometryView()
		view.SetViewMode(rendering.RenderViewModeNormal)
		view.SetGeometryView(rendering.GeometryShaded)
		view.SetLayerMask(rendering.RenderLayerMaterialPreview)
	}
	size := p.panel.Layout().PixelSize()
	if size[0] > 0 && size[1] > 0 && (p.camera.Width() != size[0] || p.camera.Height() != size[1]) {
		p.camera.ViewportChanged(size[0], size[1])
	}
	mouse := &p.ed.Host().Window.Mouse
	_, hover := stage.HoveredViewportKind()
	p.control(mouse, hover && allowCamera, matrix.Float(dt))
	view.SetCamera(p.camera)
	p.position()
	if p.spin {
		p.azimuth += matrix.Float(dt) * .72
	}
	local := p.rig < len(previewRigs)
	view.SetSkyLightOnly(local)
	if local {
		profile := previewProfile
		profile.Reflections.Map = p.panorama
		if view.Lighting() != profile {
			_ = view.SetLighting(profile)
		}
		view.SetSkyEnvironment(previewEnvironment(p.rig, p.exposure, p.azimuth))
	} else {
		cfg := p.ed.Host().LightingProfiles
		profile := cfg.Resolve(stage.Manager().StageId(), runtime.GOOS)
		if profile.MemoryMiB == 0 {
			profile, _ = lighting.Preset("off")
		}
		if view.Lighting() != profile {
			_ = view.SetLighting(profile)
		}
		view.SetSkyEnvironment(rendering.SkyEnvironment{})
	}
}

func (p *studioPreview) control(m *hid.Mouse, hover bool, dt matrix.Float) {
	c := p.camera
	if !m.Held(hid.MouseButtonLeft) {
		p.dragging = hover && m.Pressed(hid.MouseButtonLeft)
	}
	if p.orbit || p.dragging {
		yaw, pitch := matrix.Rad2Deg(c.Yaw()), matrix.Rad2Deg(c.Pitch())
		if p.orbit {
			yaw += dt * 25
		}
		if p.dragging && hover && m.Held(hid.MouseButtonLeft) {
			yaw -= m.DX * .4
			pitch = max(-86, min(pitch+m.DY*.4, 86))
		}
		c.SetYawAndPitch(yaw, pitch)
		c.SetLookAt(matrix.Vec3Zero())
	}
	if hover && m.ScrollY != 0 {
		c.SetZoom(max(1.25, min(c.Zoom()*(1-.1*m.ScrollY), 18)))
	}
}

// An opaque checker gives translucent surfaces depth and a pattern to distort,
// and guarantees the opaque pass runs even for transparent-only materials.
func (p *studioPreview) createFloor() error {
	host := p.ed.Host()
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		return err
	}
	data := shader_data_registry.Create("basic")
	data.SetModel(matrix.Mat4Identity())
	p.floor = data
	host.Drawings.AddDrawing(rendering.Drawing{
		Mesh: previewBoard(host.MeshCache()), Material: mat, ShaderData: data,
		Layer: rendering.RenderLayerMaterialPreview, SkipShadows: true,
	})
	return nil
}

func previewBoard(cache *rendering.MeshCache) *rendering.Mesh {
	const key = "editor:material-studio-floor"
	if m, ok := cache.FindMesh(key); ok {
		return m
	}
	const cells = 48
	quad, order := rendering.MeshPlaneData()
	verts := make([]rendering.Vertex, 0, cells*cells*4)
	indices := make([]uint32, 0, cells*cells*6)
	for row := range cells {
		for col := range cells {
			tint := matrix.Color{.135, .15, .18, 1}
			if (row+col)%2 == 0 {
				tint = matrix.Color{.20, .225, .26, 1}
			}
			pos := matrix.Vec3{matrix.Float(col) - (cells-1)*.5, 0, matrix.Float(row) - (cells-1)*.5}
			start := uint32(len(verts))
			for _, v := range quad {
				v.Position = v.Position.Add(pos).Scale(.46)
				v.Position[1] = -1.035
				v.Color = tint
				verts = append(verts, v)
			}
			for _, i := range order {
				indices = append(indices, i+start)
			}
		}
	}
	return cache.Mesh(key, verts, indices)
}
