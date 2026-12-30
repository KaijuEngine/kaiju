// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// Plan owns the sampling locations independently of any tracer. Grids are
// ordered by priority, then X-fastest within each rectangular region.
// Omitted samples are never traced and keep zero validity in the field.
type Plan struct {
	Classifications                        []Classification
	Regions                                []RegionInfo
	Issues                                 []CoverageIssue
	Grids                                  []lighting.ProbeGrid
	Positions                              []matrix.Vec3
	Warnings                               []string
	RegionCount, MemoryBytes, ArchiveBytes int
	Spacing                                matrix.Float
	slots                                  []int
}

// Offset and Count index the unexcluded positions, not packed field slots.
type RegionInfo struct {
	Offset  int          `json:"offset"`
	Count   int          `json:"count"`
	Spacing matrix.Float `json:"spacing"`
	Origin  matrix.Vec3  `json:"origin"`
	Size    [3]int       `json:"size"`
}

// CoverageIssue is transient. Resolve IDs against the current layout so
// camera navigation never uses coordinates from a stale bake.
type CoverageIssue struct {
	ID      string      `json:"id"`
	Entity  string      `json:"entity,omitempty"`
	Message string      `json:"message"`
	Center  matrix.Vec3 `json:"center"`
	Extent  matrix.Vec3 `json:"extent"`
}

func (p *Plan) issue(kind, entity, message string, b bounds) {
	id := kind
	if entity != "" {
		id += "/" + entity
	}
	p.Issues = append(p.Issues, CoverageIssue{ID: id, Entity: entity, Message: message, Center: b.lo.Scale(.5).Add(b.hi.Scale(.5)), Extent: b.hi.Subtract(b.lo).Scale(.5)})
}

// FocusIssue resolves a transient warning against the live layout.
func (p *Plan) FocusIssue(id string) (*CoverageIssue, error) {
	if id == "" {
		return nil, nil
	}
	for i := range p.Issues {
		if p.Issues[i].ID == id {
			return &p.Issues[i], nil
		}
	}
	return nil, errors.New("unknown coverage warning, inspect layout again")
}

type bounds struct{ lo, hi matrix.Vec3 }

func (b bounds) contains(p matrix.Vec3) bool {
	for a := range 3 {
		if p[a] < b.lo[a] || p[a] > b.hi[a] {
			return false
		}
	}
	return true
}

func (b bounds) intersects(other bounds) bool {
	for a := range 3 {
		if b.hi[a] < other.lo[a] || b.lo[a] > other.hi[a] {
			return false
		}
	}
	return true
}

func finite(p matrix.Vec3) bool { return !p.IsNaN() && !p.IsInf(0) }

type regionRequest struct {
	bounds
	spacing matrix.Float
}

// A half-cell offset keeps probes off common integer-aligned surfaces. Align
// every region to the world lattice. Extend one spacing past all receivers
// for interpolation and the edge fade, including thin and flat geometry.
func (r regionRequest) grid(scale matrix.Float) (lighting.ProbeGrid, bool) {
	s := r.spacing * scale
	if !(s > 0 && s <= math.MaxFloat32) {
		return lighting.ProbeGrid{}, false
	}
	g := lighting.ProbeGrid{Spacing: s}
	for a := range 3 {
		low := math.Floor(float64(r.lo[a])/float64(s) - .5)
		high := math.Ceil(float64(r.hi[a])/float64(s) - .5)
		span := high - low + 3
		if !(span >= 3 && span <= lighting.MaxProbeBytes/32) {
			return lighting.ProbeGrid{}, false
		}
		g.Origin[a] = matrix.Float(low-.5) * s
		g.Size[a] = int(span)
	}
	_, err := g.Count()
	return g, err == nil
}

// Restrict automatic refinements to a small number of local clusters. The
// coarse field always covers the complete scene. High-gradient areas near
// local lights, emissive meshes and groups of small props take priority.
const maxDetailRegions = 12

type detail struct {
	lo, hi matrix.Vec3
	score  int
}

