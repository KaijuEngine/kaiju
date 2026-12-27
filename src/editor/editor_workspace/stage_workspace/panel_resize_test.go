package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_settings"
)

func TestFitStagePanels(t *testing.T) {
	type sizes = editor_settings.StagePanelSizes
	defaults := sizes{HierarchyWidth: 224, DetailsWidth: 316, ContentHeight: 128}
	narrow := sizes{HierarchyWidth: 192, DetailsWidth: 296, ContentHeight: 128}
	prefs := sizes{HierarchyWidth: 420, DetailsWidth: 440, ContentHeight: 360}
	for _, tc := range []struct {
		name                  string
		prefs                 sizes
		w, h                  int
		hideTree, hideDetails bool
		want                  sizes
	}{
		{"defaults", sizes{}, 1280, 640, false, false, defaults},
		{"responsive", sizes{}, 1100, 640, false, false, narrow},
		{"one preference", sizes{DetailsWidth: 360}, 1100, 640, false, false, sizes{HierarchyWidth: 192, DetailsWidth: 360, ContentHeight: 128}},
		{"smaller window", prefs, 920, 400, false, false, sizes{HierarchyWidth: 280, DetailsWidth: 240, ContentHeight: 240}},
		{"hide hierarchy", prefs, 920, 640, true, false, sizes{HierarchyWidth: 280, DetailsWidth: 440, ContentHeight: 360}},
		{"hide details", prefs, 920, 640, false, true, sizes{HierarchyWidth: 420, DetailsWidth: 240, ContentHeight: 360}},
		{"restore", prefs, 1280, 640, false, false, prefs},
		{"minimum", sizes{HierarchyWidth: 1, DetailsWidth: 1, ContentHeight: 1}, 1280, 640, false, false, sizes{HierarchyWidth: 160, DetailsWidth: 240, ContentHeight: 96}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fitStagePanels(tc.prefs, tc.w, tc.h, tc.hideTree, tc.hideDetails); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
