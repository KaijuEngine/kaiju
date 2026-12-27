// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/rendering/loaders/gltf"
)

// Only the web exporter retains these mappings. Using the page builder's
// original vertex numbers avoids a second, mesh-sized vertex lookup table.
type webGeometrySources []webMeshSource

type webMeshSource struct {
	key   string
	pages map[int][]webPageSource
}

type webPageSource struct {
	key   string
	remap []uint32
}

func (s *webGeometrySources) add(key string) *webMeshSource {
	*s = append(*s, webMeshSource{key, make(map[int][]webPageSource)})
	return &(*s)[len(*s)-1]
}

// The launcher needs only numeric ranges, never asset names. Offsets are
// absolute byte addresses in the reassembled, potentially unaligned archive.
type webGeometry struct {
	Indices  [][3]int64 // offset, count, bytes per index
	Sections []webVertexSection
}

type webVertexSection struct {
	Streams [5]int64 // position, normal, tangent, UV0, color. Zero means zero fill.
	Count   int
	Pages   [][2]int64 // offset, vertex count
}

// Compare the actual compressed parts, including the incremental launcher
// cost. Small meshes can cost more to describe than they save. Both outputs
// stay in the build's private temporary directory until publishWeb succeeds.
func (s webGeometrySources) split(dir string, chunkMB uint32) ([]webPart, *webGeometry, error) {
	parts, err := splitWebArchive(dir, chunkMB)
	if err != nil || len(s) == 0 {
		return parts, nil, err
	}
	path := filepath.Join(dir, "game.dat")
	recipe, err := s.pack(path)
	if err != nil || recipe == nil {
		return parts, nil, err
	}
	candidate := filepath.Join(dir, "geometry")
	if err := os.Mkdir(candidate, 0755); err != nil {
		return nil, nil, err
	}
	if _, err := splitWebArchiveInto(path, candidate, chunkMB); err != nil {
		return nil, nil, err
	}
	metadata, err := json.Marshal(recipe)
	if err != nil {
		return nil, nil, err
	}
	// Reserve 64 bytes for the JSON script tag and decoder separator.
	savings := -int64(len(webGeometryDecoder) + len(metadata) + 64)
	for _, part := range parts {
		plain, err := os.Stat(filepath.Join(dir, part.Name))
		if err != nil {
			return nil, nil, err
		}
		filtered, err := os.Stat(filepath.Join(candidate, part.Name))
		if err != nil {
			return nil, nil, err
		}
		savings += plain.Size() - filtered.Size()
	}
	if savings <= 0 {
		return parts, nil, nil
	}
	for _, part := range parts {
		if err := os.Rename(filepath.Join(candidate, part.Name), filepath.Join(dir, part.Name)); err != nil {
			return nil, nil, err
		}
	}
	slog.Info("Packed lossless web geometry", "sections", len(recipe.Sections), "indexStreams", len(recipe.Indices), "savedBytes", savings)
	return parts, recipe, nil
}

// Filter only the private staging file after packaging and before gzip.
// Nothing moves: the index, CRCs and chunk boundaries describe the original.
// Each source is read and checked against its CRC before its first write.
func (s webGeometrySources) pack(path string) (out *webGeometry, err error) {
	if len(s) == 0 {
		return nil, nil
	}
	archive, err := content_archive.OpenArchiveFile(path, nil)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	dst, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, dst.Close()) }()
	out = &webGeometry{}
	for _, source := range s {
		raw, err := archive.Read(source.key)
		if err != nil {
			return nil, err
		}
		entry, _ := archive.AssetInfo(source.key)
		layout, ok := webGLBLayout(raw)
		if !ok {
			continue
		}
		if err := out.filterMesh(archive, dst, source, raw, int64(entry.Offset), layout); err != nil {
			return nil, fmt.Errorf("mesh %s: %w", source.key, err)
		}
	}
	if len(out.Sections)+len(out.Indices) == 0 {
		return nil, nil
	}
	return out, nil
}

// Only consider simple, contiguous accessors in the embedded BIN chunk.
// Skip unfamiliar layouts. They still ship normally through gzip.
type webGLB struct {
	gltf.GLTF
	start, size int
}

func webGLBLayout(raw []byte) (webGLB, bool) {
	var l webGLB
	if len(raw) < 28 || string(raw[:4]) != "glTF" || binary.LittleEndian.Uint32(raw[4:]) != 2 ||
		int(binary.LittleEndian.Uint32(raw[8:])) != len(raw) || string(raw[16:20]) != "JSON" {
		return l, false
	}
	n := int(binary.LittleEndian.Uint32(raw[12:]))
	if n < 0 || n > len(raw)-28 || string(raw[24+n:28+n]) != "BIN\x00" {
		return l, false
	}
	l.start = 28 + n
	l.size = int(binary.LittleEndian.Uint32(raw[20+n:]))
	if l.size < 0 || l.size > len(raw)-l.start || json.Unmarshal(raw[20:20+n], &l.GLTF) != nil {
		return l, false
	}
	return l, true
}

func (l *webGLB) stream(index int, kind string, component int32, width int) (offset, count int) {
	if index < 0 || index >= len(l.Accessors) {
		return 0, 0
	}
	a := l.Accessors[index]
	if a.Type != kind || a.ComponentType != component || a.Count <= 0 || a.ByteOffset < 0 ||
		a.BufferView < 0 || int(a.BufferView) >= len(l.BufferViews) {
		return 0, 0
	}
	v := l.BufferViews[a.BufferView]
	if v.Buffer != 0 || v.ByteStride != 0 || v.ByteOffset < 0 || v.ByteLength < 0 ||
		int(v.ByteLength) > l.size-int(v.ByteOffset) || int(a.Count) > (int(v.ByteLength)-int(a.ByteOffset))/width {
		return 0, 0
	}
	return l.start + int(v.ByteOffset) + int(a.ByteOffset), int(a.Count)
}

