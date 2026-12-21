package navigation

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"math"
	"slices"
)

// A Detour reference is meaningful only within one ordering of resident
// layers. Two windows can share a source digest and assign the same numeric
// reference to completely different polygons.
func (m *Mesh) topologyDigest() [sha256.Size]byte {
	h := sha256.New()
	h.Write(m.SourceDigest[:])
	for _, group := range m.Groups {
		for _, t := range group.Tiles {
			for _, l := range t.Layers {
				h.Write(l.Digest[:])
			}
		}
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

func writeFace(w hash.Hash, f Face) {
	var buf [49]byte
	n := 0
	for _, p := range f.Points {
		for _, v := range p {
			binary.LittleEndian.PutUint32(buf[n:], math.Float32bits(v))
			n += 4
		}
	}
	buf[n] = f.Area
	n++
	for _, d := range f.Depth {
		binary.LittleEndian.PutUint32(buf[n:], math.Float32bits(d))
		n += 4
	}
	w.Write(buf[:])
}

// GeometryDigest binds the exact terrain, imported collision, static cuts and
// profile settings to the cooked result. Dynamic silhouettes are independent.
func GeometryDigest(g Geometry, profiles []Profile) [32]byte {
	h := sha256.New()
	binary.Write(h, binary.LittleEndian, uint32(meshVersion))
	profiles = slices.Clone(profiles)
	slices.SortFunc(profiles, func(a, b Profile) int { return cmp.Compare(a.Name, b.Name) })
	for _, p := range profiles {
		binary.Write(h, binary.LittleEndian, uint32(len(p.Name)))
		h.Write([]byte(p.Name))
		binary.Write(h, binary.LittleEndian, [6]float32{p.Radius, p.Height, p.Step, p.Grade, p.Speed, p.SwimSpeed})
	}
	binary.Write(h, binary.LittleEndian, uint64(len(g.Faces)))
	for _, f := range g.Faces {
		writeFace(h, f)
	}
	for _, c := range g.Cuts {
		binary.Write(h, binary.LittleEndian, c)
	}
	writeLinks(h, g.Links)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
