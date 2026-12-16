package visibility

import (
	"kaijuengine.com/engine/visibility/internal/packet"
	"kaijuengine.com/matrix"
)

// View3D spans azimuth around Up and elevation above or below Direction.
// The full angles are in degrees, horizontal (0,360] and vertical (0,180].
// Direction and Up must be independent. Up is orthogonalized against Direction.
// Range is a positive radial distance. Mask zero includes all geometry.
type View3D struct {
	Origin, Direction, Up             matrix.Vec3
	HorizontalFOV, VerticalFOV, Range matrix.Float
	Mask                              uint64
}

type frame3D struct {
	View3D
	right matrix.Vec3
}

func (v View3D) prepare() (frame3D, bool) {
	if !(v.HorizontalFOV > 0 && v.HorizontalFOV <= 360 && v.VerticalFOV > 0 && v.VerticalFOV <= 180 &&
		v.Range > 0 && !matrix.IsInf(v.Range, 1) && matrix.Abs(v.Origin[0]) <= matrix.FloatMax &&
		matrix.Abs(v.Origin[1]) <= matrix.FloatMax && matrix.Abs(v.Origin[2]) <= matrix.FloatMax) {
		return frame3D{}, false
	}
	right := v.Direction.Cross(v.Up)
	f, r := v.Direction.LengthSquared(), right.LengthSquared()
	if !(f > 0 && f <= matrix.FloatMax && r > 0 && r <= matrix.FloatMax) {
		return frame3D{}, false
	}
	v.Direction = v.Direction.Scale(1 / matrix.Sqrt(f))
	right = right.Scale(1 / matrix.Sqrt(r))
	v.Up = right.Cross(v.Direction)
	v.Mask = mask3D(v.Mask)
	return frame3D{v, right}, true
}

type sector3D struct {
	frame3D
	cosine, sine matrix.Float
}

func (f frame3D) sector() sector3D {
	return sector3D{f, matrix.Cos(matrix.Deg2Rad(f.HorizontalFOV * .5)), matrix.Sin(matrix.Deg2Rad(f.VerticalFOV * .5))}
}

func (v sector3D) sees(s *Scene3D, p matrix.Vec3) bool {
	d := p.Subtract(v.Origin)
	dist2 := d.LengthSquared()
	if !(dist2 <= v.Range*v.Range && dist2 <= matrix.FloatMax) {
		return false
	}
	if dist2 == 0 {
		return true
	}
	if v.VerticalFOV < 180 && matrix.Abs(d.Dot(v.Up)) > (v.sine+2*matrix.FloatEpsilon)*matrix.Sqrt(dist2) {
		return false
	}
	if v.HorizontalFOV < 360 {
		f, r := d.Dot(v.Direction), d.Dot(v.right)
		if f < (v.cosine-2*matrix.FloatEpsilon)*matrix.Sqrt(f*f+r*r) {
			return false
		}
	}
	return s.cast(v.Origin, d, 1, v.Mask, true) == 1
}

// Test3D tests range and angles, then exits on the first occluder before
// target. It does not use an approximate sampled mesh. The origin and first
// surface are visible. A nil scene checks the view alone. Invalid views fail.
func Test3D(s *Scene3D, v View3D, target matrix.Vec3) bool {
	f, ok := v.prepare()
	return ok && f.sector().sees(s, target)
}

// QueryTargets3D writes indices of visible targets in input order and returns
// the count, or -1 without writing on invalid views or len(dst)<len(targets).
func QueryTargets3D(s *Scene3D, v View3D, targets []matrix.Vec3, dst []int) int {
	f, ok := v.prepare()
	if !ok || len(dst) < len(targets) {
		return -1
	}
	sec := f.sector()
	n := 0
	for i, p := range targets {
		if sec.sees(s, p) {
			dst[n] = i
			n++
		}
	}
	return n
}

// Directions3D writes columns*rows unit vectors in the same order as Query3D.
// Columns run from left to right, rows from bottom to top. The seam is
// repeated at 360 degrees. Each dimension must be at least two. Returns
// the number written or -1 without writing on bad input or short storage.
func Directions3D(v View3D, columns, rows int, dst []matrix.Vec3) int {
	f, ok := v.prepare()
	if !ok || columns < 2 || rows < 2 || columns > len(dst)/rows {
		return -1
	}
	// The final output row doubles as scratch. Only rows+columns pairs of
	// trigonometric functions are needed regardless of the grid resolution.
	horizontal := dst[(rows-1)*columns : rows*columns]
	dx := matrix.Deg2Rad(v.HorizontalFOV) / matrix.Float(columns-1)
	for i := range horizontal {
		angle := (matrix.Float(i) - .5*matrix.Float(columns-1)) * dx
		horizontal[i] = f.Direction.Scale(matrix.Cos(angle)).Add(f.right.Scale(matrix.Sin(angle)))
	}
	if v.HorizontalFOV == 360 {
		horizontal[0] = f.Direction.Negative()
		horizontal[columns-1] = horizontal[0]
	}
	dy := matrix.Deg2Rad(v.VerticalFOV) / matrix.Float(rows-1)
	for row := range rows {
		angle := (matrix.Float(row) - .5*matrix.Float(rows-1)) * dy
		h, y := matrix.Cos(angle), matrix.Sin(angle)
		if v.VerticalFOV == 180 && (row == 0 || row == rows-1) {
			h = 0
		}
		up := f.Up.Scale(y)
		out := dst[row*columns : (row+1)*columns]
		for i, d := range horizontal {
			out[i] = d.Scale(h).Add(up)
		}
	}
	return columns * rows
}

