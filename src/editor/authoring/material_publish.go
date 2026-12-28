// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/textures"
)

type StudioPublication struct {
	Files []db.MaterialFile
	State ms.State
}

func PrepareStudioPublication(ctx context.Context, s ms.State, file string) (StudioPublication, error) {
	return (*Document)(nil).PrepareStudioPublication(ctx, s, file)
}

func (d *Document) PrepareStudioPublication(ctx context.Context, s ms.State, file string) (StudioPublication, error) {
	var out StudioPublication
	if s.Quality == nil || s.Quality.Recipe == nil {
		return out, errors.New("generate a material candidate first")
	}
	candidate := s.Clone()
	if candidate.Quality.Dependencies == nil {
		candidate.Quality.Dependencies = map[string]string{}
	}
	for i, p := range candidate.Doc.Parameters {
		if !textures.IsEmbeddedBaked(p.Asset) || ms.IsPaintTexture(p.ID) {
			continue
		}
		raw, err := textures.EmbeddedBaked(p.Asset)
		if err != nil {
			return out, err
		}
		if _, err = textures.ReadBaked(raw); err != nil {
			return out, err
		}
		ext := ".png"
		if strings.HasPrefix(p.Asset, textures.BakedKTX) {
			ext = ".ktx"
		}
		id := uuid.NewV7().String()
		path := fmt.Sprintf("%s-bake-%d%s", strings.TrimSuffix(file, ".material"), len(out.Files)+1, ext)
		candidate.Quality.Dependencies[id] = ms.Digest(raw)
		candidate.Doc.Parameters[i].Asset = textures.BakedData + id
		out.Files = append(out.Files, db.MaterialFile{ID: id, Path: path, Data: raw})
	}
	id := uuid.NewV7().String()
	raw, err := d.CookStudio(ctx, candidate, id)
	if err != nil {
		return out, err
	}
	out.Files = append(out.Files, db.MaterialFile{ID: id, Path: file, Data: raw})
	out.State = candidate
	return out, nil
}

func (d *Document) PublishStudio(ctx context.Context, p StudioPublication, source, revision string) error {
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return err
		}
		defer release()
	}
	if source != "" {
		current, _, _, err := d.OpenStudio(source)
		if err != nil {
			return err
		}
		if ms.Revision(current) != revision {
			return errors.New("material changed during bake, reopen its source")
		}
	}
	staged := map[string]bool{}
	for _, f := range p.Files {
		staged[f.ID] = true
	}
	for id, digest := range p.State.Quality.Dependencies {
		if staged[id] {
			continue
		}
		if !db.MatchesBakeDependency(d.Files, d.Cache, id, digest) {
			return fmt.Errorf("bake dependency %q changed during publication", id)
		}
	}
	return db.CommitMaterialBundle(ctx, d.Files, d.Cache, p.Files)
}

func (d *Document) ApproveStudio(s *ms.State, profile, key string, locks []ms.Lock) error {
	raw, id, _, err := d.StudioSource(key)
	if err != nil {
		return err
	}
	candidate, err := ms.ReadSource(raw)
	if err != nil {
		return err
	}
	if candidate.Quality != nil {
		for key, digest := range candidate.Quality.Dependencies {
			if !db.MatchesBakeDependency(d.Files, d.Cache, key, digest) {
				return fmt.Errorf("bake dependency %s changed, regenerate before approval", key)
			}
		}
	}
	return s.Approve(profile, id, raw, candidate, locks)
}
