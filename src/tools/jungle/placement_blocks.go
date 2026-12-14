package jungle

import "kaijuengine.com/matrix"

// PlacementBlock references one contiguous part of a prototype's immutable
// matrix stream. Low and High include the transformed extents of all models.
type PlacementBlock struct {
	Models    []matrix.Mat4
	Low, High matrix.Vec3
	PlacementBounds
}

// PlacementBounds is all that tier selection needs after the immutable
// stream has been registered. Retaining it alone keeps the scan pointer-free.
type PlacementBounds struct {
	start, end           matrix.Vec3 // bounds of centers, excluding model extents
	minRadius, maxRadius matrix.Float
}

// PlacementBlocks builds one reusable stream, in Morton order on the ground
// plane. The exporter sorts cells lexicographically, so directly slicing
// them can join opposite ends of the map in a single block. Only the last
// block can be short. Treat both the stream and its block slices as read-only.
func (idx *ResidencyIndex) PlacementBlocks(id, maxPlacements int) ([]matrix.Mat4, []PlacementBlock) {
	if maxPlacements < 1 {
		panic("invalid placement block size")
	}
	src := idx.placementSource(id)
	n := len(src.models)
	if n == 0 {
		return nil, nil
	}
	order := mortonOrder(src)
	ordered := make([]matrix.Mat4, n)
	blocks := make([]PlacementBlock, 1+(n-1)/maxPlacements)
	for i := range blocks {
		first := i * maxPlacements
		end := first + min(maxPlacements, n-first)
		b := &blocks[i]
		b.Models = ordered[first:end:end]
		mm := matrix.NewVec3MinMax()
		centers := matrix.NewVec3MinMax()
		b.minRadius = matrix.FloatMax
		for j := first; j < end; j++ {
			k := order[j].id
			ordered[j] = src.models[k]
			box := &src.boxes[k]
			centers.Min = matrix.Vec3Min(centers.Min, box.center)
			centers.Max = matrix.Vec3Max(centers.Max, box.center)
			mm.Min = matrix.Vec3Min(mm.Min, box.center.Subtract(box.extent))
			mm.Max = matrix.Vec3Max(mm.Max, box.center.Add(box.extent))
			b.minRadius = min(b.minRadius, box.radius)
			b.maxRadius = max(b.maxRadius, box.radius)
		}
		b.Low, b.High = mm.Min, mm.Max
		b.start, b.end = centers.Min, centers.Max
	}
	return ordered, blocks
}

type mortonEntry struct {
	key, id uint32
}

// Spread ten bits into even positions. Stable radix passes preserve source
// order within each bin without repeatedly moving full matrices.
func spreadXZ(v uint32) uint32 {
	v = (v | v<<8) & 0x00ff00ff
	v = (v | v<<4) & 0x0f0f0f0f
	v = (v | v<<2) & 0x33333333
	return (v | v<<1) & 0x55555555
}

func mortonOrder(src *residencyPrototype) []mortonEntry {
	mm := matrix.NewVec3MinMax()
	for _, block := range src.blocks {
		mm.Min = matrix.Vec3Min(mm.Min, block.low)
		mm.Max = matrix.Vec3Max(mm.Max, block.high)
	}
	span := mm.Max.Subtract(mm.Min)
	scale := 1023 / max(1, span[0], span[2])
	order := make([]mortonEntry, len(src.boxes))
	for i := range src.boxes {
		p := src.boxes[i].center.Subtract(mm.Min)
		key := spreadXZ(uint32(p[0]*scale)) | spreadXZ(uint32(p[2]*scale))<<1
		order[i] = mortonEntry{key, uint32(i)}
	}
	tmp := make([]mortonEntry, len(order))
	for _, shift := range [...]int{0, 10} {
		var cursor [1024]int
		for _, e := range order {
			cursor[(e.key>>shift)&1023]++
		}
		offset := 0
		for k, n := range cursor {
			cursor[k], offset = offset, offset+n
		}
		for _, e := range order {
			k := (e.key >> shift) & 1023
			tmp[cursor[k]] = e
			cursor[k]++
		}
		order, tmp = tmp, order
	}
	return order
}

// Tiers returns a conservative mask of InstanceTiers and whether any model
// can cast a shadow in w. The GPU still performs the exact per-model tests.
// The nearest and farthest distances bound every center for the whole window.
func (b *PlacementBounds) Tiers(w ResidencyWindow) (mask uint8, caster bool) {
	camera, shadow := b.DetailMasks(w, 0)
	return camera, shadow != 0
}

// DetailMasks bounds camera and shadow LOD independently over the same
// travel window. A zero shadow scale shares camera detail. Both passes
// refine the selected leaves on the GPU.
func (b *PlacementBounds) DetailMasks(w ResidencyWindow, shadowScale matrix.Float) (camera, shadow uint8) {
	travel := w.travel + .1
	a, z := b.start.Subtract(w.eye), w.eye.Subtract(b.end)
	nx, ny, nz := max(0, a[0], z[0]), max(0, a[1], z[1]), max(0, a[2], z[2])
	near := matrix.Sqrt(nx*nx+ny*ny+nz*nz) - travel
	caster := near <= w.casterRange+b.maxRadius
	if !caster && near > w.far+w.padding*b.maxRadius {
		return 0, 0
	}
	fx, fy, fz := min(a[0], z[0]), min(a[1], z[1]), min(a[2], z[2])
	far := matrix.Sqrt(fx*fx+fy*fy+fz*fz) + travel
	camera = b.tierMask(near, far, w.scale)
	if caster {
		shadow = camera
		if shadowScale > 0 {
			shadow = b.tierMask(near, far, shadowScale)
		}
	}
	return camera, shadow
}

func (b *PlacementBounds) tierMask(near, far, scale matrix.Float) uint8 {
	minSize, maxSize := b.minRadius*scale, b.maxRadius*scale
	mask := uint8(1)
	for i := 1; i < tierCount; i++ {
		cut := tierMinPixels[i]
		if maxSize < near*cut {
			break
		}
		if minSize >= far*cut {
			mask = 0
		}
		mask |= 1 << i
	}
	return mask
}
