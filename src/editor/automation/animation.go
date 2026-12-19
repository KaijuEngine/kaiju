package automation

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

// A script edits a clone. Only an explicit publication can update the
// workspace. The workspace revision guards against a concurrent artist edit;
// the model revision identifies a particular document inside the script.
type animationDraft struct {
	target                           string
	point                            matrix.Vec3
	pathVisible, ghosts              bool
	asset                            authoring.AnimationAsset
	editorRevision, owner            string
	links                            map[string]string
	time                             float64
	isolated, playing, autoKey, loop bool
}

func (a animationDraft) info(doc *Document) Args {
	m := a.asset.Model
	// Draft edits, undo and preview overrides can each change this list.
	// A stale Stage owner must not make the draft itself unreadable.
	links, _ := doc.AnimationAnalysisLinks(a.owner, a.links)
	_, missing := m.MissingTargets(links)
	states := make([]animationdoc.State, len(m.Clip().Tracks))
	for i := range states {
		states[i] = m.State(i)
	}
	return Args{"missingTargets": missing, "target": a.target, "point": a.point, "pathVisible": a.pathVisible, "ghosts": a.ghosts, "clip": m.Clip(), "states": states, "revision": m.Revision(), "dirty": m.Dirty(), "canUndo": m.CanUndo(), "canRedo": m.CanRedo(),
		"id": a.asset.ID, "path": a.asset.Path, "owner": a.owner, "links": a.links, "time": a.time, "isolated": a.isolated, "playing": a.playing, "autoKey": a.autoKey, "loop": a.loop}
}

func (w *workspace) currentAnimation(ctx context.Context) (animationDraft, error) {
	if !w.live {
		a := w.animationPreview
		if a.asset.Model == nil {
			return a, errors.New("no animation preview, use animation.new or animation.open followed by animation.preview")
		}
		a.asset.Model = a.asset.Model.Clone()
		return a, nil
	}
	var a animationDraft
	v, err := w.a.Invoke(ctx, "animation.current", nil)
	if err != nil {
		return a, err
	}
	info, _ := v.(Args)
	a.asset, _ = info["asset"].(authoring.AnimationAsset)
	a.editorRevision, _ = info["revision"].(string)
	if a.asset.Model == nil || a.editorRevision == "" {
		return a, errors.New("missing live animation document or revision")
	}
	a.asset.Model = a.asset.Model.Clone()
	a.owner, _ = info["owner"].(string)
	a.links, _ = info["links"].(map[string]string)
	a.links = maps.Clone(a.links)
	delete(a.links, "") // Self is always implicit in automation requests.
	a.time, _ = info["time"].(float64)
	a.isolated, _ = info["isolated"].(bool)
	a.playing, _ = info["playing"].(bool)
	a.autoKey, _ = info["autoKey"].(bool)
	a.target, _ = info["target"].(string)
	a.point, _ = info["point"].(matrix.Vec3)
	a.pathVisible, _ = info["pathVisible"].(bool)
	a.ghosts, _ = info["ghosts"].(bool)
	a.loop, _ = info["loop"].(bool)
	return a, nil
}

// Accept only the fields advertised for the selected operation. Lua numbers
// and inspection parameters then take the same typed JSON decoding path.
type animationRequest struct {
	AllowPartial                          bool
	Adjacent                              string
	Track                                 *int
	Target                                *string
	Point                                 *matrix.Vec3
	PathVisible, Ghosts                   *bool
	Variation                             string
	CandidateRevision                     string
	Shared                                bool
	Samples                               int
	Tracks                                []int
	Checks                                []animation.Check
	ID, Path, Owner, Name, Revision, Mode string
	Links                                 map[string]string
	Time, From, To                        *float64
	Frame                                 *int
	Isolated, Playing, AutoKey, Loop      *bool
	Start                                 bool
}

