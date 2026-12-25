//go:build gireference && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Keep local keys, per-face row ordinals, all cuts, anchors and actual
// interpolation. Remove only atlas packing and absolute table indices.
type editSupport struct {
	geometry           contactFace
	axes               CacheAxes
	tree, lattice, fan []uint32
	rects              []PieceRect
	anchors            []matrix.Vec3
	bands              []contactBand
	rows               []incident.SurfaceQuery
}

type editState struct {
	a                        PieceAtlas
	faces                    []editSupport
	owner, guards            []int
	contact, buried, fanRows []int
	obstacles                [][]uint32
}

// Reconstruct the same ordinary, ambiguous and lifted obstacle classes
// passed to the swept splitter. Compare sets in addition to visit order.
func editObstacles(t *testing.T, geo []contactFace, report ContactReport) [][]uint32 {
	rows := make([][]uint32, len(geo))
	prisms := make([]int, len(geo))
	for _, c := range report.Segments {
		rows[c.Face] = append(rows[c.Face], c.Other)
	}
	for _, pairs := range [][][2]uint32{report.Ambiguous, report.Coplanar} {
		for _, pair := range pairs {
			for i, id := range pair {
				other := pair[1-i]
				if cacheLiftAxis(geo[id], geo[other]) < 0 {
					prisms[id]++
					rows[id] = append(rows[id], other)
				}
			}
		}
	}
	for _, adaptive := range []bool{false, true} {
		if err := cacheLiftContactsFor(geo, rows, prisms, adaptive); err != nil {
			t.Fatal(err)
		}
	}
	for i, r := range rows {
		for j := range len(r) - prisms[i] {
			r[j] |= 1 << 29
		}
	}
	return rows
}