func requests(ctx context.Context, scene *Scene, s matrix.Float) (required, detailRequests []regionRequest, exclude []bounds, warnings []string, err error) {
	var extent bounds
	populated := false
	clusters := make(map[matrix.Vec3]detail)
	add := func(b bounds, priority int) {
		if !populated {
			extent = b
			populated = true
		} else {
			extent.lo = matrix.Vec3Min(extent.lo, b.lo)
			extent.hi = matrix.Vec3Max(extent.hi, b.hi)
		}
		center := b.lo.Scale(.5).Add(b.hi.Scale(.5))
		key := center
		for i, v := range key {
			key[i] = matrix.Round(v / (s * 6))
		}
		d := clusters[key]
		if d.score == 0 {
			d.lo, d.hi = center, center
		} else {
			d.lo = matrix.Vec3Min(d.lo, center)
			d.hi = matrix.Vec3Max(d.hi, center)
		}
		d.score += priority
		clusters[key] = d
	}
	for _, obj := range scene.Instances {
		if len(obj.Vertices) == 0 {
			continue
		}
		var b bounds
		for i, v := range obj.Vertices {
			if i%2048 == 0 && ctx.Err() != nil {
				err = ctx.Err()
				return
			}
			p := obj.Model.TransformPoint(v.Position)
			if !finite(p) {
				err = fmt.Errorf("GI mesh %q has invalid bounds", obj.ID)
				return
			}
			if i == 0 {
				b = bounds{p, p}
			} else {
				b.lo = matrix.Vec3Min(b.lo, p)
				b.hi = matrix.Vec3Max(b.hi, p)
			}
		}
		priority := 1
		if obj.Material.Emission != (matrix.Vec3{}) {
			priority = 8
		}
		add(b, priority)
	}
	for _, l := range scene.Lights {
		if l.Type == "directional" || (l.Mode != "mixed" && l.Mode != "baked") {
			continue
		}
		if !finite(l.Position) {
			err = fmt.Errorf("invalid GI light %q position", l.ID)
			return
		}
		add(bounds{l.Position, l.Position}, 16)
	}
	if populated {
		required = append(required, regionRequest{extent, s})
	}
	for _, v := range scene.Volumes {
		b := bounds{v.Min, v.Max}
		if !finite(v.Min) || !finite(v.Max) || v.Min[0] >= v.Max[0] || v.Min[1] >= v.Max[1] || v.Min[2] >= v.Max[2] {
			err = fmt.Errorf("invalid GI volume %q bounds", v.ID)
			return
		}
		switch v.Mode {
		case "exclude":
			exclude = append(exclude, b)
		case "include":
			required = append(required, regionRequest{b, s})
		case "density":
			if !(v.Spacing > 0 && v.Spacing <= math.MaxFloat32) {
				err = fmt.Errorf("invalid GI density %q spacing", v.ID)
				return
			}
			required = append(required, regionRequest{b, v.Spacing})
		default:
			err = fmt.Errorf("unsupported GI volume mode %q", v.Mode)
			return
		}
	}
	if len(required) == 0 {
		err = errors.New("GI coverage needs geometry, a local light or an Include volume")
		return
	}
	if len(required) > lighting.MaxProbeRegions {
		err = fmt.Errorf("GI region limit exceeded (%d)", lighting.MaxProbeRegions)
		return
	}
	manual := required
	if populated {
		manual = required[1:]
	}
	for _, r := range manual {
		for _, e := range exclude {
			if e.intersects(r.bounds) {
				warnings = append(warnings, "An Exclude volume overrides requested GI coverage. Check gaps in the coverage view.")
				break
			}
		}
		if len(warnings) > 0 {
			break
		}
	}
	candidates := make([]detail, 0, len(clusters))
	for _, d := range clusters {
		candidates = append(candidates, d)
	}
	slices.SortFunc(candidates, func(a, b detail) int {
		if a.score != b.score {
			return cmp.Compare(b.score, a.score)
		}
		return slices.Compare(a.lo[:], b.lo[:])
	})
	pad := matrix.NewVec3XYZ(1.5 * s)
	for _, d := range candidates {
		b := bounds{d.lo.Subtract(pad), d.hi.Add(pad)}
		// An explicit density override owns local refinement in its bounds.
		custom := false
		for _, v := range scene.Volumes {
			if v.Mode == "density" && b.intersects(bounds{v.Min, v.Max}) {
				custom = true
				break
			}
		}
		if !custom {
			detailRequests = append(detailRequests, regionRequest{b, s / 2})
		}
		if len(detailRequests) == maxDetailRegions {
			break
		}
	}
	return
}

