package scene_visibility

import (
	"fmt"
	"iter"
	"math"
	"math/bits"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// CellBatch describes a single scene_cells.comp dispatch. A spatial cell
// is one leaf of a prototype's tree and has at most 32 placements. The
// returned slices are valid until the iterator advances.
type CellBatch struct {
	Words            []uint32
	Cells            []Range
	GroupsX, GroupsY uint32
	Draws            []Draw
}

// DrawGeometry describes a prototype's section in the caller's shared buffers.
type DrawGeometry struct {
	IndexCount, FirstIndex uint32
	VertexOffset           int32
}

// Draw reserves a disjoint region of the instance stream for a prototype.
// FirstInstance indexes the local PlacementIDs and the compacted output.
type Draw struct {
	DrawGeometry
	Prototype, FirstInstance, Capacity uint32
}

// scene_cells.comp header: leaf count, leaves, masks, commands, draw count,
// placement remap, placement count, source records, output records, stride,
// shared tail size. Each camera has six planes and an optional detail band.
// A template record follows the array of cameras. Instance-record batches
// reserve one depth-rejection counter per pose after the indirect commands.
// Addresses and strides throughout the buffer are measured in uint32 words.
const (
	headerWords  = 11
	cameraWords  = 30
	cellWords    = 10
	boxWords     = 6
	commandWords = 5
)

// CellBatches packs camera planes, leaf records and placement bounds into
// one SSBO per dispatch. Chunk by storage, not by scene size. Each placement
// crosses the upload boundary once, even for a whole camera path.
func (idx *Index) CellBatches(frusta []geometry.Frustum) (iter.Seq[CellBatch], error) {
	return idx.cellBatches(frusta, nil, 0)
}

// DrawBatches additionally generates one indexed indirect command per
// prototype per chunk. With recordWords == 0 the shader writes original
// placement IDs. Otherwise populate Records in PlacementIDs order before
// dispatch to compact the vertex instance records themselves. Order within
// a draw is unspecified. Render opaque or masked surfaces with this path.
//
// Copy Words to persistent storage once per slot. For subsequent dispatches
// only the camera and command counts need resetting via Prepare. Synchronize
// compute writes with both indirect command and instance reads before drawing.
func (idx *Index) DrawBatches(frusta []geometry.Frustum, geometryFor func(prototype uint32) DrawGeometry, recordWords uint32) (iter.Seq[CellBatch], error) {
	if geometryFor == nil {
		return nil, fmt.Errorf("missing prototype geometry")
	}
	return idx.cellBatches(frusta, geometryFor, recordWords)
}

func (idx *Index) cellBatches(frusta []geometry.Frustum, geometryFor func(uint32) DrawGeometry, recordWords uint32) (iter.Seq[CellBatch], error) {
	if len(frusta) == 0 || len(frusta) > 65535 {
		return nil, fmt.Errorf("invalid camera count %d", len(frusta))
	}
	// Vulkan 1.1 guarantees a 128 MiB storage range. Leave some headroom.
	const maxWords = 96 << 18
	first := headerWords + len(frusta)*cameraWords
	rejections := 0
	if recordWords != 0 {
		rejections = len(frusta)
	}
	// Static draw streams have one prototype and one camera. Put the
	// command and its rejection counter before the shared material tail
	// so the entire changing region is one small, contiguous header.
	inline := recordWords != 0 && len(idx.prototypes) == 1 && len(frusta) == 1
	if inline {
		first += commandWords + 1
		rejections = 0
	}
	perCell := uint64(cellWords + leafSize*boxWords + len(frusta))
	if geometryFor != nil {
		perCell += leafSize*(1+uint64(recordWords)+uint64(max(1, recordWords))*uint64(len(frusta))) + commandWords*uint64(len(frusta))
	}
	if perCell+uint64(recordWords) > uint64(maxWords-first-rejections) {
		return nil, fmt.Errorf("a cell with %d cameras and %d words per record exceeds dispatch storage", len(frusta), recordWords)
	}
	first += int(recordWords)
	limit := min(len(idx.nodes), (maxWords-first-rejections)/int(perCell))
	return func(yield func(CellBatch) bool) {
		words := make([]uint32, first+limit*int(perCell)+rejections)
		cells := make([]Range, 0, limit)
		var draws []Draw
		prototypeIndex := 0
		putBox := func(at int, b bounds) {
			for _, v := range b {
				for _, n := range v {
					words[at] = math.Float32bits(float32(n))
					at++
				}
			}
		}
		for cursor := 0; cursor < len(idx.nodes); {
			words[10] = 0
			cells = cells[:0]
			draws = draws[:0]
			box := first + limit*cellWords
			for cursor < len(idx.nodes) && len(cells) < limit {
				n := &idx.nodes[cursor]
				cursor++
				if n.right != 0 {
					continue
				}
				offset := first + len(cells)*cellWords
				words[offset], words[offset+1] = uint32(box), n.end-n.first
				putBox(offset+2, n.box)
				cells = append(cells, Range{n.first, n.end - n.first})
				if geometryFor != nil {
					for n.first >= idx.nodes[idx.prototypes[prototypeIndex].root].end {
						prototypeIndex++
					}
					p := idx.prototypes[prototypeIndex].id
					local := n.first - cells[0].First
					if len(draws) == 0 || draws[len(draws)-1].Prototype != p {
						draws = append(draws, Draw{DrawGeometry: geometryFor(p), Prototype: p, FirstInstance: local})
					}
					draws[len(draws)-1].Capacity += n.end - n.first
					words[offset+8], words[offset+9] = uint32(len(draws)-1), local
				}
				for _, b := range idx.boxes[n.first:n.end] {
					putBox(box, b)
					box += boxWords
				}
			}
			words[0], words[1], words[2] = uint32(len(cells)), uint32(first), uint32(box)
			end := box + len(cells)*len(frusta)
			clear(words[box:end])
			if geometryFor != nil {
				words[4] = uint32(len(draws))
				if inline {
					words[3] = headerWords + cameraWords
				} else {
					words[3] = uint32(end)
					end += len(draws)*commandWords*len(frusta) + rejections
				}
				start, last := cells[0].First, cells[len(cells)-1]
				ids := idx.ids[start : last.First+last.Count]
				words[5], words[6] = uint32(end), uint32(len(ids))
				end += copy(words[end:], ids)
				words[7], words[9] = uint32(end), recordWords
				end += len(ids) * int(recordWords)
				words[8] = uint32(end)
				end += len(ids) * int(max(1, recordWords)) * len(frusta)
			}
			b := CellBatch{Words: words[:end], Cells: cells, GroupsX: uint32((len(cells) + 63) / 64), GroupsY: uint32(len(frusta)), Draws: draws}
			// A full workgroup cooperates on each leaf's instance copies.
			// Larger dispatches retain the one-invocation-per-leaf path.
			if recordWords != 0 && len(cells) <= 65535 {
				b.GroupsX = uint32(len(cells))
			}
			for pose, f := range frusta {
				for i, d := range draws {
					at := b.CommandOffset(pose) + uint32(i)*commandWords
					words[at], words[at+2], words[at+3], words[at+4] = d.IndexCount, d.FirstIndex, uint32(d.VertexOffset), d.FirstInstance
				}
				b.Prepare(pose, f)
			}
			if !yield(b) {
				return
			}
		}
	}, nil
}

// PlacementIDs returns the stable source IDs ordered by spatial leaf.
func (b CellBatch) PlacementIDs() []uint32 { return b.Words[b.Words[5]:b.Words[7]] }

func (b CellBatch) PlacementCount() uint32 { return b.Words[6] }

// CellBounds returns the world-space min and max for one packed leaf.
func (b CellBatch) CellBounds(leaf uint32) (lo, hi matrix.Vec3) {
	w := b.Words[b.Words[1]+leaf*cellWords+2:]
	for i := range 3 {
		lo[i] = matrix.Float(math.Float32frombits(w[i]))
		hi[i] = matrix.Float(math.Float32frombits(w[i+3]))
	}
	return
}

// PackSourceTail omits shared words from the immutable input. Call this
// before populating Records. The output keeps the full vertex binding stride.
func (b *CellBatch) PackSourceTail(n uint32) {
	b.SetSharedTail(n)
	b.Words[8] = b.Words[7] + b.PlacementCount()*(b.Words[9]-n)
	b.Words = b.Words[:b.InstanceOffset(int(b.GroupsY))]
}

// SplitStaticTail follows PackSourceTail on a single-prototype, single-pose
// batch before filling Records. Compact only the model, keeping the material
// in the fenced header for a zero-stride binding. The last sixteen words
// must remain available for the alternate shadow planes in scene_cells.comp.
func (b *CellBatch) SplitStaticTail() {
	if b.GroupsY != 1 || b.DrawCount() != 1 || b.Words[9]-b.Words[10] != 16 ||
		b.Words[1] != b.StaticTailOffset()+b.Words[9] || uint32(len(b.Records())) != b.PlacementCount()*16 {
		panic("expected a packed static model batch")
	}
	b.Words[9], b.Words[10] = 16, 0
	// Spend at most 15 of the reclaimed words to align both matrix streams
	// on 64-byte boundaries. Keep the remap contiguous with the source.
	pad := -b.Words[7] & 15
	if pad != 0 && int(b.InstanceOffset(1)+pad) <= len(b.Words) {
		copy(b.Words[b.Words[5]+pad:], b.PlacementIDs())
		b.Words[5] += pad
		b.Words[7] += pad
		b.Words[8] += pad
	}
	b.Words = b.Words[:b.InstanceOffset(1)]
}

// StaticTailOffset locates the separate material payload in words.
func (b CellBatch) StaticTailOffset() uint32 { return b.RejectionOffset(0) + 1 }

func (b CellBatch) WriteStaticTail(tail []uint32) {
	dst := b.Words[b.StaticTailOffset() : b.Words[1]-16]
	if len(tail) > len(dst) {
		panic("material exceeds static header")
	}
	copy(dst, tail)
	clear(dst[len(tail):])
}

// Records is the writable source stream for a nonzero record stride.
func (b CellBatch) Records() []uint32 { return b.Words[b.Words[7]:b.Words[8]] }

// SetSharedTail replaces the last n words of every output record with a
// shared template. Source records retain their original stride.
func (b CellBatch) SetSharedTail(n uint32) {
	if n > b.Words[9] {
		panic("shared tail exceeds instance stride")
	}
	b.Words[10] = n
}

func (b CellBatch) SharedTail() []uint32 {
	return b.Words[b.Words[1]-b.Words[10] : b.Words[1]]
}

func (b CellBatch) DrawCount() uint32 { return b.Words[4] }

// CommandOffset points at packed VkDrawIndexedIndirectCommand records in words.
func (b CellBatch) CommandOffset(pose int) uint32 {
	return b.Words[3] + uint32(pose)*b.DrawCount()*commandWords
}

// RejectionOffset is valid for batches with vertex instance records.
func (b CellBatch) RejectionOffset(pose int) uint32 {
	return b.CommandOffset(int(b.GroupsY)) + uint32(pose)
}

// InstanceOffset points at the compacted vertex stream in words. Bind here
// and use the command's firstInstance to index each prototype's survivors.
func (b CellBatch) InstanceOffset(pose int) uint32 {
	return b.Words[8] + uint32(pose)*b.Words[6]*max(1, b.Words[9])
}

// DetailBand selects a half-open range of projected bounding radii. The
// radial metric is independent of view direction so offscreen casters get
// the same detail as their color pass. Zero MaxPixels means unbounded.
type DetailBand struct {
	Eye                              matrix.Vec3
	PixelScale, MinPixels, MaxPixels matrix.Float
}

func (d DetailBand) accepts(b bounds) bool {
	if d.PixelScale == 0 {
		return true
	}
	center := b[0].Add(b[1]).Scale(.5)
	d2 := center.Subtract(d.Eye).LengthSquared()
	r2 := b[1].Subtract(b[0]).Scale(.5).LengthSquared() * d.PixelScale * d.PixelScale
	return r2 >= d.MinPixels*d.MinPixels*d2 && (d.MaxPixels == 0 || r2 < d.MaxPixels*d.MaxPixels*d2)
}

// InBand is the graphics-only fallback for the compute shader's LOD test.
func (idx *Index) InBand(j uint32, d DetailBand) bool { return d.accepts(idx.boxes[j]) }

// PlacementBounds takes the same spatially ordered index as InBand.
func (idx *Index) PlacementBounds(j uint32) geometry.AABB {
	b := idx.boxes[j]
	return geometry.AABBFromMinMax(b[0], b[1])
}

// Prepare updates a camera and clears its draw counters without reallocating.
// Call for each pose before reusing a completed dispatch slot.
func (b CellBatch) Prepare(pose int, f geometry.Frustum) {
	b.PrepareDetail(pose, f, DetailBand{})
}

func (b CellBatch) PrepareDetail(pose int, f geometry.Frustum, d DetailBand) {
	if pose < 0 || pose >= int(b.GroupsY) {
		panic("invalid cell camera index")
	}
	at := headerWords + pose*cameraWords
	for _, p := range f.Planes {
		for _, value := range p.Normal {
			b.Words[at] = math.Float32bits(float32(value))
			at++
		}
		b.Words[at] = math.Float32bits(float32(p.Dot))
		at++
	}
	for _, v := range [...]matrix.Float{d.Eye[0], d.Eye[1], d.Eye[2], d.PixelScale, d.MinPixels, d.MaxPixels} {
		b.Words[at] = math.Float32bits(float32(v))
		at++
	}
	for i := range b.DrawCount() {
		b.Words[b.CommandOffset(pose)+commandWords*i+1] = 0
	}
	if b.Words[9] != 0 {
		b.Words[b.RejectionOffset(pose)] = 0
	}
}

// Masks returns one survivor mask per cell after this dispatch has completed.
// Bit j refers to Index.PlacementIDs()[Cells[i].First+j].
func (b CellBatch) Masks(pose int) []uint32 {
	base := int(b.Words[2]) + pose*len(b.Cells)
	return b.Words[base : base+len(b.Cells)]
}

// CompareIDs checks the packed commands and exact, unordered placement IDs
// after an ID-only DrawBatches dispatch. ids is Index.PlacementIDs. scratch
// must be zeroed, sized to the original placement table, and can be reused
// on success. The returned counts are visible placements and nonempty draws.
func (b CellBatch) CompareIDs(pose int, ref Result, ids, scratch []uint32) (int, int, error) {
	if b.Words[9] != 0 || b.DrawCount() == 0 {
		return 0, 0, fmt.Errorf("expected a compact placement ID stream")
	}
	want, err := b.Compare(pose, ref)
	if err != nil {
		return 0, 0, err
	}
	// Intersect each CPU prototype's ranges with this chunk. Tag IDs with
	// their expected draw number to catch cross-prototype writes and duplicates.
	start := b.Cells[0].First
	end := start + uint32(len(b.PlacementIDs()))
	draw := 0
	for _, batch := range ref.Batches {
		for _, span := range ref.Ranges[batch.FirstRange : batch.FirstRange+batch.RangeCount] {
			lo, hi := max(span.First, start), min(span.First+span.Count, end)
			if lo >= hi {
				continue
			}
			for draw < len(b.Draws) && b.Draws[draw].Prototype < batch.Prototype {
				draw++
			}
			if draw == len(b.Draws) || b.Draws[draw].Prototype != batch.Prototype {
				return 0, 0, fmt.Errorf("missing draw for prototype %d", batch.Prototype)
			}
			for _, id := range ids[lo:hi] {
				if uint64(id) >= uint64(len(scratch)) {
					return 0, 0, fmt.Errorf("insufficient scratch for placement %d", id)
				}
				scratch[id] = uint32(draw) + 1
			}
		}
	}
	visible, nonempty := 0, 0
	for i, d := range b.Draws {
		at := b.CommandOffset(pose) + uint32(i)*commandWords
		cmd := b.Words[at : at+commandWords]
		if cmd[0] != d.IndexCount || cmd[1] > d.Capacity || cmd[2] != d.FirstIndex || int32(cmd[3]) != d.VertexOffset || cmd[4] != d.FirstInstance {
			return 0, 0, fmt.Errorf("pose %d prototype %d: invalid indirect command %v", pose, d.Prototype, cmd)
		}
		if cmd[1] == 0 {
			continue
		}
		nonempty++
		first := b.InstanceOffset(pose) + cmd[4]
		for _, id := range b.Words[first : first+cmd[1]] {
			if uint64(id) >= uint64(len(scratch)) || scratch[id] != uint32(i)+1 {
				return 0, 0, fmt.Errorf("pose %d prototype %d: unexpected or repeated ID %d", pose, d.Prototype, id)
			}
			scratch[id] = 0
			visible++
		}
	}
	if visible != want {
		return 0, 0, fmt.Errorf("pose %d compacted %d of %d placements", pose, visible, want)
	}
	return visible, nonempty, nil
}

// Compare checks every membership bit against CPU ranges in index order.
func (b CellBatch) Compare(pose int, ref Result) (int, error) {
	visible, r := 0, 0
	for i, mask := range b.Masks(pose) {
		cell := b.Cells[i]
		end := cell.First + cell.Count
		var want uint32
		for r < len(ref.Ranges) {
			span := ref.Ranges[r]
			if span.First >= end {
				break
			}
			a, z := max(span.First, cell.First), min(span.First+span.Count, end)
			if z > a {
				want |= (uint32(1)<<(z-a) - 1) << (a - cell.First)
			}
			if span.First+span.Count > end {
				break
			}
			r++
		}
		if mask != want {
			return 0, fmt.Errorf("pose %d, placements [%d,%d): GPU mask %08x, CPU mask %08x", pose, cell.First, end, mask, want)
		}
		visible += bits.OnesCount32(mask)
	}
	return visible, nil
}
