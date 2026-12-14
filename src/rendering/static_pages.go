package rendering

import (
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

// Static placement pages use the same leaf boundaries as the ordered visibility
// tree. Adjacent selections coalesce, so turning the camera never copies models.
const placementsPerLeaf = 32

type staticLeafList struct {
	spans   []scene_visibility.Range
	count   int
	version uint64
}

func (l *staticLeafList) reset() {
	l.spans = l.spans[:0]
	l.count = 0
	l.version++
}

func (l *staticLeafList) include(first, count int) {
	l.version++
	a, n := uint32(first/placementsPerLeaf), uint32((count+placementsPerLeaf-1)/placementsPerLeaf)
	l.count += count
	if size := len(l.spans); size != 0 {
		last := &l.spans[size-1]
		if last.First+last.Count == a {
			last.Count += n
			return
		}
	}
	l.spans = append(l.spans, scene_visibility.Range{First: a, Count: n})
}

type staticPageSelection struct {
	camera, shadow staticLeafList
	membership     shadowPageMembership
}
type staticBand struct {
	shadowScale matrix.Float
	chunks      []staticPageSelection
	end         int
	visitSlot   int // hint into the current shadow damage query, checked by identity
}

// NewPagedBand shares a single spatially ordered placement set among detail
// levels. Create the bands before registering any drawings. Place the result
// on each material section with StaticSection.Place.
func (s *StaticInstances) NewPagedBand(minPixels, maxPixels matrix.Float) (*StaticInstances, error) {
	if !s.ordered || s.pages != nil || minPixels < 0 || (maxPixels != 0 && maxPixels <= minPixels) {
		return nil, fmt.Errorf("paged bands require an ordered base and a valid detail interval")
	}
	if len(s.packed) == 0 {
		if err := s.packStaticSource(); err != nil {
			return nil, err
		}
	}
	band := &staticBand{chunks: make([]staticPageSelection, len(s.packed))}
	for i, b := range s.packed {
		// At worst every other leaf is selected in the coalesced list.
		spans := (b.Words[0] + 1) / 2
		band.chunks[i].camera.spans = make([]scene_visibility.Range, 0, spans)
		band.chunks[i].shadow.spans = make([]scene_visibility.Range, 0, spans)
		band.chunks[i].membership.spans = make([]scene_visibility.Range, 0, spans)
		band.chunks[i].membership.delta = make([]uint32, 0, b.Words[0])
	}
	return &StaticInstances{mesh: s.mesh, models: s.models, index: s.index, packed: s.packed, ordered: true,
		bounds: s.bounds, affine: s.affine, minPixels: minPixels, maxPixels: maxPixels,
		shadowStretch: s.shadowStretch, pages: band}, nil
}

// SetShadowDetailScale assigns a radial texel budget to all shadow
// sections sharing this paged band. Set it consistently across all bands
// of a prototype before registration and stage their shadow leaves at
// the same scale. By default casters follow the visible mesh silhouette.
func (s *StaticInstances) SetShadowDetailScale(scale matrix.Float) {
	if s.pages == nil || !(scale > 0 && scale <= matrix.FloatMax) {
		panic("shadow detail requires a paged band and a positive finite scale")
	}
	s.pages.shadowScale = scale
}

func (s *StaticInstances) shadowDetailScale(scale matrix.Float) matrix.Float {
	if s.pages != nil && s.pages.shadowScale != 0 {
		return s.pages.shadowScale
	}
	return scale
}

// ResetPages starts a replacement selection. Only mutate between frames after
// draining the render thread. Camera and shadow compactors retain separate
// candidate lists and test exact per-instance bounds and LOD on the GPU.
func (s *StaticInstances) ResetPages() {
	s.pages.end = 0
	for i := range s.pages.chunks {
		p := &s.pages.chunks[i]
		p.camera.reset()
		p.shadow.reset()
	}
}

// IncludePages selects a sorted, non-overlapping range in placement units.
// Ranges must cover complete 32-model leaves, including any short final leaf.
func (s *StaticInstances) IncludePages(first, count int, castsShadow bool) {
	s.includePages(first, count, true, castsShadow)
}

// IncludeShadowPages stages a range used only by the shadow detail band.
// Submit in the same sorted sequence as IncludePages.
func (s *StaticInstances) IncludeShadowPages(first, count int) {
	s.includePages(first, count, false, true)
}

func (s *StaticInstances) includePages(first, count int, camera, castsShadow bool) {
	if count <= 0 || first < s.pages.end || first%placementsPerLeaf != 0 || count > len(s.models)-first ||
		(count%placementsPerLeaf != 0 && first+count != len(s.models)) {
		panic("invalid static placement page range")
	}
	s.pages.end = first + count
	for i, b := range s.packed {
		size := int(b.PlacementCount())
		if first >= size {
			first -= size
			continue
		}
		n := min(size-first, count)
		p := &s.pages.chunks[i]
		if camera {
			p.camera.include(first, n)
		}
		if castsShadow {
			p.shadow.include(first, n)
		}
		count -= n
		if count == 0 {
			return
		}
		first = 0
	}
}

// StaticPageStats separates immutable source traffic from small culling lists
// and the virtual geometry detail pool. Counts include every pass.
type StaticPageStats struct {
	UploadedBytes, ListBytes, FallbackLeaves, OutputGrowths int
	ResidentBytes, ArenaBytes                               int
	// Count actual compact visibility jobs and compatible section reuses
	// separately. These include camera and shadow passes.
	VisibilityDispatches, SharedDispatches int
	// Extra resident mesh bytes and per-frame draws using the compact
	// depth stream, independent of placement residency.
	ShadowVertexBytes, ShadowStreamDraws int
	// Followers using another section's live GPU command, and three-output
	// visibility jobs using subgroup reservations, respectively.
	ShadowSharedCommands, ShadowBallotDispatches int
}

const StaticPageUploadBudget = 16 << 20

// StaticPageStats must be read on the render thread or after draining it.
func (g *GPUDevice) StaticPageStats() StaticPageStats { return g.static.pages.stats }
