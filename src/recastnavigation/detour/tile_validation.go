package detour

import (
	"encoding/binary"
	"math"
)

// Check the complete serialized layout before any buffer is aliased by AddTile.
// Counts are read as int32 on disk and all size arithmetic is widened for wasm.
func tileLayout(h MeshHeader, size int) bool {
	counts := [8]int32{h.VertCount, h.PolyCount, h.MaxLinkCount, h.DetailMeshCount, h.DetailVertCount, h.DetailTriCount, h.BVNodeCount, h.OffMeshConCount}
	widths := [8]int64{12, int64(unsafeSizeOfPoly()), int64(unsafeSizeOfLink()), 12, 12, 4, 16, int64(unsafeSizeOfOffMeshConnection())}
	total := int64(unsafeSizeOfMeshHeader())
	for i, v := range counts {
		if v < 0 {
			return false
		}
		total += int64(v) * widths[i]
	}
	return h.VertCount > 0 && h.VertCount < 65536 && h.PolyCount > 0 && h.PolyCount <= 65535 && h.MaxLinkCount > 0 && h.DetailMeshCount <= h.PolyCount && h.OffMeshConCount <= h.PolyCount && total == int64(size)
}
func validTileData(h MeshHeader, b []byte) bool {
	if !tileLayout(h, len(b)) || !Visfinite(h.Bmin) || !Visfinite(h.Bmax) || !Visfinite([3]float32{h.WalkableHeight, h.WalkableRadius, h.WalkableClimb}) || h.DetailMeshCount != h.PolyCount-h.OffMeshConCount || h.OffMeshConCount > 0 && h.OffMeshBase != h.DetailMeshCount {
		return false
	}
	vert := b[int(unsafeSizeOfMeshHeader()):]
	polys := vert[12*int(h.VertCount):]
	detail := polys[int(h.PolyCount)*int(unsafeSizeOfPoly())+int(h.MaxLinkCount)*int(unsafeSizeOfLink()):]
	tris := detail[int(h.DetailMeshCount)*12+int(h.DetailVertCount)*12:]
	tree := tris[4*int(h.DetailTriCount):]
	cons := tree[16*int(h.BVNodeCount):]
	for i := range int(h.VertCount) * 3 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(vert[4*i:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	for i := range int(h.PolyCount) {
		p := polys[i*int(unsafeSizeOfPoly()):]
		n := int(p[30])
		kind := p[31] >> 6
		if i < int(h.DetailMeshCount) {
			if n < 3 || n > VertsPerPolygon || kind != PolyTypeGround {
				return false
			}
		} else if n != 2 || kind != PolyTypeOffMeshConnection {
			return false
		}
		for j := range n {
			if int32(binary.LittleEndian.Uint16(p[4+2*j:])) >= h.VertCount {
				return false
			}
			nei := binary.LittleEndian.Uint16(p[16+2*j:])
			if nei&ExtLink == 0 && int32(nei) > h.PolyCount {
				return false
			}
		}
		if i < int(h.DetailMeshCount) {
			d := detail[i*12:]
			v, t := uint64(binary.LittleEndian.Uint32(d)), uint64(binary.LittleEndian.Uint32(d[4:]))
			nv, nt := int(d[8]), uint64(d[9])
			if v+uint64(nv) > uint64(h.DetailVertCount) || t+nt > uint64(h.DetailTriCount) {
				return false
			}
			for k := range nt {
				tri := tris[(t+k)*4:]
				for _, idx := range tri[:3] {
					if int(idx) >= n+nv {
						return false
					}
				}
			}
		}
	}
	for i := range int(h.BVNodeCount) {
		v := int32(binary.LittleEndian.Uint32(tree[i*16+12:]))
		if v >= h.PolyCount || v < 0 && -int64(v) > int64(h.BVNodeCount)-int64(i) {
			return false
		}
	}
	for i := range int(h.OffMeshConCount) {
		p := int32(binary.LittleEndian.Uint16(cons[i*int(unsafeSizeOfOffMeshConnection())+28:]))
		if p < 0 || p >= h.PolyCount {
			return false
		}
	}
	return true
}
