package authoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func (p *artworkImport) images(names []string) error {
	if len(names) > v.MaxSpriteRegions {
		return errors.New("too many input images")
	}
	seen := map[string]bool{}
	for i, name := range names {
		cc, err := p.cache.Resolve(name)
		if err != nil {
			return err
		}
		if seen[cc.Id()] {
			return fmt.Errorf("duplicate image %q", name)
		}
		seen[cc.Id()] = true
		data, size, err := p.cache.SpriteTexture(p.files, cc.Id())
		if err != nil {
			return err
		}
		if i == 0 {
			p.canvas(cc.Id(), size)
		}
		label := strings.TrimSuffix(path.Base(cc.Path), path.Ext(cc.Path))
		p.layer(cc.Id(), label, cc.Id(), artDigest(data), size, matrix.Vec2{}, true, 1)
	}
	raw, _ := json.Marshal(p.next.Layers)
	p.next.Digest = artDigest(raw)
	return nil
}

func (p *artworkImport) canvas(texture string, size matrix.Vec2i) {
	p.size = size
	p.Document.Texture = texture
	p.next.Canvas = size
	p.next.Frames = []v.ArtworkFrame{{Key: "canvas", Region: v.Region{Name: "Canvas", Frame: v.Frame{Source: matrix.Vec4i{0, 0, size[0], size[1]}, Size: size, Pivot: matrix.Vec2FromArray(size).Scale(.5)}}}}
}

func (p *artworkImport) layer(key, name, texture, digest string, size matrix.Vec2i, origin matrix.Vec2, visible bool, opacity matrix.Float) {
	center := matrix.Vec2FromArray(size).Scale(.5)
	layer := v.SpriteLayer{Name: name, Texture: texture, Pivot: center, Offset: origin.Add(center), Tint: matrix.ColorWhite(), Visible: visible, Opacity: opacity, Order: int32(len(p.next.Layers))}
	p.next.Layers = append(p.next.Layers, v.ArtworkLayer{Key: key, Layer: layer, Digest: digest})
}

func keep[T comparable](target *T, manual, previous T, name string, overrides *[]string) {
	if manual != previous {
		*target = manual
		*overrides = append(*overrides, name)
	}
}

func layerOverrides(next *v.SpriteLayer, cur, old v.SpriteLayer) []string {
	var fields []string
	keep(&next.Name, cur.Name, old.Name, "name", &fields)
	if cur.Texture != old.Texture || cur.Region != old.Region {
		next.Texture, next.Region = cur.Texture, cur.Region
		fields = append(fields, "source")
	}
	keep(&next.Pivot, cur.Pivot, old.Pivot, "pivot", &fields)
	keep(&next.Offset, cur.Offset, old.Offset, "offset", &fields)
	keep(&next.Visible, cur.Visible, old.Visible, "visibility", &fields)
	keep(&next.Order, cur.Order, old.Order, "order", &fields)
	keep(&next.Tint, cur.Tint, old.Tint, "tint", &fields)
	keep(&next.Opacity, cur.Opacity, old.Opacity, "opacity", &fields)
	return fields
}

func regionOverrides(next *v.Region, cur, old v.Region) []string {
	var fields []string
	keep(&next.Name, cur.Name, old.Name, "name", &fields)
	keep(&next.Source, cur.Source, old.Source, "source", &fields)
	keep(&next.Trim, cur.Trim, old.Trim, "trim", &fields)
	keep(&next.Size, cur.Size, old.Size, "size", &fields)
	keep(&next.Pivot, cur.Pivot, old.Pivot, "pivot", &fields)
	keep(&next.Packed, cur.Packed, old.Packed, "packed", &fields)
	if !reflect.DeepEqual(cur.Borders, old.Borders) {
		next.Borders = cur.Borders
		fields = append(fields, "borders")
	}
	return fields
}

func (p *artworkImport) change(action, name, id string, overrides []string, fields ...string) {
	if action == "" && len(fields) > 0 {
		action = "Update"
	}
	if action == "" && len(overrides) > 0 {
		action = "Keep"
	}
	if action != "" {
		p.Changes = append(p.Changes, ArtworkChange{Action: action, Name: name, ID: id, Fields: fields, Overrides: overrides})
	}
}

