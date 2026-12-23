package meshgi

func areaLayout(name string) (int, scalar) {
	switch name {
	case "tiny":
		return 16, .5
	case "coarse":
		return 1024, 1e6
	case "mid":
		return 256, .125
	case "wide":
		return 1024, 1
	case "guard", "mask", "medium":
		return 1024, .5
	case "tight", "fine":
		return 1024, .125
	case "unique":
		return 1024, 0
	}
	panic("unknown area layout " + name)
}

func compileLayout(name string, w *Scene, s Screen, hits []Hit) *areaTable {
	n, pitch := areaLayout(name)
	return compileVisibleArea(w, s, hits, n, pitch, name == "guard" || name == "mask" || name == "wide" || name == "tight")
}
