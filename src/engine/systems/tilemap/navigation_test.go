package tilemap

import (
	"testing"

	"kaijuengine.com/engine/systems/visual2d"
)

func TestNavigationMetadata(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want Navigation
	}{
		{"", Navigation{Tag: "rock", Cost: 1}}, {"NaN", Navigation{Tag: "rock", Cost: 1}},
		{"+Inf", Navigation{Tag: "rock", Cost: 1}}, {"0.5", Navigation{Tag: "rock", Cost: .5}},
		{"-1", Navigation{Tag: "rock", Cost: -1, Blocked: true}},
	} {
		n := NavigationFor(visual2d.Tile{Metadata: map[string]string{"navigation": "rock", "cost": test.raw}})
		if n != test.want {
			t.Fatal(test.raw, n)
		}
	}
}
