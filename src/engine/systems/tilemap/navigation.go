package tilemap

import (
	"strconv"
	"strings"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// Navigation is a hint for a project's pathfinder. The game chooses how
// layers combine, which tags apply to an actor, and what an empty cell means.
type Navigation struct {
	Tag     string       `json:"tag"`
	Cost    matrix.Float `json:"cost"`
	Blocked bool         `json:"blocked"`
}

// NavigationFor reads optional, case-sensitive tile metadata. A negative
// travel cost blocks traversal. Unspecified or malformed costs default to 1.
func NavigationFor(tile visual2d.Tile) Navigation {
	n := Navigation{Tag: tile.Metadata["navigation"], Cost: 1}
	if raw := strings.TrimSpace(tile.Metadata["cost"]); raw != "" {
		value, err := strconv.ParseFloat(raw, 32)
		if cost := matrix.Float(value); err == nil && !matrix.IsNaN(cost) && !matrix.IsInf(cost, 0) {
			n.Cost, n.Blocked = cost, cost < 0
		}
	}
	return n
}
