package detour

import "slices"

// CloneTopology preserves references and list order in an independently editable mesh.
// Immutable tile geometry is shared. Off-mesh endpoint vertices can move when
// neighboring tiles connect, so tiles containing those endpoints get a private copy.
func (m *NavMesh) CloneTopology() *NavMesh {
	out := *m
	out.Tiles = slices.Clone(m.Tiles)
	out.PosLookup = make([]*MeshTile, len(m.PosLookup))
	local := func(t *MeshTile) *MeshTile {
		if t == nil {
			return nil
		}
		return &out.Tiles[t.index]
	}
	out.NextFree = local(m.NextFree)
	for i, t := range m.PosLookup {
		out.PosLookup[i] = local(t)
	}
	for i := range out.Tiles {
		dst := &out.Tiles[i]
		dst.Next = local(dst.Next)
		dst.Polys = slices.Clone(dst.Polys)
		dst.Links = slices.Clone(dst.Links)
		if len(dst.OffMeshCons) > 0 {
			dst.Verts = slices.Clone(dst.Verts)
		}
	}
	return &out
}
