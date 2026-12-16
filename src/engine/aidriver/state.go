/******************************************************************************/
/* state.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package aidriver

import (
	"encoding/json"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

// PlaytestState is an opt-in, read-only snapshot for Lua test assertions.
// Marshal on the host thread so the driver never retains game-owned maps.
func gameplaySnapshot(game any) json.RawMessage {
	if source, ok := game.(interface{ PlaytestState() map[string]any }); ok {
		b, err := json.Marshal(source.PlaytestState())
		if err == nil && len(b) <= 65536 {
			return b
		}
	}
	return nil
}

type sizeXY struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type scaleXY struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// stateResponse is the game.state result. It is the contract anchor that
// lets a client translate screenshot pixels into the logical points the engine
// expects: window is logical size, framebuffer is the screenshot's pixel size,
// and scale is framebuffer/window per axis (2.0 on a Retina display).
type stateResponse struct {
	Gameplay        json.RawMessage  `json:"gameplay,omitempty"`
	Camera          *cameraState     `json:"camera,omitempty"`
	Simulation      simulationStatus `json:"simulation"`
	Runtime         float64          `json:"runtime"`
	Physics         bool             `json:"physics"`
	Frame           uint64           `json:"frame"`
	Focused         bool             `json:"focused"`
	Window          sizeXY           `json:"window"`
	Framebuffer     sizeXY           `json:"framebuffer"`
	Scale           scaleXY          `json:"scale"`
	CoordinateSpace string           `json:"coordinate_space"`
}

// Include the actual projection so clients can reproduce Go-driven zoom and FOV.
type cameraState struct {
	Position     matrix.Vec3 `json:"position"`
	LookAt       matrix.Vec3 `json:"lookAt"`
	Up           matrix.Vec3 `json:"up"`
	Width        float32     `json:"width"`
	Height       float32     `json:"height"`
	Near         float32     `json:"near"`
	Far          float32     `json:"far"`
	Orthographic bool        `json:"orthographic"`
	Projection   matrix.Mat4 `json:"projection"`
}

func describeCamera(cam cameras.Camera) *cameraState {
	if cam == nil {
		return nil
	}
	return &cameraState{cam.Position(), cam.LookAt(), cam.Up(), cam.Width(), cam.Height(), cam.NearPlane(), cam.FarPlane(), cam.IsOrthographic(), cam.Projection()}
}

func computeScale(winW, winH, fbW, fbH int) scaleXY {
	sx, sy := float32(1), float32(1)
	if winW > 0 {
		sx = float32(fbW) / float32(winW)
	}
	if winH > 0 {
		sy = float32(fbH) / float32(winH)
	}
	return scaleXY{X: sx, Y: sy}
}

// stateCommand reads window/framebuffer/focus state on the game-loop thread.
type stateCommand struct {
	reply chan stateResponse
}

func (c *stateCommand) apply(d *driver) {
	winW := d.host.Window.Width()
	winH := d.host.Window.Height()
	fbW, fbH := d.framebufferSize(winW, winH)
	c.reply <- stateResponse{
		Gameplay:        gameplaySnapshot(d.host.Game()),
		Camera:          describeCamera(d.host.PrimaryCamera()),
		Simulation:      simulationState(d.host),
		Runtime:         d.host.Runtime(),
		Physics:         d.host.Physics().IsActive(),
		Frame:           d.host.Frame(),
		Focused:         d.focused,
		Window:          sizeXY{Width: winW, Height: winH},
		Framebuffer:     sizeXY{Width: fbW, Height: fbH},
		Scale:           computeScale(winW, winH, fbW, fbH),
		CoordinateSpace: spaceFramebuffer,
	}
}
