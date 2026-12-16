// Copyright (c) 2026 Brent Farris. MIT License.
package automation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
)

var explorationMethods = []method{
	table("material.response_states", session.Read, "kaiju.material.response_states{states={{name='Idle'},{name='Glow',inputs={charge=1}}}} samples 1..8 named states independently. Supply simultaneous numeric gameplay inputs. Omitted inputs keep authored parameters. Returns normalized inputs and driven parameters. Accepts path, id, variation or open draft, optional revision. Pass the same states to capture target studio for a Vulkan comparison.", materialResponseStates),
	table("material.gallery", session.Read, "kaiju.material.gallery{path='Content/Glass.material'} lists published branches. Optional branch name returns a review against the draft.", materialGallery),
	table("material.fork", session.Save, "kaiju.material.fork{name='Dawn',parent='Warm',description='Light amber'} saves the opened draft to its gallery. Optional galleryRevision.", materialGallery),
	table("material.share", session.Save, "kaiju.material.share{variation='Warm'} promotes one private proposal. Optional name, parent, description, revision, galleryRevision.", materialGallery),
	table("material.checkout", session.Draft, "kaiju.material.checkout{branch='Warm'} opens a complete snapshot in the draft. Set merge=true for a three-way merge with optional paths, or blend=0.5 for numeric controls.", materialGallery),
	table("material.transplant", session.Draft, "kaiju.material.transplant{branch='Warm',layer='layer.highlight'} appends one independent effect with its dependencies.", materialGallery),
	table("material.generate", session.Draft, "kaiju.material.generate{seed=29,ranges={opacity={0.3,0.8}},protect={{kind='layer',id='layer.highlight'}}} randomizes eligible controls in a draft.", materialExplore),
	table("material.paint", session.Draft, "kaiju.material.paint{mask={layer='layer.highlight',resolution=512,origin={0,0},tiles={2,1},strokes={{points={{0.9,0.5},{1.1,0.5}},pressure={0.5,1},radius=0.08,hardness=0.7,strength=1,spacing=0.2}}}} replaces UV strokes. mode='append' keeps previous strokes and grid. mode='resize' replays them at a new resolution with optional origin and tiles. Up to four 4096x4096 pages per mask. Optional stroke.wrapU, wrapV and erase. Enable both for corner seams.", materialExplore),
	table("material.response", session.Draft, "kaiju.material.response{preset='charge'} adds an editable gameplay response. Or pass response={id,tracks} or lighting={layer,axis,stops}.", materialExplore),
	table("material.sample", session.Read, "kaiju.material.sample{input='charge',value=0.5} returns the response parameters without modifying defaults.", materialExplore),
	table("material.audition", session.Draft, "kaiju.material.audition{input='charge',value=0.5} samples preview and diagnostic shots without editing defaults. Call audition{} to clear.", materialExplore),
}

