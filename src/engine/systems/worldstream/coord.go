// Package worldstream identifies sectors in a world's horizontal grid.
package worldstream

import "cmp"

type Coord struct{ X, Z int }

// Compare orders sectors deterministically for streaming and checkpointing.
func Compare(a, b Coord) int { return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Z, b.Z)) }
