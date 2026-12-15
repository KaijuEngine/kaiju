package automation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
)

// Review and merge operate on complete values. Keep generated binary payloads
// and nested source snapshots out of Lua's bounded result arena.
func materialChanges(changes []ms.Change) []ms.Change {
	summarize := func(value any) any {
		switch v := value.(type) {
		case materials.Parameter:
			if textures.IsEmbeddedBaked(v.Asset) {
				return Args{"id": v.ID, "type": v.Type, "label": v.Label, "embedded": true, "digest": ms.Digest([]byte(v.Asset))}
			}
		case ms.PaintMask:
			return maskSummary(v)
		case *ms.QualitySettings:
			if v != nil && len(v.Source) > 0 {
				return Args{"recipe": v.Recipe, "dependencies": v.Dependencies, "sourceDigest": ms.Digest(v.Source), "approved": v.Approved, "budgets": v.Budgets}
			}
		}
		return value
	}
	for i, c := range changes {
		changes[i].Before = summarize(c.Before)
		changes[i].After = summarize(c.After)
	}
	return changes
}

// A proposal remembers the version the author started with. Only paths
// changed by the proposal may be accepted. A more recent manual change to
// the same declaration requires a fresh proposal.
func materialReview(b *batch, name string, a Args) (any, error) {
	option := "paths"
	if name == "material.compare" {
		option = "against"
	}
	if err := materialOptions(name, a, "variation", "proposalRevision", option); err != nil {
		return nil, err
	}
	k, _ := a["variation"].(string)
	v, ok := b.studio.variants[k]
	if !ok {
		return nil, fmt.Errorf("unknown material variation %q", k)
	}
	if r := a["proposalRevision"]; r != nil && r != ms.Revision(v.State) {
		return nil, errors.New("material proposal changed")
	}
	d := b.material
	if name == "material.compare" {
		if a["against"] != nil {
			var err error
			d, err = b.resolveMaterial(Args{"variation": a["against"]})
			if err != nil {
				return nil, err
			}
		} else if d.State.Doc.Version == 0 {
			d.State = v.origin
		}
	} else if d.State.Doc.Version == 0 || d.ID != v.ID {
		return nil, errors.New("open the proposal's original material before accepting")
	}
	if err := materialRevision(a, d); err != nil {
		return nil, err
	}
	review := ms.Review(v.origin, d.State, v.State)
	if name == "material.compare" {
		return Args{"changes": materialChanges(review.Changes), "proposed": materialChanges(review.Proposed), "available": review.Available, "conflicts": review.Conflicts, "revision": ms.Revision(d.State), "proposalRevision": ms.Revision(v.State)}, nil
	}
	var paths []string
	if a["paths"] != nil {
		if err := materialDecode(a["paths"], &paths); err != nil {
			return nil, err
		}
	}
	next, err := review.Merge(d.State, v.State, paths, b.studio.locks[d.ID])
	if err != nil {
		return nil, err
	}
	b.material.State = next
	return Args{"revision": ms.Revision(next), "changes": materialChanges(ms.Compare(d.State, next))}, nil
}

