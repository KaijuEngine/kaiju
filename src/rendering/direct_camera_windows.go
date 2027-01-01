//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/lighting"
)

type directCameraKey struct {
	stack         lighting.CameraStack
	width, height int
	request       postRequest
	revision      uint64
	accumulate    bool
	display       bool
}

type directCamera struct {
	steps                [lighting.MaxCameraPasses + 1]d3d12.CameraPush
	packed               []byte
	key                  directCameraKey
	chain                *d3d12.CameraChain
	slot                 int
	last                 float32
	used, valid, history bool
	window               cameraWindow
	previous             matrix.Mat4
	sun                  matrix.Vec3
	phase                uint32
}

func (b *direct3D) resetCameras() {
	for view, c := range b.cameras {
		if !c.used {
			c.chain.Close()
			delete(b.cameras, view)
		}
		c.used = false
	}
}

func (b *direct3D) prepareCamera(device *GPUDevice, state *globalUniformBufferSet, request postRequest, display bool) (*directCamera, error) {
	plan := &state.camera
	width, height := b.WorldSize()
	key := directCameraKey{stack: plan.active, width: width, height: height, request: request, revision: device.cameraRevision.Load()}
	key.accumulate = plan.accumulate
	key.display = display
	if b.cameras == nil {
		b.cameras = make(map[*globalUniformBufferSet]*directCamera)
	}
	if old := b.cameras[state]; old != nil {
		if old.used {
			return nil, errors.New("D3D12 duplicate camera resolve for view")
		}
		if old.key == key {
			return old, nil
		}
		old.chain.Close()
		delete(b.cameras, state)
	}
	c := &directCamera{key: key}
	var codes [][]byte
	if display {
		codes = make([][]byte, plan.count+1)
		for i, pass := range plan.active[:plan.count] {
			if pass.Effect != lighting.CameraGraph {
				continue
			}
			db := device.Painter.caches.AssetDatabase()
			program := pass.Preview
			if program == nil {
				data, err := db.Read(pass.Asset)
				if err != nil {
					return nil, err
				}
				program, err = ReadCameraProgram(data)
				if err != nil {
					return nil, err
				}
			} else if err := ValidateCameraProgram(program); err != nil {
				return nil, err
			}
			code, err := loadComputeDXIL(db, program.Code)
			if err != nil {
				return nil, fmt.Errorf("camera effect %s: %w", pass.Asset, err)
			}
			codes[i+1] = code
			c.history = c.history || program.History
		}
	}
	var err error
	c.chain, err = b.NewCameraChain(request.meter, request.bloom, request.shafts, c.history, plan.accumulate, codes)
	if err != nil {
		return nil, err
	}
	b.cameras[state] = c
	return c, nil
}

