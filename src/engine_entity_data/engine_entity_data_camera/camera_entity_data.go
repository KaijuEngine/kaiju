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
	"kaijuengine.com/rendering/textures"
)

var bindingKey = ""

type CameraType int

const (
	CameraTypePerspective CameraType = iota
	CameraTypeOrthographic
	CameraTypeTurntable
)

func init() {
	engine.RegisterEntityData(CameraEntityData{})
}

func BindingKey() string {
	if bindingKey == "" {
		bindingKey = pod.QualifiedNameForLayout(CameraEntityData{})
	}
	return bindingKey
}

type CameraEntityData struct {
	PixelPerfect    bool       `tip:"Use the project pixel grid for this orthographic camera. Overrides Width, Height and FitViewport."`
	ReferenceWidth  int        `default:"320" tip:"Width of the reference view in art pixels."`
	ReferenceHeight int        `default:"180" tip:"Height of the reference view in art pixels."`
	PixelFraming    string     `default:"fixed" options:"fixed,expand" tip:"Center a fixed view with bars or show extra complete rows and columns."`
	PixelSnapping   string     `default:"reference" options:"reference,screen" tip:"Align sprites to reference pixels or individual screen pixels."`
	Width           float32    `default:"0" tip:"Set projection width. With Height this sets perspective aspect or orthographic world width. Zero uses the viewport width."`
	Height          float32    `default:"0" tip:"Set projection height. With Width this sets perspective aspect or orthographic world height. Zero uses the viewport height."`
	FOV             float32    `clamp:"60,45,120" tip:"Set the perspective field of view in degrees. Higher angles fit more of the scene in view."` //default,min,max
	NearPlane       float32    `default:"0.01" tip:"Clip geometry closer to the camera than this distance. Raising it improves depth precision."`
	FarPlane        float32    `default:"500.0" tip:"Clip geometry beyond this distance from the camera."`
	Type            CameraType `tip:"Choose perspective projection, a turntable camera or orthographic projection with no distance scaling."`
	IsMainCamera    bool       `tip:"Make this the primary game camera when the component initializes."`
	FitViewport     bool       `tip:"Expand the orthographic view to preserve the authored framing when the viewport aspect ratio changes."`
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
		ReferenceWidth: 320, ReferenceHeight: 180, PixelFraming: "fixed", PixelSnapping: "reference",
		FOV:          60,
		NearPlane:    0.01,
		FarPlane:     500,
		IsMainCamera: false,
	}
}

func (c CameraEntityData) Init(e *engine.Entity, host *engine.Host) {
	cm := &CameraModule{}
	e.AddNamedData("CameraModule", cm)
	cm.entity = e
	cm.host = host
	cm.settings = c
	vw, vh := cm.viewport()
	cm.camera = c.NewCameraForPPU(&e.Transform, vw, vh, host.PixelsPerUnit())
	cm.updateId = host.Updater.AddUpdate(cm.update)
	cm.entity.OnDestroy.Add(func() { host.Updater.RemoveUpdate(&cm.updateId) })
	if c.IsMainCamera {
		cm.SetAsActive()
	}
}

func (c *CameraModule) viewport() (float32, float32) {
	if w := c.host.Window; w != nil {
		return max(1, float32(w.GameWidth())), max(1, float32(w.GameHeight()))
	}
	return max(1, c.settings.Width), max(1, c.settings.Height)
}

func (c *CameraModule) SetAsActive() {
	c.host.Cameras.Primary.ChangeCamera(c.camera)
}

func (c *CameraModule) update(deltaTime float64) {
	p := &c.host.Cameras.Primary
	if !c.entity.IsActive() || !p.Equal(c.camera) {
		return
	}
	if c.settings.PixelPerfect && c.settings.Type == CameraTypeOrthographic {
		vw, vh := c.viewport()
		c.camera.(*cameras.StandardCamera).SetPixelLayout(c.settings.layout(vw, vh, c.host.PixelsPerUnit()))
	} else if c.settings.Type == CameraTypeOrthographic && c.settings.FitViewport {
		w, h := c.settings.ProjectionSize(c.viewport())
		if w != c.camera.Width() || h != c.camera.Height() {
			c.camera.SetProperties(c.settings.FOV, c.settings.NearPlane, c.settings.FarPlane, w, h)
		}
	}
	applyPose(c.camera, &c.entity.Transform)
}

// ProjectionSize resolves authored world extents against a game window or preview.
func (c CameraEntityData) ProjectionSize(vw, vh float32) (float32, float32) {
	vw, vh = max(vw, 1), max(vh, 1)
	w, h := c.Width, c.Height
	if c.Type == CameraTypeOrthographic && c.FitViewport && (w > 0 || h > 0) {
		h = max(h, w*vh/vw)
		return h * vw / vh, h
	}
	if w <= 0 {
		w = vw
	}
	if h <= 0 {
		h = vh
	}
	return w, h
}