// Layout plans all resident bytes before tracing. Honor manual coverage and
// reduce optional refinement first, then coarsen the requested spacings until
// the complete required layout fits. Keep density ratios intact.
func Layout(ctx context.Context, scene *Scene, settings lighting.BakedGI) (*Plan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if scene == nil {
		return nil, errors.New("missing GI scene")
	}
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	settings = settings.Defaults("")
	budget := settings.MemoryMiB << 20
	required, extra, exclude, warnings, err := requests(ctx, scene, settings.Spacing)
	if err != nil {
		return nil, err
	}
	p := &Plan{Warnings: warnings, Classifications: scene.Classifications}
	count := 0
	add := func(req regionRequest, scale matrix.Float) bool {
		grid, ok := req.grid(scale)
		if !ok {
			return false
		}
		if slices.Contains(p.Grids, grid) {
			return true
		}
		n, _ := grid.Count()
		if len(p.Grids) >= lighting.MaxProbeRegions || lighting.ProbeResidentBytes(len(p.Grids)+1, count+n) > budget {
			return false
		}
		p.Grids = append(p.Grids, grid)
		count += n
		return true
	}
	scale := matrix.Float(1)
	for {
		p.Grids = p.Grids[:0]
		count = 0
		ok := true
		for _, req := range required {
			if !add(req, scale) {
				ok = false
				break
			}
		}
		if ok {
			break
		}
		scale *= 1.25
		if scale > 1<<30 {
			return nil, errors.New("GI coverage exceeds budget or coordinate range. Reduce coverage or increase spacing")
		}
	}
	p.Spacing = settings.Spacing * scale
	if scale > 1 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("GI memory budget increased base spacing to %.3g m. Check coverage near walls.", p.Spacing))
		area := required[0].bounds
		for _, r := range required[1:] {
			area.lo = matrix.Vec3Min(area.lo, r.lo)
			area.hi = matrix.Vec3Max(area.hi, r.hi)
		}
		p.issue("budget", "", "Coarser base spacing", area)
	}
	for _, req := range extra {
		if !add(req, 1) {
			p.Warnings = append(p.Warnings, "GI memory or region budget limited automatic local detail.")
			p.issue("detail", "", "Local detail exceeds budget", req.bounds)
			break
		}
	}
	slices.SortStableFunc(p.Grids, func(a, b lighting.ProbeGrid) int {
		if a.Spacing != b.Spacing {
			return cmp.Compare(a.Spacing, b.Spacing)
		}
		if a.Origin != b.Origin {
			return slices.Compare(a.Origin[:], b.Origin[:])
		}
		return slices.Compare(a.Size[:], b.Size[:])
	})
	p.RegionCount = len(p.Grids)
	p.MemoryBytes = lighting.ProbeResidentBytes(p.RegionCount, count)
	p.ArchiveBytes = lighting.ProbeArchiveBytes(p.RegionCount, count)
	p.Positions = make([]matrix.Vec3, 0, count)
	if len(exclude) > 0 {
		p.slots = make([]int, 0, count)
	}
	slot := 0
	omitted := make([]int, len(exclude))
	for _, g := range p.Grids {
		start := len(p.Positions)
		for z := range g.Size[2] {
			for y := range g.Size[1] {
				for x := range g.Size[0] {
					if slot%2048 == 0 && ctx.Err() != nil {
						return nil, ctx.Err()
					}
					pos := g.Origin.Add(matrix.NewVec3(x, y, z).Scale(g.Spacing))
					omit := false
					for k, box := range exclude {
						if box.contains(pos) {
							omitted[k]++
							omit = true
							break
						}
					}
					if !omit {
						p.Positions = append(p.Positions, pos)
						if len(exclude) > 0 {
							p.slots = append(p.slots, slot)
						}
					}
					slot++
				}
			}
		}
		p.Regions = append(p.Regions, RegionInfo{start, len(p.Positions) - start, g.Spacing, g.Origin, g.Size})
	}
	if len(p.Positions) == 0 {
		return nil, errors.New("all GI probes are excluded")
	}
	if slot > len(p.Positions) {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d excluded probes. Check GI coverage at exclusion boundaries.", slot-len(p.Positions)))
	}
	// Include intersections even if a very thin exclusion misses all samples.
	k := 0
	for _, v := range scene.Volumes {
		if v.Mode != "exclude" {
			continue
		}
		b, n := exclude[k], omitted[k]
		k++
		for _, other := range scene.Volumes {
			if other.Mode == "exclude" {
				continue
			}
			if b.intersects(bounds{other.Min, other.Max}) {
				p.issue("overlap", v.ID, "Overlapping volumes", bounds{matrix.Vec3Max(b.lo, other.Min), matrix.Vec3Min(b.hi, other.Max)})
				break
			}
		}
		if n > 0 {
			p.issue("exclude", v.ID, fmt.Sprintf("%d excluded probes", n), b)
		}
	}
	// A surface beyond all region bounds fades to ambient. Check the
	// cardinal limits of each local Baked light as a quick placement hint.
	gaps := 0
	for _, l := range scene.Lights {
		if l.Mode != "baked" || l.Type == "directional" || l.Range <= 0 {
			continue
		}
		if gap, ok := p.rangeGap(l.Position, l.Range); ok {
			gaps++
			p.issue("range", l.ID, "Light exceeds coverage", bounds{matrix.Vec3Min(gap, l.Position), matrix.Vec3Max(gap, l.Position)})
		}
	}
	if gaps != 0 {
		label := "lights"
		if gaps == 1 {
			label = "light"
		}
		p.Warnings = append(p.Warnings, fmt.Sprintf("GI coverage ends within range of %d Baked %s. Check the coverage view or extend with an Include volume.", gaps, label))
	}
	return p, nil
}

