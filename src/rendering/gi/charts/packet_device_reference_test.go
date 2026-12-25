//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"io"
	"math"
	"math/bits"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

// Gallery submits boxes grouped by material. Recover their permutation from
// unique bounding corners, then require the complete ordered geometry key.
// Keep both face orders so the reference can use its original primary rays.
func packetGalleryOrder(t *testing.T, parts []Placement, a *PieceAtlas, key [32]byte) ([]Placement, []int, []int) {
	byCorner := map[matrix.Vec3]int{}
	for i, p := range parts {
		v := p.Positions[0]
		for _, q := range p.Positions {
			v[0], v[1], v[2] = min(v[0], q[0]), min(v[1], q[1]), max(v[2], q[2])
		}
		byCorner[v] = i
	}
	h := sha256.New()
	io.WriteString(h, "kaiju/exposed-32/1")
	ordered := make([]Placement, len(parts))
	from, to := make([]int, len(a.Axes)), make([]int, len(a.Axes))
	for i := range parts {
		origin := a.Axes[i*12].Origin
		j, ok := byCorner[origin]
		if !ok {
			t.Fatal("unmatched box", i, origin)
		}
		delete(byCorner, origin)
		p := parts[j]
		ordered[i] = p
		for k := range 12 {
			from[i*12+k] = j*12 + k
			to[j*12+k] = i*12 + k
		}
		binary.Write(h, binary.LittleEndian, [2]uint64{uint64(len(p.Positions)), uint64(len(p.Indices))})
		binary.Write(h, binary.LittleEndian, p.Positions)
		binary.Write(h, binary.LittleEndian, p.Indices)
	}
	if sha256.Sum256(append(h.Sum(nil), "packet/1"...)) != key {
		t.Fatal("Gallery geometry differs from prepared stream")
	}
	return ordered, from, to
}

const referencePacketStride = 384

// Decode independently of the encoder and shader. All masses are exact
// multiples of 2^-36, so the FP64 gain bound needs no tolerance.
func referencePacketMass(word uint32) float64 {
	e, m := int(word>>27), float64(word>>21&63)
	if e == 0 {
		return m * 0x1p-36
	}
	return math.Ldexp(1+m/64, e-31)
}

