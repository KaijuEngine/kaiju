//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/matrix"
)

// Expose packet visibility variation without using the classification to
// shade. Both orders receive exactly the same lifted endpoints and bits.
// Index in the input chunk breaks ties before the true visibility bit.
const packetChunk = 32768

type packetWork struct {
	angular, spatial           []uint64
	lo, hi                     matrix.Vec3
	count, blocked             int
	angularMixed, spatialMixed int
}

func interleavePacket(x, y, z uint32, n uint) uint32 {
	var code uint32
	for k := range n {
		code |= ((x >> k) & 1) << (3 * k)
		code |= ((y >> k) & 1) << (3*k + 1)
		code |= ((z >> k) & 1) << (3*k + 2)
	}
	return code
}

func packetDirection(d matrix.Vec3) uint32 {
	a := d.Abs()
	k := 0
	if a[1] > a[k] {
		k = 1
	}
	if a[2] > a[k] {
		k = 2
	}
	if a[k] == 0 {
		return ^uint32(0)
	}
	face := uint32(2 * k)
	if d[k] < 0 {
		face++
	}
	xy := func(i int) uint32 { return uint32(min(16383, max(0, (d[i]/a[k]+1)*8192))) }
	x, y := xy((k+1)%3), xy((k+2)%3)
	code := face << 28
	for i := range 14 {
		code |= ((x >> i) & 1) << (2 * i)
		code |= ((y >> i) & 1) << (2*i + 1)
	}
	return code
}

func (w *packetWork) add(p, lamp matrix.Vec3, blocked bool) {
	w.count++
	tag := uint64(len(w.angular)) << 1
	if blocked {
		tag++
		w.blocked++
	}
	cell := func(i int) uint32 {
		if w.hi[i] <= w.lo[i] {
			return 0
		}
		return uint32(min(1023, max(0, 1024*(p[i]-w.lo[i])/(w.hi[i]-w.lo[i]))))
	}
	key := interleavePacket(cell(0), cell(1), cell(2), 10)
	w.spatial = append(w.spatial, uint64(key)<<32|tag)
	w.angular = append(w.angular, uint64(packetDirection(p.Subtract(lamp)))<<32|tag)
	if len(w.angular) == packetChunk {
		w.flush()
	}
}

func mixedLanes(keys []uint64) int {
	slices.Sort(keys)
	count := 0
	for len(keys) > 0 {
		n := min(8, len(keys))
		for _, x := range keys[1:n] {
			if (x^keys[0])&1 != 0 {
				count += n
				break
			}
		}
		keys = keys[n:]
	}
	return count
}

func (w *packetWork) flush() {
	w.angularMixed += mixedLanes(w.angular)
	w.spatialMixed += mixedLanes(w.spatial)
	w.angular = w.angular[:0]
	w.spatial = w.spatial[:0]
}

func (w *packetWork) report(label string) {
	w.flush()
	fmt.Fprintf(os.Stderr, "WINDOW_PACKET %s count=%d blocked=%d angular=%d spatial=%d\n", label, w.count, w.blocked, w.angularMixed, w.spatialMixed)
	*w = packetWork{lo: w.lo, hi: w.hi, angular: w.angular, spatial: w.spatial}
}
