// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/gibake"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering/lighting"
)

func init() { db.CheckGISnapshot = checkGISnapshot }

// Keep the authoring report useful while a Stage is being edited. Only a
// release build requires a current product, and only for its own target.
func (v *projectCheck) giBakes(ctx context.Context, loc ValidationIssue, s stages.Stage) {
	d := *v.doc
	d.Stage = s
	d.Stage.Id = loc.Asset
	c := d.Lighting
	platforms := []string{""}
	for key := range c.Overrides {
		stage, platform, _ := strings.Cut(key, "@")
		if (stage == "" || stage == loc.Asset) && platform != "" {
			_, active := c.Scope(loc.Asset, platform)
			if active != "" {
				platforms = append(platforms, platform)
			}
		}
	}
	slices.Sort(platforms)
	for _, platform := range slices.Compact(platforms) {
		if !c.Resolve(loc.Asset, platform).BakedGI.Enabled || ctx.Err() != nil {
			continue
		}
		scope := platform
		if scope == "" {
			scope = v.messages.Label("editor.validation.giDefault", "Stage default")
		}
		warn := func(msg string) {
			loc.Code, loc.Message = "gi.bake", scope+": "+msg
			v.report.Warnings = append(v.report.Warnings, loc)
		}
		b := c.GIFor(loc.Asset, platform)
		err := b.Validate()
		if err == nil {
			err = d.CheckGI(ctx, c, platform)
		}
		if err == nil {
			_, err = b.ReadField(d.Files)
		}
		if err != nil {
			warn(v.messages.FormatLabel("editor.validation.giBake", "{error}. Run a production bake and save Lighting before release.", localization.Args{"error": err}))
			continue
		}
		for _, message := range b.Warnings {
			warn(message)
		}
	}
}

// BakeGI never writes files. A job owns its source snapshot and its result
// only becomes visible to an editor/session after the revision check.
func (d *Document) BakeGI(ctx context.Context, c lighting.Config, platform string, preview bool, progress func(int, int)) (lighting.Config, error) {
	if d.Stage.Id == "" {
		return c, errors.New("save the Stage before baking GI")
	}
	if !lighting.ValidPlatform(platform) {
		return c, errors.New("invalid GI platform")
	}
	p := c.Resolve(d.Stage.Id, platform)
	settings := p.BakedGI.Defaults(platform)
	if err := settings.Validate(); err != nil {
		return c, err
	}
	s, err := d.GIScene(ctx, c, platform, preview)
	if err != nil {
		return c, err
	}
	b, err := gibake.Run(ctx, s, settings, preview, progress)
	if err != nil {
		return c, err
	}
	settings.Enabled = true
	p.BakedGI = settings
	return c.With(d.Stage.Id, platform, p, false).WithGI(d.Stage.Id, platform, b), nil
}

// CheckGI compares semantic inputs. Editing an unrelated entity or changing a
// preview setting does not invalidate a production bake.
func (d *Document) CheckGI(ctx context.Context, c lighting.Config, platform string) error {
	id := d.Stage.Id
	b := c.GIFor(id, platform)
	if b == nil {
		return errors.New("missing GI bake")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := d.GIScene(ctx, c, platform, b.Preview)
	if err != nil {
		return err
	}
	settings := c.Resolve(id, platform).BakedGI.Defaults(platform)
	fp, err := gibake.Fingerprint(ctx, s, settings)
	if err != nil {
		return err
	}
	if fp != b.Fingerprint {
		return fmt.Errorf("GI bake is stale for %s: %s changed", id, gibake.Changes(b, s, settings))
	}
	return nil
}

func checkGISnapshot(fs *pfs.FileSystem, id, platform string, raw []byte, c lighting.Config) error {
	stage, err := DecodeStage(raw)
	if err != nil {
		return err
	}
	stage.Id = id
	cache, err := db.ReadSources(fs)
	if err != nil {
		return err
	}
	d := Document{Stage: stage, Cache: cache, Files: fs}
	return d.CheckGI(context.Background(), c, platform)
}

// Write content-addressed products before the configuration points at them.
// A failed or interrupted save cannot replace a previous manifest's data.
func (d *Document) saveGI(base, next lighting.Config) error {
	for key, b := range next.GIBakes {
		if b != nil && b.Preview {
			return fmt.Errorf("%s: GI previews cannot be saved. Run a production bake or clear the preview", key)
		}
		if b == base.GIBakes[key] || b == nil || b.Field == nil {
			continue
		}
		id, platform, ok := strings.Cut(key, "@")
		if !ok || id == "" || !lighting.ValidPlatform(platform) {
			return fmt.Errorf("invalid GI scope %q", key)
		}
		if d.Stage.Id == id {
			if err := d.CheckGI(context.Background(), next, platform); err != nil {
				return err
			}
		}
		saved, err := openDocument(d.Files, id)
		if err != nil {
			return fmt.Errorf("save Stage %s before saving GI: %w", id, err)
		}
		if err := saved.CheckGI(context.Background(), next, platform); err != nil {
			return fmt.Errorf("saved Stage does not match the production bake: %w", err)
		}
		if err := db.WriteGIBake(d.Files, b); err != nil {
			return fmt.Errorf("save GI for %s: %w", key, err)
		}
	}
	return nil
}
