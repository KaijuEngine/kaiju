package shadowatlas

import (
	"math/bits"
	"testing"

	"kaijuengine.com/matrix"
)

// Start with a full view to force overflow, then pan a narrow orthographic
// camera across the pyramid. These bounds are in screen pixels. No light
// pages are specified, even for the repeated final view.
var crops = [len(path)][4]uint32{
	{0, 0, size, size}, {40, 54, 52, 66}, {45, 57, 57, 69}, {50, 60, 62, 72},
	{56, 64, 68, 76}, {75, 75, 87, 87}, {60, 50, 72, 62}, {60, 50, 72, 62},
}

// Map camera pixel centers and depth directly to light-space texel coordinates
// and depth. Fixed point keeps page boundaries identical across GPU vendors.
func receiverTransform(t *testing.T, camera, light projection) [3][4]int32 {
	t.Helper()
	inv := camera.view
	inv.Inverse()
	project := func(x, y, z matrix.Float) matrix.Vec3 {
		p := camera.low.Add(matrix.Vec3{
			(x + .5) * camera.span[0] / size,
			(y + .5) * camera.span[1] / size,
			(4094 - z) * camera.span[2] / 4092,
		})
		q := light.view.TransformPoint(inv.TransformPoint(p)).Subtract(light.low)
		return matrix.Vec3{size * q[0] / light.span[0], size * q[1] / light.span[1], 4094 - 4092*q[2]/light.span[2]}
	}
	origin := project(0, 0, 0)
	columns := [4]matrix.Vec3{
		project(size, 0, 0).Subtract(origin).Scale(1.0 / size),
		project(0, size, 0).Subtract(origin).Scale(1.0 / size),
		project(0, 0, 4096).Subtract(origin).Scale(1.0 / 4096),
		origin,
	}
	var m [3][4]int32
	for i := range m {
		var bound matrix.Float
		for j, column := range columns {
			v := matrix.Round(column[i] * 65536)
			bound += matrix.Abs(v) * [4]matrix.Float{size, size, 4096, 1}[j]
			m[i][j] = int32(v)
		}
		if bound >= 1<<31-32768 {
			t.Fatal("camera reprojection exceeds int32")
		}
	}
	return m
}

