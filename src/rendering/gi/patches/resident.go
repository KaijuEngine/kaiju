// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"unsafe"

	"kaijuengine.com/tinybvh"
)

// Residency belongs to one mapped allocation. Its owner must reset it
// before replacing or overwriting that storage. Only read-only ranges are
// eligible. Never retain site history, mutable TLAS data or material state.
type Residency struct {
	trees            map[int]*tinybvh.BVH
	faces            map[int]*uint32
	skipped          int
	directory, table int
	lengths          []int
	tiles            map[int]tileRange
	// Enable only for copy-on-write images. Keep rewriting editable pixels
	// when the caller cannot guarantee immutable backing arrays.
	ImmutableTiles bool
	// MaxWords limits optional alignment, zero uses the storage format limit.
	MaxWords int
}

type tileRange struct {
	first *uint32
	words int
}

// UntouchedBytes includes any unused alignment space in this snapshot.
func (r Residency) UntouchedBytes() int { return r.skipped * 4 }

// MetadataBytes counts the retained keys and values, excluding map overhead.
func (r Residency) MetadataBytes() int {
	word := int(unsafe.Sizeof(int(0)))
	return (len(r.trees)+len(r.faces))*2*word + cap(r.lengths)*word + len(r.tiles)*(word+int(unsafe.Sizeof(tileRange{})))
}

type packing struct {
	old, next Residency
	align     int
}

// Keep large storage ranges stable when a few placements are added or
// removed. The shader only accesses the explicit offsets in the header.
func (p *packing) end(n int) int {
	if p == nil || p.align == 0 {
		return n
	}
	return (n + p.align - 1) & ^(p.align - 1)
}

func (p *packing) pad(w []uint32) []uint32 {
	if p == nil {
		return w
	}
	end := p.end(len(w))
	p.next.skipped += end - len(w)
	return w[:end]
}

func (p *packing) mesh(w []uint32, tree *tinybvh.BVH) []uint32 {
	if p != nil {
		at := len(w)
		p.next.trees[at] = tree
		if p.old.trees[at] == tree {
			n := nodeWords*tree.NodeCount() + tree.ReferenceCount()
			p.next.skipped += n
			return w[:at+n]
		}
	}
	return appendTree(w, tree)
}

func (p *packing) triangles(dst []uint32, at int, src []uint32) {
	if p != nil && len(src) > 0 {
		// Each rigidObject owns a fresh immutable slice for its entire lifetime.
		// Retain the pointer as a Go reference so its address cannot be recycled.
		p.next.faces[at] = &src[0]
		if p.old.faces[at] == &src[0] {
			p.next.skipped += len(src)
			return
		}
	}
	copy(dst[at:at+len(src)], src)
}

// The directory stores one pointer per primitive. Equal consecutive
// lengths at the same address refer to the same material slot, even if
// its tint, textures, or geometry changed. Rewrite the slot itself.
func (p *packing) directory(w []uint32, header, table int, objects []rigidObject) {
	at, prev := header, 0
	if p != nil {
		p.next.directory, p.next.table = header, table
		p.next.lengths = make([]int, len(objects))
		prev = p.old.directory
	}
	for i, obj := range objects {
		n := len(obj.triangles) / 18
		keep := false
		if p != nil {
			p.next.lengths[i] = n
			if i < len(p.old.lengths) {
				old := p.old.lengths[i]
				keep = prev == at && old == n && p.old.table == table
				prev += old
			}
		}
		if keep {
			p.next.skipped += n
		} else {
			for j := range n {
				w[at+j] = uint32(table + i*materialWords)
			}
		}
		at += n
	}
}

func (p *packing) pixels(w, pixels []uint32) []uint32 {
	if p != nil && p.next.ImmutableTiles {
		if p.next.tiles == nil {
			p.next.tiles = make(map[int]tileRange)
		}
		key := tileRange{&pixels[0], len(pixels)}
		p.next.tiles[len(w)] = key
		if p.old.tiles[len(w)] == key {
			p.next.skipped += len(pixels)
			return w[:len(w)+len(pixels)]
		}
	}
	return append(w, pixels...)
}

func newPacking(n int) *packing {
	p := &packing{next: Residency{trees: make(map[int]*tinybvh.BVH, n), faces: make(map[int]*uint32, n)}}
	return p
}
