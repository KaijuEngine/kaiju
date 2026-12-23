// Copyright (c) 2015-present Brent Farris. MIT License.

package incident

import (
	"errors"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

// AdaptiveLevels chooses fixed lattice intervals by triangle area in world
// square metres. The largest requested level wins across a connected chart.
// The resulting plan must fit the production trial's 32-direction ray cap.
func AdaptiveLevels(faces []Triangle) ([]uint8, error) {
	if len(faces) == 0 || len(faces) > 4096 {
		return nil, errors.New("incident: adaptive lattice needs 1 to 4096 faces")
	}
	center, err := sceneCenter(faces)
	if err != nil {
		return nil, err
	}
	levels := make([]uint8, len(faces))
	normals := make([]matrix.Vec3, len(faces))
	parent := make([]int, len(faces))
	for i, face := range faces {
		// Match the exact rebasing and normalization used by NewSampledLevels
		// for connectivity. Area uses the original world-space edge lengths.
		a, b, c := face.P[0], face.P[1], face.P[2]
		area := b.Subtract(a).Cross(c.Subtract(a)).Length() * .5
		a, b, c = a.Subtract(center), b.Subtract(center), c.Subtract(center)
		normals[i] = b.Subtract(a).Cross(c.Subtract(a))
		if normals[i].LengthSquared() < 1e-20 || !(area > 0) {
			return nil, errors.New("incident: degenerate adaptive face")
		}
		normals[i].Normalize()
		parent[i] = i
		switch {
		case area < .25:
			levels[i] = 2
		case area < 2:
			levels[i] = 4
		case area > 12:
			levels[i] = 13
		default:
			levels[i] = 6
		}
	}
	root := func(i int) int {
		for i != parent[i] {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, e := range coplanarEdges(faces, func(i int) matrix.Vec3 { return normals[i] }) {
		a, b := root(e.a/3), root(e.b/3)
		parent[b] = a
		levels[a] = max(levels[a], levels[b])
	}
	sites := 0
	for i := range levels {
		levels[i] = levels[root(i)]
		sites += gi.Stride(int(levels[i]))
	}
	if sites > (1<<20)/32 {
		return nil, errors.New("incident: adaptive lattice exceeds 1048576 visibility rays")
	}
	return levels, nil
}