// NewPreviewCamera frames the authored camera for a requested output shape.
// A fixed orthographic view keeps its long edge when rotating a preview. An
// explicit single axis stays fixed. FitViewport keeps both authored minima.
// Only the preview copy changes, leaving the runtime camera and Stage intact.
func (c CameraEntityData) NewPreviewCamera(t *matrix.Transform, vw, vh float32) cameras.Camera {
	return c.NewPreviewCameraForPPU(t, vw, vh, textures.DefaultPixelsPerUnit)
}

func (c CameraEntityData) NewPreviewCameraForPPU(t *matrix.Transform, vw, vh, ppu float32) cameras.Camera {
	if c.PixelPerfect && c.Type == CameraTypeOrthographic {
		return c.NewCameraForPPU(t, vw, vh, ppu)
	}
	vw, vh = max(1, vw), max(1, vh)
	if c.Type != CameraTypeOrthographic {
		// Perspective and turntable cameras keep their vertical field of view.
		c.Width, c.Height = vw, vh
	} else if !c.FitViewport {
		switch {
		case c.Width > 0 && c.Height > 0:
			extent := max(c.Width, c.Height)
			if vw >= vh {
				c.Width, c.Height = extent, extent*vh/vw
			} else {
				c.Width, c.Height = extent*vw/vh, extent
			}
		case c.Width > 0:
			c.Height = c.Width * vh / vw
		case c.Height > 0:
			c.Width = c.Height * vw / vh
		}
	}
	return c.NewCamera(t, vw, vh)
}

// NewCamera constructs a camera with the authored projection and world pose.
func (c CameraEntityData) NewCamera(t *matrix.Transform, vw, vh float32) cameras.Camera {
	return c.NewCameraForPPU(t, vw, vh, textures.DefaultPixelsPerUnit)
}

func (c CameraEntityData) layout(vw, vh, ppu float32) cameras.PixelLayout {
	w, h := c.ReferenceWidth, c.ReferenceHeight
	if w <= 0 {
		w = 320
	}
	if h <= 0 {
		h = 180
	}
	return cameras.FitPixels(max(1, int(vw)), max(1, int(vh)), w, h, ppu, c.PixelFraming == "expand", c.PixelSnapping == "screen")
}

func (c CameraEntityData) NewCameraForPPU(t *matrix.Transform, vw, vh, ppu float32) cameras.Camera {
	w, h := c.ProjectionSize(vw, vh)
	pos := t.WorldPosition()
	var cam cameras.Camera
	switch c.Type {
	case CameraTypeOrthographic:
		cam = cameras.NewStandardCameraOrthographic(w, h, vw, vh, pos)
	case CameraTypeTurntable:
		cam = cameras.ToTurntable(cameras.NewStandardCamera(w, h, vw, vh, pos))
	default:
		cam = cameras.NewStandardCamera(w, h, vw, vh, pos)
	}
	cam.SetProperties(c.FOV, c.NearPlane, c.FarPlane, w, h)
	if c.Type == CameraTypeOrthographic && c.PixelPerfect {
		cam.(*cameras.StandardCamera).SetPixelLayout(c.layout(vw, vh, ppu))
	}
	applyPose(cam, t)
	return cam
}

func applyPose(cam cameras.Camera, t *matrix.Transform) {
	pos := t.WorldPosition()
	f := t.WorldMatrix().ViewForward()
	if f.Length() <= matrix.FloatSmallestNonzero {
		f = matrix.Vec3ViewForward()
	}
	f = f.Normal()
	at := pos.Add(f)
	if standard, ok := cam.(*cameras.StandardCamera); ok {
		// Keep the runtime's world-up convention, including on rolled entities.
		up := matrix.Vec3Up()
		if matrix.Abs(f[1]) > .99999 {
			up = matrix.Vec3{0, 0, -1}
		}
		standard.SetPositionAndLookAtWithUp(pos, at, up)
		if grid := standard.PixelLayout(); grid.Active() {
			right, vertical := standard.Right(), standard.Up()
			ppu := matrix.Float(grid.PPU)
			snap := func(axis matrix.Vec3) matrix.Vec3 {
				n := pos.Dot(axis) * ppu
				return axis.Scale((matrix.Round(n) - n) / ppu)
			}
			offset := snap(right).Add(snap(vertical))
			standard.SetPositionAndLookAtWithUp(pos.Add(offset), at.Add(offset), up)
		}
		return
	}
	cam.SetPositionAndLookAt(pos, at)
}
