//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "testing"

func TestD3D12LocalLightUploadReuse(t *testing.T) {
	var l directLocalLighting
	words := make([]uint32, localLightHeaderWords+localLightRecordWords)
	check := func(reason string) {
		t.Helper()
		if !l.needsUpload(words) || l.needsUpload(words) {
			t.Fatal(reason)
		}
	}
	check("first view")
	words[8] = 1
	check("directional mask changed in place")
	words[len(words)-1] = 100
	check("shadow offset changed")
	l.invalidate()
	check("submission failed")
	for _, other := range [][]uint32{words[:localLightHeaderWords], nil, make([]uint32, len(l.small)+1)} {
		if !l.needsUpload(other) {
			t.Fatal("second view must replace the first")
		}
		check("stale data reused across views")
	}
}
