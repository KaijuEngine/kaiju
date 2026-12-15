package authoring

import (
	"errors"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/kui"
)

// expandLayers is shared by the headless and live adapters. Resolve against
// the preceding edit's result, and charge the ordinary edit budget for every
// generated move or insertion.
func (e StudioEdit) expandLayers(source string) ([]StudioEdit, error) {
	if e.Op != "duplicate" && e.Op != "group" {
		return []StudioEdit{e}, nil
	}
	if len(e.Keys) == 0 || len(e.Keys) > 128 {
		return nil, errors.New("expected 1 to 128 layer keys")
	}
	tree, err := kui.Parse(source)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, n := range tree.Nodes {
		known[n.Key] = true
	}
	for _, k := range e.Keys {
		if !known[k] {
			return nil, fmt.Errorf("unknown or repeated layer key %q", k)
		}
		delete(known, k)
	}
	if e.Op == "duplicate" {
		edits, _, err := DuplicateLayers(source, e.Keys)
		return edits, err
	}
	edits, _, err := GroupLayers(tree, e.Keys, e.Value)
	return edits, err
}

// StudioSelection returns top-level selected subtrees in source order. Never
// apply a destructive edit twice to a child selected with its ancestor.
func StudioSelection(tree *kui.Document, keys []string) []*kui.Element {
	selected := map[string]bool{}
	for _, k := range keys {
		selected[k] = true
	}
	var out []*kui.Element
	for _, n := range tree.Nodes {
		if selected[n.Key] && (len(out) == 0 || out[len(out)-1].End <= n.Start) {
			out = append(out, n)
		}
	}
	return out
}

func freeLayerName(used map[string]bool, base string) string {
	key := base
	for i := 2; used[key]; i++ {
		key = base + strconv.Itoa(i)
	}
	used[key] = true
	return key
}

func StudioKey(tree *kui.Document, base string) string {
	used := map[string]bool{}
	for _, n := range tree.Nodes {
		used[n.Key] = true
	}
	return freeLayerName(used, base)
}

// DuplicateLayers prepares one patch. Only edit actual opening-tag spans
// (including self-closing tags), preserving comments and binding expressions.
func DuplicateLayers(source string, keys []string) ([]StudioEdit, []string, error) {
	d, err := kui.Parse(source)
	if err != nil {
		return nil, nil, err
	}
	roots := StudioSelection(d, keys)
	if len(roots) == 0 || roots[0].Parent == "" {
		return nil, nil, errors.New("select layers below the screen root")
	}
	used, ids := map[string]bool{}, map[string]bool{}
	for _, n := range d.Nodes {
		used[n.Key], ids[n.Attrs["id"]] = true, true
	}
	copies, remap := map[string]string{}, map[string]string{}
	for _, root := range roots {
		for _, n := range d.Nodes {
			if n.Start >= root.Start && n.End <= root.End {
				copies[n.Key] = freeLayerName(used, n.Key)
				if id := n.Attrs["id"]; id != "" {
					remap[id] = freeLayerName(ids, id)
				}
			}
		}
	}
	var edits []StudioEdit
	local := map[string]string{}
	var selected []string
	for _, root := range roots {
		fragment := strings.Builder{}
		offset := root.Start
		edit := StudioEdit{Op: "insert", Parent: root.Parent}
		for _, n := range d.Nodes {
			if n.Start < root.Start {
				continue
			}
			if n.Start >= root.End {
				if n.Parent == root.Parent {
					edit.Before = n.Key
				}
				break
			}
			tag := source[n.Start:n.Inner]
			for _, m := range slices.Backward(studioAttr.FindAllStringSubmatchIndex(tag, -1)) {
				name := strings.ToLower(tag[m[2]:m[3]])
				var value string
				switch name {
				case "key":
					value = copies[n.Key]
				case "class":
					// Shared styles stay linked. A generated local rule is private
					// to its authored key, including its state and width variants.
					classes := strings.Fields(n.Attrs[name])
					for i, class := range classes {
						suffix, ok := strings.CutPrefix(class, "ui-"+n.Key+"-")
						if ok && localSuffix.MatchString(suffix) {
							classes[i] = freshLocalClass(source, copies[n.Key], suffix)
							local["."+class] = "." + classes[i]
							value = strings.Join(classes, " ")
						}
					}
				case "id", "for", "commandfor", "list", "form":
					value = remap[n.Attrs[name]]
				case "href":
					if target := remap[strings.TrimPrefix(n.Attrs[name], "#")]; target != "" {
						value = "#" + target
					}
				}
				if value != "" && m[4] >= 0 {
					tag = tag[:m[4]] + `"` + html.EscapeString(value) + `"` + tag[m[5]:]
				}
			}
			fragment.WriteString(source[offset:n.Start])
			fragment.WriteString(tag)
			offset = n.Inner
		}
		fragment.WriteString(source[offset:root.End])
		edit.Value = fragment.String()
		edits = append(edits, edit)
		selected = append(selected, copies[root.Key])
	}
	if len(local) > 0 {
		// Clone immediately after the original so @media conditions,
		// stylesheet order and all author formatting survive the copy.
		var styles strings.Builder
		offset := 0
		for _, rule := range DesignRules(source, d) {
			base, _, _ := strings.Cut(rule.Selector, ":")
			clone := local[base]
			if rule.Timeline != "" || clone == "" {
				continue
			}
			styles.WriteString(source[offset : rule.end+1])
			styles.WriteString("\n" + clone + rule.Selector[len(base):] + " {")
			styles.WriteString(source[rule.start : rule.end+1])
			offset = rule.end + 1
		}
		if offset > 0 {
			styles.WriteString(source[offset:])
			edits = append([]StudioEdit{{Op: "replace", Value: styles.String()}}, edits...)
		}
	}
	return edits, selected, nil
}

// GroupLayers restricts grouping to contiguous siblings. Otherwise the
// operation would implicitly reorder unselected elements.
func GroupLayers(tree *kui.Document, keys []string, layout string) ([]StudioEdit, string, error) {
	roots := StudioSelection(tree, keys)
	if len(roots) == 0 || roots[0].Parent == "" {
		return nil, "", errors.New("select layers below the screen root")
	}
	parent := roots[0].Parent
	for _, n := range tree.Nodes {
		if n.Start >= roots[0].Start && n.End <= roots[len(roots)-1].End && n.Parent == parent && !slices.Contains(roots, n) {
			return nil, "", errors.New("select adjacent layers to group")
		}
	}
	key := StudioKey(tree, "group")
	style := "display: flex; gap: 12px; flex-direction: column"
	switch layout {
	case "Row":
		style = "display: flex; gap: 12px; flex-direction: row"
	case "Grid":
		style = "display: grid; gap: 12px; grid-template-columns: 1fr 1fr"
	case "Column":
	default:
		return nil, "", fmt.Errorf("unknown group layout %q", layout)
	}
	edits := []StudioEdit{{Op: "insert", Parent: parent, Before: roots[0].Key, Value: `<div key="` + key + `" style="` + style + `"></div>`}}
	for _, n := range roots {
		if n.Parent != parent {
			return nil, "", errors.New("grouping requires siblings")
		}
		edits = append(edits, StudioEdit{Op: "move", Key: n.Key, Parent: key})
	}
	return edits, key, nil
}
