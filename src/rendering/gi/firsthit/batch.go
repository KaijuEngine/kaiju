// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Query identifies a point by its original world triangle and barycentrics.
// No owner or direction depends on camera visibility or the receiver index.
type Query struct {
	Face uint32
	U, V matrix.Float
}

const (
	headerWords = 16 + 32*16
	MaxQueries  = 32768
	MaxSamples  = 4096
	MaxVisits   = 8192
)

// Batch owns one storage buffer image. Upload the complete initial contents,
// then replace only its header when changing lights, seed or sample count.
// The result of each dispatch is a float3 and a traversal count per query.
// A failed query is unknown and must never be published as black or sky.
type Batch struct {
	words         []uint32
	output, count int
}

func put3(dst []uint32, v matrix.Vec3) {
	for i, x := range v {
		dst[i] = math.Float32bits(float32(x))
	}
}

func Prepare(faces []incident.Triangle, materials []MaterialFace, queries []Query) (*Batch, error) {
	if len(materials) != len(faces) || len(queries) == 0 || len(queries) > MaxQueries {
		return nil, errors.New("firsthit: invalid material or query count")
	}
	for _, q := range queries {
		if int64(q.Face) >= int64(len(faces)) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return nil, errors.New("firsthit: query outside triangle")
		}
	}
	geometry, err := Build(faces)
	if err != nil {
		return nil, err
	}
	materialsData, err := PackMaterials(materials)
	if err != nil {
		return nil, err
	}
	n := len(queries)
	end := headerWords + len(geometry.Nodes) + len(geometry.Faces) + len(materialsData) + 4*n
	data := make([]uint32, end+4*n)
	offset := headerWords
	data[0] = uint32(offset)
	data[1] = uint32(len(geometry.Nodes) / 8)
	offset += copy(data[offset:], geometry.Nodes)
	data[2] = uint32(offset)
	offset += copy(data[offset:], geometry.Faces)
	data[3] = uint32(offset)
	offset += copy(data[offset:], materialsData)
	data[5], data[6], data[7] = uint32(offset), uint32(n), uint32(end)
	for _, q := range queries {
		putQuery(data[offset:], faces, q)
		offset += 4
	}
	for j := end + 3; j < len(data); j += 4 {
		data[j] = ^uint32(0)
	}
	return &Batch{data, end, n}, nil
}

func putQuery(dst []uint32, faces []incident.Triangle, q Query) {
	p := faces[q.Face].P
	point := p[0].Add(p[1].Subtract(p[0]).Scale(q.U)).Add(p[2].Subtract(p[0]).Scale(q.V))
	put3(dst, point)
	dst[3] = q.Face
}

func vectorBound(v matrix.Vec3) bool {
	for _, x := range v {
		if !(x >= -1e6 && x <= 1e6) {
			return false
		}
	}
	return true
}

func (b *Batch) Update(lights []incident.Source, samples, visits int, seed uint32) ([]uint32, error) {
	if b == nil || b.count < 1 {
		return nil, errors.New("firsthit: uninitialized batch")
	}
	var area uint32
	if base := b.words[11]; base != 0 {
		area = b.words[base]
	}
	return updateHeader(b.words, b.count, area, lights, samples, visits, seed)
}

func updateHeader(words []uint32, count int, area uint32, lights []incident.Source, samples, visits int, seed uint32) ([]uint32, error) {
	if samples < 1 || samples > MaxSamples || visits < 1 || visits > MaxVisits || len(lights) > 32 ||
		count*samples > (1<<22)/(1+len(lights)) {
		return nil, errors.New("firsthit: invalid dispatch or ray budget")
	}
	if words[11] != 0 {
		if area < 1 || area > MaxEmissionSamples || count*(samples*(1+len(lights))+int(area)) > 1<<22 {
			return nil, errors.New("firsthit: combined area and cosine budget exceeded")
		}
	}
	var src [headerWords]uint32
	copy(src[:16], words[:16])
	src[4], src[8], src[9], src[10] = uint32(len(lights)), uint32(samples), uint32(visits), seed
	for i, l := range lights {
		if !vectorBound(l.Position) || !vectorBound(l.Direction) || !materialRange(l.Radiance, 1e12) ||
			!materialRange(matrix.Vec3{l.Constant, l.Linear, l.Quadratic}, 1e12) ||
			!(l.ClusterRange >= 0 && l.ClusterRange <= 1e12 && l.Cutoff >= -1 && l.Cutoff <= 1 && l.OuterCutoff >= -1 && l.OuterCutoff <= 1) ||
			l.Kind > incident.SpotSource || l.Kind == incident.SpotSource && l.Cutoff < l.OuterCutoff {
			return nil, errors.New("firsthit: invalid light")
		}
		if l.Kind != incident.PointSource {
			if l.Direction.LengthSquared() <= 1e-8 {
				return nil, errors.New("firsthit: missing light direction")
			}
			l.Direction.Normalize()
		}
		row := src[16+i*16:][:16]
		put3(row, l.Position)
		row[3] = uint32(l.Kind)
		put3(row[4:], l.Radiance)
		row[7] = math.Float32bits(float32(l.ClusterRange))
		put3(row[8:], l.Direction)
		row[11] = math.Float32bits(float32(l.Cutoff))
		put3(row[12:], matrix.Vec3{l.Constant, l.Linear, l.Quadratic})
		row[15] = math.Float32bits(float32(l.OuterCutoff))
	}
	copy(words, src[:])
	return words[:headerWords:headerWords], nil
}

// Words is the complete initial upload after Update succeeds. The caller
// may copy this slice, but must leave the internal offsets and nodes intact.
func (b *Batch) Words() []uint32 {
	if b == nil || b.count == 0 || b.words[8] == 0 {
		return nil
	}
	return b.words
}
func (b *Batch) ResultOffset() int { return b.output }
func (b *Batch) Groups() uint32    { return uint32(b.count) }

func Decode(row []uint32) (matrix.Vec3, uint32, bool) {
	if len(row) < 4 || row[3] == ^uint32(0) || row[3] == 0 {
		return matrix.Vec3{}, 0, false
	}
	var v matrix.Vec3
	for i := range v {
		v[i] = matrix.Float(math.Float32frombits(row[i]))
	}
	if !materialRange(v, 65504) {
		return matrix.Vec3{}, 0, false
	}
	return v, row[3], true
}
