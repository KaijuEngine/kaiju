// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

// Diagnostic only. Keep the actual anchored GPU assignment unchanged.
// Elect at most one additional covered point per original bin on the CPU.
// Replay those proposed links with the unmodified, unanchored assignment
// shader. Neither the query counts nor these replays measure runtime cost.
const (
	secondaryClear = iota
	secondaryRadius
	secondaryCut
	secondaryPrism
	secondaryCauses
)

// canShare tests radius, finite cuts, then prisms. Its instrumentation
// identifies which stage failed without introducing another guard policy.
func secondaryReason(g *guardProbe, face uint32, p, q matrix.Vec3) int {
	prisms := g.total.prisms
	if g.canShare(face, p, q) {
		return secondaryClear
	}
	if guardVector(p).Subtract(guardVector(q)).LengthSquared() > .06249997 {
		return secondaryRadius
	}
	if g.total.prisms != prisms {
		return secondaryPrism
	}
	return secondaryCut
}

func secondaryBlocked(s *visibleSupport, face uint32, p, q matrix.Vec3) bool {
	return s.tree.IsOccluded(tinybvh.Ray{Origin: q.Add(s.normals[face].Scale(1e-5)), Direction: p.Subtract(q), Limit: 1})
}

// Use the actual pixel's bin even near a rounding boundary. Score by the
// original quantized center metric, then by the full row-major pixel ID.
func secondaryScore(t *testing.T, v *firsthit.Requests, data []uint32, bin, face, pixel int, p matrix.Vec3) uint32 {
	row := data[int(v.Camera[7])+12*face:]
	local := v.Nearest + bin - int(row[3])
	cols := int(row[7])
	if local < 0 || local >= cols*int(row[11]) || pixel >= 1<<20 {
		t.Fatal("secondary request address", bin, face, pixel)
	}
	d := p.Subtract(requestPoint(row))
	x := d.Dot(requestPoint(row[4:])) - matrix.Float(local%cols) - .5
	y := d.Dot(requestPoint(row[8:])) - matrix.Float(local/cols) - .5
	return uint32(min(4094, (x*x+y*y)*8188))<<20 | uint32(pixel)
}