func materialExplore(b *batch, name string, a Args) (any, error) {
	d, err := b.resolveMaterial(nil)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	s := d.State.Clone()
	var recipe *ms.Generation
	switch name {
	case "material.generate":
		if err = materialOptions(name, a, "seed", "ranges", "protect"); err != nil {
			return nil, err
		}
		recipe = &ms.Generation{}
		if err = materialDecode(Args{"seed": a["seed"], "ranges": a["ranges"], "protect": a["protect"]}, recipe); err != nil {
			return nil, err
		}
		s, err = recipe.Generate(d.State, b.studio.locks[d.ID])
	case "material.sample", "material.audition":
		if err = materialOptions(name, a, "input", "value"); err != nil {
			return nil, err
		}
		if name == "material.audition" && a["input"] == nil && a["value"] == nil {
			b.material.audition = nil
			return Args{"revision": ms.Revision(d.State)}, nil
		}
		var v matrix.Float
		if err = readNumber(a["value"], &v); err != nil {
			return nil, err
		}
		id, _ := a["input"].(string)
		s, err = ms.SampleResponse(d.State, id, v)
		if err != nil {
			return nil, err
		}
		if name == "material.audition" {
			b.material.audition = &s
			b.material.auditionBase = ms.Revision(d.State)
			b.material.input = id
			for _, r := range d.State.Responses {
				if r.ID == id {
					b.material.fraction, _ = r.Normalize(v)
					break
				}
			}
		}
		return Args{"parameters": s.Doc.Parameters, "revision": ms.Revision(d.State)}, nil
	case "material.paint":
		if err = materialOptions(name, a, "mask", "mode"); err != nil {
			return nil, err
		}
		err = paintDraft(&s, a, &b.studio.painter)
	case "material.response":
		if err = materialOptions(name, a, "preset", "response", "lighting"); err != nil {
			return nil, err
		}
		n := 0
		for _, k := range []string{"preset", "response", "lighting"} {
			if a[k] != nil {
				n++
			}
		}
		if n != 1 {
			return nil, errors.New("choose preset, response or lighting")
		}
		if a["lighting"] != nil {
			var c ms.LightingCurve
			if err = materialDecode(a["lighting"], &c); err == nil {
				err = ms.SetLighting(&s, c)
			}
		} else {
			var r ms.Response
			if a["preset"] != nil {
				id, _ := a["preset"].(string)
				r, err = ms.ResponsePreset(s, id)
			} else {
				err = materialDecode(a["response"], &r)
			}
			if err == nil {
				err = ms.SetResponse(&s, r)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	result, err := replaceDraft(b, s)
	if err == nil {
		b.material.recipe = recipe
	}
	return result, err
}
func replaceDraft(b *batch, next ms.State) (Args, error) {
	d := b.material
	if err := ms.CheckLocks(d.State, next, b.studio.locks[d.ID]); err != nil {
		return nil, err
	}
	if err := ms.ValidateSource(next); err != nil {
		return nil, err
	}
	b.material.State = next
	return Args{"revision": ms.Revision(next), "changes": materialChanges(ms.Compare(d.State, next))}, nil
}

func maskSummary(m ms.PaintMask) Args {
	w, h, _ := m.Dimensions()
	res := m.Resolution
	if res == 0 {
		res = ms.DefaultMaskResolution
	}
	return Args{"layer": m.Layer, "width": w, "height": h, "resolution": res, "origin": m.Origin,
		"tiles": [2]int{w / res, h / res}, "strokes": len(m.Strokes), "pages": m.TextureIDs()}
}

func paintDraft(s *ms.State, a Args, painter *ms.MaskPainter) error {
	var mask ms.PaintMask
	if err := materialGridDecode(a["mask"], &mask); err != nil {
		return err
	}
	existing := slices.IndexFunc(s.Masks, func(m ms.PaintMask) bool { return m.Layer == mask.Layer })
	switch a["mode"] {
	case nil, "replace":
	case "append":
		if len(mask.Strokes) == 0 {
			return errors.New("append requires strokes")
		}
		if existing >= 0 {
			old := s.Masks[existing]
			if mask.Resolution != 0 || mask.Origin != [2]int{} || mask.Tiles != [2]int{} {
				return errors.New("append uses the existing mask grid, resize it separately")
			}
			old.Strokes = slices.Concat(old.Strokes, mask.Strokes)
			mask = old
		}
	case "resize":
		if existing < 0 || mask.Resolution == 0 || len(mask.Strokes) != 0 {
			return errors.New("resize needs an existing layer, a resolution and no new strokes")
		}
		old := s.Masks[existing]
		old.Resolution = mask.Resolution
		if mask.Tiles != [2]int{} {
			old.Tiles = mask.Tiles
		}
		for key := range a["mask"].(Args) {
			if strings.EqualFold(key, "origin") {
				old.Origin = mask.Origin
			}
		}
		mask = old
	default:
		return errors.New("choose replace, append or resize")
	}
	return painter.SetMask(s, mask)
}

func materialGallery(b *batch, name string, a Args) (any, error) {
	var keys []string
	var selector Args
	switch name {
	case "material.gallery":
		keys = []string{"path", "id", "branch"}
		selector = a
	case "material.share":
		keys = []string{"variation", "name", "parent", "description", "galleryRevision"}
		selector = Args{"variation": a["variation"]}
	case "material.fork":
		keys = []string{"name", "parent", "description", "galleryRevision"}
	case "material.transplant":
		keys = []string{"branch", "layer"}
	case "material.checkout":
		keys = []string{"branch", "merge", "paths", "blend"}
	}
	if err := materialOptions(name, a, keys...); err != nil {
		return nil, err
	}
	d, err := b.resolveMaterial(selector)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	g, rev, err := authoring.LoadGallery(b.doc.Files, d.ID)
	if err != nil {
		return nil, err
	}
	if a["galleryRevision"] != nil && a["galleryRevision"] != rev {
		return nil, errors.New("gallery changed, refresh before editing")
	}
	if name == "material.fork" || name == "material.share" {
		if err = b.independent(); err != nil {
			return nil, err
		}
		title, _ := a["name"].(string)
		parent, _ := a["parent"].(string)
		description, _ := a["description"].(string)
		origin := "automation"
		if name == "material.share" {
			origin = "proposal"
			if title == "" {
				title, _ = a["variation"].(string)
			}
		}
		if d.recipe != nil {
			origin = "generated"
		}
		branch := ms.Branch{Name: title, Parent: parent, Description: description, Origin: origin, Recipe: d.recipe}
		if err = g.Fork(branch, d.origin, d.State); err != nil {
			return nil, err
		}
		b.publish = func() (any, error) {
			if !b.p.Save {
				return nil, errors.New("save permission required")
			}
			if err := b.checkMaterialCommit(d); err != nil {
				return nil, err
			}
			return b.a.WriteContent(b.ctx, b.base, func(ctx context.Context, doc *Document) (Args, error) {
				if doc.Files != b.doc.Files {
					return nil, errors.New("material project changed")
				}
				if d.BaseRevision != "" {
					saved, _, _, err := doc.OpenStudio(d.ID)
					if err != nil {
						return nil, err
					}
					if ms.Revision(saved) != d.BaseRevision {
						return nil, errors.New("material changed on disk")
					}
				}
				saved, err := doc.ForkGallery(ctx, d.ID, rev, branch, d.origin, d.State)
				if err != nil {
					return nil, err
				}
				return Args{"branch": saved}, nil
			})
		}
		return Args{"name": title, "revision": ms.Revision(d.State)}, nil
	}
	output := Args{"branches": g.Branches, "galleryRevision": rev, "revision": ms.Revision(d.State)}
	if name == "material.gallery" && a["branch"] == nil {
		return output, nil
	}
	title, _ := a["branch"].(string)
	v, err := g.Find(title)
	if err != nil {
		return nil, err
	}
	source := g.Sources[v.Revision]
	review := ms.Review(g.Sources[v.Base], d.State, source)
	if name == "material.gallery" {
		review.Changes = materialChanges(review.Changes)
		review.Proposed = materialChanges(review.Proposed)
		output["review"] = review
		return output, nil
	}
	var next ms.State
	locks := b.studio.locks[d.ID]
	switch {
	case name == "material.transplant":
		id, _ := a["layer"].(string)
		next, err = ms.Transplant(d.State, source, id, locks)
	case a["merge"] == true:
		if a["blend"] != nil {
			return nil, errors.New("choose merge or blend")
		}
		var paths []string
		if a["paths"] != nil {
			if err := materialDecode(a["paths"], &paths); err != nil {
				return nil, err
			}
		}
		next, err = review.Merge(d.State, source, paths, locks)
	case a["paths"] != nil || a["merge"] != nil && a["merge"] != false:
		return nil, fmt.Errorf("select paths with merge=true")
	case a["blend"] != nil:
		var weight matrix.Float
		if err = readNumber(a["blend"], &weight); err == nil {
			next, err = ms.BlendControls(d.State, source, weight, locks)
		}
	default:
		next, err = ms.Accept(d.State, source, nil, locks)
	}
	if err != nil {
		return nil, err
	}
	return replaceDraft(b, next)
}
