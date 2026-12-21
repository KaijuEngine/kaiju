package navigation

import (
	"encoding/binary"
	"fmt"
	"hash"
	"math"

	"kaijuengine.com/recastnavigation/detour"
)

// Link connects walkable endpoints across a gap, stair, or ledge. Detour
// resolves endpoints within the same tile or one of its eight neighbors.
type Link struct {
	Start, End    Position
	Radius        float32
	Bidirectional bool
}

func (l Link) Validate() error {
	if !validPoint(l.Start) || !validPoint(l.End) || l.Start == l.End || !finite(l.Radius) || l.Radius <= 0 {
		return fmt.Errorf("invalid navigation link endpoints or radius")
	}
	for _, i := range []int{0, 2} {
		if math.Abs(float64(coord(l.Start[i])-coord(l.End[i]))) > 1 {
			return fmt.Errorf("navigation link must stay within the same or adjacent tiles")
		}
	}
	return nil
}

func writeLinks(h hash.Hash, links []Link) {
	if len(links) == 0 {
		return
	}
	h.Write([]byte("links"))
	binary.Write(h, binary.LittleEndian, uint64(len(links)))
	for _, l := range links {
		binary.Write(h, binary.LittleEndian, l)
	}
}

func (l Link) add(p *detour.NavMeshCreateParams) {
	p.OffMeshConVerts = append(p.OffMeshConVerts, l.Start[:]...)
	p.OffMeshConVerts = append(p.OffMeshConVerts, l.End[:]...)
	p.OffMeshConRad = append(p.OffMeshConRad, l.Radius)
	p.OffMeshConFlags = append(p.OffMeshConFlags, 1<<Walk)
	p.OffMeshConAreas = append(p.OffMeshConAreas, Walk)
	var dir uint8
	if l.Bidirectional {
		dir = detour.OffMeshConBidir
	}
	p.OffMeshConDir = append(p.OffMeshConDir, dir)
	p.OffMeshConCount++
}

func linkFrom(c detour.OffMeshConnection) Link {
	return Link{Start: Position(c.Pos[:3]), End: Position(c.Pos[3:]), Radius: c.Rad, Bidirectional: c.Flags&detour.OffMeshConBidir != 0}
}

// Run the horizontal funnel separately on each side of a link. A link can
// start under the agent or climb vertically, in which case a single funnel
// would collapse the endpoints and let the motor walk on the wrong floor.
func (j *search) straightPath(start, end Position, points []float32, flags []uint8, refs []detour.PolyRef, crossings int) (int, error) {
	count, first := 0, 0
	section := func(limit int, to Position) error {
		path := j.path[first:limit]
		n, err := j.group.project.FindStraightPath(start, to, path, len(path), points[count*3:], flags[count:], refs[count:], len(refs)-count, crossings)
		if n == 0 && err == nil {
			return detour.ErrInvalidParam
		}
		count += n
		return err
	}
	for i, ref := range j.path {
		_, poly := j.group.nav.GetTileAndPolyByRefUnsafe(ref)
		if poly.GetType() != detour.PolyTypeOffMeshConnection {
			continue
		}
		if i == first {
			return 0, detour.ErrInvalidParam
		}
		depart, land, err := j.group.nav.GetOffMeshConnectionPolyEndPoints(j.path[i-1], ref)
		if err != nil {
			return 0, err
		}
		if err = section(i, depart); err != nil {
			return 0, err
		}
		// Never start crossing on a partial route without a landing polygon.
		if i+1 == len(j.path) {
			return count, nil
		}
		refs[count-1] = ref
		start, first = land, i+1
	}
	if err := section(len(j.path), end); err != nil {
		return 0, err
	}
	return count, nil
}

// ValidateLinks checks that each requested connection has at least one
// clearance group where both ends attach to the baked (uncut) surface.
func (w *WorldMesh) ValidateLinks(links []Link) error {
	if len(links) == 0 {
		return nil
	}
	connected := map[Link]bool{}
	for _, g := range w.ordered {
		for i := range g.base.Nav.Tiles {
			t := &g.base.Nav.Tiles[i]
			for _, con := range t.OffMeshCons {
				var ends uint8
				for j := t.Polys[con.Poly].FirstLink; j != detour.NullLink; j = t.Links[j].Next {
					ends |= 1 << t.Links[j].Edge
				}
				if ends == 3 {
					connected[linkFrom(con)] = true
				}
			}
		}
	}
	for _, l := range links {
		if !connected[l] {
			return fmt.Errorf("navigation link %v to %v does not attach at both ends", l.Start, l.End)
		}
	}
	return nil
}
