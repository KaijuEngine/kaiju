// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import "slices"

// A rect covers [x,x+w) by [y,y+h) texels, including the chart's gutters.
type rect struct{ x, y, w, h int }

const (
	maxPackAxis  = 16384
	maxPackRects = 131072
)

type placement struct {
	index uint32
	x, y  uint16
}

// pack assigns chart origins without rotating or reordering the input. Failed
// attempts leave the input untouched. False can mean fragmentation as well as
// invalid input or insufficient space: this is a heuristic, not an exact fit test.
//
// Run only on layout changes. Scratch payload is 8 bytes per rectangle plus
// 4 bytes per texel on the longer axis (at most 1088 KiB). Positive dimensions
// and the axis bound keep area arithmetic safe even on 32-bit hosts.
func pack(rects []rect, width, height int) bool {
	if width <= 0 || height <= 0 || width > maxPackAxis || height > maxPackAxis || len(rects) > maxPackRects {
		return false
	}
	free := width * height
	for _, r := range rects {
		if r.w <= 0 || r.h <= 0 || r.w > width || r.h > height {
			return false
		}
		free -= r.w * r.h
		if free < 0 {
			return false
		}
	}
	if len(rects) == 0 {
		return true
	}

	order := make([]placement, len(rects))
	for i := range order {
		order[i].index = uint32(i)
	}
	axis := max(width, height)
	scratch := make([]uint16, 2*axis)
	// Try tall charts first, then sweep in the other direction if fragmented.
	// Transpose the whole problem on retry, not individual charts.
	for pass := range 2 {
		size := func(r rect) (int, int) {
			if pass == 1 {
				return r.h, r.w
			}
			return r.w, r.h
		}
		slices.SortFunc(order, func(a, b placement) int {
			aw, ah := size(rects[a.index])
			bw, bh := size(rects[b.index])
			if ah != bh {
				return bh - ah
			}
			if aw != bw {
				return bw - aw
			}
			return int(a.index) - int(b.index)
		})
		cols, rows := size(rect{w: width, h: height})
		sky, queue := scratch[:cols], scratch[axis:]
		clear(sky)
		fit := true
		for i := range order {
			p := &order[i]
			w, h := size(rects[p.index])
			x, y := lowestSpan(sky, queue, w)
			if y+h > rows {
				fit = false
				break
			}
			for j := x; j < x+w; j++ {
				sky[j] = uint16(y + h)
			}
			p.x, p.y = uint16(x), uint16(y)
			if pass == 1 {
				p.x, p.y = p.y, p.x
			}
		}
		if fit {
			for _, p := range order {
				rects[p.index].x, rects[p.index].y = int(p.x), int(p.y)
			}
			return true
		}
	}
	return false
}

// lowestSpan finds the leftmost span with minimum peak height. The queue
// holds column indices in descending height order. Each column enters once
// and leaves at most once, so even wide charts need only one linear scan.
func lowestSpan(sky, queue []uint16, span int) (x, y int) {
	head, tail := 0, 0
	y = maxPackAxis + 1
	for i, h := range sky {
		if head < tail && int(queue[head]) <= i-span {
			head++
		}
		for tail > head && sky[queue[tail-1]] <= h {
			tail--
		}
		queue[tail] = uint16(i)
		tail++
		if i+1 >= span && int(sky[queue[head]]) < y {
			x, y = i+1-span, int(sky[queue[head]])
			if y == 0 {
				break
			}
		}
	}
	return x, y
}
