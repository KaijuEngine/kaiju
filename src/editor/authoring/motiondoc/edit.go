package motiondoc

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	runtime "kaijuengine.com/engine/motion/motiondoc"
)

// An Edit addresses authored identities, never an evaluated pose or an array
// index. Parent is a group ID (empty for root). Before is a sibling ID.
type Edit struct {
	Op, ID, Parent, Before string
	Values                 map[string]any
	Unset                  []string
}

// Drafts are immutable. A transaction may be previewed and discarded without
// touching the previous revision. History retains only bounded source data.
type Draft struct {
	history [][]byte
	pos     int
}

func New(data []byte) (*Draft, error) {
	if _, _, err := runtime.References(data); err != nil {
		return nil, err
	}
	return &Draft{history: [][]byte{slices.Clone(data)}}, nil
}

func (d *Draft) Revision() string                  { return fmt.Sprintf("%x", sha256.Sum256(d.history[d.pos])) }
func (d *Draft) Source() (runtime.Document, error) { return runtime.Decode(d.history[d.pos]) }
func (d *Draft) Data() []byte                      { return slices.Clone(d.history[d.pos]) }
func (d *Draft) Undo() (*Draft, error)             { return d.step(-1) }
func (d *Draft) Redo() (*Draft, error)             { return d.step(1) }

// FreezeFrame prepares a single undoable conversion of procedural graphics.
func (d *Draft) FreezeFrame(ctx context.Context, t float64) ([]Edit, error) {
	doc, err := d.Source()
	if err != nil {
		return nil, err
	}
	shapes, err := doc.FreezeFrame(ctx, t)
	if err != nil {
		return nil, err
	}
	return []Edit{{Op: "document.update", Values: fields{"shapes": shapes}, Unset: []string{"script", "seed"}}}, nil
}
func (d *Draft) step(delta int) (*Draft, error) {
	pos := d.pos + delta
	if pos < 0 || pos >= len(d.history) {
		return nil, errors.New("motion: no more history")
	}
	return &Draft{d.history, pos}, nil
}

// Apply validates the final document, so a single edit can refer to an object
// added later in the same transaction. Project binding happens before publish.
func (d *Draft) Apply(revision string, edits []Edit) (*Draft, error) {
	if d.Revision() != revision {
		return nil, errors.New("motion: draft changed, inspect and retry")
	}
	doc, err := d.Preview(edits)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return d.Replace(revision, data)
}

// Preview applies a gesture to a private tree without serializing it or
// creating history. Compile before drawing. Commit through Apply on release.
func (d *Draft) Preview(edits []Edit) (runtime.Document, error) {
	if len(edits) == 0 || len(edits) > 1024 {
		return nil, errors.New("motion: expected 1..1024 edits")
	}
	doc, err := d.Source()
	if err != nil {
		return nil, err
	}
	for i, e := range edits {
		if err := apply(doc, e); err != nil {
			return nil, fmt.Errorf("edits[%d]: %w", i+1, err)
		}
	}
	return doc, nil
}

// Replace commits a reviewed source (including a multi-edit AI proposal) as
// one history step. Keep exact bytes so undo restores the original revision.
func (d *Draft) Replace(revision string, data []byte) (*Draft, error) {
	if revision != d.Revision() {
		return nil, errors.New("motion: draft changed, inspect and retry")
	}
	next, err := New(data)
	if err != nil {
		return nil, err
	}
	if next.Revision() == d.Revision() {
		return d, nil
	}
	start, size := d.pos+1, len(data)
	for start > 0 && d.pos+1-start < 64 {
		size += len(d.history[start-1])
		if size > 32<<20 {
			break
		}
		start--
	}
	next.history = append(slices.Clone(d.history[start:d.pos+1]), next.history[0])
	next.pos = len(next.history) - 1
	return next, nil
}

type fields = map[string]any

func locate(parent fields, key, id string) (fields, string, int) {
	list, _ := parent[key].([]any)
	for i, v := range list {
		item, _ := v.(fields)
		if item["id"] == id {
			return parent, key, i
		}
		if item["type"] == "group" {
			if p, k, j := locate(item, "children", id); j >= 0 {
				return p, k, j
			}
		}
	}
	return nil, "", -1
}

func update(obj fields, e Edit) error {
	if len(e.Values)+len(e.Unset) == 0 {
		return errors.New("empty edit")
	}
	if _, ok := e.Values["id"]; ok {
		return errors.New("identities cannot be changed")
	}
	for _, k := range e.Unset {
		if _, set := e.Values[k]; set || k == "id" {
			return fmt.Errorf("cannot unset %s", k)
		}
		delete(obj, k)
	}
	maps.Copy(obj, e.Values)
	return nil
}

func apply(doc runtime.Document, e Edit) error {
	kind, op, _ := strings.Cut(e.Op, ".")
	if op != "move" && op != "add" && (e.Parent != "" || e.Before != "") {
		return errors.New("placement requires add or move")
	}
	if e.Op == "document.update" && e.ID == "" {
		return update(doc, e)
	}
	if e.ID == "" {
		return errors.New("expected an ID")
	}
	if (op == "remove" || op == "move") && (len(e.Values) != 0 || len(e.Unset) != 0) {
		return fmt.Errorf("%s does not take fields", op)
	}
	if kind == "parameter" {
		params, _ := doc["parameters"].(fields)
		if params == nil {
			params = fields{}
			doc["parameters"] = params
		}
		if op == "set" && len(e.Unset) == 0 {
			params[e.ID] = e.Values
			return nil
		}
		if _, ok := params[e.ID]; ok && op == "remove" {
			delete(params, e.ID)
			return nil
		}
		return fmt.Errorf("invalid parameter edit %q", e.ID)
	}
	switch kind {
	case "shape", "track", "moment", "event":
	default:
		return fmt.Errorf("unknown edit %q", e.Op)
	}
	key := kind + "s"
	var obj fields
	parent, k, i := locate(doc, key, e.ID)
	if op == "add" {
		if i >= 0 || len(e.Unset) > 0 {
			return fmt.Errorf("cannot add %s %q", kind, e.ID)
		}
		obj = fields{"id": e.ID}
		if err := update(obj, e); err != nil {
			return err
		}
	} else {
		if i < 0 {
			return fmt.Errorf("missing %s %q", kind, e.ID)
		}
		list := parent[k].([]any)
		obj = list[i].(fields)
		switch op {
		case "update":
			return update(obj, e)
		case "move", "remove":
			parent[k] = slices.Delete(list, i, i+1)
			if op == "remove" {
				return nil
			}
		default:
			return fmt.Errorf("unknown edit %q", e.Op)
		}
	}
	dst := fields(doc)
	if e.Parent != "" {
		p, k, i := locate(doc, "shapes", e.Parent)
		if i < 0 || kind != "shape" {
			return fmt.Errorf("invalid destination %q", e.Parent)
		}
		dst = p[k].([]any)[i].(fields)
		if dst["type"] != "group" {
			return errors.New("parent must be a group")
		}
		key = "children"
	}
	items, _ := dst[key].([]any)
	index := len(items)
	if e.Before != "" {
		index = slices.IndexFunc(items, func(raw any) bool { v, _ := raw.(fields); return v["id"] == e.Before })
		if index < 0 {
			return fmt.Errorf("missing sibling %q", e.Before)
		}
	}
	dst[key] = slices.Insert(items, index, any(obj))
	return nil
}
