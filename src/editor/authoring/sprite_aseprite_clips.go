package authoring

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"

	v "kaijuengine.com/engine/systems/visual2d"
)

func asepriteClips(doc string, a *v.Artwork) ([]v.FrameClip, error) {
	if a == nil || a.Kind != "aseprite" {
		return nil, nil
	}
	tags := a.Tags
	if len(tags) == 0 {
		tags = []v.ArtworkTag{{Name: "All frames", To: len(a.Frames) - 1, Direction: "forward"}}
	}
	clips := make([]v.FrameClip, 0, len(tags))
	count := 0
	for _, t := range tags {
		if t.From < 0 || t.To < t.From || t.To >= len(a.Frames) {
			return nil, fmt.Errorf("invalid frame tag %q", t.Name)
		}
		count += t.To - t.From + 1
		if count > v.MaxSpriteRegions {
			return nil, fmt.Errorf("too many Aseprite clip frames")
		}
		repeat := 0
		if t.Repeat != "" {
			var err error
			repeat, err = strconv.Atoi(t.Repeat)
			if err != nil || repeat < 0 {
				return nil, fmt.Errorf("invalid tag repeat count %q", t.Repeat)
			}
		}
		c := v.FrameClip{ID: artID(doc, "tag:"+t.Name), Name: t.Name, FPS: 10, Loop: repeat != 1, Repeat: repeat, PingPong: t.Direction == "pingpong" || t.Direction == "pingpong_reverse"}
		if !c.Loop {
			c.Repeat = 0
		}
		for _, f := range a.Frames[t.From : t.To+1] {
			c.Frames = append(c.Frames, v.ClipFrame{Region: f.Region.ID, Duration: f.Duration, Hold: 1})
		}
		if t.Direction == "reverse" || t.Direction == "pingpong_reverse" {
			slices.Reverse(c.Frames)
		}
		clips = append(clips, c)
	}
	return clips, nil
}

func (p *artworkImport) mergeAsepriteClips() error {
	p.next.ClipsImported = true
	old, err := asepriteClips(p.Document.ContentID, p.baseline)
	if err != nil {
		return err
	}
	next, err := asepriteClips(p.Document.ContentID, p.next)
	if err != nil {
		return err
	}
	previous := map[string]v.FrameClip{}
	for _, clip := range old {
		previous[clip.ID] = clip
	}
	positions := map[string]int{}
	for i, c := range p.Document.Clips {
		positions[c.ID] = i
	}
	for _, clip := range next {
		original, matched := previous[clip.ID]
		idx, present := positions[clip.ID]
		if !present {
			if !matched || !p.baseline.ClipsImported {
				p.Document.Clips = append(p.Document.Clips, clip)
				p.change("Add", clip.Name, clip.ID, nil, "clip")
			}
			continue
		}
		manual := p.Document.Clips[idx]
		if reflect.DeepEqual(original, manual) {
			p.Document.Clips[idx] = clip
			continue
		}
		// Keep the user's clip, including reordered or repeated regions. Refresh
		// only frame durations that still agree with the previous export.
		timing := map[string]int{}
		for _, f := range original.Frames {
			timing[f.Region] = f.Duration
		}
		updates := map[string]int{}
		for _, f := range clip.Frames {
			updates[f.Region] = f.Duration
		}
		for j, f := range manual.Frames {
			if oldDuration, ok := timing[f.Region]; ok && oldDuration == f.Duration && updates[f.Region] > 0 {
				manual.Frames[j].Duration = updates[f.Region]
			}
		}
		p.change("Keep", manual.Name, manual.ID, []string{"clip edits"})
	}
	return nil
}