func checkSecondaryRequests(t *testing.T, name string, tick int, pass offscreen.Pass, v *firsthit.Requests,
	r *visibleRaster, s *visibleSupport, g *guardProbe, plain, input, out []uint32, actual *offscreen.Pass) {
	t.Helper()
	// In a device implementation the second incident plane can hold a
	// score per bin and a compact list before publication. After election
	// the original scores are dead and can hold the secondary site IDs.
	const listCap = 32768
	if 1+v.Bins+listCap > v.Width*v.Height {
		t.Fatal("secondary scratch exceeds the second incident plane")
	}
	list := make([]int, 0, listCap)
	second := make([]uint32, v.Size)
	copy(second, plain)
	copy(second, v.Header[:])
	copy(second[v.CameraOffset:], v.Camera[:])
	scores := second[v.Nearest : v.Nearest+v.Bins]
	for i := range scores {
		scores[i] = requestClear
	}
	point := func(data []uint32, id, face uint32) matrix.Vec3 {
		if id == 0 || id > data[6] || id > data[15] {
			t.Fatal("missing site", id, face)
		}
		row := data[v.Queries+4*int(id-1):]
		if row[3] != face {
			t.Fatal("crossed original primitive", face, row[3])
		}
		return requestPoint(row)
	}
	var primary, blocked, self, representative [secondaryCauses]int
	var private, regular int
	for _, score := range input[v.Nearest : v.Nearest+v.Bins] {
		if score != requestClear {
			regular++
		}
	}
	for j, owner := range r.owner {
		got := out[v.Owners+j]
		if got&requestPrivate == 0 {
			continue
		}
		private++
		face := owner - 1
		key := input[v.Owners+j]
		if owner == 0 || key == 0 || int(key) > v.Bins || plain[int(v.Camera[11])+int(key)-1] != face {
			t.Fatal("invalid private membership", j, owner, key)
		}
		bin := int(key) - 1
		p := point(out, got&^requestPrivate, face)
		q := point(out, out[v.Nearest+v.Bins+bin], face)
		cause := secondaryReason(g, face, p, q)
		primary[cause]++
		if secondaryBlocked(s, face, p, q) {
			blocked[cause]++
		}
		// Separate endpoint uncertainty from an obstruction along the
		// link. A rejected endpoint is never eligible, even as a winner.
		own := secondaryReason(g, face, p, p)
		self[own]++
		representative[secondaryReason(g, face, q, q)]++
		if own != secondaryClear || cause == secondaryClear {
			continue
		}
		if len(list) == cap(list) {
			t.Fatal("secondary list overflow", tick, listCap)
		}
		list = append(list, j)
		second[v.Owners+j] = key
		scores[bin] = min(scores[bin], secondaryScore(t, v, input, bin, int(face), j, p))
	}
	if regular+private != int(out[6]) {
		t.Fatal("lost baseline sites")
	}
	t.Logf("tick %d anchored %d occupied %d private %d. [clear radius cut prism] rejected links %v, lifted blockers %v, rejected pixel self %v, primary point self %v", tick, out[6], regular, private, primary, blocked, self, representative)

	// This isolated dispatch has no anchors and no primary winners in its
	// input. A secondary election cannot displace a previously accepted link.
	replay := requestDispatch(t, pass, second)
	if replay[14] != 0 || replay[6] > firsthit.MaxQueries || !slices.Equal(replay[v.Nearest:v.Nearest+v.Bins], scores) {
		t.Fatal("invalid secondary replay", tick, replay[6], replay[14])
	}
	var winners, remaining, recovered, disputed, unsafe, occluded int
	var rejected [secondaryCauses]int
	var longest matrix.Float
	seen := make([]bool, replay[6])
	for _, j := range list {
		face := r.owner[j] - 1
		key := second[v.Owners+j]
		bin := int(key) - 1
		winner := int(scores[bin] & 0xfffff)
		if winner >= len(r.owner) || second[v.Owners+winner] != key || r.owner[winner] != face+1 {
			t.Fatal("wrong secondary winner", bin, winner)
		}
		p := point(out, out[v.Owners+j]&^requestPrivate, face)
		q := point(out, out[v.Owners+winner]&^requestPrivate, face)
		id := replay[v.Nearest+v.Bins+bin]
		if point(replay, id, face) != q {
			t.Fatal("secondary representative moved", bin, winner)
		}
		got := replay[v.Owners+j]
		if j == winner {
			winners++
			if got != key {
				t.Fatal("lost secondary winner")
			}
		} else {
			reason := secondaryReason(g, face, p, q)
			if got&requestPrivate != 0 {
				remaining++
				rejected[reason]++
				id = got &^ requestPrivate
				if point(replay, id, face) != p {
					t.Fatal("private fallback moved", j)
				}
			} else {
				if got != key {
					t.Fatal("secondary bin changed", j, key, got)
				}
				// Audit every accepted segment. Never use a successful
				// lifted ray as permission to override either guard test.
				length := p.Subtract(q).Length()
				longest = max(longest, length)
				if !(length <= .25) || anchorCrosses(s, face, p, q) {
					unsafe++
				}
				if secondaryBlocked(s, face, p, q) {
					occluded++
				}
				if reason != secondaryClear {
					disputed++
				} else {
					recovered++
				}
				continue
			}
		}
		if seen[id-1] {
			t.Fatal("duplicate secondary producer", j, id)
		}
		seen[id-1] = true
	}
	if slices.Contains(seen, false) || winners+remaining != int(replay[6]) || winners+remaining+recovered+disputed != len(list) {
		t.Fatal("secondary site accounting mismatch")
	}
	t.Logf("tick %d list %d/%d winners %d residual private %d [clear radius cut prism] %v, disputed %d, net savings %d/%d (%.3f%%), sites %d, longest %.7g m unsafe %d blocked %d, reserved scratch %d bytes", tick, len(list), listCap, winners, remaining, rejected, disputed, recovered, private, 100*float64(recovered)/float64(max(1, private)), int(out[6])-recovered, longest, unsafe, occluded, 4*(1+v.Bins+listCap))
	if unsafe+occluded+disputed != 0 {
		t.Error("unsafe or disputed secondary connection")
	}
	if name == "nocturne" && 2*recovered < private {
		t.Errorf("reject secondary election: recovered %d of %d private sites at tick %d", recovered, private, tick)
	}
	if actual != nil {
		checkSecondaryAssignment(t, tick, pass, *actual, v, r, s, g, input, out, second, replay, list, name == "gallery" && tick == 12)
	}
}