// The shared camera planner assigns ping-pong and history slots. Only the
// combine draw sees postLens.w, so subsequent UI draws keep the original UBO.
func (b *direct3D) endWorld(device *GPUDevice, state *globalUniformBufferSet, shadows [MaxCascades]*d3d12.Texture) error {
	request := state.request
	plan := &state.camera
	u := *(*GlobalShaderData)(state.mapped[0])
	// Match the native camera scratch limit independently of Vulkan caps.
	plan.accumulate = u.SceneSky[3] > 0 && u.SkyTint[3] <= 0 && u.SceneIndirect[3] >= 0 && plan.canAccumulate(state.temporal, 1<<30)
	still := plan.accumulate && state.temporal.stationary() && b.MotionFlags()&4 == 0
	mixed := plan.accumulate && state.temporal.mixedMotion() && b.MotionFlags()&4 == 0
	raw := still && !state.temporal.upscaling()
	if err := b.resolveHistory(state.temporal, raw || mixed); err != nil {
		return errors.Join(err, b.EndWorld(b.globals))
	}
	if u.SkyTint[3] > 0 {
		b.markPass("combine")
		return b.EndWorld(b.globals)
	}
	air := &state.lights.atmosphere
	request.shafts = request.shafts && air.active && u.Atmosphere.Controls[0] > 0 && u.Atmosphere.Controls[1] > 0 && u.SceneSunRadiance[3] > 0 && u.CascadeCount > 0
	if request.shafts {
		for i := range shadows {
			shadows[i] = shadows[min(i, int(u.CascadeCount)-1)]
			request.shafts = request.shafts && shadows[i] != nil
		}
	}
	// Use the same FP16 display resolve with and without temporal filtering.
	// Switching between direct and quantized output shifts flat colors by a
	// display step even when all eight samples have identical radiance.
	display := u.SceneSky[3] > 0 && u.SceneIndirect[3] >= 0
	if inlineDisplayResolve && plan.count == 0 && !plan.accumulate {
		// The combine shader can apply tone mapping and bloom directly when
		// no subsequent camera pass or temporal history needs the FP16 image.
		display = false
	}
	if !display && !request.meter && !request.bloom && !request.shafts {
		b.markPass("combine")
		return b.EndWorld(b.globals)
	}
	c, err := b.prepareCamera(device, state, request, display)
	if err != nil {
		return errors.Join(err, b.EndWorld(b.globals))
	}
	c.used = true
	width, height := b.WorldSize()
	u.ScreenSize = matrix.Vec2{matrix.Float(width), matrix.Float(height)}
	delta := matrix.Float(u.Time - c.last)
	valid := c.valid && delta >= 0
	c.valid = false
	frame := d3d12.CameraFrame{Chain: c.chain, Slot: c.slot, Threshold: float32(u.Post.Lens[1]), Blend: 1}
	u.Post.Runtime[2] = 0
	if request.shafts {
		frame.Shadows = shadows
		// Mirror the reprojection validity and phase sequence of recordShafts.
		var params shaftGPU
		if valid && c.sun.Dot(air.sky.SunDirection) > .999 {
			params.push.valid = 1
		} else {
			c.phase = 0
		}
		params.push.previous, params.push.phase = c.previous, c.phase
		shaftPushLayout.pack(unsafe.Pointer(&frame.Shafts), unsafe.Pointer(&params.push))
		c.phase = (c.phase + 1) % 16
		c.sun = air.sky.SunDirection
		c.previous = matrix.Mat4Multiply(u.View, u.Projection)
		u.Post.Runtime[2] = matrix.Float(2 * ((width + 3) / 4) * ((height + 3) / 4))
		u.Post.Runtime[3] = 1
	}
	if request.meter {
		u.Post.Runtime[0] = max(1, matrix.Abs(u.Post.Runtime[0]))
		if valid {
			frame.Blend = float32(matrix.Clamp(3*delta, 0, 1))
		}
	}
	if request.bloom {
		u.Post.Runtime[1] = max(1, matrix.Abs(u.Post.Runtime[1]))
	}
	if display {
		final := plan.route(uint32(width*height), c.history, valid, c.slot, delta)
		if mixed {
			frame.Temporal = b.histories[state.temporal]
			frame.TemporalSlot = state.temporal.dst
		}
		offset := uint32(plan.imageCount(c.history) * width * height)
		outlines := c.window.advance(&plan.steps[0], offset, valid, still, mixed, state.temporal.upscaling())
		u.Post.Lens[3] = matrix.Float(final+1) + matrix.Float(outlines)/16
		frame.Steps = c.steps[:plan.count+1]
		for i := range frame.Steps {
			cameraPushLayout.pack(unsafe.Pointer(&frame.Steps[i]), unsafe.Pointer(&plan.steps[i]))
		}
	}
	if c.packed == nil {
		c.packed = make([]byte, viewportUniformLayout.size)
	}
	packed := c.packed
	viewport := viewportShaderData{GlobalShaderData: u, display: (*viewportShaderData)(state.mapped[0]).display}
	viewportUniformLayout.pack(unsafe.Pointer(&packed[0]), unsafe.Pointer(&viewport))
	if b.timing != nil {
		b.markPass("camera passes")
		frame.MarkPass = b.markPass
	}
	if err := b.EndWorldCamera(packed, &frame); err != nil {
		return err
	}
	c.valid, c.last, c.slot = true, u.Time, c.slot^1
	return nil
}
