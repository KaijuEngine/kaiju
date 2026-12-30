package rendering

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

// Keep the far plane finite and distinct from infinity in the editor's
// float32 perspective projection with a 0.01 near plane.
const DefaultViewportDistance float32 = 10_000

func ValidViewportDistance(distance float32) bool {
	return distance >= 1 && distance <= DefaultViewportDistance
}

// ViewportDisplay describes working aids on one editing view. It is never
// part of a stage or the game's authored lighting configuration.
type ViewportDisplay struct {
	ViewDistance float32             `json:"viewDistance"`
	Grid         ViewportGrid        `json:"grid"`
	Markers      ViewportMarkers     `json:"markers"`
	Environment  ViewportEnvironment `json:"environment"`
	Helpers      bool                `json:"helpers"`
}

type ViewportMarkers struct {
	Enabled   bool    `json:"enabled"`
	Size      float32 `json:"size"` // logical pixels
	Occlusion string  `json:"occlusion"`
	Lights    bool    `json:"lights"`
	Cameras   bool    `json:"cameras"`
	Effects   bool    `json:"effects"`
	Audio     bool    `json:"audio"`
}

type ViewportGrid struct {
	Visible        bool        `json:"visible"`
	Contrast       string      `json:"contrast"`
	Color          matrix.Vec3 `json:"color"`
	Opacity        float32     `json:"opacity"`
	Scale          string      `json:"scale"`
	Spacing        float32     `json:"spacing"`
	MajorDivisions int         `json:"majorDivisions"`
	Thickness      float32     `json:"thickness"`
	Axes           bool        `json:"axes"`
	AxisOpacity    float32     `json:"axisOpacity"`
}

type ViewportEnvironment struct {
	FullQuality   bool        `json:"fullQuality"`
	Background    string      `json:"background"`
	Color         matrix.Vec3 `json:"color"`
	Brightness    float32     `json:"brightness"`
	Fog           bool        `json:"fog"`
	Shafts        bool        `json:"shafts"`
	CameraEffects bool        `json:"cameraEffects"`
	CameraPasses  bool        `json:"cameraPasses"`
}

type GridPlane uint8

const (
	GridXZ GridPlane = iota + 1
	GridXY
	GridYZ
)

// DefaultViewportDisplay keeps Stage picking and overlays aligned with the
// scene. Full-screen camera passes can move pixels after projection.
func DefaultViewportDisplay() ViewportDisplay {
	d := AuthoredViewportDisplay()
	d.Environment.FullQuality = false
	d.Environment.CameraPasses = false
	return d
}

// AuthoredViewportDisplay leaves the lighting profile's camera stack intact.
func AuthoredViewportDisplay() ViewportDisplay {
	return ViewportDisplay{
		ViewDistance: DefaultViewportDistance,
		Helpers:      true,
		Markers: ViewportMarkers{
			Enabled: true, Size: 24, Occlusion: "ghost",
			Lights: true, Cameras: true, Effects: true, Audio: true,
		},
		Grid: ViewportGrid{
			Visible: true, Contrast: "auto", Color: matrix.Vec3{.65, .65, .65}, Opacity: .65,
			Scale: "adaptive", Spacing: 1, MajorDivisions: 10, Thickness: 1, Axes: true, AxisOpacity: .9,
		},
		Environment: ViewportEnvironment{
			FullQuality: true,
			Background:  "sky", Color: matrix.Vec3{.32, .32, .32}, Brightness: 1,
			Fog: true, Shafts: true, CameraEffects: true, CameraPasses: true,
		},
	}
}

func ViewportPreset(name string) (ViewportDisplay, error) {
	d := DefaultViewportDisplay()
	switch name {
	case "editing":
	case "production":
		d = AuthoredViewportDisplay()
		d.Helpers, d.Grid.Visible = false, false
	case "modeling":
		e := &d.Environment
		e.Background, e.Fog, e.Shafts, e.CameraEffects = "neutral", false, false, false
	default:
		return ViewportDisplay{}, fmt.Errorf("unknown viewport preset %q", name)
	}
	return d, nil
}

// Effective keeps Stage overrides available when the artist returns from Lighting.
func (d ViewportDisplay) Effective(lighting bool) ViewportDisplay {
	if lighting {
		d.Environment = AuthoredViewportDisplay().Environment
	}
	return d
}

func (m ViewportMarkers) Validate() error {
	if !(m.Size >= 12 && m.Size <= 96) {
		return errors.New("marker size must be in [12,96]")
	}
	switch m.Occlusion {
	case "ghost", "visible", "occluded":
		return nil
	default:
		return errors.New("marker occlusion must be ghost, visible or occluded")
	}
}

