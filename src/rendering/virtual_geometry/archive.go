package virtual_geometry

import (
	"encoding/binary"
	"errors"
	"math"
	"strconv"
	"strings"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// ArchiveMesh loads one independently checksummed group at a time. Its
// hierarchy stores global cluster offsets without allocating source indices.
type ArchiveMesh struct {
	Hierarchy       *Hierarchy
	Min, Max        matrix.Vec3
	SourceTriangles int
	db              assets.Database
	prefix          string
}

func ArchiveMeshKey(ref string) string { return ".vg/" + ref }

func pagePrefix(ref string, section uint32) string {
	id, _, _ := strings.Cut(ref, "#mesh=")
	return ArchiveMeshKey(id) + "/" + strconv.FormatUint(uint64(section), 10) + "/"
}

func OpenArchiveMesh(db assets.Database, ref string) (*ArchiveMesh, error) {
	key := ArchiveMeshKey(ref)
	if db == nil || !db.Exists(key) {
		return nil, nil
	}
	data, err := db.Read(key)
	if err != nil {
		return nil, err
	}
	if len(data) < 32 || string(data[:4]) != "KVG1" {
		return nil, errors.New("invalid Virtualized Geometry archive metadata")
	}
	m := &ArchiveMesh{db: db, prefix: pagePrefix(ref, binary.LittleEndian.Uint32(data[4:]))}
	for i := range 3 {
		m.Min[i] = readFloat(data[8+i*4:])
		m.Max[i] = readFloat(data[20+i*4:])
		if !finite(m.Min[i]) || !finite(m.Max[i]) || m.Min[i] > m.Max[i] {
			return nil, errors.New("invalid Virtualized Geometry bounds")
		}
	}
	m.Hierarchy, err = decodeBlob(data[32:], 0, false)
	if err != nil {
		return nil, err
	}
	for _, g := range m.Hierarchy.Groups {
		if g.Depth == 0 {
			m.SourceTriangles += groupIndices(g) / 3
		}
	}
	return m, nil
}

func groupIndices(g Group) int {
	last := g.Clusters[len(g.Clusters)-1]
	return int(last.First + last.Count - g.Clusters[0].First)
}

func readFloat(data []byte) matrix.Float {
	return matrix.Float(math.Float32frombits(binary.LittleEndian.Uint32(data)))
}

// Entries use local uint16 indices and only the 16 static vertex components.
// The content archive applies obfuscation and CRC independently to each page.
const archiveVertexSize = 64

// PageCounts allows a streaming backend to check its remaining budget
// before reading a page. Missing or invalid metadata must still take
// the normal read path so the caller gets the original diagnostic.
func (m *ArchiveMesh) PageCounts(group int) (vertices, indices int, ok bool) {
	index, indexed := m.db.(interface{ AssetSize(string) (int, bool) })
	if !indexed || group < 0 || group >= len(m.Hierarchy.Groups) {
		return 0, 0, false
	}
	size, found := index.AssetSize(m.prefix + strconv.Itoa(group))
	if !found {
		return 0, 0, false
	}
	return m.pageCounts(group, size)
}

func (m *ArchiveMesh) pageCounts(group, size int) (int, int, bool) {
	n := groupIndices(m.Hierarchy.Groups[group])
	payload := size - n*2
	count := payload / archiveVertexSize
	return count, n, payload > 0 && payload%archiveVertexSize == 0 && count <= n
}

func (m *ArchiveMesh) ReadPage(group int) ([]Vertex, []uint32, error) {
	return m.ReadPageInto(group, nil, nil)
}

// ReadPageInto reuses caller-owned storage for synchronous uploads.
// Returned slices may alias the inputs until the next decode into them.
func (m *ArchiveMesh) ReadPageInto(group int, vertices []Vertex, indices []uint32) ([]Vertex, []uint32, error) {
	if group < 0 || group >= len(m.Hierarchy.Groups) {
		return nil, nil, errors.New("invalid Virtualized Geometry page")
	}
	page, err := m.db.Read(m.prefix + strconv.Itoa(group))
	if err != nil {
		return nil, nil, err
	}
	count, n, ok := m.pageCounts(group, len(page))
	if !ok {
		return nil, nil, errors.New("invalid Virtualized Geometry page length")
	}
	if cap(vertices) < count {
		vertices = make([]Vertex, count)
	} else {
		vertices = vertices[:count]
		clear(vertices) // Static pages omit skin and morph fields.
	}
	for i := range vertices {
		var a [16]matrix.Float
		for j := range a {
			a[j] = readFloat(page)
			if !finite(a[j]) {
				return nil, nil, errors.New("invalid Virtualized Geometry page vertex")
			}
			page = page[4:]
		}
		v := &vertices[i]
		copy(v.Position[:], a[:3])
		copy(v.Normal[:], a[3:6])
		copy(v.Tangent[:], a[6:10])
		copy(v.UV0[:], a[10:12])
		for j := range v.Color {
			v.Color[j] = float32(a[12+j])
		}
	}
	if cap(indices) < n {
		indices = make([]uint32, n)
	} else {
		indices = indices[:n]
	}
	for i := range indices {
		index := binary.LittleEndian.Uint16(page)
		if int(index) >= len(vertices) {
			return nil, nil, errors.New("invalid Virtualized Geometry page index")
		}
		indices[i] = uint32(index)
		page = page[2:]
	}
	return vertices, indices, nil
}

// ArchiveEntries writes a validated cooked section without interleaving
// material sections or duplicating the full source in each group.
func (h *Hierarchy) ArchiveEntries(ref string, section uint32, vertices []Vertex, emit func(string, []byte)) {
	h.ArchiveEntriesWithRemap(ref, section, vertices, func(name string, data []byte, _ []uint32) {
		emit(name, data)
	})
}

// ArchiveEntriesWithRemap also supplies the source vertex for each local
// page vertex. The remap is nil for metadata and valid only during emit.
func (h *Hierarchy) ArchiveEntriesWithRemap(ref string, section uint32, vertices []Vertex, emit func(string, []byte, []uint32)) {
	lo, hi := vertices[0].Position, vertices[0].Position
	for i := range vertices {
		lo = matrix.Vec3Min(lo, vertices[i].Position)
		hi = matrix.Vec3Max(hi, vertices[i].Position)
	}
	meta := binary.LittleEndian.AppendUint32([]byte("KVG1"), section)
	for _, v := range []matrix.Vec3{lo, hi} {
		for _, x := range v {
			meta = binary.LittleEndian.AppendUint32(meta, math.Float32bits(float32(x)))
		}
	}
	emit(ArchiveMeshKey(ref), append(meta, h.encode(false)...), nil)
	prefix := pagePrefix(ref, section)
	local := make(map[uint32]uint16)
	var remap []uint32
	for i, g := range h.Groups {
		clear(local)
		remap = remap[:0]
		start := g.Clusters[0].First
		src := h.Indices[start : start+uint32(groupIndices(g))]
		for _, index := range src {
			if _, ok := local[index]; !ok {
				local[index] = uint16(len(remap))
				remap = append(remap, index)
			}
		}
		page := make([]byte, 0, len(remap)*archiveVertexSize+2*len(src))
		for _, index := range remap {
			v := &vertices[index]
			for _, values := range [][]matrix.Float{v.Position[:], v.Normal[:], v.Tangent[:], v.UV0[:]} {
				for _, x := range values {
					page = binary.LittleEndian.AppendUint32(page, math.Float32bits(float32(x)))
				}
			}
			for _, x := range v.Color {
				page = binary.LittleEndian.AppendUint32(page, math.Float32bits(float32(x)))
			}
		}
		for _, index := range src {
			page = binary.LittleEndian.AppendUint16(page, local[index])
		}
		emit(prefix+strconv.Itoa(i), page, remap)
	}
}
