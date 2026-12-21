package navigation

import (
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/recastnavigation/recast"
)

// Recast quantizes both a continuous incline and a vertical curb to height
// differences between voxels. Compare the source planes at their common edge
// to preserve the movement motor's independent slope and step limits.
type floorPlane struct {
	y, dx, dz, dist float32
	valid           bool
}

func refineClearance(chf *recast.CompactHeightfield, g Geometry, input *tileInput, p Profile) {
	if chf.SpanCount == 0 {
		return
	}
	planes := make([]floorPlane, chf.SpanCount)
	origin := chf.Bmin
	for _, idx := range input.faces {
		f := g.Faces[idx]
		if f.Area == Solid {
			continue
		}
		a, b, c := f.Points[0], f.Points[1], f.Points[2]
		u, v := b.Subtract(a), c.Subtract(a)
		det := u[0]*v[2] - u[2]*v[0]
		if matrix.Abs(det) < 1e-8 {
			continue
		}
		dx, dz := (u[1]*v[2]-u[2]*v[1])/det, (u[0]*v[1]-u[1]*v[0])/det
		if f.Area == Walk && (det > 0 || dx*dx+dz*dz > p.Grade*p.Grade) {
			continue
		}
		ax, bx := max(0, int(math.Floor(float64((min(a[0], b[0], c[0])-origin[0])/cellSize)))), min(chf.Width-1, int((max(a[0], b[0], c[0])-origin[0])/cellSize))
		az, bz := max(0, int(math.Floor(float64((min(a[2], b[2], c[2])-origin[2])/cellSize)))), min(chf.Height-1, int((max(a[2], b[2], c[2])-origin[2])/cellSize))
		for z := az; z <= bz; z++ {
			for x := ax; x <= bx; x++ {
				rx, rz := origin[0]+(float32(x)+.5)*cellSize-a[0], origin[2]+(float32(z)+.5)*cellSize-a[2]
				s, t := (rx*v[2]-rz*v[0])/det, (u[0]*rz-u[2]*rx)/det
				if s < -.0001 || t < -.0001 || s+t > 1.0001 {
					continue
				}
				y := a[1] + rx*dx + rz*dz
				bed := y
				if f.Area == Swim {
					depth := f.Depth[0] + s*(f.Depth[1]-f.Depth[0]) + t*(f.Depth[2]-f.Depth[0])
					if depth < p.Height*.73 {
						continue
					}
					bed = y - depth
					y -= p.Height * .73
				}
				cell := chf.Cells[x+z*chf.Width]
				for j := int(cell.Index); j < int(cell.Index)+int(cell.Count); j++ {
					h := origin[1] + float32(chf.Spans[j].Y)*cellHeight
					if f.Area == Swim && chf.Areas[j] == Walk && h < y-cellHeight && h >= bed-cellSize*p.Grade-cellHeight {
						chf.Areas[j] = Solid
					}
					distance := matrix.Abs(h - y)
					if f.Area == chf.Areas[j] && distance <= cellSize*p.Grade+2*cellHeight && (!planes[j].valid || distance < planes[j].dist) {
						planes[j] = floorPlane{y, dx, dz, distance, true}
					}
				}
			}
		}
	}
	for z := 1; z < chf.Height-1; z++ {
		for x := 1; x < chf.Width-1; x++ {
			c := chf.Cells[x+z*chf.Width]
			for i := int(c.Index); i < int(c.Index)+int(c.Count); i++ {
				a := planes[i]
				if !a.valid || chf.Areas[i] == Solid {
					continue
				}
				for dir := range 4 {
					link := recast.Con(&chf.Spans[i], dir)
					if link == recast.NotConnected {
						continue
					}
					dx, dz := recast.DirOffsetX(dir), recast.DirOffsetZ(dir)
					other := chf.Cells[x+dx+(z+dz)*chf.Width]
					b := planes[int(other.Index)+link]
					if !b.valid {
						continue
					}
					d := a.y - b.y + ((a.dx+b.dx)*float32(dx)+(a.dz+b.dz)*float32(dz))*cellSize*.5
					if d > p.Step+.0001 {
						chf.Areas[i] = Solid
						break
					}
				}
			}
		}
	}
}