func animationOptions(name string, a Args) (animationRequest, error) {
	var r animationRequest
	fields := animationClasses[animationSignatures[name].options]
	for k, v := range a {
		if v == nil || !slices.ContainsFunc(fields, func(f luaField) bool { return f.Name == k }) {
			return r, fmt.Errorf("unexpected or null %s option %q", name, k)
		}
	}
	for _, f := range fields {
		value, ok := a[f.Name]
		if !f.Optional && !ok || ok && f.Type == "string" && value == "" {
			return r, fmt.Errorf("%s requires a nonempty %s", name, f.Name)
		}
	}
	if name == "animation.new" {
		// Decode the clip through animation.Decode. Its tracks contain channels,
		// whereas animation.accept's tracks are indices.
		a = maps.Clone(a)
		delete(a, "tracks")
	}
	data, err := json.Marshal(a)
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	if err != nil {
		return r, err
	}
	if point, ok := a["point"]; ok {
		v, ok := point.([]any)
		if !ok || len(v) != 3 {
			return r, errors.New("point needs three coordinates")
		}
	}
	return r, r.checkLinks()
}

func (r animationRequest) checkLinks() error {
	for slot, id := range r.Links {
		if animation.NormalizeTarget(slot) == "" || id == "" {
			return errors.New("animation links require explicit entity IDs and slots other than self")
		}
	}
	return nil
}

// A script may publish a work in progress with unresolved named roles.
// Validate supplied links even when other roles are missing. Rendering and
// Stage assignment have separate, strict binding checks.
func (b *batch) checkPreviewBindings(a *animationDraft, allowPartial bool) error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	links, err := b.doc.AnimationAnalysisLinks(a.owner, a.links)
	if err != nil {
		return err
	}
	missing, all := a.asset.Model.MissingTargets(links)
	if !allowPartial && a.owner != "" && len(missing) != 0 {
		return fmt.Errorf("unbound target %q, supply links or set allowPartial=true", missing[0])
	}
	b.animationMissing = all
	return nil
}

// Report the live preferences from the first draft read. Never inherit the
// editor revision, which would allow a new clip to overwrite a dirty one.
func (b *batch) beginAnimation(asset authoring.AnimationAsset, owner string) Args {
	d := animationDraft{asset: asset, owner: owner, loop: true, autoKey: b.live}
	if b.live {
		if current, err := b.currentAnimation(b.ctx); err == nil {
			d.autoKey, d.loop, d.isolated = current.autoKey, current.loop, current.isolated
			if owner == "" {
				d.owner = current.owner
			} else if links, err := b.doc.AnimationLinks(owner); err == nil {
				d.owner = links[""]
			}
			if d.owner == current.owner {
				d.links = current.links
			}
		}
	}
	b.animation = d
	return d.info(b.doc)
}

// Resolve aliases before comparing owners so recapturing the same entity by
// name preserves its temporary bindings. A different owner starts unlinked.
func (a *animationDraft) setPreview(d *Document, r animationRequest) error {
	owner := a.owner
	if r.Owner != "" {
		owner = r.Owner
	}
	if owner != "" {
		links, err := d.AnimationLinks(owner)
		if err != nil {
			return err
		}
		if a.owner != links[""] && a.owner != owner {
			a.links = nil
		}
		a.owner = links[""]
	}
	if r.Links != nil {
		a.links = r.Links
	}
	if len(a.links) > 0 && a.owner == "" {
		return errors.New("temporary links require a preview owner")
	}
	if r.Isolated != nil {
		a.isolated = *r.Isolated
	}
	t, err := r.seconds(a.asset.Model, a.time)
	if err != nil {
		return err
	}
	if r.Adjacent != "" {
		if r.Frame != nil || r.Time != nil || r.Playing != nil && *r.Playing {
			return errors.New("adjacent seeks from the paused playhead, omit time, frame and playing")
		}
		if r.Adjacent != "previous" && r.Adjacent != "next" {
			return errors.New("adjacent requires previous or next")
		}
		track := -1
		if r.Track != nil {
			track = *r.Track
			if track < 0 || track >= len(a.asset.Model.Clip().Tracks) {
				return fmt.Errorf("unknown track %d", track)
			}
		}
		t, _ = a.asset.Model.AdjacentKey(t, track, r.Adjacent == "next")
	} else if r.Track != nil {
		return errors.New("track requires adjacent")
	}
	a.time = t
	return nil
}

