package lighting_workspace

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	stats "kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/matrix"
)

func cacheChoices(s stats.Snapshot) []string {
	names := make([]string, 0, len(s.Streaming)+len(s.Runtime))
	for key := range s.Streaming {
		names = append(names, "SVT "+key)
	}
	for key := range s.Runtime {
		names = append(names, "RVT "+key)
	}
	slices.Sort(names)
	return names
}

func cacheDetail(s stats.Snapshot, choice string) string {
	if key, ok := strings.CutPrefix(choice, "SVT "); ok {
		if v, ok := s.Streaming[key]; ok {
			state := "Idle"
			switch {
			case v.Error != "":
				state = v.Error
			case v.Dormant:
				state = "Dormant · fallback only"
			case v.Reading:
				state = "Reading"
			case v.Pending > 0:
				state = "Queued"
			}
			return fmt.Sprintf("%s\n%d × %d · %d bytes\n%d / %d resident · %d pending\n%d loaded · %d evicted\nFeedback ID %d · %s",
				key, v.Width, v.Height, v.Bytes, v.Resident, v.Capacity, v.Pending, v.Loaded, v.Evicted, v.FeedbackID, state)
		}
	}
	if key, ok := strings.CutPrefix(choice, "RVT "); ok {
		if v, ok := s.Runtime[key]; ok {
			return fmt.Sprintf("%s\n%d bytes · %d mip pages\n%d / %d resident · %d pending\n%d updated · %d evicted · %d dirty\nGrid %d² · pool %d²\nTile %d px · border %d px\nFeedback ID %d · %d requests\n%d baked levels · %d bytes",
				key, v.Bytes, v.MipPages, v.Resident, v.Capacity, v.Pending, v.Updated, v.Evicted, v.Dirty, v.VirtualSide, v.PhysicalSide, v.TileSize, v.Border, v.FeedbackID, v.FeedbackRequests, v.BakedLevels, v.BakedBytes)
		}
	}
	return "No active virtual texture caches"
}

func (w *Workspace) updateVirtualTextures() {
	s := stats.Read(w.Host)
	w.el("vtSummary").InnerLabel().SetText(fmt.Sprintf("%d streaming · %d runtime · %.2f MiB", len(s.Streaming), len(s.Runtime), matrix.Float(s.Bytes)/(1024*1024)))
	feedback := "SVT feedback unavailable"
	if s.Feedback {
		feedback = "SVT feedback supported"
	}
	w.el("vtFeedback").InnerLabel().SetText(feedback)
	selector := w.el("vtCache").UI.ToSelect()
	names := cacheChoices(s)
	if !slices.Equal(names, w.vtChoices) || w.vtChoices == nil {
		previous := selector.Value()
		selector.ClearOptions()
		if len(names) == 0 {
			selector.AddOption("No active caches", "")
		}
		for _, name := range names {
			label := name
			if asset, err := w.ed.Cache().Read(name[4:]); err == nil {
				label = name[:4] + filepath.Base(asset.Path)
			}
			selector.AddOption(label, name)
		}
		selector.PickOptionWithoutEvent(max(0, slices.Index(names, previous)))
		w.vtChoices = names
	}
	w.el("vtDetail").InnerLabel().SetText(cacheDetail(s, selector.Value()))
}
