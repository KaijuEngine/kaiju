/******************************************************************************/
/* camera_data_binding.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_camera

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

var bindingKey = ""

type CameraType int

const (
	CameraTypePerspective CameraType = iota
	CameraTypeOrthographic
	CameraTypeTurntable
)

func init() {
	pod.Register(CameraFit(0))
	engine.RegisterEntityData(CameraEntityData{})
}

func BindingKey() string {
	if bindingKey == "" {
		bindingKey = pod.QualifiedNameForLayout(CameraEntityData{})
	}
	return bindingKey
}

type CameraEntityData struct {
	Width           float32    `default:"0" tip:"Set projection width. With Height this sets perspective aspect or orthographic world width. Zero uses the viewport width."`
	Height          float32    `default:"0" tip:"Set projection height. With Width this sets perspective aspect or orthographic world height. Zero uses the viewport height."`
	FOV             float32    `clamp:"60,45,120" tip:"Set the perspective field of view in degrees. Higher angles fit more of the scene in view."` //default,min,max
	NearPlane       float32    `default:"0.01" tip:"Clip geometry closer to the camera than this distance. Raising it improves depth precision."`
	FarPlane        float32    `default:"500.0" tip:"Clip geometry beyond this distance from the camera."`
	Type            CameraType `tip:"Choose perspective projection, a turntable camera or orthographic projection with no distance scaling."`
	IsMainCamera    bool       `tip:"Make this the primary game camera when the component initializes."`
	FitViewport     bool       `tip:"Expand the orthographic view to preserve the authored framing when the viewport aspect ratio changes."`
	ReferenceWidth  int32      `default:"0" tip:"Design resolution in pixels. Set both reference dimensions or leave both zero for automatic sizing."`
	ReferenceHeight int32      `default:"0" tip:"Design height in pixels. The reference aspect also sets the initial Stage preview shape."`
	FitMode         CameraFit  `default:"0" tip:"Orthographic fit. 0 uses Fit Viewport, 1 expands, 2 keeps height, 3 keeps width, 4 crops and 5 letterboxes."`
	PixelPerfect    bool       `tip:"Use reference pixels and Pixels Per Unit for orthographic projection and nearest presentation."`
	PixelsPerUnit   float32    `default:"100" tip:"Design pixels per world unit for orthographic reference dimensions and snapping. Zero uses 100."`
	IntegerScale    bool       `tip:"Use whole pixel multiples in pixel-perfect mode. Windows smaller than the reference crop at 1x."`
	Overscan        bool       `tip:"Fill the output at the next whole scale, cropping excess pixels instead of fitting the reference image."`
	SnapCamera      bool       `tip:"Round the pixel-perfect camera position to design pixels without changing its transform."`
	SnapSprites     bool       `tip:"Round sprite drawing positions to design pixels for this pixel-perfect camera only."`
	SafeArea        float32    `default:"0" tip:"Inset fraction for the Stage safe area on each edge. Set 0.05 for five percent or zero to hide."`
	FrameGuides     bool       `tip:"Show rule-of-thirds lines over the Stage camera preview."`
}

type CameraModule struct {
	entity   *engine.Entity
	host     *engine.Host
	updateId engine.UpdateId
	camera   cameras.Camera
	settings CameraEntityData
}

func NewCameraDataBinding() CameraEntityData {
	return CameraEntityData{
		FOV:           60,
		NearPlane:     0.01,
		FarPlane:      500,
		IsMainCamera:  false,
		PixelsPerUnit: 100,
	}
}

func (c CameraEntityData) Init(e *engine.Entity, host *engine.Host) {
	cm := &CameraModule{}
	e.AddNamedData("CameraModule", cm)
	cm.entity = e
	cm.host = host
	cm.settings = c
	vw, vh := cm.viewport()
	cm.camera = c.NewCamera(&e.Transform, vw, vh)
	cm.updateId = host.Updater.AddUpdate(cm.update)
	cm.entity.OnDestroy.Add(func() { host.Updater.RemoveUpdate(&cm.updateId) })
	if c.IsMainCamera {
		cm.SetAsActive()
	}
}

func (c *CameraModule) viewport() (float32, float32) {
	if w := c.host.Window; w != nil {
		return max(1, float32(w.Width())), max(1, float32(w.Height()))
	}
	return max(1, c.settings.Width), max(1, c.settings.Height)
}

func (c *CameraModule) SetAsActive() {
	if c.settings.Type == CameraTypeOrthographic {
		c.camera.ViewportChanged(c.viewport())
	}
	c.host.Cameras.Primary.ChangeCamera(c.camera)
}

// Projection returns the authored settings with any current animation values.
func (c *CameraModule) Projection() CameraEntityData { return c.settings }

// SyncPose also applies a seek while simulation is paused.
func (c *CameraModule) SyncPose() { c.update(0) }

// SetProjection changes projection in place. Keeping the camera identity
// lets existing render views and primary-camera references follow the edit.
func (c *CameraModule) SetProjection(fov, width, height float32) {
	c.settings.FOV, c.settings.Width, c.settings.Height = fov, width, height
	w, h := c.settings.ProjectionSize(c.viewport())
	c.camera.SetProperties(fov, c.settings.NearPlane, c.settings.FarPlane, w, h)
	if ortho, ok := c.camera.(*cameras.StandardCamera); ok && c.settings.Type == CameraTypeOrthographic {
		if c.settings.PixelPerfect || c.settings.FitMode != FitLegacy || c.settings.FitViewport || c.settings.ReferenceWidth > 0 {
			ortho.SetViewportLayout(c.settings.layout)
		}
	}
}

func (c *CameraModule) update(deltaTime float64) {
	p := &c.host.Cameras.Primary
	if !c.entity.IsActive() || !p.Equal(c.camera) {
		return
	}
	c.settings.applyPose(c.camera, &c.entity.Transform)
}

// ProjectionSize resolves authored world extents against a game window or preview.
func (c CameraEntityData) ProjectionSize(vw, vh float32) (float32, float32) {
	f := c.Framing(vw, vh)
	return f.Width, f.Height
}

// NewCamera is also used by Stage to preview the same framing and parent transform.
func (c CameraEntityData) NewCamera(t *matrix.Transform, vw, vh float32) cameras.Camera {
	vw, vh = max(vw, 1), max(vh, 1)
	w, h := c.ProjectionSize(vw, vh)
	pos := t.WorldPosition()
	var cam cameras.Camera
	switch c.Type {
	case CameraTypeOrthographic:
		ortho := cameras.NewStandardCameraOrthographic(w, h, vw, vh, pos)
		if c.PixelPerfect || c.FitMode != FitLegacy || c.FitViewport || c.ReferenceWidth > 0 {
			ortho.SetViewportLayout(c.layout)
		}
		cam = ortho
	case CameraTypeTurntable:
		cam = cameras.ToTurntable(cameras.NewStandardCamera(w, h, vw, vh, pos))
	default:
		cam = cameras.NewStandardCamera(w, h, vw, vh, pos)
	}
	cam.SetProperties(c.FOV, c.NearPlane, c.FarPlane, w, h)
	c.applyPose(cam, t)
	return cam
}

func (c CameraEntityData) applyPose(cam cameras.Camera, t *matrix.Transform) {
	pos := c.CameraPosition(t.WorldPosition())
	f := t.WorldMatrix().Forward()
	if f.Length() <= matrix.FloatSmallestNonzero {
		f = matrix.Vec3{0, 0, 1}
	}
	f = f.Normal()
	at := pos.Subtract(f)
	if standard, ok := cam.(*cameras.StandardCamera); ok {
		// Keep the runtime's world-up convention, including on rolled entities.
		up := matrix.Vec3Up()
		if matrix.Abs(f[1]) > .99999 {
			up = matrix.Vec3{0, 0, -1}
		}
		standard.SetPositionAndLookAtWithUp(pos, at, up)
		return
	}
	cam.SetPositionAndLookAt(pos, at)
}
