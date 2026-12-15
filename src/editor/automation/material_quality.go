// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"context"
	"errors"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
)

var qualityMethods = []method{
	table("material.quality", session.Read, "kaiju.material.quality{profile='Mobile'} returns profile limits, published approvals and bake recipe for the draft or a preset, variation, id or path.", materialQuality),
	table("material.budget", session.Draft, "kaiju.material.budget{profile='Mobile',budget={instructions=128,samples=4,textureMiB=32,instanceBytes=128}} sets the limits for this material.", materialQuality),
	table("material.bake", session.Draft, "kaiju.material.bake{recipe={kind='uv',node='noise',width=256,height=256,format='rgba16f',time=0,frames=8,fps=12,columns=4}} makes a looping atlas. Use time alone for a snapshot. Set mesh='sphere' or a mesh ID for mesh inputs. Set padding=0..32 (default 2). For animated positions or normals choose clip from material.clips, optionally loopClip and rootMotion. Clip and shader sample the same time and FPS. Optional origin={-1,0},tiles={2,1} covers two tiles per frame. Formats r8, rg8, rgba8, r16f, rg16f, rgba16f, rgba32f. Optional filter and frozen={scale={2}}. Other kinds lut (axis), pack (channels), resize (texture parameter), optional (layers). Use restore=true or rebake=true on a candidate.", materialQuality),
	table("material.optimize", session.Draft, "kaiju.material.optimize{profile='Mobile'} finds a cheaper compatible candidate and returns recipe, before and after. Supply an explicit recipe as in material.bake to choose the transformation.", materialQuality),
	table("material.approve", session.Draft, "kaiju.material.approve{profile='Mobile',asset='Content/Low.material'} approves a published candidate in the original draft. clear=true removes an approval. Save the original to persist.", materialQuality),
	table("material.publish", session.Save, "kaiju.material.publish{path='Content/Low.material',revision=d.revision} writes a candidate and its PNG or KTX textures as a new asset set. Use action.id to approve the alternative.", materialPublish),
}

func materialQuality(b *batch, name string, a Args) (any, error) {
	profile, _ := a["profile"].(string)
	if profile == "" {
		profile = "Desktop"
	}
	var selector Args
	options := []string{"profile"}
	switch name {
	case "material.quality":
		selector = a
		options = append(options, "preset", "path", "id", "variation")
	case "material.budget":
		options = append(options, "budget")
	case "material.approve":
		options = append(options, "asset", "clear")
	default:
		options = append(options, "recipe", "restore", "rebake")
	}
	if err := materialOptions(name, a, options...); err != nil {
		return nil, err
	}
	d, err := b.resolveMaterial(selector)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	budget, err := d.State.Budget(profile)
	if err != nil {
		return nil, err
	}
	next := d.State.Clone()
	switch name {
	case "material.quality":
		result := Args{"budget": budget, "profile": profile, "revision": ms.Revision(next)}
		if next.Quality != nil {
			result["approved"] = next.Quality.Approved
			result["recipe"] = next.Quality.Recipe
			result["dependencies"] = next.Quality.Dependencies
		}
		return result, nil
	case "material.budget":
		if a["budget"] == nil {
			return nil, errors.New("supply budget limits")
		}
		if err = materialDecode(a["budget"], &budget); err != nil {
			return nil, err
		}
		if err = next.SetBudget(profile, budget); err != nil {
			return nil, err
		}
	case "material.approve":
		key, _ := a["asset"].(string)
		if a["clear"] == true {
			if key != "" {
				return nil, errors.New("choose asset or clear")
			}
			if next.Quality != nil {
				delete(next.Quality.Approved, profile)
			}
		} else if key == "" || key == d.ID || key == d.Path {
			return nil, errors.New("choose a separate published candidate")
		} else if err = b.doc.ApproveStudio(&next, profile, key, b.studio.locks[d.ID]); err != nil {
			return nil, err
		}
	default:
		var recipe ms.BakeRecipe
		if a["restore"] == true || a["rebake"] == true {
			if a["recipe"] != nil || a["restore"] == a["rebake"] {
				return nil, errors.New("choose one of recipe, restore or rebake")
			}
			next, err = d.State.SourceMaterial()
			if err != nil {
				return nil, err
			}
			if a["restore"] == true {
				return replaceDraft(b, next)
			}
			if d.State.Quality.Recipe == nil {
				return nil, errors.New("no saved bake recipe")
			}
			recipe = *d.State.Quality.Recipe
		} else if name != "material.optimize" || a["recipe"] != nil {
			if err = materialGridDecode(a["recipe"], &recipe); err != nil {
				return nil, err
			}
			if recipe.Kind == "" {
				return nil, errors.New("specify a recipe kind")
			}
		}
		var after ms.State
		var e error
		if recipe.Kind == "" {
			after, e = b.doc.OptimizeStudio(b.ctx, next, profile, b.studio.locks[d.ID])
		} else {
			after, e = b.doc.BakeStudio(b.ctx, next, recipe, b.studio.locks[d.ID])
		}
		if e != nil {
			return nil, e
		}
		profileOf := func(s ms.State) (authoring.MaterialCost, error) {
			p, e := m.Compile(s.Doc)
			if e != nil {
				return authoring.MaterialCost{}, e
			}
			if e = validateStudio(b.doc, s, p); e != nil {
				return authoring.MaterialCost{}, e
			}
			return b.doc.MaterialProfile(s, p, profile, nil)
		}
		beforeCost, e := profileOf(next)
		if e != nil {
			return nil, e
		}
		afterCost, e := profileOf(after)
		if e != nil {
			return nil, e
		}
		result, e := replaceDraft(b, after)
		if e != nil {
			return nil, e
		}
		result["before"], result["after"] = beforeCost, afterCost
		result["recipe"] = after.Quality.Recipe
		return result, nil
	}
	return replaceDraft(b, next)
}

func materialPublish(b *batch, name string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	if err := materialOptions(name, a, "path"); err != nil {
		return nil, err
	}
	d, err := b.resolveMaterial(nil)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	file, _ := a["path"].(string)
	if err = b.doc.CheckStudioPath(file); err != nil {
		return nil, err
	}
	if b.doc.Files.FileExists(file) {
		return nil, errors.New("publish to a new material path")
	}
	p, err := m.Compile(d.State.Doc)
	if err != nil {
		return nil, err
	}
	if err = validateStudio(b.doc, d.State, p); err != nil {
		return nil, err
	}
	b.publish = func() (any, error) {
		if !b.p.Save {
			return nil, errors.New("save permission required")
		}
		if err := b.checkMaterialCommit(d); err != nil {
			return nil, err
		}
		out, err := authoring.PrepareStudioPublication(b.ctx, d.State, file)
		if err != nil {
			return nil, err
		}
		if err = b.checkMaterialCommit(d); err != nil {
			return nil, err
		}
		return b.a.WriteContent(b.ctx, b.base, func(ctx context.Context, doc *Document) (Args, error) {
			if doc.Files != b.doc.Files {
				return nil, errors.New("project changed during publication")
			}
			if err := doc.PublishStudio(ctx, out, d.ID, d.BaseRevision); err != nil {
				return nil, err
			}
			ids := []string{}
			for _, f := range out.Files {
				ids = append(ids, f.ID)
			}
			return Args{"id": ids[len(ids)-1], "ids": ids, "path": file, "revision": ms.Revision(out.State)}, nil
		})
	}
	return Args{"path": file, "revision": ms.Revision(d.State)}, nil
}
