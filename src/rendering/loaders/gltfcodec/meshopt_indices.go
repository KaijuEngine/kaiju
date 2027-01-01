/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package gltfcodec

import (
	"encoding/binary"
	"errors"
)

var errMeshoptIndex = errors.New("invalid or truncated meshopt index data")

type meshoptIndexReader []byte

func (r *meshoptIndexReader) read() (uint32, bool) {
	v, n := binary.Uvarint(*r)
	if n <= 0 || n > 5 || v > 0xffffffff {
		return 0, false
	}
	*r = (*r)[n:]
	return uint32(v), true
}

func putMeshoptIndex(dst []byte, stride int, v uint32) bool {
	if stride == 2 {
		if v > 0xffff {
			return false
		}
		binary.LittleEndian.PutUint16(dst, uint16(v))
	} else {
		binary.LittleEndian.PutUint32(dst, v)
	}
	return true
}

// A general index sequence maintains two independent delta predictors.
func meshoptIndices(src []byte, n, stride int) ([]byte, error) {
	if len(src) < 5+n || src[0] != 0xd1 {
		return nil, errMeshoptIndex
	}
	r := meshoptIndexReader(src[1 : len(src)-4])
	out := make([]byte, n*stride)
	var last [2]uint32
	for i := range n {
		v, ok := r.read()
		if !ok {
			return nil, errMeshoptIndex
		}
		last[v&1] += unzigzag(v >> 1)
		if !putMeshoptIndex(out[i*stride:], stride, last[v&1]) {
			return nil, errMeshoptIndex
		}
	}
	if len(r) != 0 {
		return nil, errMeshoptIndex
	}
	return out, nil
}

type meshoptTrianglesState struct {
	reader     meshoptIndexReader
	next, last uint32
	vertices   [16]uint32
	edges      [16][2]uint32
	v, e       int
}

// Explicit vertices update the last predictor, implicit consecutive ones
// consume next. FIFO reads must see the state before this triangle.
func (s *meshoptTrianglesState) vertex(code byte) (uint32, bool) {
	switch code {
	case 0:
		s.next++
		return s.next - 1, true
	case 15:
		v, ok := s.reader.read()
		s.last += unzigzag(v)
		return s.last, ok
	default:
		return s.vertices[(s.v-int(code))&15], int(code) <= s.v
	}
}

func (s *meshoptTrianglesState) pushVertex(v uint32) {
	s.vertices[s.v&15] = v
	s.v++
}

func (s *meshoptTrianglesState) pushEdge(a, b uint32) {
	s.edges[s.e&15] = [2]uint32{a, b}
	s.e++
}

// Decode the third vertex of a triangle that shares an earlier edge.
func (s *meshoptTrianglesState) third(code byte) (uint32, bool) {
	switch code {
	case 0, 15:
		return s.vertex(code)
	case 13:
		s.last--
	case 14:
		s.last++
	default:
		return s.vertex(code + 1)
	}
	return s.last, true
}

func meshoptTriangles(src []byte, n, stride int) ([]byte, error) {
	if n%3 != 0 || len(src) < 17+n/3 || src[0] != 0xe1 {
		return nil, errMeshoptIndex
	}
	codes := src[1 : 1+n/3]
	table := src[len(src)-16:]
	for _, entry := range table {
		if entry>>4 == 15 || entry&15 == 15 {
			return nil, errMeshoptIndex
		}
	}
	s := meshoptTrianglesState{reader: src[1+n/3 : len(src)-16]}
	out := make([]byte, n*stride)
	for i, code := range codes {
		x, y := int(code>>4), code&15
		var a, b, c uint32
		if x < 15 {
			if x >= s.e {
				return nil, errMeshoptIndex
			}
			edge := s.edges[(s.e-1-x)&15]
			a, b = edge[0], edge[1]
			var ok bool
			c, ok = s.third(y)
			if !ok {
				return nil, errMeshoptIndex
			}
			if y == 0 || y >= 13 {
				s.pushVertex(c)
			}
		} else {
			aux := table[y]
			if y >= 14 {
				if len(s.reader) == 0 {
					return nil, errMeshoptIndex
				}
				aux, s.reader = s.reader[0], s.reader[1:]
				if aux == 0 {
					s.next = 0
				}
			}
			var first byte
			if y == 15 {
				first = 15
			}
			var okA, okB, okC bool
			a, okA = s.vertex(first)
			b, okB = s.vertex(aux >> 4)
			c, okC = s.vertex(aux & 15)
			if !okA || !okB || !okC {
				return nil, errMeshoptIndex
			}
			s.pushVertex(a)
			if aux>>4 == 0 || aux>>4 == 15 {
				s.pushVertex(b)
			}
			if aux&15 == 0 || aux&15 == 15 {
				s.pushVertex(c)
			}
			s.pushEdge(b, a)
		}
		s.pushEdge(c, b)
		s.pushEdge(a, c)
		for k, v := range [...]uint32{a, b, c} {
			if !putMeshoptIndex(out[(3*i+k)*stride:], stride, v) {
				return nil, errMeshoptIndex
			}
		}
	}
	if len(s.reader) != 0 {
		return nil, errMeshoptIndex
	}
	return out, nil
}