func (d ViewportDisplay) Validate() error {
	if !ValidViewportDistance(d.ViewDistance) {
		return fmt.Errorf("view distance must be in [1,%g]", DefaultViewportDistance)
	}
	g, e := d.Grid, d.Environment
	if err := d.Markers.Validate(); err != nil {
		return err
	}
	switch g.Contrast {
	case "auto", "light", "dark", "custom":
	default:
		return errors.New("grid contrast must be auto, light, dark or custom")
	}
	switch g.Scale {
	case "adaptive", "fixed", "snap":
	default:
		return errors.New("grid scale must be adaptive, fixed or snap")
	}
	switch e.Background {
	case "sky", "neutral", "custom", "hidden":
	default:
		return errors.New("background must be sky, neutral, custom or hidden")
	}
	if !(g.Opacity >= 0 && g.Opacity <= 1 && g.AxisOpacity >= 0 && g.AxisOpacity <= 1) {
		return errors.New("grid and axis opacity must be in [0,1]")
	}
	if !(g.Spacing > 0 && g.Spacing <= math.MaxFloat32) {
		return errors.New("grid spacing must be finite and positive")
	}
	if g.MajorDivisions < 2 || g.MajorDivisions > 100 {
		return errors.New("major divisions must be in [2,100]")
	}
	if !(g.Thickness >= .5 && g.Thickness <= 3) {
		return errors.New("grid thickness must be in [0.5,3]")
	}
	if !(e.Brightness >= 0 && e.Brightness <= 2) {
		return errors.New("sky brightness must be in [0,2]")
	}
	for i, c := range g.Color {
		if !(c >= 0 && c <= 1 && e.Color[i] >= 0 && e.Color[i] <= 1) {
			return errors.New("grid and background colors require RGB values in [0,1]")
		}
	}
	return nil
}

// Appended to the global uniform buffer only for viewport composition.
// All other shaders keep their original prefix and byte count.
type ViewportUniforms struct {
	Grid, Scale, Color, Background matrix.Vec4
}

type viewportShaderData struct {
	GlobalShaderData
	display ViewportUniforms
}

// In game builds the compiler eliminates the editor composition path.
func (o *RenderViewOptions) viewportDisplay() *viewportState {
	if build.Editor {
		return o.viewport
	}
	return nil
}

type viewportState struct {
	uniforms     ViewportUniforms
	environment  ViewportEnvironment
	hideHelpers  bool
	stageEditing bool
	reduced      bool
}

// SetViewportDisplay snapshots an immutable configuration. The render thread
// may still be processing the preceding display when this call returns.
func (v *RenderView) SetViewportDisplay(d ViewportDisplay, plane GridPlane, snap float32) error {
	return v.setViewportDisplay(d, plane, snap, false, false)
}

// SetStageViewportDisplay applies the interactive preview policy only to
// Stage panes. Captures and other tools using the same display stay authored.
func (v *RenderView) SetStageViewportDisplay(d ViewportDisplay, plane GridPlane, snap float32, slow bool) error {
	return v.setViewportDisplay(d, plane, snap, true, slow)
}

func (v *RenderView) setViewportDisplay(d ViewportDisplay, plane GridPlane, snap float32, stage, slow bool) error {
	if !build.Editor {
		return errors.New("viewport display requires an editor build")
	}
	if err := d.Validate(); err != nil {
		return err
	}
	if plane < GridXZ || plane > GridYZ {
		return errors.New("unknown viewport grid plane")
	}
	next := viewportState{environment: d.Environment, hideHelpers: !d.Helpers}
	next.stageEditing = stage && !d.Environment.FullQuality
	next.reduced = next.stageEditing && slow && !d.Environment.CameraPasses
	g, u := d.Grid, &next.uniforms
	if g.Visible {
		u.Grid = matrix.NewVec4(matrix.Float(plane), g.Opacity, g.Thickness, 0)
		if g.Axes {
			u.Grid[3] = matrix.Float(g.AxisOpacity)
		}
	}
	u.Scale[1] = matrix.Float(g.MajorDivisions)
	switch g.Scale {
	case "fixed":
		u.Scale[0] = matrix.Float(g.Spacing)
	case "snap":
		u.Scale[0] = matrix.Float(g.Spacing)
		if snap > 0 && snap <= math.MaxFloat32 {
			u.Scale[0] = matrix.Float(snap)
		}
	}
	switch g.Contrast {
	case "light":
		u.Scale[2] = 1
	case "dark":
		u.Scale[2] = 2
	case "custom":
		u.Scale[2] = 3
	}
	if next.hideHelpers {
		u.Scale[3] = 1
	}
	u.Color = g.Color.AsVec4WithW(0)
	switch e := d.Environment; e.Background {
	case "sky":
		u.Background = matrix.NewVec4(.32, .32, .32, e.Brightness)
	case "neutral":
		u.Background = matrix.Vec4{.32, .32, .32, -1}
	case "custom":
		u.Background = e.Color.AsVec4WithW(-1)
	case "hidden":
		u.Background[3] = -1
	}
	v.mutex.Lock()
	if prev := v.options.viewport; prev == nil || *prev != next {
		v.options.viewport = new(next)
	}
	v.mutex.Unlock()
	return nil
}

func (v *RenderView) ClearViewportDisplay() {
	v.mutex.Lock()
	v.options.viewport = nil
	v.mutex.Unlock()
}

func (s *viewportState) apply(u *GlobalShaderData, r *postRequest) {
	e := s.environment
	if !e.Fog {
		u.SceneSun[3] = 0
		u.Atmosphere.Fog[0] = 0
		u.Atmosphere.Controls[2] = 0
	}
	if !e.Shafts {
		r.shafts = false
	}
	if !e.CameraEffects {
		r.meter, r.bloom = false, false
		u.Post = postUniforms{}
	}
}