func (p *Plan) rangeGap(origin matrix.Vec3, radius matrix.Float) (matrix.Vec3, bool) {
	for i := range 6 {
		point := origin
		point[i/2] += radius * (1 - 2*matrix.Float(i%2))
		covered := false
		for _, g := range p.Grids {
			cells := matrix.NewVec3(g.Size[0]-1, g.Size[1]-1, g.Size[2]-1)
			area := bounds{g.Origin, g.Origin.Add(cells.Scale(g.Spacing))}
			if area.contains(point) {
				covered = true
				break
			}
		}
		if !covered {
			return point, true
		}
	}
	return matrix.Vec3{}, false
}

func (p *Plan) Encode(results []Result) ([]byte, error) {
	if p == nil || len(p.Positions) != len(results) || p.slots != nil && len(p.slots) != len(results) {
		return nil, errors.New("GI result count does not match layout")
	}
	field, err := lighting.NewProbeField(p.Grids)
	if err != nil {
		return nil, err
	}
	region, start, valid := 0, 0, 0
	count, _ := p.Grids[0].Count()
	for i, res := range results {
		if res.Inside {
			continue
		}
		slot := i
		if p.slots != nil {
			slot = p.slots[i]
		}
		for slot >= start+count {
			start += count
			region++
			if region >= len(p.Grids) {
				return nil, errors.New("GI layout changed during bake")
			}
			count, _ = p.Grids[region].Count()
		}
		visibility := res.Visibility
		for j := range visibility {
			visibility[j] = min(visibility[j], p.Grids[region].Spacing) / p.Grids[region].Spacing
		}
		if err := field.SetProbe(slot, res.Coefficients, visibility); err != nil {
			return nil, fmt.Errorf("GI probe %d: %w", i, err)
		}
		valid++
	}
	if valid == 0 {
		return nil, errors.New("all GI probes are inside solids")
	}
	return field.MarshalBinary()
}
