package exercise

import (
	"maps"
)

func CloneIndex[K comparable, V any](m map[K][]V) map[K][]V { return maps.Clone(m) }