func TestSecondaryRequestGPU(t *testing.T)    { runSecondaryRequests(t, false) }
func TestSecondaryAssignmentGPU(t *testing.T) { runSecondaryRequests(t, true) }

func runSecondaryRequests(t *testing.T, verify bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_TEST_VULKAN") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires chartcheck and Vulkan")
	}
	pass := offscreen.Pass{SPIRV: siteShader(t, "firsthit_assign"), GroupsX: (visibleWidth + 7) / 8, GroupsY: (visibleHeight + 7) / 8}
	var actual *offscreen.Pass
	if verify {
		actual = &offscreen.Pass{SPIRV: siteShader(t, "firsthit_secondary"), GroupsX: 512, GroupsY: 1}
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			g := makeGuardProbe(t, parts, layout)
			v, prefix, err := firsthit.PrepareRequests(faces, firstMaterials(donors), g.words, visibleWidth, visibleHeight, 256)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			s := newVisibleSupport(t, parts, layout)
			s.detail = newVisibleDetail(t, parts, layout)
			for _, tick := range []int{12, 61} {
				r.project(t, visibleTourView(name, tick))
				_, view, proj := visibleCamera(name, tick)
				if err := v.Update(view, proj, nil, 8); err != nil {
					t.Fatal(err)
				}
				input := requestInput(t, r, v, prefix)
				if err := v.AnchorRequests(faces, input[:v.Owners]); err != nil {
					t.Fatal(err)
				}
				out := requestDispatch(t, pass, input)
				if out[14] != 0 || out[6] == 0 || out[6] > firsthit.MaxQueries {
					t.Fatal("invalid baseline", tick, out[6], out[14])
				}
				checkSecondaryRequests(t, name, tick, pass, v, r, s, g, prefix, input, out, actual)
			}
		})
	}
}

const secondaryKey = uint32(1 << 30)

