// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"math"
	"reflect"
	"testing"
)

func TestGalleryLinkCensus(t *testing.T) {
	for _, open := range []bool{false, true} {
		field := galleryColdBuild(t, open, true)()
		rows := reflect.ValueOf(field).Elem().FieldByName("cache").Elem().FieldByName("rows")
		type rgb [3]uint32
		colors := make(map[rgb]int)
		donors := make(map[uint64]int)
		var links, repeat, longest, zero, local, blockColors, empty int
		for i := 0; i < rows.Len(); i++ {
			if i%32 == 0 {
				blockColors += local
				local = 0
			}
			r := rows.Index(i)
			ids, weights := r.FieldByName("indices"), r.FieldByName("reflectance")
			visited := make(map[uint64]bool)
			longest = max(longest, ids.Len())
			if ids.Len() == 0 {
				empty++
			}
			for j := 0; j < ids.Len(); j++ {
				w := weights.Index(j)
				var key rgb
				for k := range key {
					key[k] = math.Float32bits(float32(w.Index(k).Float()))
				}
				if key == (rgb{}) {
					zero++
				}
				if colors[key] != 1+i/32 {
					local++
				}
				colors[key] = 1 + i/32
				id := ids.Index(j).Uint()
				donors[id]++
				if visited[id] {
					repeat++
				}
				visited[id] = true
				links++
			}
		}
		blockColors += local
		t.Logf("open=%t rows=%d empty=%d links=%d longest=%d donors=%d repeated=%d zero=%d distinctRGB=%d per32=%d baseline=%d dictionary=%d blockDictionary=%d", open, rows.Len(), empty, links, longest, len(donors), repeat, zero, len(colors), blockColors, links*14, links*4+len(colors)*12, links*4+blockColors*12)
	}
}
