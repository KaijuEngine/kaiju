package meshgi

import (
	"strconv"
	"strings"
)

// Build without access to a view. Only the light may change after construction.
// Relight is serialized. Query must tolerate concurrent arbitrary surface hits.
type sharedWorld interface {
	Relight(l Light)
	Query(h Hit) vec
	Stats() sharedStats
}
type sharedStats struct {
	Bytes, Sites, Links, Traces, Shadows, Checks int
}

func newSharedWorld(name string, w *Scene, s Screen) sharedWorld {
	family := strings.TrimRight(name, "0123456789")
	n, err := strconv.Atoi(name[len(family):])
	if err != nil || n < 1 {
		panic("invalid shared layout " + name)
	}
	switch family {
	case "sweep":
		return newSharedSweep(w, s, n)
	case "axis":
		return newSharedAxis(w, s, n)
	case "hybrid":
		return newSharedHybrid(w, s, n)
	case "basis":
		return newSharedBasis(w, s, n)
	case "tier":
		return newSharedTier(w, s, n)
	case "brick":
		return newSharedBrick(w, s, n)
	case "page":
		return newSharedPage(w, s, n)
	case "safe":
		return newSafeFlux(w, s, n)
	case "open":
		f := newSharedFlux(w, s, n).(*sharedFlux)
		f.open = true
		return f
	case "leaf":
		return newSharedFlux(w, s, -n)
	case "flux":
		return newSharedFlux(w, s, n)
	}
	panic("unknown shared layout " + name)
}
