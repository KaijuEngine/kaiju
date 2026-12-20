/******************************************************************************/
/* mesh_nineslice.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

type NineSliceMeshOptions struct {
	Width         float32
	Height        float32
	Pivot         [2]float32 // 0..1 from top-left; (0.5, 0.5) = center
	TexWidth      int
	TexHeight     int
	SubRect       *textures.SpriteRect
	Borders       textures.NineSlice
	PixelsPerUnit float32
	PlaneXZ       bool // false = XY quad (+Z normal), true = XZ plane (+Y normal)
	FlipX         bool
	FlipY         bool
}

// MeshNineSliceData constructs a 4x4 vertex grid (16 vertices, up to 9 quads)
// preserving corner border sizes in world units while stretching the edges and
// center. Works in both 2D (XY quad) and 3D (XY card or XZ floor plane).
func MeshNineSliceData(opts NineSliceMeshOptions) ([]Vertex, []uint32) {
	w := opts.Width
	h := opts.Height
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = 1
	}
	ppu := opts.PixelsPerUnit
	if ppu <= 0 {
		ppu = textures.DefaultPixelsPerUnit
	}
	texW := opts.TexWidth
	texH := opts.TexHeight
	if texW <= 0 {
		texW = 1
	}
	if texH <= 0 {
		texH = 1
	}

	rx, ry, rw, rh := 0, 0, texW, texH
	if opts.SubRect != nil && opts.SubRect.Width > 0 && opts.SubRect.Height > 0 {
		rx, ry, rw, rh = opts.SubRect.X, opts.SubRect.Y, opts.SubRect.Width, opts.SubRect.Height
	}

	// Clamp pixel borders to the source sub-rect.
	blPx := float32(max(0, opts.Borders.Left))
	brPx := float32(max(0, opts.Borders.Right))
	btPx := float32(max(0, opts.Borders.Top))
	bbPx := float32(max(0, opts.Borders.Bottom))
	if sumX := blPx + brPx; sumX > float32(rw) && sumX > 0 {
		scale := float32(rw) / sumX
		blPx *= scale
		brPx *= scale
	}
	if sumY := btPx + bbPx; sumY > float32(rh) && sumY > 0 {
		scale := float32(rh) / sumY
		btPx *= scale
		bbPx *= scale
	}

	// Convert border pixels to world units, clamping proportionally if target
	// size is smaller than the sum of opposing borders.
	blW := blPx / ppu
	brW := brPx / ppu
	btH := btPx / ppu
	bbH := bbPx / ppu
	if sumX := blW + brW; sumX > w && sumX > 0 {
		scale := w / sumX
		blW *= scale
		brW *= scale
	}
	if sumY := btH + bbH; sumY > h && sumY > 0 {
		scale := h / sumY
		btH *= scale
		bbH *= scale
	}

	// Horizontal and vertical grid stops in local space relative to pivot.
	left := -opts.Pivot[0] * w
	right := left + w
	xs := [4]float32{left, left + blW, right - brW, right}

	// Y runs top->bottom in image space; in XY quad top is +Y, bottom is -Y.
	// In XZ plane top is -Z, bottom is +Z (matching MeshPlaneData).
	topY := opts.Pivot[1] * h
	botY := topY - h
	ys := [4]float32{topY, topY - btH, botY + bbH, botY}

	topZ := -opts.Pivot[1] * h
	botZ := topZ + h
	zs := [4]float32{topZ, topZ + btH, botZ - bbH, botZ}

	// UV stops in normalized [0..1] texture space (top-left origin).
	invW := 1.0 / float32(texW)
	invH := 1.0 / float32(texH)
	us := [4]float32{
		float32(rx) * invW,
		(float32(rx) + blPx) * invW,
		(float32(rx+rw) - brPx) * invW,
		float32(rx+rw) * invW,
	}
	vs := [4]float32{
		float32(ry) * invH,
		(float32(ry) + btPx) * invH,
		(float32(ry+rh) - bbPx) * invH,
		float32(ry+rh) * invH,
	}
	if opts.FlipX {
		us[0], us[3] = us[3], us[0]
		us[1], us[2] = us[2], us[1]
	}
	if opts.FlipY {
		vs[0], vs[3] = vs[3], vs[0]
		vs[1], vs[2] = vs[2], vs[1]
	}

	normal := matrix.Vec3{0, 0, 1}
	if opts.PlaneXZ {
		normal = matrix.Vec3{0, 1, 0}
	}

	verts := make([]Vertex, 16)
	for row := 0; row < 4; row++ {
		for col := 0; col < 4; col++ {
			idx := row*4 + col
			var pos matrix.Vec3
			if opts.PlaneXZ {
				pos = matrix.NewVec3(xs[col], 0, zs[row])
			} else {
				pos = matrix.NewVec3(xs[col], ys[row], 0)
			}
			verts[idx] = Vertex{
				Position: pos,
				Normal:   normal,
				UV0:      matrix.NewVec2(us[col], vs[row]),
				Color:    matrix.ColorWhite(),
			}
		}
	}

	indices := make([]uint32, 0, 54)
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			if opts.Borders.OmitCenter && row == 1 && col == 1 {
				continue
			}
			tl := uint32(row*4 + col)
			tr := tl + 1
			bl := tl + 4
			br := bl + 1
			// Front-facing winding (+Z normal for XY quad, +Y normal for XZ plane),
			// matching MeshQuadData and MeshPlaneData.
			indices = append(indices, bl, tr, tl, bl, br, tr)
		}
	}
	return verts, indices
}

// MeshSpriteQuadData builds a single quad for a sprite with explicit world size,
// pivot, optional UV sub-rect, flip flags, and XY or XZ orientation.
func MeshSpriteQuadData(width, height float32, pivot [2]float32, u0, v0, u1, v1 float32, planeXZ, flipX, flipY bool) ([]Vertex, []uint32) {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}
	if flipX {
		u0, u1 = u1, u0
	}
	if flipY {
		v0, v1 = v1, v0
	}
	left := -pivot[0] * width
	right := left + width
	verts := make([]Vertex, 4)
	if planeXZ {
		topZ := -pivot[1] * height
		botZ := topZ + height
		n := matrix.Vec3{0, 1, 0}
		verts[0] = Vertex{Position: matrix.NewVec3(left, 0, botZ), Normal: n, UV0: matrix.NewVec2(u0, v1), Color: matrix.ColorWhite()}
		verts[1] = Vertex{Position: matrix.NewVec3(left, 0, topZ), Normal: n, UV0: matrix.NewVec2(u0, v0), Color: matrix.ColorWhite()}
		verts[2] = Vertex{Position: matrix.NewVec3(right, 0, topZ), Normal: n, UV0: matrix.NewVec2(u1, v0), Color: matrix.ColorWhite()}
		verts[3] = Vertex{Position: matrix.NewVec3(right, 0, botZ), Normal: n, UV0: matrix.NewVec2(u1, v1), Color: matrix.ColorWhite()}
		return verts, []uint32{0, 2, 1, 0, 3, 2}
	}
	topY := pivot[1] * height
	botY := topY - height
	n := matrix.NewVec3(0, 0, 1)
	verts[0] = Vertex{Position: matrix.NewVec3(left, botY, 0), Normal: n, UV0: matrix.NewVec2(u0, v1), Color: matrix.ColorWhite()}
	verts[1] = Vertex{Position: matrix.NewVec3(left, topY, 0), Normal: n, UV0: matrix.NewVec2(u0, v0), Color: matrix.ColorWhite()}
	verts[2] = Vertex{Position: matrix.NewVec3(right, topY, 0), Normal: n, UV0: matrix.NewVec2(u1, v0), Color: matrix.ColorWhite()}
	verts[3] = Vertex{Position: matrix.NewVec3(right, botY, 0), Normal: n, UV0: matrix.NewVec2(u1, v1), Color: matrix.ColorWhite()}
	return verts, []uint32{0, 2, 1, 0, 3, 2}
}

// NewMeshNineSlice creates or retrieves a cached nine-slice mesh for the given options.
func NewMeshNineSlice(cache *MeshCache, opts NineSliceMeshOptions) *Mesh {
	sub := ""
	if opts.SubRect != nil {
		sub = fmt.Sprintf("%d,%d,%d,%d", opts.SubRect.X, opts.SubRect.Y, opts.SubRect.Width, opts.SubRect.Height)
	}
	key := fmt.Sprintf("nineslice:%.3f:%.3f:%.3f:%.3f:%d:%d:%s:%d,%d,%d,%d:%t:%.2f:%t:%t:%t",
		opts.Width, opts.Height, opts.Pivot[0], opts.Pivot[1],
		opts.TexWidth, opts.TexHeight, sub,
		opts.Borders.Left, opts.Borders.Top, opts.Borders.Right, opts.Borders.Bottom,
		opts.Borders.OmitCenter, opts.PixelsPerUnit, opts.PlaneXZ, opts.FlipX, opts.FlipY)
	if mesh, ok := cache.FindMesh(key); ok {
		return mesh
	}
	verts, indices := MeshNineSliceData(opts)
	return cache.Mesh(key, verts, indices)
}

// NewMeshSpriteQuad creates or retrieves a cached sprite quad mesh.
func NewMeshSpriteQuad(cache *MeshCache, width, height float32, pivot [2]float32, planeXZ, flipX, flipY bool) *Mesh {
	key := fmt.Sprintf("spritequad:%.3f:%.3f:%.3f:%.3f:%t:%t:%t",
		width, height, pivot[0], pivot[1], planeXZ, flipX, flipY)
	if mesh, ok := cache.FindMesh(key); ok {
		return mesh
	}
	verts, indices := MeshSpriteQuadData(width, height, pivot, 0, 0, 1, 1, planeXZ, flipX, flipY)
	return cache.Mesh(key, verts, indices)
}
