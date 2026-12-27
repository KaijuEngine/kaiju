// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"syscall/js"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// An atlas belongs to the planner whose tiles it contains. Views can be
// rendered to differently sized targets and interleaved in the same encoder.
type webLocalShadows struct {
	views         map[*localShadowAtlas]*webLocalAtlas
	clearPipeline js.Value
	faces         []webLocalFace
}

type webLocalAtlas struct {
	depth *webTexture
	used  bool
}

type webLocalFace struct {
	x, y, size int
	frustum    geometry.Frustum
	push       webRange
}

func (f *webLocalFace) selectTile(encoder js.Value) {
	encoder.Call("setViewport", f.x, f.y, f.size, f.size, 0, 1)
	encoder.Call("setScissorRect", f.x, f.y, f.size, f.size)
}

func (s *webLocalShadows) begin() {
	for planner, a := range s.views {
		if !a.used {
			planner.invalidate()
			a.depth.Close()
			delete(s.views, planner)
		}
		a.used = false
	}
}

func (s *webLocalShadows) close() {
	for planner, a := range s.views {
		planner.invalidate()
		a.depth.Close()
	}
	clear(s.views)
}

func (s *webLocalShadows) prepare(b *webGPU, state *globalUniformBufferSet, view RenderViewFrame,
	casters *RenderPassGroup, u *GlobalShaderData, globals webRange) (*webTexture, error) {
	planner := &state.localShadows
	if casters == nil || len(state.localGrid.Sources) == 0 {
		planner.clear(view.Key())
		return nil, nil
	}
	eye := matrix.Vec3{u.CameraPosition[0], u.CameraPosition[1], u.CameraPosition[2]}
	jobs := planner.prepare(&state.localGrid, state.localSources, eye, planner.damage(view, casters))
	if planner.stats.Faces == 0 {
		return nil, nil
	}
	if s.views == nil {
		s.views = make(map[*localShadowAtlas]*webLocalAtlas)
	}
	a := s.views[planner]
	if a == nil {
		a = &webLocalAtlas{depth: b.texture(localShadowAtlasSize, localShadowAtlasSize, 1, "depth32float", 4)}
		s.views[planner] = a
	}
	a.used = true
	if len(jobs) != 0 {
		if err := s.draw(b, view, casters, globals, a.depth, jobs); err != nil {
			planner.invalidate()
			return nil, err
		}
	}
	return a.depth, nil
}

// A depth load and scissored clears preserve cached neighbors. The matrix is
// passed as a per-face uniform so masked and skinned materials use the same
// shadow entry points as the directional pass.
func (s *webLocalShadows) draw(b *webGPU, view RenderViewFrame, casters *RenderPassGroup,
	globals webRange, depth *webTexture, jobs []localShadowDraw) error {
	if !s.clearPipeline.Truthy() {
		module := b.device.Call("createShaderModule", webDict{"label": "clear local shadow tile", "code": webClearShadowTile})
		s.clearPipeline = b.device.Call("createRenderPipeline", webDict{
			"layout":       "auto",
			"vertex":       webDict{"module": module, "entryPoint": "vsMain"},
			"depthStencil": webDict{"format": depth.format, "depthWriteEnabled": true, "depthCompare": "always"},
		})
	}
	encoder := b.encoder.Call("beginRenderPass", webDict{
		"colorAttachments":       []any{},
		"depthStencilAttachment": webDict{"view": depth.view, "depthLoadOp": "load", "depthStoreOp": "store"},
	})
	defer encoder.Call("end")
	encoder.Call("setPipeline", s.clearPipeline)
	s.faces = s.faces[:0]
	var push [128]byte
	for i := range jobs {
		job := &jobs[i]
		face := webLocalFace{x: job.X, y: job.Y, size: job.Size}
		face.frustum.ExtractPlanes(job.Matrix)
		binary.LittleEndian.PutUint32(push[:], ^job.Offset)
		projection := packMat4(job.Matrix)
		copy(push[16:], webBytes(projection[:]))
		face.push = b.upload(push[:])
		face.selectTile(encoder)
		encoder.Call("draw", 3)
		s.faces = append(s.faces, face)
	}
	p := webPass{b: b, encoder: encoder, globals: globals, cascade: 0, format: depth.format, depth: depth, localFaces: s.faces}
	return p.groups(casters, view)
}

const webClearShadowTile = `
@vertex fn vsMain(@builtin(vertex_index) i:u32)->@builtin(position) vec4f {
    let corner=vec2f(f32(i&1u),f32(i>>1u));
    return vec4f(corner*4.0-1.0,1.0,1.0);
}`
