// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// A private constant has its own display address and four unlit samples.
// The rectangle lives in (T,D): distance along the contact edge and signed
// distance from the blocker plane. A band never replaces a known leaf.
type contactBand struct {
	face, other             uint32
	origin, tangent, normal matrix.Vec3
	loT, hiT, loD, hiD      matrix.Float
	anchor                  matrix.Vec3
	query                   incident.SurfaceQuery
	samples                 [4]incident.SurfaceQuery
}

func (b *contactBand) contains(p matrix.Vec3) bool {
	d := p.Subtract(b.origin)
	t, z := d.Dot(b.tangent), d.Dot(b.normal)
	return t > b.loT && t < b.hiT && z > b.loD && z < b.hiD
}

func (a *PieceAtlas) bandOwner(face uint32, p matrix.Vec3) uint32 {
	start, _ := slices.BinarySearchFunc(a.bands, face, func(b contactBand, f uint32) int { return int(b.face) - int(f) })
	for i := start; i < len(a.bands) && a.bands[i].face == face; i++ {
		if a.bands[i].contains(p) {
			return uint32(len(a.Rects) - len(a.bands) + i)
		}
	}
	return cacheUnknown
}

// Prove separation of the whole swept band from each other triangle.
// A single separating plane works for every query, every packet sample
// and each segment between them, including at intermediate lift heights.
type bandBox struct {
	center, extent contactPoint
	edge           [3]contactPoint
}

func (b *bandBox) clear(f contactFace) bool {
	p := exteriorFace(f)
	for i := range 3 {
		if min(p[0][i], p[1][i], p[2][i]) > b.center[i]+b.extent[i] ||
			max(p[0][i], p[1][i], p[2][i]) < b.center[i]-b.extent[i] {
			return true
		}
	}
	for i := range p {
		p[i] = p[i].Subtract(b.center)
	}
	separated := func(n contactPoint) bool {
		x, y, z := n.Dot(p[0]), n.Dot(p[1]), n.Dot(p[2])
		r := math.Abs(n.Dot(b.edge[0])) + math.Abs(n.Dot(b.edge[1])) + math.Abs(n.Dot(b.edge[2])) + 2*contactTolerance*n.Length()
		return min(x, y, z) > r || max(x, y, z) < -r
	}
	if separated(p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))) {
		return true
	}
	for _, axis := range b.edge {
		if separated(axis) {
			return true
		}
		for i, q := range p {
			if separated(axis.Cross(q.Subtract(p[(i+1)%3]))) {
				return true
			}
		}
	}
	return false
}

func bandVec(p contactPoint) matrix.Vec3 { return matrix.NewVec3(p[0], p[1], p[2]) }

