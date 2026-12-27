// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Share the editor's viewport target and resize management, but isolate every
// studio drawing, the turntable and its illumination from the active stage.
type studioPreview struct {
	motion                    previewMotion
	shadows, hideGround       bool
	onChange                  func()
	ed                        editor_workspace.WorkspaceEditorInterface
	panel                     *ui.UI
	previous                  editor_stage_view.StageViewportKind
	view                      *rendering.RenderView
	previousMode              rendering.RenderViewMode
	previousGeometry          rendering.GeometryViewMode
	camera                    *cameras.TurntableCamera
	shape                     *rendering.Mesh
	paintUV                   *paintUVCheck
	meshID                    string
	floor                     rendering.DrawInstance
	live, pinned              *previewSample
	cancel                    context.CancelFunc
	pending                   <-chan previewResult
	status                    string
	rig                       int
	exposure, azimuth         matrix.Float
	spin, orbit, dragging     bool
	environmentPath, panorama string
}

type previewSample struct {
	camera *lighting.CameraProgram
	bypass bool
	masks  map[maskBinding]string
	key    [32]byte
	slot   int
	mat    *rendering.Material
	data   *rendering.PropertyDrawInstance
	attrs  []materials.RendererAttribute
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
		p.meshID = "sphere"
		p.motion.speed = 1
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
		p.view.SetSkyLightOnly(false)
		p.view.SetSkyEnvironment(rendering.SkyEnvironment{})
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
	if p.meshID == "cube" {
		p.camera.SetYawPitchZoom(32, -23, 5.45)
	} else {
		p.camera.SetYawPitchZoom(0, -10, 3.85)
	}
	p.camera.SetLookAt(matrix.Vec3Zero())
}

func (p *studioPreview) comparing() bool {
	return p.pinned != nil || p.live != nil && p.live.camera != nil && p.live.bypass
}