func materialCommand(b *batch, name string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	s := &b.studio
	if name == "material.variation" || name == "material.discard" {
		if err := materialOptions(name, a, "name"); err != nil {
			return nil, err
		}
	}
	k, _ := a["name"].(string)
	if name == "material.discard" {
		v, ok := s.variants[k]
		if !ok {
			return nil, errors.New("unknown material variation")
		}
		if err := materialRevision(a, v); err != nil {
			return nil, err
		}
		b.publish = func() (any, error) { delete(s.variants, k); return Args{"discarded": k}, nil }
		return true, nil
	}
	var selector Args
	if name == "material.preview" && a["variation"] != nil {
		selector = Args{"variation": a["variation"]}
	}
	d, err := b.resolveMaterial(selector)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	switch name {
	case "material.lock", "material.unlock":
		return b.materialLocks(name, d, a)
	case "material.variation":
		if strings.TrimSpace(k) == "" || len(k) > 128 {
			return nil, errors.New("choose a material variation name of 1..128 bytes")
		}
		if _, ok := s.variants[k]; ok || len(s.variants) >= 8 {
			return nil, errors.New("discard a material variation first (8 unique names maximum)")
		}
		b.publish = func() (any, error) {
			if s.variants == nil {
				s.variants = map[string]materialDraft{}
			}
			s.variants[k] = d
			return Args{"variation": k, "revision": ms.Revision(d.State)}, nil
		}
		return true, nil
	}
	opts := Args{}
	for key, val := range a {
		switch key {
		case "variation", "revision":
			continue
		case "mesh":
			if v, _ := val.(string); v == "" {
				return nil, errors.New("expected mesh name or asset ID")
			}
		case "pose", "ground", "shadows":
		case "rig", "node", "scope", "compare", "exposure", "playing", "speed":
			if !b.live {
				return nil, fmt.Errorf("%s requires live Material Studio", key)
			}
		default:
			return nil, fmt.Errorf("unknown material preview option %q", key)
		}
		opts[key] = val
	}
	mesh, _ := opts["mesh"].(string)
	prior := s.study
	if mesh != "" && mesh != s.mesh {
		prior.Pose = nil
	}
	study, err := studioSettingsFor(opts, prior)
	if err != nil {
		return nil, err
	}
	if !b.live && study.Pose != nil {
		key := mesh
		if key == "" {
			key = s.mesh
		}
		frame := StudioFrame{Mesh: key}
		if err := configureStudioFrame(b.doc, &frame, opts, *s); err != nil {
			return nil, err
		}
	}
	if !b.live && mesh != "" {
		if _, err := studioMesh(b.doc, mesh); err != nil {
			return nil, err
		}
	}
	b.publish = func() (any, error) {
		if err := b.checkMaterialCommit(d); err != nil {
			return nil, err
		}
		if b.live {
			opts["origin"] = d.origin
			opts["displayRevision"] = d.displayRevision
			if d.audition != nil && d.auditionBase == ms.Revision(d.State) {
				if opts["node"] != nil || opts["compare"] == true {
					return nil, errors.New("audition requires a single material view")
				}
				opts["audition"] = d.audition
				opts["input"], opts["fraction"] = d.input, d.fraction
			}
			opts["state"], opts["revision"], opts["baseRevision"] = d.State, d.EditorRevision, d.BaseRevision
			opts["id"], opts["path"] = d.ID, d.Path
			return b.a.Invoke(b.ctx, "material.preview", opts)
		}
		s.study = study
		s.preview = d
		if mesh != "" {
			s.mesh = mesh
		}
		return Args{"target": "studio", "revision": ms.Revision(d.State)}, nil
	}
	return true, nil
}

func (b *batch) checkMaterialCommit(d materialDraft) error {
	locks := b.studio.locks[d.ID]
	// Even without session locks, an older variation can predate an
	// artist protection saved on disk. Re-read the authoritative source.
	if len(locks) == 0 && d.EditorRevision == "" && d.ID == "" {
		return nil
	}
	before := d.origin
	if d.EditorRevision != "" || d.ID == "" {
		current, _, err := b.currentMaterial()
		if err == nil && current.ID == d.ID {
			before = current.State
		}
		if d.EditorRevision != "" && (err != nil || current.ID != d.ID || ms.Revision(before) != d.EditorRevision) {
			return errors.New("Material Studio changed, reload material.current")
		}
	} else if d.ID != "" {
		state, _, _, err := b.doc.OpenStudio(d.ID)
		if err != nil {
			return err
		}
		before = state
	}
	return ms.CheckLocks(before, d.State, locks)
}

func (b *batch) materialLocks(name string, d materialDraft, a Args) (any, error) {
	keys := []string{"locks"}
	if name == "material.unlock" {
		keys = append(keys, "all")
	}
	if err := materialOptions(name, a, keys...); err != nil {
		return nil, err
	}
	current := b.studio.locks[d.ID]
	var next []ms.Lock
	if name == "material.unlock" && a["all"] == true {
		if a["locks"] != nil {
			return nil, errors.New("choose locks or all")
		}
	} else {
		var targets []ms.Lock
		if err := materialDecode(a["locks"], &targets); err != nil || len(targets) == 0 {
			return nil, errors.New("provide a nonempty locks array with kind and id")
		}
		next = slices.Clone(current)
		if name == "material.lock" {
			var err error
			next, err = ms.NormalizeLocks(d.State, append(next, targets...))
			if err != nil {
				return nil, err
			}
		} else {
			for _, t := range targets {
				i := slices.Index(next, t)
				if i < 0 {
					return nil, fmt.Errorf("unknown material lock %q", t.ID)
				}
				next = slices.Delete(next, i, i+1)
			}
		}
	}
	b.publish = func() (any, error) {
		if b.studio.locks == nil {
			b.studio.locks = map[string][]ms.Lock{}
		}
		if len(next) == 0 {
			delete(b.studio.locks, d.ID)
		} else {
			b.studio.locks[d.ID] = next
		}
		return Args{"locks": append([]ms.Lock{}, next...)}, nil
	}
	return true, nil
}
