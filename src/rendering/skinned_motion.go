package rendering

import (
	"encoding/binary"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
)

type skinnedMotionDraw struct {
	mesh              *Mesh
	current, previous []matrix.Mat4
	fresh             bool
	unskinned         bool
	positionOffset    int
}

// Reuse one contiguous palette store per submission instead of allocating
// separate slices for each visible character. The map survives compaction.
type skinnedMotionPoses struct {
	poses  map[rigidMotionKey][]matrix.Mat4
	joints []matrix.Mat4
}

type skinnedMotionFrame struct {
	previous, pending skinnedMotionPoses
	draws             []skinnedMotionDraw
}

func (m *skinnedMotionFrame) reset() {
	clear(m.pending.poses)
	m.pending.joints = m.pending.joints[:0]
	clear(m.draws)
	m.draws = m.draws[:0]
}

func (m *skinnedMotionFrame) hasChanges() bool {
	return len(m.draws) != 0 || len(m.previous.poses) != len(m.pending.poses)
}

// A deforming mesh without bones uses one model matrix in each palette.
func (m *skinnedMotionFrame) addDeformedModel(mesh *Mesh, current, previous matrix.Mat4, offset int) {
	start := len(m.pending.joints)
	m.pending.joints = append(m.pending.joints, current, previous)
	pair := m.pending.joints[start:]
	m.draws = append(m.draws, skinnedMotionDraw{mesh: mesh, current: pair[:1], previous: pair[1:], unskinned: true, positionOffset: offset})
}

// Both stock and programmable motion read the compact table used by
// skinMatrix in kaiju.glsl. Never sample live bones on the render thread.
func motionPalettes(state *DrawInstanceViewState) []byte {
	n := state.visibleCount
	if len(state.frameData.bound) <= jointBinding {
		return nil
	}
	data := state.frameData.bound[jointBinding]
	if n > len(data)/jointHeaderSize {
		return nil
	}
	// packJointBuffer writes consecutive palettes with offsets in vec4s.
	// Validate before publishing any part of a truncated or invalid group.
	at := n * jointHeaderSize
	for i := range n {
		header := data[i*jointHeaderSize:]
		count := binary.NativeEndian.Uint32(header[4:])
		if count == 0 {
			continue
		}
		if binary.NativeEndian.Uint32(header) != uint32(at/jointHeaderSize) ||
			uint64(count) > uint64((len(data)-at)/mat4Size) {
			return nil
		}
		at += int(count) * mat4Size
	}
	return data[:at]
}

func (m *skinnedMotionFrame) capture(mesh *Mesh, state *DrawInstanceViewState, hasHistory bool, deform deformMotionSample) {
	n := state.visibleCount
	data := motionPalettes(state)
	if data == nil {
		return
	}
	if m.pending.poses == nil {
		m.pending.poses = make(map[rigidMotionKey][]matrix.Mat4, n)
	}
	payload := data[n*jointHeaderSize:]
	joints := unsafe.Slice((*matrix.Mat4)(unsafe.Pointer(unsafe.SliceData(payload))), len(payload)/mat4Size)
	start := len(m.pending.joints)
	m.pending.joints = append(m.pending.joints, joints...)
	for i, instance := range state.visible[:n] {
		count := int(binary.NativeEndian.Uint32(data[i*jointHeaderSize+4:]))
		key := rigidMotionKey{instance.Base(), mesh, mesh.topologyRevision}
		current := m.pending.joints[start : start+count]
		start += count
		m.pending.poses[key] = current
		if !hasHistory {
			continue
		}
		prev, ok := m.previous.poses[key]
		if !ok || len(prev) != count || deform.fresh {
			// A newly bound or resized skeleton has no matching prior pose.
			m.draws = append(m.draws, skinnedMotionDraw{mesh: mesh, current: current, fresh: true})
		} else if deform.offset != 0 || !slices.Equal(prev, current) {
			m.draws = append(m.draws, skinnedMotionDraw{mesh: mesh, current: current, previous: prev, positionOffset: deform.offset})
		}
	}
}