func (p *studioPreview) compare() error {
	if p.pinned != nil {
		p.pinned.destroy()
		p.pinned = nil
	} else {
		if p.live == nil || p.pending != nil {
			return fmt.Errorf("wait for preview before pinning")
		}
		if p.live.camera != nil {
			p.live.bypass = !p.live.bypass
			return nil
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
	shape, motion, err := previewMesh(p.ed, id)
	if err != nil {
		return err
	}
	return p.setMesh(id, shape, motion)
}

func previewMesh(ed editor_workspace.WorkspaceEditorInterface, id string) (*rendering.Mesh, previewMotion, error) {
	m := previewMotion{speed: 1, key: id}
	var mesh *rendering.Mesh
	var src *kaiju_mesh.KaijuMesh
	if id == "selected" {
		man := ed.StageView().Manager()
		if !man.HasSelection() || man.LastSelected().StageData.Mesh == nil {
			return nil, m, fmt.Errorf("select a mesh in Stage first")
		}
		selected := man.LastSelected().StageData
		mesh = selected.Mesh
		m.key = selected.Description.Mesh
		if m.key == "" {
			m.key = mesh.Key()
		}
		// Procedural Stage meshes have a render key but no asset or animation rig.
		if ed.Host().AssetDatabase().Exists(kaiju_mesh.ParseMeshRef(m.key).Asset) {
			if km, err := kaiju_mesh.ReadMesh(m.key, ed.Host()); err == nil {
				src = &km
			}
		}
	} else {
		var err error
		mesh, src, err = authoring.StudioMesh(ed.Host(), id)
		if err != nil {
			return nil, m, err
		}
	}
	if mesh.Bounds().Extent.Length() == 0 {
		return nil, m, fmt.Errorf("empty preview mesh")
	}
	if src != nil && len(src.Joints) > 0 {
		rig, err := authoring.NewStudioRig(src)
		if err != nil {
			m.warning = err.Error()
		} else {
			m.rig = rig
			m.clips = rig.Clips()
		}
	}
	return mesh, m, nil
}

func (p *studioPreview) setMesh(id string, mesh *rendering.Mesh, motion previewMotion) error {
	if p.pinned != nil && p.motion.palette != nil {
		return fmt.Errorf("release Compare before switching animated meshes")
	}
	changeVariant := (p.motion.palette != nil) != (motion.palette != nil)
	p.motion = motion
	p.paintUV = nil
	p.shape, p.meshID = mesh, id
	if changeVariant {
		p.live.destroy()
		p.live = nil
	}
	if p.onChange != nil {
		p.onChange()
	}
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
		Layer: rendering.RenderLayerMaterialPreview, SkipShadows: !s.mat.CastsShadows,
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
		p.place(p.live, matrix.Vec3Zero(), matrix.Float(size))
		return
	}
	// Keep the two objects side by side even as the camera orbits.
	size = min(1, aspect*.53)
	right := p.camera.Position().Subtract(p.camera.LookAt()).Cross(matrix.Vec3Up()).Normal().Negative()
	offset := right.Scale(matrix.Float(size * 1.16))
	p.place(p.live, offset, matrix.Float(size))
	p.place(p.pinned, offset.Negative(), matrix.Float(size))
}

func (p *studioPreview) lighting(rig int, exposure matrix.Float) {
	if p.rig != rig {
		p.azimuth = 0
	}
	p.rig = min(max(rig, 0), len(rigs)-1)
	p.exposure = max(.01, min(exposure, 16))
}

// Bake the temporary reflection environment through the same project-rooted
// importer as Lighting. A failed import leaves the previous map in place.
func (p *studioPreview) environment(path string) error {
	path = strings.TrimSpace(path)
	doc := authoring.Document{Files: p.ed.ProjectFileSystem()}
	profile, err := doc.ImportLighting(authoring.StudioLighting(), authoring.LightingAsset{Path: path, Remove: path == ""}, false)
	if err != nil {
		return err
	}
	p.environmentPath, p.panorama = path, profile.Reflections.Map
	return nil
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
	if size[0] > 0 && size[1] > 0 && (matrix.Float(p.camera.Width()) != size[0] || matrix.Float(p.camera.Height()) != size[1]) {
		p.camera.ViewportChanged(float32(size[0]), float32(size[1]))
	}
	mouse := &p.ed.Host().Window.Mouse
	_, hover := stage.HoveredViewportKind()
	p.control(mouse, hover && allowCamera, matrix.Float(dt))
	if allowCamera && !p.dragging {
		if g, ok := p.ed.Host().Window.Navigation.Take(p, hover); ok {
			c := p.camera
			if g.Alt {
				c.Orbit(matrix.Vec3{-g.Pan[1] * .005, -g.Pan[0] * .005, 0})
			} else {
				k := c.Zoom() / matrix.Float(max(1, c.Height()))
				c.SetLookAt(c.LookAt().Add(c.Right().Scale(-g.Pan[0] * k)).Add(c.Up().Scale(g.Pan[1] * k)))
			}
			zoom := matrix.Clamp(c.Zoom()/g.Scale, 1.25, 18)
			if g.Direct && g.Scale != 1 {
				if pt, valid := p.panel.CursorPositionInBox(); valid {
					at := matrix.Vec2{pt[0] * size[0], (1 - pt[1]) * size[1]}
					if hit, ok := c.ForwardPlaneHit(at, c.LookAt()); ok {
						c.DollyTo(zoom/c.Zoom()-1, hit)
					}
				}
			}
			c.SetZoom(zoom)
		}
	}
	view.SetCamera(p.camera)
	p.position()
	if p.spin {
		p.azimuth += matrix.Float(dt) * .72
	}
	local := rigs[p.rig] != "Stage"
	view.SetSkyLightOnly(local)
	applyProfile := func(profile lighting.Profile) {
		if p.live != nil && p.live.camera != nil {
			profile = p.live.camera.PreviewProfile(profile)
			profile.Post.BypassPasses = p.live.bypass
		}
		if view.Lighting() != profile {
			if err := view.SetLighting(profile); err != nil {
				p.status = err.Error()
			}
		}
	}
	if local {
		profile := authoring.StudioRigLighting(p.shadows)
		profile.Reflections.Map = p.panorama
		applyProfile(profile)
		env, _ := authoring.StudioEnvironment(rigs[p.rig], p.exposure, p.azimuth)
		view.SetIsolatedSky(p.ed.Host().Window.GpuInstance.PrimaryDevice(), env)
	} else {
		cfg := p.ed.Host().LightingProfiles
		profile := cfg.Resolve(stage.Manager().StageId(), runtime.GOOS)
		if profile.MemoryMiB == 0 {
			profile, _ = lighting.Preset("off")
		}
		applyProfile(profile)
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
			yaw -= matrix.Float(m.DX * .4)
			pitch = max(-86, min(pitch+matrix.Float(m.DY*.4), 86))
		}
		pivot := c.LookAt()
		c.SetYawAndPitch(yaw, pitch)
		c.SetLookAt(pivot)
	}
	if hover && m.ScrollY != 0 {
		c.SetZoom(max(1.25, min(c.Zoom()*matrix.Float((1-.1*m.ScrollY)), 18)))
	}
}

// An opaque checker gives translucent surfaces depth and a pattern to distort,
// and guarantees the opaque pass runs even for transparent-only materials.
func (p *studioPreview) createFloor() error {
	var next rendering.DrawInstance
	if !p.hideGround {
		var err error
		next, err = authoring.StudioGround(p.ed.Host(), rendering.RenderLayerMaterialPreview, p.shadows)
		if err != nil {
			return err
		}
	}
	if p.floor != nil {
		p.floor.Destroy()
	}
	p.floor = next
	return nil
}

func previewBoard(cache *rendering.MeshCache) *rendering.Mesh {
	return authoring.StudioBoard(cache)
}
