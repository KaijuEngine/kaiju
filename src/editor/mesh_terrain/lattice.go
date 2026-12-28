package mesh_terrain

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// LatticeResolution uses X-fastest offsets. A legacy 2x2x2 lattice keeps
// the original eight corner indices.
func LatticeResolution(op Operation) ([3]int, error) {
	n := [3]int{op.CageX, op.CageY, op.CageZ}
	for i, v := range n {
		if v == 0 {
			n[i] = 2
		} else if v < 2 || v > 32 {
			return n, fmt.Errorf("lattice resolution needs 2 to 32 points per axis")
		}
	}
	if count := n[0] * n[1] * n[2]; len(op.Points) > 0 && len(op.Points) != count {
		return n, fmt.Errorf("lattice needs %d offsets for this resolution", count)
	}
	return n, nil
}

// ResampleCage transfers authored offsets onto a different grid, preserving
// the corners and the current interpolation kernel in normalized cage space.
func (op *Operation) ResampleCage(previous Operation) error {
	if op.Tool != "lattice" || len(previous.Points) == 0 ||
		previous.CageX == op.CageX && previous.CageY == op.CageY && previous.CageZ == op.CageZ {
		return nil
	}
	if _, err := LatticeResolution(previous); err != nil {
		return err
	}
	next := *op
	next.Points = nil
	n, err := LatticeResolution(next)
	if err != nil {
		return err
	}
	previous.Size, previous.Radius = matrix.Vec3{}, 1
	next.Points = make([]matrix.Vec3, n[0]*n[1]*n[2])
	for i := range next.Points {
		var p matrix.Vec3
		k := i
		for axis, count := range n {
			p[axis] = 2*matrix.Float(k%count)/matrix.Float(count-1) - 1
			k /= count
		}
		next.Points[i] = latticeOffset(p, previous.Normal, previous)
	}
	op.Points = next.Points
	return nil
}

// LatticeHalfSize resolves the shared radius fallback for each cage axis.
func (op Operation) LatticeHalfSize() matrix.Vec3 {
	return matrix.Vec3{op.extent(0), op.extent(1), op.extent(2)}
}

// Each axis contributes two linear or four Catmull-Rom basis functions.
// Fold ghost points into neighboring coefficients by linear extrapolation,
// so even a cubic cage reproduces any translation or affine shear exactly.
func latticeAxis(t matrix.Float, n int, cubic bool) (int, [4]matrix.Float) {
	x := matrix.Clamp(t, 0, 1) * matrix.Float(n-1)
	i := min(int(x), n-2)
	f := x - matrix.Float(i)
	if !cubic || n == 2 {
		return i - 1, [4]matrix.Float{0, 1 - f, f, 0}
	}
	a, b := 1-f, f
	w := [4]matrix.Float{-.5 * b * a * a, 1 - 2.5*b*b + 1.5*b*b*b, 1 - 2.5*a*a + 1.5*a*a*a, -.5 * a * b * b}
	if i == 0 {
		w[1] += 2 * w[0]
		w[2] -= w[0]
		w[0] = 0
	}
	if i == n-2 {
		w[2] += 2 * w[3]
		w[1] -= w[3]
		w[3] = 0
	}
	return i - 1, w
}

func latticeOffset(local, axis matrix.Vec3, op Operation) matrix.Vec3 {
	var uvw matrix.Vec3
	for j := range uvw {
		uvw[j] = .5 + .5*local[j]/op.extent(j)
	}
	if len(op.Points) == 0 {
		return axis.Scale(uvw.Y())
	}
	n, _ := LatticeResolution(op)
	x, wx := latticeAxis(uvw.X(), n[0], op.Mode == "cubic")
	y, wy := latticeAxis(uvw.Y(), n[1], op.Mode == "cubic")
	z, wz := latticeAxis(uvw.Z(), n[2], op.Mode == "cubic")
	var p matrix.Vec3
	for k, c := range wz {
		if c == 0 {
			continue
		}
		for j, b := range wy {
			if b == 0 {
				continue
			}
			for i, a := range wx {
				if a != 0 {
					p.AddAssign(op.Points[x+i+n[0]*(y+j+n[1]*(z+k))].Scale(a * b * c))
				}
			}
		}
	}
	return p
}