// Query3D samples first-hit positions, capped at Range, in Directions3D
// order. Returns columns*rows or -1 without writing on invalid input or
// insufficient output. This angular grid approximates the visible boundary.
// Small occluders between rays can be missed. Use Test3D for point queries.
func Query3D(s *Scene3D, v View3D, columns, rows int, dst []matrix.Vec3) int {
	n := Directions3D(v, columns, rows, dst)
	if n < 0 {
		return -1
	}
	s.castRows(v.Origin, v.Range, mask3D(v.Mask), columns, rows, dst[:n], dst[:n])
	return n
}

// CastDirections3D clips precomputed world-space unit vectors, such as
// those from Directions3D, and writes first-hit positions. Group neighboring
// directions together for coherent traversal. Directions and dst may be the
// same slice or disjoint. Returns len(directions) or -1 without writing on
// invalid origin, nonpositive/nonfinite limit, or insufficient output.
func CastDirections3D(s *Scene3D, origin matrix.Vec3, limit matrix.Float, mask uint64, directions, dst []matrix.Vec3) int {
	if len(dst) < len(directions) || !(limit > 0 && limit <= matrix.FloatMax &&
		matrix.Abs(origin[0]) <= matrix.FloatMax && matrix.Abs(origin[1]) <= matrix.FloatMax && matrix.Abs(origin[2]) <= matrix.FloatMax) {
		return -1
	}
	s.castRows(origin, limit, mask3D(mask), len(directions), 1, directions, dst)
	return len(directions)
}

func (s *Scene3D) castRows(origin matrix.Vec3, limit matrix.Float, mask uint64, columns, rows int, directions, dst []matrix.Vec3) {
	if s == nil || len(s.nodes) == 0 || s.nodes[0].Mask&mask == 0 {
		for i, d := range directions {
			dst[i] = origin.Add(d.Scale(limit))
		}
		return
	}
	// In double precision builds maintain precision through the whole query.
	if matrix.FloatEpsilon < 1e-10 {
		for i, d := range directions {
			dst[i] = origin.Add(d.Scale(s.cast(origin, d, limit, mask, false)))
		}
		return
	}
	// Keep neighboring rays together. Packets never straddle opposite sides
	// of an angular grid row, where traversal would diverge.
	var rays packet.Rays3
	for y := range rows {
		row := directions[y*columns : (y+1)*columns]
		out := dst[y*columns : (y+1)*columns]
		for i := 0; i < columns; i += 8 {
			dirs := row[i:min(i+8, columns)]
			for j, d := range dirs {
				rays.X[j], rays.Y[j], rays.Z[j] = float32(inverse3D(d[0])), float32(inverse3D(d[1])), float32(inverse3D(d[2]))
				rays.Limit[j] = float32(limit)
			}
			for j := len(dirs); j < 8; j++ {
				rays.Limit[j] = -1
			}
			s.trace8(&rays, origin, dirs, mask)
			for j, d := range dirs {
				out[i+j] = origin.Add(d.Scale(matrix.Float(rays.Limit[j])))
			}
		}
	}
}

// VolumeIndices3D triangulates the sampled surface from Query3D, facing the
// observer. The four outer edges are open. At depth discontinuities triangles
// can bridge a gap. Returns 6*(columns-1)*(rows-1) or -1 on invalid sizes.
func VolumeIndices3D(columns, rows int, dst []uint32) int {
	if columns < 2 || rows < 2 || columns-1 > len(dst)/6/(rows-1) || uint64(columns) > (1<<32)/uint64(rows) {
		return -1
	}
	n := 0
	for y := 0; y < rows-1; y++ {
		for x := 0; x < columns-1; x++ {
			a := uint32(y*columns + x)
			b := a + uint32(columns)
			dst[n], dst[n+1], dst[n+2] = a, a+1, b
			dst[n+3], dst[n+4], dst[n+5] = b, a+1, b+1
			n += 6
		}
	}
	return n
}