func (r animationRequest) seconds(m *animationdoc.Document, current float64) (float64, error) {
	t := current
	if r.Time != nil {
		t = *r.Time
	}
	if r.Frame != nil {
		if r.Time != nil {
			return 0, errors.New("choose time in seconds or frame")
		}
		t = float64(*r.Frame) / m.Clip().FPS
	}
	if !(t >= 0 && t <= m.Clip().Duration) {
		return 0, errors.New("time must be inside the animation")
	}
	return t, nil
}

func animationCall(b *batch, name string, a Args) (any, error) {
	r, err := animationOptions(name, a)
	if err != nil {
		return nil, err
	}
	switch name {
	case "animation.current":
		if r.Variation != "" {
			if r.ID != "" || r.Path != "" {
				return nil, errors.New("choose variation or asset")
			}
			m, err := b.openAnimationVariant(r, nil)
			if err != nil {
				return nil, err
			}
			return (animationDraft{asset: authoring.AnimationAsset{Model: m}}).info(b.doc), nil
		}
	case "animation.targets":
		return b.doc.AnimationTargets(b.ctx, r.Owner)
	case "animation.assign":
		if err := b.doc.AssignAnimation(r.Owner, r.ID, r.Name, r.Links); err != nil {
			return nil, err
		}
		return Args{"owner": r.Owner, "id": r.ID, "name": r.Name}, nil
	case "animation.new":
		source := maps.Clone(a)
		delete(source, "owner")
		data, err := json.Marshal(source)
		if err != nil {
			return nil, err
		}
		plan, err := animation.Decode(data)
		if err != nil {
			return nil, err
		}
		m, err := animationdoc.NewDraft(plan.Clip())
		if err != nil {
			return nil, err
		}
		return b.beginAnimation(authoring.AnimationAsset{Model: m}, r.Owner), nil
	case "animation.open":
		if r.Variation != "" {
			if r.Path != "" || r.ID != "" {
				return nil, errors.New("choose variation or asset")
			}
			m, err := b.openAnimationVariant(r, nil)
			if err != nil {
				return nil, err
			}
			return b.beginAnimation(authoring.AnimationAsset{Model: m}, r.Owner), nil
		}
		asset, err := b.doc.OpenAnimation(r.Path, r.ID)
		if err != nil {
			return nil, err
		}
		return b.beginAnimation(asset, r.Owner), nil
	}
	d := &b.animation
	if r.ID != "" || r.Path != "" && name != "animation.save" {
		asset, err := b.doc.OpenAnimation(r.Path, r.ID)
		if err != nil {
			return nil, err
		}
		d = &animationDraft{asset: asset, loop: true}
	} else if d.asset.Model == nil {
		*d, err = b.currentAnimation(b.ctx)
		if err != nil {
			return nil, err
		}
	}
	m := d.asset.Model
	if r.Variation != "" && name != "animation.accept" && name != "animation.compare" {
		if r.ID != "" || r.Path != "" {
			return nil, errors.New("choose variation or asset")
		}
		candidate, err := b.openAnimationVariant(r, m)
		if err != nil {
			return nil, err
		}
		copy := *d
		copy.asset = authoring.AnimationAsset{Model: candidate}
		d, m = &copy, candidate
	}
	if r.Revision != "" && r.Revision != m.Revision() {
		return nil, errors.New("animation revision changed, inspect it again")
	}
	switch name {
	case "animation.copy", "animation.cut":
		if r.From == nil || r.To == nil {
			return nil, errors.New("key selection requires from and to")
		}
		collect := m.CopyKeys
		if name == "animation.cut" {
			collect = m.CutKeys
		}
		keys, err := collect(r.Tracks, *r.From, *r.To)
		if err != nil {
			return nil, err
		}
		if name == "animation.cut" {
			d.playing = false
		}
		return Args{"clipboard": keys, "revision": m.Revision(), "count": keys.Count(), "span": keys.Span()}, nil
	case "animation.paste":
		at, err := r.seconds(m, d.time)
		if err != nil {
			return nil, err
		}
		// Clipboard data can cross VM boundaries. Validate incoming channels
		// with the same strict decoder used when importing a clip.
		raw, ok := a["clipboard"].(Args)
		if !ok || len(raw) != 1 || raw["tracks"] == nil {
			return nil, errors.New("supply clipboard.tracks from animation.copy or animation.cut")
		}
		data, err := json.Marshal(Args{"name": "clipboard", "duration": animation.MaxDuration, "tracks": raw["tracks"]})
		if err != nil {
			return nil, err
		}
		src, err := animation.Decode(data)
		if err != nil {
			return nil, err
		}
		if _, err := m.PasteKeys(animationdoc.Clipboard{Tracks: src.Clip().Tracks}, at); err != nil {
			return nil, err
		}
		d.time, d.playing = at, false
		return d.info(b.doc), nil
	case "animation.variations":
		return Args{"private": b.animationVariants.Names(), "shared": m.Variants.Names(), "revision": m.Revision()}, nil
	case "animation.analyze", "animation.path", "animation.check", "animation.compare":
		return b.analyzeAnimation(name, d, r)
	case "animation.accept":
		candidate, err := b.openAnimationVariant(r, m)
		if err != nil {
			return nil, err
		}
		if r.CandidateRevision != "" && candidate.Revision() != r.CandidateRevision {
			return nil, errors.New("animation variation changed, compare it again")
		}
		if err = m.Accept(candidate, r.Tracks); err != nil {
			return nil, err
		}
		d.time = min(d.time, m.Clip().Duration)
		return d.info(b.doc), nil
	case "animation.current":
		return d.info(b.doc), nil
	case "animation.evaluate":
		t, err := r.seconds(m, d.time)
		if err != nil {
			return nil, err
		}
		values := make([]Args, len(m.Clip().Tracks))
		for i, tr := range m.Clip().Tracks {
			values[i] = Args{"track": i, "target": tr.Target, "component": tr.Component, "property": tr.Property, "axis": tr.Axis, "mode": tr.Mode, "value": m.Plan().Sample(i, t), "enabled": m.Enabled(i)}
		}
		return Args{"time": t, "frame": t * m.Clip().FPS, "values": values, "revision": m.Revision()}, nil
	case "animation.trace":
		return traceAnimation(m, r)
	case "animation.patch":
		ops, err := animationEdits(a["operations"])
		if err != nil {
			return nil, err
		}
		if err := m.Apply(ops...); err != nil {
			return nil, err
		}
		d.time = min(d.time, m.Clip().Duration)
		return d.info(b.doc), nil
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	switch name {
	case "animation.variation", "animation.discard", "animation.share":
		if name == "animation.variation" && r.Shared {
			return nil, errors.New("use animation.share to share a private variation")
		}
		if name == "animation.share" || (name == "animation.discard" && r.Shared) {
			current, err := b.currentAnimation(b.ctx)
			if err != nil {
				return nil, err
			}
			if current.asset.Model.Revision() != m.Revision() {
				return nil, errors.New("use the current workspace revision to change shared variations")
			}
			*d = current
			m = d.asset.Model
			if name == "animation.share" {
				v, err := b.animationVariants.Open(r.Name)
				if err != nil {
					return nil, err
				}
				if err = m.Variants.Keep(r.Name, v); err != nil {
					return nil, err
				}
			} else if err = m.Variants.Discard(r.Name); err != nil {
				return nil, err
			}
			if b.live {
				// A gallery edit must not rewind playback, change selections,
				// or require every Stage binding to be resolved.
				b.action, b.params = "animation.preview", Args{"asset": d.asset, "revision": d.editorRevision, "variationsOnly": true}
				return d.info(b.doc), nil
			}
		} else {
			v := b.animationVariants
			if name == "animation.variation" {
				err = v.Keep(r.Name, m)
			} else {
				err = v.Discard(r.Name)
			}
			if err != nil {
				return nil, err
			}
			b.publish = func() (any, error) { b.animationVariants = v; return Args{"name": r.Name}, nil }
			return d.info(b.doc), nil
		}
	case "animation.save":
		return b.saveAnimation(r.Path)
	case "animation.undo", "animation.redo":
		if name == "animation.undo" && !m.Undo() || name == "animation.redo" && !m.Redo() {
			return nil, errors.New("no animation history in that direction")
		}
		d.time = min(d.time, m.Clip().Duration)
		d.playing = false
	case "animation.preview":
		if err := d.setPreview(b.doc, r); err != nil {
			return nil, err
		}
		if r.Target != nil {
			d.target = animation.NormalizeTarget(*r.Target)
			if d.target != "" {
				links, err := b.doc.AnimationAnalysisLinks(d.owner, d.links)
				if err != nil {
					return nil, err
				}
				if links[d.target] == "" {
					return nil, fmt.Errorf("unbound preview target %q", d.target)
				}
			}
		}
		if r.Point != nil {
			d.point = *r.Point
		}
		if r.PathVisible != nil {
			d.pathVisible = *r.PathVisible
		}
		if r.Ghosts != nil {
			d.ghosts = *r.Ghosts
		}
		if !b.live && (r.PathVisible != nil || r.Ghosts != nil) {
			return nil, errors.New("viewport overlays require the editor, use animation.path headlessly")
		}
		if r.Playing != nil {
			d.playing = *r.Playing
		} else if r.Frame != nil || r.Time != nil || r.Adjacent != "" {
			d.playing = false
		}
		if r.AutoKey != nil {
			d.autoKey = *r.AutoKey
		}
		if r.Loop != nil {
			d.loop = *r.Loop
		}
		if !b.live && (d.playing || d.autoKey) {
			return nil, errors.New("live animation transport and auto-key require the editor")
		}
	default:
		return nil, fmt.Errorf("unknown animation operation %q", name)
	}
	if name != "animation.share" && name != "animation.discard" {
		if err := b.checkPreviewBindings(d, r.AllowPartial); err != nil {
			return nil, err
		}
	}
	if b.live {
		b.action, b.params = "animation.preview", Args{"target": d.target, "point": d.point, "pathVisible": d.pathVisible, "ghosts": d.ghosts, "asset": d.asset, "revision": d.editorRevision, "owner": d.owner, "links": d.links, "time": d.time, "isolated": d.isolated, "playing": d.playing, "loop": d.loop}
		if r.AutoKey != nil {
			b.params["autoKey"] = *r.AutoKey
		}
	} else {
		b.publish = func() (any, error) {
			b.animationPreview = *d
			return Args{"revision": m.Revision(), "time": d.time}, nil
		}
	}
	return d.info(b.doc), nil
}

func (b *batch) saveAnimation(path string) (Args, error) {
	d := b.animation
	if path != "" && path != d.asset.Path {
		d.asset.Path, d.asset.ID, d.asset.Baseline = path, "", nil
	}
	if d.asset.Path == "" {
		return nil, errors.New("new animations need a Content/*.kanim path")
	}
	b.publish = func() (any, error) {
		if b.live {
			live, ok := b.a.(interface {
				SaveAnimation(context.Context, *Document, *authoring.AnimationAsset, string) (Args, error)
			})
			if !ok {
				return nil, errors.New("editor animation saves unavailable")
			}
			return live.SaveAnimation(b.ctx, b.base, &d.asset, d.editorRevision)
		}
		out, err := b.a.WriteContent(b.ctx, b.base, d.asset.Save)
		if err == nil {
			b.animationPreview = d
		}
		return out, err
	}
	return Args{"path": d.asset.Path, "revision": d.asset.Model.Revision(), "new": d.asset.ID == ""}, nil
}

func traceAnimation(m *animationdoc.Document, r animationRequest) (Args, error) {
	trace, err := m.Trace(r.From, r.To, r.Mode, r.Start)
	if err != nil {
		return nil, err
	}
	return Args{"revision": m.Revision(), "events": trace.Events}, nil
}

func animationEdits(raw any) ([]animationdoc.Op, error) {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 || len(list) > 4096 {
		return nil, errors.New("animation.patch needs 1..4096 operations")
	}
	ops := make([]animationdoc.Op, len(list))
	for i, entry := range list {
		a, ok := entry.(Args)
		if !ok {
			return nil, fmt.Errorf("edit %d must be an object", i+1)
		}
		o := &ops[i]
		o.Track, o.Index = -1, -1
		data, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		if err := jsonv2.Unmarshal(data, o, jsonv2.RejectUnknownMembers(true)); err != nil {
			return nil, fmt.Errorf("edit %d: %w", i+1, err)
		}
		if err := checkAnimationEdit(a, *o); err != nil {
			return nil, fmt.Errorf("edit %d (%s): %w", i+1, o.Op, err)
		}
	}
	return ops, nil
}

// Missing indices must never default to editing or deleting the first row.
// Require authored zero values explicitly for the same reason.
func checkAnimationEdit(a Args, o animationdoc.Op) error {
	for k, v := range a {
		if v == nil || k != "op" && !slices.Contains(animationEditFields[o.Op], k) {
			return fmt.Errorf("unexpected or null option %q", k)
		}
	}
	required := func(obj Args, keys ...string) error {
		for _, k := range keys {
			if obj[k] == nil {
				return fmt.Errorf("missing %q", k)
			}
		}
		return nil
	}
	switch o.Op {
	case "recipe":
		return required(a, "recipe")
	case "retime":
		return required(a, "index", "to")
	case "check":
		return required(a, "check")
	case "removeCheck":
		return required(a, "index")
	case "protect":
		if err := required(a, "kind", "protected"); err != nil {
			return err
		}
		if o.Kind == "track" {
			return required(a, "track")
		}
		if o.Kind == "key" {
			return required(a, "track", "index")
		}
		return required(a, "index")
	case "key":
		if (o.Track == -1) != (a["channel"] != nil) {
			return errors.New("supply track or channel")
		}
		key, _ := a["key"].(Args)
		return required(key, "time", "value")
	case "track":
		if err := required(a, "track", "channel"); err != nil {
			return err
		}
		ch, _ := a["channel"].(Args)
		keys, _ := ch["keys"].([]any)
		for _, v := range keys {
			k, _ := v.(Args)
			if err := required(k, "time", "value"); err != nil {
				return err
			}
		}
	case "removeKey":
		return required(a, "track", "from")
	case "state":
		return required(a, "track", "state")
	case "marker", "cue":
		v, _ := a[o.Op].(Args)
		if o.Op == "cue" && (o.Cue.Marker != "" || v["crossing"] != nil) {
			if v["crossing"] != nil {
				cross, _ := v["crossing"].(Args)
				return required(cross, "property", "value")
			}
			return nil
		}
		return required(v, "time")
	case "ripple":
		return required(a, "from", "offset")
	case "move", "duplicate", "stretch", "delete":
		if err := required(a, "from", "to"); err != nil {
			return err
		}
		if o.Op == "stretch" {
			return required(a, "factor")
		}
		if o.Op != "delete" {
			return required(a, "offset")
		}
	}
	return nil
}

// In particular, reject a singular track selector on a range operation.
// Silently omitting its tracks list would retime the entire document.
var animationEditFields = map[string][]string{
	"recipe": {"recipe", "from", "to", "tracks", "amount"}, "retime": {"index", "to"}, "check": {"index", "check"}, "removeCheck": {"index"}, "protect": {"track", "kind", "index", "protected"},
	"key": {"track", "channel", "key"}, "track": {"track", "channel"},
	"removeKey": {"track", "from"}, "removeTrack": {"track"}, "state": {"track", "state"},
	"marker": {"marker", "index"}, "removeMarker": {"index"}, "cue": {"cue", "index"}, "removeCue": {"index"},
	"move": {"from", "to", "offset", "tracks"}, "duplicate": {"from", "to", "offset", "tracks"},
	"stretch": {"from", "to", "factor", "offset", "tracks"}, "delete": {"from", "to", "tracks"},
	"ripple": {"from", "offset", "tracks"}, "settings": {"name", "duration", "fps"},
}