// Mirror the static page's 16 float words. A missing optional stream is
// usable only when the page actually contains zeros for those components.
var webAttributes = [...]struct {
	name, kind string
	width      int
}{
	{"POSITION", gltf.VEC3, 12}, {"NORMAL", gltf.VEC3, 12}, {"TANGENT", gltf.VEC4, 16},
	{"TEXCOORD_0", gltf.VEC2, 8}, {"COLOR_0", gltf.VEC4, 16},
}

func (l *webGLB) attributes(p gltf.Primitive) (streams [5]int, count int) {
	for i, f := range webAttributes {
		id, ok := p.Attributes[f.name]
		if !ok {
			continue
		}
		offset, n := l.stream(int(id), f.kind, gltf.FLOAT, f.width)
		if n == 0 || i > 0 && count != n {
			return streams, 0
		}
		streams[i], count = offset, n
	}
	return streams, count
}

func (g *webGeometry) filterMesh(archive *content_archive.Archive, dst *os.File, source webMeshSource, raw []byte, base int64, l webGLB) error {
	var indices [][3]int
	for section, mesh := range l.Meshes {
		for _, p := range mesh.Primitives {
			if p.Indices == nil {
				continue
			}
			id := int(*p.Indices)
			offset, n := l.stream(id, gltf.SCALAR, gltf.UNSIGNED_INT, 4)
			width := 4
			if n == 0 {
				offset, n = l.stream(id, gltf.SCALAR, gltf.UNSIGNED_SHORT, 2)
				width = 2
			}
			if n >= 256 {
				indices = append(indices, [3]int{offset, n, width})
			}
		}
		pages := source.pages[section]
		if len(pages) == 0 || len(mesh.Primitives) != 1 {
			continue
		}
		streams, n := l.attributes(mesh.Primitives[0])
		if n == 0 {
			continue
		}
		set := webVertexSection{Count: n}
		for i, start := range streams {
			if start != 0 {
				set.Streams[i] = base + int64(start)
			}
		}
		for _, p := range pages {
			page, err := archive.Read(p.key)
			if err != nil {
				return err
			}
			packed := packWebPage(raw, streams, n, page, p.remap)
			if packed == nil {
				continue
			}
			entry, _ := archive.AssetInfo(p.key)
			offset := int64(entry.Offset)
			if _, err = dst.WriteAt(packed, offset); err != nil {
				return err
			}
			set.Pages = append(set.Pages, [2]int64{offset, int64(len(p.remap))})
		}
		if len(set.Pages) > 0 {
			g.Sections = append(g.Sections, set)
		}
	}
	// Primitives may share an accessor. Never transform a byte twice.
	slices.SortFunc(indices, func(a, b [3]int) int { return a[0] - b[0] })
	end := 0
	for _, r := range indices {
		start, count, width := r[0], r[1], r[2]
		if start < end {
			continue
		}
		end = start + count*width
		// Bound the browser's temporary storage even for very large meshes.
		for start < end {
			n := min((end-start)/width, 1<<18)
			packed := packWebIndices(raw[start:start+n*width], width)
			if _, err := dst.WriteAt(packed, base+int64(start)); err != nil {
				return err
			}
			g.Indices = append(g.Indices, [3]int64{base + int64(start), int64(n), int64(width)})
			start += n * width
		}
	}
	return nil
}

// Separate the bytes of each delta so gzip can compress runs of identical
// high bytes. Arithmetic wraps at the original unsigned component width.
func packWebIndices(src []byte, width int) []byte {
	dst := make([]byte, len(src))
	n := len(src) / width
	var prev uint32
	for i := range n {
		var index uint32
		if width == 2 {
			index = uint32(binary.LittleEndian.Uint16(src[i*2:]))
		} else {
			index = binary.LittleEndian.Uint32(src[i*4:])
		}
		delta := index - prev
		prev = index
		for j := range width {
			dst[j*n+i] = byte(delta >> (8 * j))
		}
	}
	return dst
}

// Store one-based references in four byte planes. A zero reference consumes
// a literal 64-byte vertex. Compare raw words, including signed zeros, rather
// than assuming imported, transformed or generated attributes match the GLB.
func packWebPage(raw []byte, streams [5]int, count int, page []byte, remap []uint32) []byte {
	n := len(remap)
	if n < 16 || n > len(page)/64 {
		return nil
	}
	dst := make([]byte, n*64)
	next := 4 * n
	var vertex [64]byte
	for i, v := range remap {
		if uint64(v) >= uint64(count) {
			return nil
		}
		at := 0
		for j, offset := range streams {
			width := webAttributes[j].width
			if offset != 0 {
				start := offset + int(v)*width
				copy(vertex[at:at+width], raw[start:start+width])
			}
			at += width
		}
		original := page[i*64 : (i+1)*64]
		if !bytes.Equal(original, vertex[:]) {
			// Leave mostly literal pages in their original representation.
			if next+64 > len(dst)/2 {
				return nil
			}
			copy(dst[next:], original)
			next += 64
			continue
		}
		for j := range 4 {
			dst[j*n+i] = byte((v + 1) >> (8 * j))
		}
	}
	return dst
}
