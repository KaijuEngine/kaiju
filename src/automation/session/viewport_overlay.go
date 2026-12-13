package session

import (
	"errors"
	"fmt"

	"kaijuengine.com/matrix"
)

type ViewportSegment struct {
	Points [2]matrix.Vec3
	Color  matrix.Color
}

// ParseViewportOverlay checks the result before an interactive callback can
// commit edits. The renderer only needs a bounded list of world-space lines.
func ParseViewportOverlay(raw any) ([]ViewportSegment, error) {
	// The Lua decoder treats an empty table as an empty object.
	if empty, ok := raw.(Args); ok && len(empty) == 0 {
		return nil, nil
	}
	lines, ok := raw.([]any)
	if !ok || len(lines) > 256 {
		return nil, errors.New("overlay must be an array of up to 256 segments")
	}
	segments := make([]ViewportSegment, len(lines))
	for i, line := range lines {
		item, _ := line.(Args)
		color := matrix.ColorWhite()
		if value, supplied := item["color"]; supplied {
			rgb, ok := overlayVector(value, 0, 1)
			if !ok {
				return nil, fmt.Errorf("overlay[%d].color requires three RGB values in [0,1]", i+1)
			}
			color = matrix.NewColor(rgb[0], rgb[1], rgb[2], 1)
		}
		segments[i].Color = color
		for j, key := range []string{"from", "to"} {
			point, ok := overlayVector(item[key], -1e6, 1e6)
			if !ok {
				return nil, fmt.Errorf("overlay[%d].%s requires three world coordinates in [-1e6,1e6]", i+1, key)
			}
			segments[i].Points[j] = point
		}
	}
	return segments, nil
}

func overlayVector(raw any, lo, hi matrix.Float) (matrix.Vec3, bool) {
	var v matrix.Vec3
	values, ok := raw.([]any)
	if !ok || len(values) != 3 {
		return v, false
	}
	for i, x := range values {
		switch n := x.(type) {
		case float64:
			v[i] = matrix.Float(n)
		case int64:
			v[i] = matrix.Float(n)
		default:
			return v, false
		}
		if !(lo <= v[i] && v[i] <= hi) {
			return v, false
		}
	}
	return v, true
}