func editBuild(t *testing.T, parts []Placement, moving int) editState {
	t.Helper()
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildPrivatePieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a.MatchRing()
	if err = a.PrepareFans(parts, l, nil, nil); err != nil {
		t.Fatal(err)
	}
	if a.Unrepresented != 0 || a.DepthExhausted != 0 {
		t.Fatal("incomplete atlas")
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	n := len(geo)
	s := editState{a: a, faces: make([]editSupport, n), contact: make([]int, n), buried: make([]int, n), fanRows: make([]int, n)}
	for i, p := range parts {
		for range len(p.Indices) / 3 {
			s.owner = append(s.owner, i)
		}
	}
	report, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	s.obstacles = editObstacles(t, geo, report)
	for _, c := range report.Segments {
		if s.owner[c.Other] == moving || s.owner[c.Face] == moving {
			s.contact[c.Face]++
		}
	}
	solids, _, err := Solids(parts)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range a.volumes {
		s.guards = append(s.guards, s.owner[solids[v.owner].Faces[0]])
	}
	texels := make([]uint32, a.Width*a.Height)
	for row, q := range a.Queries {
		f := &s.faces[q.Face]
		f.rows = append(f.rows, q)
		texels[a.Taps[row]] = uint32(len(f.rows))
		if row >= len(a.Taps)-a.nFan {
			s.fanRows[q.Face]++
		}
	}
	for _, b := range a.bands {
		s.faces[b.face].bands = append(s.faces[b.face].bands, b)
	}
	local := make([]uint32, len(a.Rects))
	for k, r := range a.Rects {
		id := a.Regions.Faces[k]
		f := &s.faces[id]
		local[k] = uint32(len(f.rects))
		f.anchors = append(f.anchors, a.Regions.Anchors[k])
		f.rects = append(f.rects, PieceRect{U: r.U, V: r.V, W: r.W, H: r.H})
		if r.W == 0 {
			s.buried[id]++
		}
		for j := range r.H {
			tap := (r.Y+j)*a.Width + r.X
			f.lattice = append(f.lattice, texels[tap:tap+r.W]...)
		}
		if off := a.fans[k]; off != 0 {
			table := a.fans[off:]
			for cell, d := range table[1 : 1+(r.W-1)*(r.H-1)] {
				if d == 0 {
					continue
				}
				p := table[d:]
				f.fan = append(f.fan, local[k], uint32(cell), p[0], p[1], p[2])
				for i := uint32(3); i < 3+3*p[0]; i += 3 {
					addr := p[i+2]
					if addr != ^uint32(0) {
						addr = texels[int(addr>>16)*a.Width+int(addr&65535)]
						if addr == 0 {
							t.Fatal("missing fan row")
						}
					}
					f.fan = append(f.fan, p[i], p[i+1], addr)
				}
			}
		}
	}
	for i, g := range geo {
		f := &s.faces[i]
		f.axes, f.geometry = a.Axes[i], g
		var walk func(uint32)
		walk = func(k uint32) {
			if k == cacheUnknown {
				f.tree = append(f.tree, k)
				return
			}
			if k&cacheBranch == 0 {
				f.tree = append(f.tree, local[k])
				return
			}
			b := a.Regions.Nodes[k&^cacheBranch:]
			f.tree = append(f.tree, cacheBranch, b[0], b[1], b[2])
			walk(b[3])
			walk(b[4])
		}
		walk(a.Regions.Roots[i])
	}
	groups := map[CacheAxes][]int{}
	for i, g := range a.Axes {
		g.Cols, g.Rows = 0, 0
		groups[g] = append(groups[g], i)
	}
	var shared, cross int
	for _, ids := range groups {
		if len(ids) < 2 {
			continue
		}
		shared++
		for _, i := range ids[1:] {
			if s.owner[i] != s.owner[ids[0]] {
				cross++
				break
			}
		}
	}
	t.Logf("rows=%d fanRows=%d %dx%d wordsFan=%d leaves=%d nodes=%d bands=%d gridGroups=%d shared=%d crossPlacement=%d guardOwners=%v guardBytes=%d", len(a.Taps), a.nFan, a.Width, a.Height, a.FanWords(), len(a.Rects), len(a.Regions.Nodes)/5, len(a.bands), len(groups), shared, cross, s.guards, a.ExteriorBytes())
	return s
}

// Compare the fresh builds as multisets. Multiple private taps can have
// exactly the same reconstructed point, so counts by address and phase
// are independent upper bounds on matches, not a joint correspondence.
func TestPartitionDependencies(t *testing.T) {
	path := os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS")
	if path == "" || matrix.FloatBits != 32 {
		t.Skip("requires public Gallery placements")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	if err = json.Unmarshal(data, &parts); err != nil {
		t.Fatal(err)
	}
	moving := -1
	for i, p := range parts {
		lo, hi := p.Positions[0], p.Positions[0]
		for _, v := range p.Positions {
			lo, hi = matrix.Vec3Min(lo, v), matrix.Vec3Max(hi, v)
		}
		// gallery.py Partition, center (4.1,2,0), size (.2,4,10).
		if lo == (matrix.Vec3{4, 0, -5}) && hi == (matrix.Vec3{4.2, 4, 5}) {
			if moving != -1 {
				t.Fatal("ambiguous partition")
			}
			moving = i
		}
	}
	if moving < 0 || len(parts) != 23 {
		t.Fatal("public Gallery changed")
	}
	before := editBuild(t, parts, moving)
	for i := range parts[moving].Positions {
		parts[moving].Positions[i][1] += 10
	} // gameplay/door.go
	after := editBuild(t, parts, moving)
	t.Logf("moving=%d +10m", moving)
	type point struct {
		face uint32
		p    matrix.Vec3
	}
	type keyed struct {
		point
		id uint32
	}
	points := map[point]int{}
	queries := map[incident.SurfaceQuery]int{}
	address, phase := map[keyed]int{}, map[keyed]int{}
	type metric [16]int
	var total metric
	stats := make([]metric, len(parts))
	for dir, s := range []editState{before, after} {
		for row, q := range s.a.Queries {
			m := &stats[s.owner[q.Face]]
			m[dir]++
			v := s.faces[q.Face].geometry.p
			p := point{q.Face, v[0].Add(v[1].Subtract(v[0]).Scale(q.U)).Add(v[2].Subtract(v[0]).Scale(q.V))}
			a := keyed{p, s.a.Taps[row]}
			d := keyed{p, (uint32(row) * 0x9e3779b9) >> 8} // runtime_hit.comp
			if dir == 0 {
				points[p]++
				queries[q]++
				address[a]++
				phase[d]++
				continue
			}
			if points[p] > 0 {
				m[2]++
				points[p]--
			}
			if address[a] > 0 {
				m[3]++
				address[a]--
			}
			if phase[d] > 0 {
				m[4]++
				phase[d]--
			}
			if queries[q] > 0 {
				m[5]++
				queries[q]--
			}
		}
	}
	var stable, stableRows, stableSlots, stableFans, stableLeaves int
	var sameSet, orderOnly, orderChangedSupport, grids, gridRows int
	dirty := map[CacheAxes]bool{}
	for id, f := range before.faces {
		g := after.faces[id]
		r, s := before.obstacles[id], after.obstacles[id]
		sameOrder := slices.Equal(r, s)
		slices.Sort(r)
		slices.Sort(s)
		same := slices.Equal(r, s) && f.geometry == g.geometry && f.axes == g.axes && slices.Equal(f.bands, g.bands)
		for _, other := range r {
			if before.owner[other&0xffff] == moving {
				same = false
			}
		}
		if same {
			sameSet++
			if !sameOrder {
				orderOnly++
				if !reflect.DeepEqual(f, g) {
					orderChangedSupport++
				}
			}
		} else {
			for _, grid := range []CacheAxes{f.axes, g.axes} {
				grid.Cols, grid.Rows = 0, 0
				dirty[grid] = true
			}
		}
		m := &stats[before.owner[id]]
		m[6]++
		if reflect.DeepEqual(f, g) {
			m[7]++
			m[8] += len(f.rows)
			m[9] += len(f.lattice)
			m[10] += before.fanRows[id]
			m[11] += len(f.rects)
		}
		if equalPlanarGrid(f.axes, g.axes) {
			m[12]++
		}
		m[13] += before.contact[id] + after.contact[id]
		m[14] += before.buried[id]
		m[15] += after.buried[id]
	}
	for _, f := range before.faces {
		grid := f.axes
		grid.Cols, grid.Rows = 0, 0
		if !dirty[grid] {
			grids++
			gridRows += len(f.rows)
		}
	}
	t.Logf("same receiver, bands and obstacle multiset faces=%d reordered=%d reorderedWithNewSupport=%d untouched grid faces=%d originalRows=%d (ignores ordering, no transport reuse)", sameSet, orderOnly, orderChangedSupport, grids, gridRows)
	t.Log("per placement: old/new rows, retained point/address/phase/barycentric, faces/equal, equal rows/slots/fan rows/leaves, equal grids, partition segment sides, buried old/new")
	for i, m := range stats {
		t.Logf("%2d %v", i, m)
		if m[6] == m[7] {
			stable++
			stableRows += m[8]
			stableSlots += m[9]
			stableFans += m[10]
			stableLeaves += m[11]
		}
		for j, x := range m {
			total[j] += x
		}
	}
	t.Logf("total %v fully equal placements=%d rows=%d slots=%d fanRows=%d leaves=%d guardsEqual=%v", total, stable, stableRows, stableSlots, stableFans, stableLeaves, slices.Equal(before.guards, after.guards))
}
