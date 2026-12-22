package motiondoc

import (
	"errors"
	"fmt"
	"slices"
)

// A linked instance is a group in its parent's clock. Resolve IDs only in
// the compiled copy. The asset retains links, sparse overrides and local IDs.
type linkedGroup struct {
	group     map[string]any
	id, asset string
	overrides map[string]any
}

func (l *assetLoader) expand(data []byte, overrides map[string]any, prefix string) (Document, *Composition, error) {
	id := ""
	if len(l.stack) > 0 {
		id = l.stack[len(l.stack)-1]
	}
	cached := l.documents[id]
	l.bytes += max(len(data), cached.size)
	if len(l.stack) > maxDepth || l.bytes > 32<<20 {
		return nil, nil, errors.New("motion: linked compositions exceed depth or expanded source budget")
	}
	source := cached.doc
	if source == nil {
		var err error
		source, err = Decode(data)
		if err != nil {
			return nil, nil, err
		}
		if l.documents != nil {
			l.documents[id] = cachedSource{source, len(data)}
		}
	}
	if _, ok := source["version"]; !ok {
		return nil, nil, errors.New("expected a versioned .kmotion document")
	}
	d, meta, err := source.resolve(overrides)
	if err != nil {
		return nil, nil, err
	}
	if prefix != "" && d["script"] != nil {
		return nil, nil, errors.New("a linked composition cannot contain a frame script")
	}
	var links []linkedGroup
	var visit func(any) error
	visit = func(raw any) error {
		shapes, _ := raw.([]any)
		l.shapes += len(shapes)
		if l.shapes > maxShapes {
			return fmt.Errorf("motion: expanded composition exceeds %d shapes", maxShapes)
		}
		for _, v := range shapes {
			s, _ := v.(map[string]any)
			id, _ := s["id"].(string)
			s["id"] = prefix + id
			if s["type"] == "group" {
				if err := visit(s["children"]); err != nil {
					return err
				}
			}
			if s["type"] != "instance" {
				continue
			}
			asset, _ := s["asset"].(string)
			if !assetID(asset) {
				return fmt.Errorf("instance %q requires an asset ID", id)
			}
			params, ok := s["overrides"].(map[string]any)
			if _, set := s["overrides"]; set && !ok {
				return fmt.Errorf("instance %q overrides must be an object", id)
			}
			if _, set := s["children"]; set {
				return fmt.Errorf("instance %q cannot have children", id)
			}
			delete(s, "asset")
			delete(s, "overrides")
			s["type"], s["children"] = "group", []any{}
			links = append(links, linkedGroup{s, id, asset, params})
		}
		return nil
	}
	if err = visit(d["shapes"]); err != nil {
		return nil, nil, err
	}
	tracks, _ := d["tracks"].([]any)
	if prefix != "" {
		for _, v := range tracks {
			t := v.(map[string]any)
			t["target"] = prefix + t["target"].(string)
		}
	}
	for _, link := range links {
		if l.inspect {
			if !slices.Contains(l.motions, link.asset) {
				l.motions = append(l.motions, link.asset)
			}
			continue
		}
		if l.db == nil {
			return nil, nil, errors.New("motion: linked assets require a database")
		}
		if slices.Contains(l.stack, link.asset) {
			return nil, nil, fmt.Errorf("cyclic motion reference %q", link.asset)
		}
		var childData []byte
		if l.documents[link.asset].doc == nil {
			childData, err = l.db.Read(link.asset)
			if err != nil {
				return nil, nil, fmt.Errorf("instance %q: %w", link.id, err)
			}
		}
		l.stack = append(l.stack, link.asset)
		child, _, err := l.expand(childData, link.overrides, prefix+link.id+"/")
		l.stack = l.stack[:len(l.stack)-1]
		if err != nil {
			return nil, nil, fmt.Errorf("instance %q (%s): %w", link.id, link.asset, err)
		}
		children, _ := child["shapes"].([]any)
		if bg, ok := child["background"]; ok {
			children = append([]any{map[string]any{"type": "rect", "width": child["width"], "height": child["height"], "fill": bg, "order": -1000000}}, children...)
		}
		clip := []any{0, 0, child["width"], child["height"]}
		if _, ok := link.group["clip"]; ok {
			children = []any{map[string]any{"type": "group", "clip": clip, "children": children}}
		} else {
			link.group["clip"] = clip
		}
		link.group["children"] = children
		childTracks, _ := child["tracks"].([]any)
		if len(tracks)+len(childTracks) > maxTracks {
			return nil, nil, errors.New("motion: too many expanded tracks")
		}
		tracks = append(tracks, childTracks...)
	}
	if len(links) > 0 && len(tracks) > 0 {
		d["tracks"] = tracks
	}
	// resolve already scoped every track to its own document. Validate
	// child-only settings (including inferred event bounds) before the
	// parent takes just the linked artwork and tracks.
	if prefix != "" {
		if err := meta.build(d, l.image); err != nil {
			return nil, nil, err
		}
		meta.Canvas.Close()
	}
	return d, meta, nil
}
