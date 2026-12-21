package navigation

import (
	"fmt"
	"unsafe"
)

func sliceBytes[T any](s []T) int64 {
	var element T
	return int64(cap(s)) * int64(unsafe.Sizeof(element))
}

// ContentCost estimates the installed polygon backing and largest decoded layer.
// The prepared document owns the compressed bytes. Detour aliases the tile data.
func (m *Mesh) ContentCost() (resident, scratch int64, err error) {
	if m == nil {
		return
	}
	resident = sliceBytes(m.Groups) + sliceBytes(m.Profiles)
	var legacy layerDecoder
	for _, g := range m.Groups {
		resident += sliceBytes(g.Tiles)
		for _, t := range g.Tiles {
			resident += sliceBytes(t.Layers)
			for _, l := range t.Layers {
				size := int64(l.DecodedBytes)
				if size == 0 {
					raw, e := legacy.unpack(l)
					if e != nil {
						return 0, 0, e
					}
					size = int64(len(raw))
				} else if size <= 3*layerCells || size > maxLayerBytes || l.checksum() != l.Digest {
					return 0, 0, fmt.Errorf("invalid baked navigation size or checksum")
				}
				resident += size - layerCells*3
				scratch = max(scratch, size)
			}
		}
	}
	return
}

func (w *WorldMesh) ContentBytes() int64 {
	var n int64
	for _, g := range w.ordered {
		n += sliceBytes(g.nav.Tiles)
		for _, t := range g.nav.Tiles {
			n += sliceBytes(t.Data) + sliceBytes(t.DetailMeshes) + sliceBytes(t.OffMeshCons)
		}
	}
	return n
}
func (w *StreamRuntime) ContentBytes() int64 {
	var n int64
	if detail, ok := w.Runtime.(interface{ ContentBytes() int64 }); ok {
		n = detail.ContentBytes()
	}
	for _, regions := range w.regions {
		for _, ids := range regions {
			n += sliceBytes(ids)
		}
	}
	return n
}
