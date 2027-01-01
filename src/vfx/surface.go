package vfx

import (
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// MaxSurfaceTriangles bounds the baked triangle count per layer, including
// degenerate faces. Mesh indices and other vertex attributes aren't needed at
// runtime. Every three consecutive positions form one face.
const MaxSurfaceTriangles = 65536

type surfaceFace struct {
	start, ab, ac, normal matrix.Vec3
	probability           matrix.Float
	alias                 uint32
}

// One alias table per immutable layer plan keeps birth work constant even
// on large meshes. The normal is local to the layer, as is the velocity.
func compileSurface(vertices []matrix.Vec3) ([]surfaceFace, error) {
	if len(vertices) == 0 || len(vertices)%3 != 0 || len(vertices) > 3*MaxSurfaceTriangles {
		return nil, localization.Errorf("expected 1..%d triangles as triples of XYZ points", MaxSurfaceTriangles)
	}
	faces := make([]surfaceFace, 0, len(vertices)/3)
	// Accumulate weights in double precision to preserve small triangles on
	// meshes with very different face sizes. The factor 1/2 cancels out.
	weights := make([]float64, 0, cap(faces))
	var total float64
	for i := 0; i < len(vertices); i += 3 {
		a, b, c := vertices[i], vertices[i+1], vertices[i+2]
		ab, ac := b.Subtract(a), c.Subtract(a)
		n := ab.Cross(ac)
		if !validVector(a) || !validVector(ab) || !validVector(ac) || !validVector(n) {
			return nil, localization.Errorf("triangle %d needs finite vertices, edges and area", i/3)
		}
		// Avoid squaring very small or large cross products.
		scale := max(matrix.Abs(n[0]), matrix.Abs(n[1]), matrix.Abs(n[2]))
		if scale == 0 {
			continue
		}
		n = n.Shrink(scale)
		length := n.Length()
		weight := float64(scale) * float64(length)
		weights = append(weights, weight)
		total += weight
		faces = append(faces, surfaceFace{start: a, ab: ab, ac: ac, normal: n.Shrink(length), probability: 1})
	}
	if len(faces) == 0 || matrix.IsInf(total, 0) {
		return nil, localization.Errorf("surface needs a finite, positive area")
	}

	// Each bucket holds 1/N of the total area. Pair an underfilled bucket
	// with an overfilled one and give the latter its unused probability.
	small := make([]int, 0, len(faces))
	large := make([]int, 0, len(faces))
	for i := range weights {
		weights[i] *= float64(len(faces)) / total
		if weights[i] < 1 {
			small = append(small, i)
		} else {
			large = append(large, i)
		}
	}
	for len(small) != 0 && len(large) != 0 {
		i, j := small[len(small)-1], large[len(large)-1]
		small = small[:len(small)-1]
		faces[i].probability = matrix.Float(weights[i])
		faces[i].alias = uint32(j)
		weights[j] -= 1 - weights[i]
		if weights[j] < 1 {
			large = large[:len(large)-1]
			small = append(small, j)
		}
	}
	return faces, nil
}

func (s *stream) sampleSurface(faces []surfaceFace) (matrix.Vec3, matrix.Vec3) {
	// Use independent high and low words for the bucket and alias coin.
	r := s.rng.Uint64()
	i := (r >> 32) * uint64(len(faces)) >> 32
	f := &faces[i]
	if matrix.Float(uint32(r)>>8)*(1.0/(1<<24)) >= f.probability {
		f = &faces[f.alias]
	}
	// Reflect a uniform square across its diagonal for uniform barycentrics.
	u, v := s.random(), s.random()
	if u+v > 1 {
		u, v = 1-u, 1-v
	}
	return f.start.Add(f.ab.Scale(u)).Add(f.ac.Scale(v)), f.normal
}

func (s *stream) sampleBox(radius matrix.Float) (matrix.Vec3, matrix.Vec3) {
	face := int(s.random() * 6)
	axis := face / 2
	var normal, point matrix.Vec3
	normal[axis] = matrix.Float(2*(face%2) - 1)
	point[axis] = normal[axis] * radius
	point[(axis+1)%3] = (2*s.random() - 1) * radius
	point[(axis+2)%3] = (2*s.random() - 1) * radius
	return point, normal
}
