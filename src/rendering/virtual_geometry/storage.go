package virtual_geometry

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"math"

	"kaijuengine.com/matrix"
)

// BlobFormat is stored in the Kaiju extras of each cooked GLB primitive.
// The little-endian header holds group, cluster and index counts and the
// payload checksum. Group records are followed by their clusters. All index
// data follows the metadata in a single contiguous, word-aligned array.
const BlobFormat = "kaiju.virtualized_geometry.le.v1"

const (
	headerSize  = 16
	groupSize   = 28
	clusterSize = 12
)

func (h *Hierarchy) Encode() []byte {
	return h.encode(true)
}

func (h *Hierarchy) encode(includeIndices bool) []byte {
	indices := h.Indices
	if !includeIndices {
		indices = nil
	}
	clusters := 0
	for _, g := range h.Groups {
		clusters += len(g.Clusters)
	}
	out := make([]byte, 0, headerSize+groupSize*len(h.Groups)+clusterSize*clusters+4*len(indices))
	word := func(v uint32) { out = binary.LittleEndian.AppendUint32(out, v) }
	number := func(v matrix.Float) { word(math.Float32bits(float32(v))) }
	word(uint32(len(h.Groups)))
	word(uint32(clusters))
	word(uint32(len(h.Indices)))
	word(0)
	for _, g := range h.Groups {
		for _, x := range g.Center {
			number(x)
		}
		number(g.Radius)
		number(g.Error)
		word(uint32(g.Depth))
		word(uint32(len(g.Clusters)))
		for _, c := range g.Clusters {
			word(uint32(c.Refined))
			word(c.First)
			word(c.Count)
		}
	}
	for _, i := range indices {
		word(i)
	}
	binary.LittleEndian.PutUint32(out[12:], crc32.ChecksumIEEE(out[headerSize:]))
	return out
}

// Decode validates the record lengths before allocating and restores the
// parent links needed for atomic group replacement.
func Decode(data []byte, vertexCount int) (*Hierarchy, error) {
	return decodeBlob(data, vertexCount, true)
}

func decodeBlob(data []byte, vertexCount int, includeIndices bool) (*Hierarchy, error) {
	if len(data) < headerSize {
		return nil, errors.New("truncated virtualized geometry header")
	}
	word := func() uint32 {
		v := binary.LittleEndian.Uint32(data)
		data = data[4:]
		return v
	}
	number := func() matrix.Float { return matrix.Float(math.Float32frombits(word())) }
	groups, clusters, indices, crc := word(), word(), word(), word()
	size := uint64(groups)*groupSize + uint64(clusters)*clusterSize
	if includeIndices {
		size += uint64(indices) * 4
	}
	if size != uint64(len(data)) || groups > clusters || uint64(clusters)*3 > uint64(indices) {
		return nil, errors.New("invalid virtualized geometry payload size")
	}
	if crc32.ChecksumIEEE(data) != crc {
		return nil, errors.New("virtualized geometry checksum mismatch")
	}
	h := &Hierarchy{Groups: make([]Group, groups)}
	remaining := make([]Cluster, clusters)
	for i := range h.Groups {
		g := &h.Groups[i]
		for j := range g.Center {
			g.Center[j] = number()
		}
		g.Radius, g.Error = number(), number()
		g.Depth = int(word())
		count := word()
		if count == 0 || count > ClustersPerGroup || count > uint32(len(remaining)) {
			return nil, errors.New("invalid virtualized geometry cluster count")
		}
		g.Clusters, remaining = remaining[:count:count], remaining[count:]
		for j := range g.Clusters {
			g.Clusters[j] = Cluster{Refined: int(int32(word())), First: word(), Count: word()}
		}
	}
	if len(remaining) != 0 {
		return nil, errors.New("unreferenced virtualized geometry clusters")
	}
	if !includeIndices {
		if err := h.validateGroups(indices); err != nil {
			return nil, err
		}
		return h, nil
	}
	h.Indices = make([]uint32, indices)
	for i := range h.Indices {
		h.Indices[i] = word()
	}
	if err := h.Validate(vertexCount); err != nil {
		return nil, err
	}
	return h, nil
}
