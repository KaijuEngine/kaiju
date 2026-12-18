package sprite_workspace

import (
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestImportSummaryPagesPreserveWarningsAndOverrides(t *testing.T) {
	p := &authoring.ArtworkPreview{Warnings: []string{"verify sheet dimensions"}}
	for i := range 64 {
		p.Changes = append(p.Changes, authoring.ArtworkChange{Action: "update", Name: fmt.Sprintf("frame%02d", i), Overrides: []string{"pivot"}})
	}
	var all []string
	for i := range 3 {
		text, page, pages := artworkSummary(p, i)
		if page != i || pages != 3 {
			t.Fatalf("page %d of %d", page, pages)
		}
		all = append(all, strings.Split(text, "\n")...)
	}
	if len(all) != 65 || all[0] != p.Warnings[0] || all[64] != "update frame63 (kept pivot)" {
		t.Fatalf("unexpected changes: %v", all)
	}
}