// Restrict this refinement to an ordinary edge lying exactly in an
// axis-aligned receiver. No inferred contacts or lifted-only markers.
// The orthogonal chart on this short edge avoids cancellation against
// the distant origin of a large floor triangle.
func (a *PieceAtlas) contactBands(geo []contactFace, face, other uint32, dst []contactBand) []contactBand {
	f := geo[face]
	plane := -1
	for i := range 3 {
		if f.p[0][i] == f.p[1][i] && f.p[1][i] == f.p[2][i] {
			plane = i
			break
		}
	}
	if plane < 0 {
		return dst
	}
	h := f.p[0][plane]
	blocker := geo[other]
	q := exteriorFace(blocker)
	at := -1
	for i := range q {
		if blocker.p[i][plane] == h && blocker.p[(i+1)%3][plane] == h && blocker.p[(i+2)%3][plane] != h {
			at = i
			break
		}
	}
	if at < 0 {
		return dst
	}
	o := q[at]
	e, z := q[(at+1)%3].Subtract(o), q[(at+2)%3].Subtract(o)
	length := e.Length()
	n := e.Cross(z)
	if !(length > .002 && length <= .25 && n.Length() > .01*length*z.Length()) {
		return dst
	}
	t, n := e.Scale(1/length), n.Normal()
	across := n
	across[plane] = 0
	if across.Length() < .25 {
		return dst
	}
	across = across.Scale(1 / across.LengthSquared())
	fixed, adaptive := cacheLift(f), adaptiveContactLift(f)
	lift := fixed
	if adaptive.LengthSquared() > fixed.LengthSquared() {
		lift = adaptive
	}
	const width = 32e-6
	const inset = .00025
	// FP32 unit roundoff for the rounded unit axes, local subtraction
	// and three-component dot. Length bounds the tangential separation,
	// and the plane condition bounds the transverse separation by 4D.
	// Add slack for inverse coordinates, lift addition and chord endpoints.
	const unit = 0x1p-24
	guard := 16*unit*(length+4*width) + 4*unit*math.Abs(float64(h)) + 5e-8
	if guard >= inset/4 {
		return dst
	}
	// Within one open interval all three height signs are invariant.
	// Never borrow either outer interval for an intervening strip.
	cuts := []float64{-width, 0, -n.Dot(adaptive), -n.Dot(fixed), width}
	slices.Sort(cuts)
next:
	for i := 1; i < len(cuts); i++ {
		lo, hi := max(-width, cuts[i-1]), min(width, cuts[i])
		// Keep a two-micrometre strip clear of the actual edge, including
		// any coincident cap lying flat against the opposite side.
		edgePad := 2 * contactTolerance / across.Length()
		if lo >= 0 {
			lo = max(lo, edgePad)
		} else {
			hi = min(hi, -edgePad)
		}
		if hi-lo <= 2*guard {
			continue
		}
		box := bandBox{center: o.Add(e.Scale(.5)).Add(lift.Scale(.5)).Add(across.Scale((lo + hi) * .5)), edge: [3]contactPoint{
			t.Scale(length*.5 - inset + guard), across.Scale((hi - lo - guard) * .5), lift.Scale(.5),
		}}
		box.extent = box.edge[0].Abs().Add(box.edge[1].Abs()).Add(box.edge[2].Abs()).Add(contactPoint{2e-6, 2e-6, 2e-6})
		for i, g := range geo {
			if uint32(i) != face && uint32(i) != other && !box.clear(g) {
				continue next
			}
		}
		b := contactBand{face: face, other: other, origin: blocker.p[at], tangent: bandVec(t), normal: bandVec(n),
			loT: inset, hiT: matrix.Float(length - inset), loD: matrix.Float(lo + guard), hiD: matrix.Float(hi - guard)}
		center := (lo + hi) * .5
		if lo == -width {
			center = max(center, hi-4e-6)
		}
		if hi == width {
			center = min(center, lo+4e-6)
		}
		valid := true
		for j, x := range [...]float64{.5, .125, .375, .625, .875} {
			w := o.Add(t.Scale(inset + x*(length-2*inset))).Add(across.Scale(center))
			query, p, ok := pieceQuery(face, f, bandVec(w))
			if !ok || !b.contains(p) || a.owner(face, p, nil) != cacheUnknown {
				valid = false
				break
			}
			for _, v := range [...]contactPoint{{}, adaptive, fixed} {
				s := cacheWorld(p.Add(bandVec(v))).Subtract(o).Dot(n)
				if (center+v.Dot(n))*s <= 0 || math.Abs(s) <= guard {
					valid = false
					break
				}
			}
			if !valid {
				break
			}
			if j == 0 {
				b.query, b.anchor = query, p
			} else {
				b.samples[j-1] = query
			}
		}
		if valid {
			dst = append(dst, b)
		}
	}
	return dst
}

// BuildBandPieceAtlas retains the exact swept tree, atlas addresses and
// exterior guard. New private constants occupy previously unused texels.
func BuildBandPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildBandAtlas(parts, l, 0)
}

// BuildPlanarPieceAtlas keeps private contact guards, sharing incident
// samples only between proven compatible footprints on a plane.
func BuildPlanarPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildBandAtlas(parts, l, 1)
}

// BuildSeparatedPieceAtlas also checks separating axes of the swept hull.
func BuildSeparatedPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildBandAtlas(parts, l, 2)
}

// BuildPrivatePieceAtlas uses the same plane coordinates on neighbors but
// makes no claim that two rows evaluate identical lighting. Runtime point
// samples do not use the four-sample aliases in packetSamples.
func BuildPrivatePieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildBandAtlas(parts, l, 3)
}

// BuildProjectedPieceAtlas preserves the private cuts but projects
// one-point transport samples onto the actual geometric support.
func BuildProjectedPieceAtlas(parts []Placement, l Layout) (PieceAtlas, error) {
	return buildBandAtlas(parts, l, 4)
}

func buildBandAtlas(parts []Placement, l Layout, recipe int) (PieceAtlas, error) {
	planar := recipe != 0
	a, err := buildLatticeAtlas(parts, l, true, true, cacheSwept, planar, recipe == 4)
	if err != nil {
		return PieceAtlas{}, err
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		return PieceAtlas{}, err
	}
	report, err := FindContacts(parts, l)
	if err != nil {
		return PieceAtlas{}, err
	}
	if len(geo)*len(report.Segments) > 1<<25 {
		return PieceAtlas{}, errors.New("charts: band contact work limit")
	}
	var bands []contactBand
	for _, s := range report.Segments {
		bands = a.contactBands(geo, s.Face, s.Other, bands)
		if len(bands)+len(a.Taps) > 40000 {
			return PieceAtlas{}, errors.New("charts: band capacity exceeded")
		}
	}
	slices.SortStableFunc(bands, func(a, b contactBand) int { return int(a.face) - int(b.face) })
	if recipe == 3 || recipe == 4 {
		a.privateRows = true
		a.shared = make([]uint32, len(a.Taps))
	} else if planar {
		a.separated = recipe == 2
		if err := a.sharePlanar(geo); err != nil {
			return PieceAtlas{}, err
		}
	}
	if err := a.attachBands(bands); err != nil {
		return PieceAtlas{}, err
	}
	return a, nil
}
