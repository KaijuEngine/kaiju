package file_browser

import (
	"testing"
	"time"
)

func TestTypeAhead(t *testing.T) {
	tests := []struct {
		name    string
		entries []string
		current int
		keys    string
		want    []int
	}{
		{"narrow and prefer exact", []string{"Games", "Gift", "GitHub", "git", "Images", "Tools"}, -1, "gIT", []int{0, 1, 3}},
		{"keep matching selection", []string{"GitHub", "GitLab", "Games"}, 0, "git", []int{1, 1, 1}},
		{"wrap in display order", []string{"Git", "Games", "Gift"}, 1, "git", []int{2, 2, 0}},
		{"cycle repeated letter", []string{"G", "Games", "Git"}, -1, "ggGg", []int{0, 1, 2, 0}},
		{"real repeated prefix", []string{"Games", "Git", "GGTools"}, -1, "ggt", []int{0, 2, 2}},
		{"unmatched prefix", []string{"Git", "Zip"}, -1, "gz", []int{0, -1}},
		{"file names", []string{"Étage.txt", "Étude.go"}, -1, "étu", []int{0, 0, 1}},
		{"empty list", nil, -1, "g", []int{-1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fb FileBrowser
			for _, name := range tt.entries {
				fb.entries = append(fb.entries, browserEntry{name: name})
			}
			now := time.Unix(0, 0)
			current := tt.current
			for i, key := range []rune(tt.keys) {
				got := fb.typeAhead(key, current, now)
				if got != tt.want[i] {
					t.Fatalf("key %d (%q) matched index %d, want %d", i, key, got, tt.want[i])
				}
				if got >= 0 {
					current = got
				}
				now = now.Add(100 * time.Millisecond)
			}
		})
	}
}

func TestTypeAheadTimeout(t *testing.T) {
	fb := FileBrowser{entries: []browserEntry{{name: "Git"}, {name: "Images"}, {name: "Tools"}}}
	now := time.Unix(0, 0)
	current := fb.typeAhead('g', -1, now)
	for _, key := range "it" {
		now = now.Add(900 * time.Millisecond)
		current = fb.typeAhead(key, current, now)
		if current != 0 {
			t.Fatalf("prefix expired while typing %q", key)
		}
	}
	if got := fb.typeAhead('i', current, now.Add(time.Second)); got != 1 {
		t.Fatalf("expected a fresh search for Images after a pause, got index %d", got)
	}
}