func TestJungleReceivers(t *testing.T) {
	vertices, indices, sun := pyramid(t)
	light := fit(vertices, sun)
	camera := fit(vertices, matrix.Vec3{-.5, -.27, -.87}.Normal())
	buf, depth := stage(t, light.triangles(vertices, indices))
	cameraBuf, cameraDepth := stage(t, camera.triangles(vertices, indices))
	proj := receiverTransform(t, camera, light)
	buf[payload] = uint32(len(buf) - payload)
	for _, row := range proj {
		for _, v := range row {
			buf = append(buf, uint32(v))
		}
	}
	for i, crop := range crops {
		f := buf[1+i*frameWords:]
		clear(f[:side])
		f[side] = pages // disable the scripted caster
		buf = append(buf, crop[:]...)
	}
	buf = append(buf, cameraBuf[header:]...)
	const pixels = len(path) * size * size
	buf[payload+1] = uint32(len(buf) - payload)
	buf[payload+2] = buf[payload+1] + uint32(3*pixels)
	buf = append(buf, make([]uint32, 4*pixels)...)
	passes := atlasPasses(t, "RECEIVERS", "RESIDENT", "RASTER", "RESOLVE", "FILTER")
	runAtlas(t, buf, passes)

	// Use independent dense triangle rasterization for both camera and sun.
	// Visit each of the four taps individually to catch cross-page filtering.
	samples := buf[payload+int(buf[payload+1]):]
	filtered := buf[payload+int(buf[payload+2]):]
	seams, partial := 0, 0
	var requests [len(path)]int
	receivers, checked := 0, 0
	for frame, crop := range crops {
		f := buf[1+frame*frameWords:]
		var rows [side]uint32
		for pixel, z := range cameraDepth {
			x, y := uint32(pixel%size), uint32(pixel/size)
			at := (frame*size*size + pixel) * 3
			if x < crop[0] || y < crop[1] || x >= crop[2] || y >= crop[3] || z == 4095 {
				if samples[at+2] != ^uint32(0) {
					t.Fatalf("frame %d unexpected receiver at %d,%d", frame, x, y)
				}
				continue
			}
			receivers++
			var sample [3]uint32
			for i, row := range proj {
				v := int64(x)*int64(row[0]) + int64(y)*int64(row[1]) + int64(z)*int64(row[2]) + int64(row[3])
				if i < 2 {
					sample[i] = uint32(min(max(v, 65536), (size-1)*65536))
				} else {
					sample[i] = uint32(min(max((v+32768)>>16, 0), 4095))
				}
			}
			if got := [3]uint32(samples[at:]); got != sample {
				t.Fatalf("frame %d receiver %d,%d got %v, want %v", frame, x, y, got, sample)
			}
			for tap := range 4 {
				tx := (int(sample[0])-32768)/65536 + tap%2
				ty := (int(sample[1])-32768)/65536 + tap/2
				rows[ty/tile] |= 1 << (tx / tile)
			}
		}
		for y, row := range rows {
			if f[y] != row {
				t.Fatalf("frame %d row %d got %016b, want %016b", frame, y, f[y], row)
			}
			requests[frame] += bits.OnesCount32(row)
		}
		count := requests[frame]
		if count == 0 || (count > slots) != (frame == 0) {
			t.Fatalf("unexpected receiver demand frame %d: %d", frame, count)
		}
		if hits, fills, overflow := f[side+1], f[side+2], f[side+4]; int(hits+fills) != min(count, slots) ||
			int(overflow) != max(0, count-slots) || (frame == len(path)-1 && fills != 0) {
			t.Fatalf("frame %d demand %d, hits/fills/overflow %d/%d/%d", frame, count, hits, fills, overflow)
		}
		// Only the initial, cold full view overflows. The allocator fills
		// its first 'slots' pages in row-major order and falls back after.
		rank := 0
		for p := range pages {
			if rows[p/side]&(1<<(p%side)) == 0 {
				continue
			}
			var expected [texels]uint32
			nearest := uint32(4095)
			for j := range expected {
				expected[j] = depth[(p/side*tile+j/tile)*size+p%side*tile+j%tile]
				nearest = min(nearest, expected[j])
			}
			for j, want := range expected {
				if rank >= slots {
					want = nearest
				}
				if got := f[side+5+p*texels+j]; got != want {
					t.Fatalf("frame %d page %d texel %d got %d want %d", frame, p, j, got, want)
				}
				checked++
			}
			rank++
		}
		// Resolved depths were checked against dense CPU rasterization.
		// Interpolate their comparisons independently in fixed point.
		for pixel := range size * size {
			idx := frame*size*size + pixel
			s := samples[3*idx:]
			if s[2] == ^uint32(0) {
				continue
			}
			x, y := int(s[0])-32768, int(s[1])-32768
			if (x>>16)%tile == tile-1 || (y>>16)%tile == tile-1 {
				seams++
			}
			wx, wy := uint64(x&65535), uint64(y&65535)
			var sum uint64
			for dy, b := range [2]uint64{65536 - wy, wy} {
				for dx, a := range [2]uint64{65536 - wx, wx} {
					tx, ty := (x>>16)+dx, (y>>16)+dy
					p := ty/tile*side + tx/tile
					if f[side+5+p*texels+ty%tile*tile+tx%tile]+1 < s[2] {
						sum += a * b
					}
				}
			}
			want := int((sum*65535 + 1<<31) >> 32)
			if want > 0 && want < 65535 {
				partial++
			}
			if delta := int(filtered[idx]) - want; delta < -1 || delta > 1 {
				t.Fatalf("frame %d pixel %d filtered shadow %d, want %d", frame, pixel, filtered[idx], want)
			}
		}
	}
	if seams == 0 || partial == 0 {
		t.Fatal("missing cross-page or partially shadowed receivers")
	}
	t.Logf("%d cross-page filter footprints, %d partially shadowed receivers", seams, partial)
	t.Logf("%d visible receivers, requests %v, %d exact shadow depths", receivers, requests, checked)
}
