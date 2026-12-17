package rendering

import (
	"slices"

	"kaijuengine.com/matrix"
)

type deformMotionSample struct {
	points   []matrix.Vec3
	topology uint32
	offset   int // one-based offset in the previous-position upload, zero for unchanged
	fresh    bool
}

type deformMotionPoses struct {
	meshes map[*Mesh]deformMotionSample
	points []matrix.Vec3
}

// Each view may submit at a different cadence. Only submitted samples can
// describe the image being reprojected. Instances share local positions.
type deformMotionFrame struct {
	previous, pending deformMotionPoses
	upload            [][]matrix.Vec3
	count             int
}

func (m *deformMotionFrame) reset() {
	clear(m.pending.meshes)
	m.pending.points = m.pending.points[:0]
	clear(m.upload)
	m.upload = m.upload[:0]
	m.count = 0
}

func (m *deformMotionFrame) capture(mesh *Mesh, hasHistory bool) deformMotionSample {
	if len(mesh.deformPositions) == 0 {
		return deformMotionSample{}
	}
	p := &m.pending
	if sample, ok := p.meshes[mesh]; ok {
		return sample
	}
	if p.meshes == nil {
		p.meshes = make(map[*Mesh]deformMotionSample)
	}
	start := len(p.points)
	p.points = append(p.points, mesh.deformPositions...)
	s := deformMotionSample{points: p.points[start:], topology: mesh.topologyRevision}
	if hasHistory {
		prev := m.previous.meshes[mesh]
		if prev.topology != s.topology || len(prev.points) != len(s.points) {
			// Includes the first upload after a previously static mesh bends.
			s.fresh = true
		} else if !slices.Equal(prev.points, s.points) {
			s.offset = m.count + 1
			m.upload = append(m.upload, prev.points)
			m.count += len(prev.points)
		}
	}
	p.meshes[mesh] = s
	return s
}
