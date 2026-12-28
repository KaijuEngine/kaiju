package lighting_workspace

import (
	"fmt"
	"maps"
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
			return fmt.Sprintf("%s\n%d × %d · %d bytes\n%s\n%d / %d resident · %d pending\n%d loaded · %d evicted\nFeedback ID %d · %s",
				key, v.Width, v.Height, v.Bytes, atlasDetail(v.Format, v.AtlasBytes), v.Resident, v.Capacity, v.Pending, v.Loaded, v.Evicted, v.FeedbackID, state)
		}
	}
	if key, ok := strings.CutPrefix(choice, "RVT "); ok {
		if v, ok := s.Runtime[key]; ok {
			detail := fmt.Sprintf("%s\n%d bytes · %d mip pages\n%d / %d resident · %d pending\n%d updated · %d evicted · %d dirty\nGrid %d² · pool %d²\nTile %d px · border %d px\nFeedback ID %d · %d requests\n%d baked levels · %d bytes",
				key, v.Bytes, v.MipPages, v.Resident, v.Capacity, v.Pending, v.Updated, v.Evicted, v.Dirty, v.VirtualSide, v.PhysicalSide, v.TileSize, v.Border, v.FeedbackID, v.FeedbackRequests, v.BakedLevels, v.BakedBytes)
			detail += "\n" + atlasDetail(v.Format, v.AtlasBytes)
			if v.Adaptive {
				detail += fmt.Sprintf("\nAdaptive · %d / %d regions · %d evicted", v.Regions, v.RegionCapacity, v.RegionEvictions)
			} else {
				detail += "\nDense page table"
			}
			detail += fmt.Sprintf("\nPages · GPU %d · CPU %d · baked %d\nGPU total %d · %d batches · %d fallbacks",
				v.GPUPages, v.CPUPages, v.BakedPages, v.GPULoaded, v.GPUBatches, v.GPUFallbacks)
			detail += fmt.Sprintf("\nGPU-only slots %d / %d\nDirect writes %d · %d raw bytes",
				v.DirectResident, v.Resident, v.DirectPages, v.DirectBytes)
			if v.GPUError != "" {
				detail += "\n" + v.GPUError
			}
			return detail
		}
	}
	return "No active virtual texture caches"
}

func atlasDetail(format string, bytes int) string {
	if format == "" {
		return "Atlas format unavailable"
	}
	return fmt.Sprintf("%s atlas · %d bytes", strings.ToUpper(format), bytes)
}

func (w *Workspace) updateVirtualTextures() {
	s := stats.Read(w.Host)
	w.el("vtSummary").InnerLabel().SetText(fmt.Sprintf("%d streaming · %d runtime · %.2f MiB", len(s.Streaming), len(s.Runtime), matrix.Float(s.Bytes)/(1024*1024)))
	feedback := "No SVT feedback"
	if s.Feedback {
		feedback = "SVT feedback available"
	}
	w.el("vtFeedback").InnerLabel().SetText(feedback + " · Preferred " + strings.ToUpper(s.PreferredFormat))
	var pools []string
	for _, format := range slices.Sorted(maps.Keys(s.AtlasBytes)) {
		pools = append(pools, fmt.Sprintf("%s %.2f MiB", strings.ToUpper(format), matrix.Float(s.AtlasBytes[format])/(1024*1024)))
	}
	if len(pools) == 0 {
		pools = append(pools, "0 MiB")
	}
	w.el("vtPools").InnerLabel().SetText("Atlas memory · " + strings.Join(pools, " · "))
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