// Compare by producer pixel, not by the order of the atomics. The control
// is the unchanged anchored pass plus independent CPU election and a replay
// of just the eligible pixels through the ordinary assignment shader.
func checkSecondaryAssignment(t *testing.T, tick int, assign, resolve offscreen.Pass, v *firsthit.Requests, r *visibleRaster,
	s *visibleSupport, g *guardProbe, input, original, election, oracle []uint32, list []int, faults bool) {
	t.Helper()
	// Keep the next frame's control header free of scratch addresses.
	enabled, field := *v, *v.Visible
	enabled.Visible = &field
	scratch := v.Owners + len(r.owner)
	if !enabled.EnableSecondary() || int(enabled.Header[13]) != scratch || input[13] != 0 {
		t.Fatal("invalid secondary plane")
	}
	stage := slices.Clone(input)
	copy(stage, enabled.Header[:])
	slots := scratch + 1 + v.Bins
	stage[scratch] = 0
	for i := scratch + 1; i < slots; i++ {
		stage[i] = requestClear
	}
	// Distinguish writes of pixel zero from untouched and retired entries.
	for i := slots; i < v.Queries; i++ {
		stage[i] = 0xdecafbad
	}
	for i := v.Nearest + v.Bins; i < len(stage); i++ {
		stage[i] = requestClear
	}
	first := requestDispatch(t, assign, stage)
	if first[14] != 0 || first[6]+uint32(len(list)) != original[6] || int(first[scratch]) != len(list) ||
		!slices.Equal(stage[v.Nearest:v.Nearest+v.Bins], first[v.Nearest:v.Nearest+v.Bins]) ||
		!slices.Equal(stage[slots+len(list):v.Queries], first[slots+len(list):v.Queries]) ||
		!slices.Equal(stage[v.Queries+4*int(first[6]):v.Nearest], first[v.Queries+4*int(first[6]):v.Nearest]) {
		t.Fatal("wrong primary count, scratch writes or status", tick, first[14], first[6], original[6], first[scratch], len(list))
	}
	listed := make([]bool, len(r.owner))
	for _, j := range first[slots : slots+len(list)] {
		if int(j) >= len(listed) || listed[j] || election[v.Owners+int(j)] == 0 || first[v.Owners+int(j)] != election[v.Owners+int(j)] {
			t.Fatal("invalid compact membership", tick, j)
		}
		listed[j] = true
	}
	for _, j := range list {
		if !listed[j] {
			t.Fatal("lost eligible pixel", tick, j)
		}
	}
	var scoreRounding int
	for bin, cpu := range election[v.Nearest : v.Nearest+v.Bins] {
		gpu := first[scratch+1+bin]
		if gpu == cpu {
			continue
		}
		// A fused dot may round the score by one. The winning pixel and
		// exact occupancy must still match the independent CPU election.
		if cpu == requestClear || gpu == requestClear || gpu&0xfffff != cpu&0xfffff || max(gpu, cpu)-min(gpu, cpu) != 1<<20 {
			t.Fatal("secondary election changed", tick, bin, gpu, cpu)
		}
		scoreRounding++
	}
	out := requestDispatch(t, resolve, first)
	if out[14] != 0 || out[6] != first[6]+oracle[6] || out[6] > firsthit.MaxQueries ||
		!slices.Equal(out[:6], stage[:6]) || !slices.Equal(out[7:v.Owners], stage[7:v.Owners]) ||
		!slices.Equal(out[scratch:v.Queries+4*int(first[6])], first[scratch:v.Queries+4*int(first[6])]) ||
		!slices.Equal(out[v.Queries+4*int(out[6]):v.Nearest], stage[v.Queries+4*int(out[6]):v.Nearest]) ||
		!slices.Equal(out[v.Nearest+v.Bins:], first[v.Nearest+v.Bins:]) {
		t.Fatal("wrong secondary count, status or memory boundary", tick, first[6], oracle[6], out[6], out[14])
	}
	for bin, score := range election[v.Nearest : v.Nearest+v.Bins] {
		if score == requestClear && out[v.Nearest+bin] != stage[v.Nearest+bin] {
			t.Fatal("overwrote score without a secondary producer", bin)
		}
	}
	read := func(data []uint32, id, face uint32) matrix.Vec3 {
		if id == 0 || id > data[6] || id > firsthit.MaxQueries {
			t.Fatal("bad site ID", id, face)
		}
		q := data[v.Queries+4*int(id-1):]
		if q[3] != face {
			t.Fatal("wrong producer face", q[3], face)
		}
		return requestPoint(q)
	}
	seen := make([]bool, out[6])
	var primary, private, winners, saved int
	for j, owner := range r.owner {
		idx := v.Owners + j
		key, old, got := stage[idx], original[idx], out[idx]
		if owner == 0 {
			if got != 0 || first[idx] != 0 {
				t.Fatal("assigned sky", j)
			}
			continue
		}
		face, bin := owner-1, int(key)-1
		var id uint32
		if !listed[j] && first[idx] != got {
			t.Fatal("second pass changed unlisted pixel", j)
		}
		switch {
		case old&requestPrivate == 0:
			if listed[j] || old != key || got != key {
				t.Fatal("displaced primary", j)
			}
			if int(stage[v.Nearest+bin]&0xfffff) != j {
				continue
			}
			id = out[v.Nearest+v.Bins+bin]
			if read(out, id, face) != read(original, original[v.Nearest+v.Bins+bin], face) {
				t.Fatal("moved primary", j)
			}
			primary++
		case !listed[j] || oracle[idx]&requestPrivate != 0:
			id = got &^ requestPrivate
			if got&requestPrivate == 0 || read(out, id, face) != read(original, old&^requestPrivate, face) {
				t.Fatal("lost private pixel", j)
			}
			private++
		default:
			if got != secondaryKey|key || oracle[idx] != key {
				t.Fatal("wrong secondary key", j, got, key)
			}
			id = out[v.Nearest+bin]
			q := read(out, id, face)
			if q != read(oracle, oracle[v.Nearest+v.Bins+bin], face) {
				t.Fatal("moved secondary", j)
			}
			if int(first[scratch+int(key)]&0xfffff) != j {
				p := read(original, old&^requestPrivate, face)
				if !g.canShare(face, p, q) || anchorCrosses(s, face, p, q) || secondaryBlocked(s, face, p, q) {
					t.Fatal("unsafe actual secondary segment", tick, j, face, p, q)
				}
				saved++
				continue
			}
			winners++
		}
		if seen[id-1] || (id > first[6]) != listed[j] {
			t.Fatal("duplicate or wrong-stage producer", j, id)
		}
		seen[id-1] = true
	}
	if slices.Contains(seen, false) || primary+private+winners != int(out[6]) || int(original[6])-saved != int(out[6]) {
		t.Fatal("incomplete secondary accounting")
	}
	t.Logf("tick %d actual primary %d secondary %d private %d saved %d queries %d one-step score rounding %d", tick, primary, winners, private, saved, out[6], scoreRounding)
	if faults {
		secondaryAssignmentFaults(t, assign, resolve, v, stage, first)
	}
}