// The last source snapshot is the common ancestor. Match by the source key
// first, then resolve the user's edited record by its persistent local ID.
func (p *artworkImport) merge() error {
	oldLayers := map[string]v.ArtworkLayer{}
	oldFrames := map[string]v.ArtworkFrame{}
	for _, entry := range p.baseline.Layers {
		oldLayers[entry.Key] = entry
	}
	for _, entry := range p.baseline.Frames {
		oldFrames[entry.Key] = entry
	}
	doc := &p.Document
	layers := map[string]int{}
	for i, l := range doc.Layers {
		layers[l.ID] = i
	}
	for i := range p.next.Layers {
		item := &p.next.Layers[i]
		old, existed := oldLayers[item.Key]
		delete(oldLayers, item.Key)
		if existed {
			item.Layer.ID = old.Layer.ID
		} else {
			item.Layer.ID = artID(doc.ContentID, "layer:"+item.Key)
		}
		layer := item.Layer
		index, present := layers[layer.ID]
		if !present {
			if existed {
				p.change("Keep deletion", old.Layer.Name, layer.ID, nil)
				continue
			}
			p.change("Add", layer.Name, layer.ID, nil)
			doc.Layers = append(doc.Layers, layer)
			continue
		}
		if !existed {
			// An earlier import retained this now-returning source as a manual layer.
			p.change("Keep", doc.Layers[index].Name, layer.ID, []string{"detached layer"})
			continue
		}
		overrides := layerOverrides(&layer, doc.Layers[index], old.Layer)
		before := old.Layer
		delta := layerOverrides(&before, item.Layer, old.Layer)
		if old.Digest != item.Digest {
			delta = append(delta, "pixels")
		}
		p.change("", layer.Name, layer.ID, overrides, delta...)
		doc.Layers[index] = layer
	}
	for _, old := range p.baseline.Layers {
		if _, removed := oldLayers[old.Key]; !removed {
			continue
		}
		if idx, ok := layers[old.Layer.ID]; ok {
			l := &doc.Layers[idx]
			if l.Visible == old.Layer.Visible {
				l.Visible = false
			}
			p.change("Detach", l.Name, l.ID, []string{"layer and references"})
			p.Warnings = append(p.Warnings, "Source removed "+old.Layer.Name+". Retained the layer for existing variations and Stage references.")
		}
	}
	current := map[string]v.Region{}
	for _, r := range doc.Regions {
		current[r.ID] = r
	}
	next := make([]v.Region, 0, len(p.next.Frames))
	for i := range p.next.Frames {
		item := &p.next.Frames[i]
		old, existed := oldFrames[item.Key]
		delete(oldFrames, item.Key)
		if existed {
			item.Region.ID = old.Region.ID
		} else {
			item.Region.ID = artID(doc.ContentID, "region:"+item.Key)
		}
		region := item.Region
		cur, present := current[region.ID]
		delete(current, region.ID)
		if !present && existed {
			return fmt.Errorf("source region %q was deleted manually, restore it or choose a new destination", region.Name)
		}
		if present {
			if !existed {
				return fmt.Errorf("source frame %q collides with a manual region", region.Name)
			}
			overrides := regionOverrides(&region, cur, old.Region)
			before := old.Region
			delta := regionOverrides(&before, item.Region, old.Region)
			if old.Duration != item.Duration {
				delta = append(delta, fmt.Sprintf("%d → %d ms", old.Duration, item.Duration))
			}
			p.change("", region.Name, region.ID, overrides, delta...)
		} else {
			p.change("Add", region.Name, region.ID, nil)
		}
		next = append(next, region)
	}
	for _, old := range p.baseline.Frames {
		if _, removed := oldFrames[old.Key]; !removed {
			continue
		}
		if r, ok := current[old.Region.ID]; ok {
			p.change("Detach", r.Name, r.ID, []string{"region and references"})
			p.Warnings = append(p.Warnings, "Source removed "+r.Name+". Retained the last region. Check its pixels before applying.")
		}
	}
	for _, r := range doc.Regions {
		if _, exists := current[r.ID]; exists {
			next = append(next, r)
		}
	}
	for _, change := range tileChanges(*doc, next) {
		p.change("Review", change.Name, change.ID, nil, "tile source changed")
	}
	if len(oldFrames) > 0 {
		detached := map[string]bool{}
		for _, f := range oldFrames {
			detached[f.Region.ID] = true
		}
		for _, t := range doc.Tiles {
			if detached[t.Region] {
				p.change("Review", t.Name, t.ID, nil, "tile region detached")
			}
		}
	}
	doc.Regions = next
	if p.next.Kind == "aseprite" {
		if err := p.mergeAsepriteClips(); err != nil {
			return err
		}
	}
	if !slices.Equal(p.next.Tags, p.baseline.Tags) {
		p.change("Update", "Aseprite tags", "", nil)
	}
	if len(p.Changes) == 0 && p.next.Digest != p.baseline.Digest {
		p.change("Update", "source pixels or metadata", "", nil)
	}
	if len(p.next.Frames) == 0 {
		return errors.New("artwork has no frames")
	}
	return nil
}