func auditPacketGeometry(t *testing.T, parts []Placement, a *PieceAtlas, faces []incident.Triangle, basis []firsthit.Query, links []uint32, tree *tinybvh.BVH) {
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	e := panelExchange{faces: faces}
	// The independent tree and the writer can pick different box faces
	// on an exact contact. Require the writer's layout to reproduce the
	// saved ID on the same ray in addition to verifying coplanarity.
	var vertices []matrix.Vec3
	for _, f := range faces {
		vertices = append(vertices, f.P[:]...)
	}
	writer, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	var terms, members, tested, occluded, empty, ties int
	disputed := map[[2]uint32]int{}
	var peak float64
	for i := range a.Taps {
		var origins, normals [4]matrix.Vec3
		check := i%251 == 0 || i == len(a.Taps)-1
		if check {
			qs, _ := maskFootprint(t, a, geo, &e, i)
			for j, q := range qs {
				p, n, lift := e.data(q)
				origins[j], normals[j] = p.Add(lift), n
			}
		}
		var gain float64
		for _, v := range links[i*referencePacketStride:][:referencePacketStride] {
			if v == 0 {
				continue
			}
			mask, start, mass := v>>13&255, 8*int(v&8191), referencePacketMass(v)
			if mask == 0 || start+bits.Len32(mask) > len(basis) || !(mass > 0 && mass <= 1) {
				t.Fatal("invalid packet", i, v)
			}
			gain += mass
			terms++
			members += bits.OnesCount32(mask)
			if !check {
				continue
			}
			for ; mask != 0; mask &= mask - 1 {
				id := start + bits.TrailingZeros32(mask)
				q := basis[id]
				p, n, _ := e.data(q)
				tested++
				reachable := false
				tied := false
				var near uint32
				var latest matrix.Float
				for j, o := range origins {
					d := p.Subtract(o)
					if q.Face == a.Queries[i].Face || d.Dot(n) >= 0 || d.Dot(normals[j]) <= 0 {
						continue
					}
					ray := tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001}
					hit, ok := tree.Intersect(ray)
					if ok && hit.Prim == q.Face {
						reachable = true
						break
					}
					if ok && matrix.Float(hit.T) > latest {
						near, latest = hit.Prim, matrix.Float(hit.T)
					}
					if ok && matrix.Abs(matrix.Float(hit.T)-1) < 1e-5 {
						coplanar := true
						for _, x := range faces[hit.Prim].P {
							coplanar = coplanar && x.Subtract(faces[q.Face].P[0]).Dot(n) == 0
						}
						if coplanar {
							other, found := writer.Intersect(ray)
							tied = tied || (found && other.Prim == q.Face && matrix.Abs(matrix.Float(other.T)-1) < 1e-5)
						}
					}
				}
				if !reachable {
					disputed[[2]uint32{q.Face, near}]++
					if tied {
						ties++
						continue
					}
					if occluded == 0 {
						t.Errorf("row %d donor %d unreachable from all four strata face=%d blocker=%d t=%g p=%v origins=%v", i, id, q.Face, near, latest, p, origins)
					}
					occluded++
				}
			}
		}
		if !(gain >= 0 && gain <= 1) {
			t.Fatal("gain", i, gain)
		}
		if gain == 0 {
			empty++
		}
		peak = max(peak, gain)
	}
	t.Logf("rows=%d empty=%d terms=%d members=%d maxGain=%.10f unreachable=%d/%d", len(a.Taps), empty, terms, members, peak, occluded, tested)
	t.Logf("ties=%d disagreements=%v", ties, disputed)
	if terms == 0 || tested == 0 {
		t.Fatal("no transport coverage")
	}
}

func referencePacketGather(dst, signals []matrix.Vec3, links []uint32) {
	for row := range dst {
		var sum matrix.Vec3
		for _, v := range links[row*referencePacketStride:][:referencePacketStride] {
			if v == 0 {
				continue
			}
			mask, start := v>>13&255, 8*int(v&8191)
			weight := matrix.Float(referencePacketMass(v)) / matrix.Float(bits.OnesCount32(mask))
			var block matrix.Vec3
			for ; mask != 0; mask &= mask - 1 {
				block.AddAssign(signals[start+bits.TrailingZeros32(mask)])
			}
			sum.AddAssign(block.Scale(weight))
		}
		dst[row] = sum
	}
}

// Decode the actual published RGB16F values for the independent hidden test.
func packetPublished(words []uint32, at int) (v matrix.Vec3) {
	for j := range v {
		h := words[2*at+j/2] >> (16 * (j % 2)) & 65535
		e, m := int(h>>10), int(h&1023)
		if e > 0 {
			m += 1024
		}
		v[j] = matrix.Float(math.Ldexp(float64(m), max(1, e)-25))
	}
	return
}

