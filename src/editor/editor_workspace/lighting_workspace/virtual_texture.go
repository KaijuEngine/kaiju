package lighting_workspace

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	stats "kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/localization"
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

func cacheDetail(m *localization.Messages, s stats.Snapshot, choice string) string {
	if key, ok := strings.CutPrefix(choice, "SVT "); ok {
		if v, ok := s.Streaming[key]; ok {
			state := m.Label("editor.lightDetail.waiting", "Idle")
			switch {
			case v.Error != "":
				state = v.Error
			case v.Dormant:
				state = m.Label("editor.lightDetail.dormant", "Dormant · fallback only")
			case v.Reading:
				state = m.Label("editor.lightDetail.reading", "Reading")
			case v.Pending > 0:
				state = m.Label("editor.lightDetail.queued", "Queued")
			}
			return m.FormatLabel("editor.lightDetail.streaming", "{asset}\n{width} × {height} · {bytes} bytes\n{atlas}\n{resident} / {capacity} resident · {pending} pending\n{loaded} loaded · {evicted} evicted\nFeedback ID {id} · {state}", localization.Args{
				"asset":    key,
				"width":    v.Width,
				"height":   v.Height,
				"bytes":    v.Bytes,
				"atlas":    atlasDetail(m, v.Format, v.AtlasBytes),
				"resident": v.Resident,
				"capacity": v.Capacity,
				"pending":  v.Pending,
				"loaded":   v.Loaded,
				"evicted":  v.Evicted,
				"id":       v.FeedbackID,
				"state":    state,
			})
		}
	}
	if key, ok := strings.CutPrefix(choice, "RVT "); ok {
		if v, ok := s.Runtime[key]; ok {
			detail := m.FormatLabel("editor.lightDetail.runtime", "{asset}\n{bytes} bytes · {mip} mip pages\n{resident} / {capacity} resident · {pending} pending\n{updated} updated · {evicted} evicted · {dirty} dirty\nGrid {grid}² · pool {pool}²\nTile {tile} px · border {border} px\nFeedback ID {id} · {requests} requests\n{levels} baked levels · {size} bytes", localization.Args{
				"asset":    key,
				"bytes":    v.Bytes,
				"mip":      v.MipPages,
				"resident": v.Resident,
				"capacity": v.Capacity,
				"pending":  v.Pending,
				"updated":  v.Updated,
				"evicted":  v.Evicted,
				"dirty":    v.Dirty,
				"grid":     v.VirtualSide,
				"pool":     v.PhysicalSide,
				"tile":     v.TileSize,
				"border":   v.Border,
				"id":       v.FeedbackID,
				"requests": v.FeedbackRequests,
				"levels":   v.BakedLevels,
				"size":     v.BakedBytes,
			})
			detail += "\n" + atlasDetail(m, v.Format, v.AtlasBytes)
			if v.Adaptive {
				detail += "\n" + m.FormatLabel("editor.lightDetail.adaptive", "Adaptive · {regions} / {capacity} regions · {evictions} evicted", localization.Args{"regions": v.Regions, "capacity": v.RegionCapacity, "evictions": v.RegionEvictions})
			} else {
				detail += "\n" + m.Label("editor.lightDetail.dense", "Dense page table")
			}
			detail += "\n" + m.FormatLabel("editor.lightDetail.pageCount", "Pages · GPU {gpu} · CPU {cpu} · baked {baked}\nGPU total {total} · {batches} batches · {fallbacks} fallbacks", localization.Args{
				"gpu":       v.GPUPages,
				"cpu":       v.CPUPages,
				"baked":     v.BakedPages,
				"total":     v.GPULoaded,
				"batches":   v.GPUBatches,
				"fallbacks": v.GPUFallbacks,
			})
			detail += "\n" + m.FormatLabel("editor.lightDetail.direct", "GPU-only slots {slots} / {resident}\nDirect writes {writes} · {bytes} raw bytes", localization.Args{
				"slots":    v.DirectResident,
				"resident": v.Resident,
				"writes":   v.DirectPages,
				"bytes":    v.DirectBytes,
			})
			if v.GPUError != "" {
				detail += "\n" + v.GPUError
			}
			return detail
		}
	}
	return m.Label("editor.lightstatus.noCaches", "No active virtual texture caches")
}

func atlasDetail(m *localization.Messages, format string, bytes int) string {
	if format == "" {
		return m.Label("editor.lightDetail.atlas", "Atlas format unavailable")
	}
	return m.FormatLabel("editor.lightDetail.atlasBytes", "{format} atlas · {bytes} bytes", localization.Args{"format": strings.ToUpper(format), "bytes": bytes})
}

func (w *Workspace) updateVirtualTextures() {
	s := stats.Read(w.Host)
	w.el("vtSummary").InnerLabel().SetText(w.Host.Messages.Format("editor.lightstatus.summary", localization.Args{"streaming": len(s.Streaming), "runtime": len(s.Runtime), "size": fmt.Sprintf("%.2f", matrix.Float(s.Bytes)/(1024*1024))}))
	feedback := w.Host.Messages.Label("editor.lightstatus.noFeedback", "No SVT feedback")
	if s.Feedback {
		feedback = w.Host.Messages.Label("editor.lightstatus.feedback", "SVT feedback available")
	}
	w.el("vtFeedback").InnerLabel().SetText(feedback + " · " + w.Host.Messages.Label("editor.lightstatus.preferred", "Preferred") + " " + strings.ToUpper(s.PreferredFormat))
	var pools []string
	for _, format := range slices.Sorted(maps.Keys(s.AtlasBytes)) {
		pools = append(pools, fmt.Sprintf("%s %.2f MiB", strings.ToUpper(format), matrix.Float(s.AtlasBytes[format])/(1024*1024)))
	}
	if len(pools) == 0 {
		pools = append(pools, "0 MiB")
	}
	w.el("vtPools").InnerLabel().SetText(w.Host.Messages.Label("editor.lightstatus.atlas", "Atlas memory") + " · " + strings.Join(pools, " · "))
	selector := w.el("vtCache").UI.ToSelect()
	names := cacheChoices(s)
	if !slices.Equal(names, w.vtChoices) || w.vtChoices == nil {
		previous := selector.Value()
		selector.ClearOptions()
		if len(names) == 0 {
			selector.AddOption(lightingLabel(w.Host.Messages, "No active caches"), "")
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
	detail := cacheDetail(w.Host.Messages, s, selector.Value())

	w.el("vtDetail").InnerLabel().SetText(detail)
}