func secondaryAssignmentFaults(t *testing.T, assign, resolve offscreen.Pass, v *firsthit.Requests, stage, first []uint32) {
	t.Helper()
	scratch := int(stage[13])
	slots := scratch + 1 + v.Bins
	if first[scratch] == 0 {
		t.Fatal("no secondary candidates for failure tests")
	}
	key := int(first[v.Owners+int(first[slots])])
	pixel := int(first[scratch+key] & 0xfffff)
	idx := v.Owners + pixel
	// Keep the original primary score and isolate one eligible pixel.
	// A full compact list must assign it privately without writing a slot.
	full := slices.Clone(stage)
	clear(full[v.Owners:scratch])
	full[idx] = uint32(key)
	full[scratch] = firsthit.MaxQueries
	got := requestDispatch(t, assign, full)
	if got[14] != 0 || got[6] != 1 || got[idx] != requestPrivate|1 || got[scratch] != firsthit.MaxQueries+1 ||
		!slices.Equal(got[scratch+1:v.Queries], full[scratch+1:v.Queries]) ||
		!slices.Equal(got[v.Queries+4:], full[v.Queries+4:]) {
		t.Fatal("lost private fallback on full compact list", got[14], got[6], got[idx], got[scratch])
	}
	// Isolate a winner so that capacity failure is guaranteed to exercise
	// an allocation. Malformed inputs must leave every payload untouched.
	for _, fault := range []string{"disabled", "bad pixel", "bad key", "bad score", "bad winner", "overflow"} {
		bad := slices.Clone(first)
		bad[scratch] = 1
		bad[slots] = uint32(pixel)
		wantStatus, wantSites := uint32(2), bad[6]
		switch fault {
		case "disabled":
			bad[13], wantStatus = 0, 0
		case "bad pixel":
			bad[slots] = uint32(v.Width * v.Height)
		case "bad key":
			bad[idx] = requestPrivate | 1
		case "bad score":
			bad[scratch+key] = requestClear
		case "bad winner":
			bad[scratch+key] = uint32(v.Width * v.Height)
		case "overflow":
			bad[15], wantStatus = bad[6], 8
			wantSites++
		}
		out := requestDispatch(t, resolve, bad)
		bad[14], bad[6] = wantStatus, wantSites
		if !slices.Equal(out, bad) {
			t.Fatal("secondary fault", fault, out[14], out[6], wantStatus, wantSites)
		}
	}
}