// Replay the complete prepared Gallery in CPU-only mode or dispatch both
// real passes against the same serialized words. This is not a timing run.
func TestPacketDeviceReference(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PACKET_INPUT")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires FP32 chartcheck directory and Gallery packet file")
	}
	gpu := os.Getenv("KAIJU_TEST_VULKAN") == "1"
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	digest := sha256.New()
	r := bufio.NewReader(io.TeeReader(file, digest))
	read := func(v any) {
		if err := binary.Read(r, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	var key [32]byte
	read(&key)
	patch := newReflectorWorld(t, dir)
	a, err := ReadPrepared(r, len(patch.faces))
	if err != nil || len(a.Taps) != 35668 {
		t.Fatal("wrong Gallery preparation", len(a.Taps), err)
	}
	parts, from, to := packetGalleryOrder(t, visibleParts(t, dir, "gallery"), &a, key)
	faces, donors := slices.Clone(patch.faces), slices.Clone(patch.donors)
	black := slices.Clone(donors)
	var vertices []matrix.Vec3
	for i, j := range from {
		faces[i], donors[i], black[i] = patch.faces[j], patch.donors[j], patch.black[j]
		vertices = append(vertices, faces[i].P[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var count uint32
	read(&count)
	if count == 0 || count > 65535 {
		t.Fatal("bad basis", count)
	}
	basis := make([]firsthit.Query, count)
	read(basis)
	links := make([]uint32, len(a.Taps)*referencePacketStride)
	read(links)
	if _, err := r.ReadByte(); err != io.EOF {
		t.Fatal("packet stream has trailing data", err)
	}
	t.Logf("gpu=%v donors=%d sha256=%x", gpu, count, digest.Sum(nil))
	for _, q := range basis {
		if int(q.Face) >= len(faces) {
			t.Fatal("unknown basis face", q)
		}
	}
	auditPacketGeometry(t, parts, &a, faces, basis, links, tree)

	w, h := a.Width, a.Height
	header := 2 * w * h
	expected := make([]matrix.Vec3, len(a.Taps))
	pixels := make([]byte, 8*w*h)
	results := map[int][]uint32{}
	var stats reflectorStats
	hiddenTicks := []int{110, 120, 130, 140, 294, 304, 314, 324}
	patchSize := map[int]int{110: 4781, 120: 5043, 130: 5476, 140: 7178, 294: 4276, 304: 3661, 314: 3536, 324: 3422}
	for edit, d := range [][]visibleDonor{donors, black} {
		m := firstMaterials(d)
		base, err := firsthit.NewPieceTransfer(faces, m, basis[:1], basis)
		if err != nil {
			t.Fatal(err)
		}
		field, err := base.AttributionDonors(basis, m)
		if err != nil {
			t.Fatal(err)
		}
		var data []uint32
		err = firsthit.PackPacketTransfer(faces, m, basis, a.Taps, w, h, referencePacketStride, func(dst []uint32) error {
			if len(dst) != len(links) {
				t.Fatal("bad links extent")
			}
			copy(dst, links)
			return nil
		}, func(n int) []uint32 { data = make([]uint32, n); return data })
		if err != nil {
			t.Fatal(err)
		}
		meta := data[header : header+12]
		start, end, scratch := int(meta[7]), int(meta[8]), int(meta[9])
		if meta[0] != count || int(meta[1]) != len(a.Taps) || meta[10] != referencePacketStride ||
			len(data) != scratch+4*(len(basis)+1) || !slices.Equal(data[end:scratch], a.Taps) || !slices.Equal(data[start:end], links) {
			t.Fatal("bad packed geometry", meta)
		}
		immutable := slices.Clone(data[header:start])
		passes := []offscreen.Pass{
			{SPIRV: firsthit.PacketTransferShader, GroupsX: (meta[0] + 63) / 64, GroupsY: 1},
			{SPIRV: firsthit.PacketTransferShader, GroupsX: (meta[1] + 63) / 64, GroupsY: 1},
		}
		ticks := hiddenTicks
		if edit == 0 {
			ticks = append(append([]int{12}, hiddenTicks...), 325, 361, 0, 12)
		}
		for _, tick := range ticks {
			lamp, power := visibleLamp("gallery", max(1, tick))
			lights := []incident.Source{lamp}
			if tick == 0 {
				lights, power = nil, 0
			}
			if _, changed, err := field.Update(lights); err != nil || !changed {
				t.Fatal("CPU relight", tick, err)
			}
			signals := field.AttributionSignals()
			referencePacketGather(expected, signals, links)
			if !attributionPack(pixels, a.Taps, expected) {
				t.Fatal("invalid CPU output", tick)
			}
			if gpu {
				p, err := firsthit.DevicePieceTransferPush(lights, w, h)
				if err != nil {
					t.Fatal(err)
				}
				gather := p
				gather[0] = 1
				if err := offscreen.RunBindingsPushedWords(passes, [][]uint32{data}, append(p[:], gather[:]...)); err != nil {
					t.Fatal("dispatch", err)
				}
				if !slices.Equal(data[header:start], immutable) || !slices.Equal(data[start:end], links) || !slices.Equal(data[end:scratch], a.Taps) || [4]uint32(data[scratch:]) != [4]uint32{} {
					t.Fatal("changed immutable storage", tick)
				}
			} else {
				for i := range data[:header] {
					data[i] = binary.LittleEndian.Uint32(pixels[4*i:])
				}
			}
			var counts [3]int
			var rounded, lit, badStatus, badSignal, badHalf int
			for i, rgb := range signals {
				want := deviceLampStatus(tree, data[int(meta[6])+15*i:][:15], lights)
				counts[want]++
				got := data[scratch+4*(i+1):][:4]
				if gpu && got[3] != want {
					badStatus++
				}
				for k, x := range rgb {
					if !(x >= 0 && x <= math.MaxFloat32) || want != 1 && x != 0 {
						t.Fatal("invalid donor", i, x, want)
					}
					if !gpu {
						continue
					}
					y := matrix.Float(math.Float32frombits(got[k]))
					if !(y >= 0 && matrix.Abs(y-x) <= 2e-6*max(1, x)) || (x == 0) != (y == 0) {
						badSignal++
					}
				}
			}
			for i := range 4 * w * h {
				want := binary.LittleEndian.Uint16(pixels[2*i:])
				got := uint16(data[i/2] >> (16 * (i % 2)))
				if got != 0 {
					lit++
				}
				if want == got {
					continue
				}
				if got > 0 && got < 0x7c00 && want > 0 && max(got, want)-min(got, want) == 1 {
					rounded++
				} else {
					badHalf++
				}
			}
			if gpu {
				t.Logf("edit=%d tick=%d skipped/clear/blocked=%v litChannels=%d oneStep=%d badStatus/FP32/half=%d/%d/%d", edit, tick, counts, lit, rounded, badStatus, badSignal, badHalf)
			} else {
				t.Logf("CPU edit=%d tick=%d skipped/clear/blocked=%v litChannels=%d", edit, tick, counts, lit)
			}
			if badStatus+badSignal+badHalf != 0 || (lit == 0) != (power == 0) || (counts[1] == 0) != (power == 0) {
				t.Error("parity or blackout", tick)
			}
			if edit == 0 {
				if old := results[tick]; old != nil && !slices.Equal(old, data[:header]) {
					t.Error("nonrepeatable lamp return", tick)
				}
				if tick == 120 && slices.Equal(results[12], data[:header]) {
					t.Error("lamp movement had no effect")
				}
				results[tick] = slices.Clone(data[:header])
				continue
			}
			q, weights := patch.patch(t, tick, patchSize[tick], lamp, false)
			ref, err := chartref.Evaluate(patch.faces, lights, patch.delta, q, 4096, 0xbd651a4+uint64(tick))
			if err != nil {
				t.Fatal(err)
			}
			for i, p := range q {
				p.Face = to[p.Face]
				var v matrix.Vec3
				pieceTransferTaps(&a, p, func(at int, weight matrix.Float) {
					v.AddAssign(packetPublished(results[tick], at).Subtract(packetPublished(data, at)).Scale(weight))
				})
				stats.add(ref[i], v, visibleAlbedo(p, faces[p.Face], &donors[p.Face]), weights[i], 0, 0)
			}
		}
	}
	stats.report(t, "packet16F", "hiddenTicks", len(hiddenTicks))
	if stats.positive == 0 || stats.lost != 0 || stats.got < .95*stats.ref || stats.got > 1.05*stats.ref || stats.err.absolute > .15*stats.err.truth {
		t.Error("hidden response outside screen")
	}
}
