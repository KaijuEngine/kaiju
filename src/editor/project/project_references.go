/******************************************************************************/
/* project_references.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"kaijuengine.com/engine/systems/sequence"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/stages"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type ContentReference struct {
	Id           string
	Name         string
	Source       string
	SubReference []ContentReference
}

func (p *Project) FindReferences(id string) ([]ContentReference, error) {
	defer tracing.NewRegion("Project.FindReferences").End()
	refs := []ContentReference{}
	err := p.FindReferencesWithCallback(id, func(ref ContentReference) {
		refs = append(refs, ref)
	})
	return refs, err
}

func (p *Project) FindReferencesWithCallback(id string, onFound func(ref ContentReference)) error {
	defer tracing.NewRegion("Project.FindReferencesWithCallback").End()
	var err error
	funcs := []func(id string, onFound func(ref ContentReference)) error{
		p.findReferencesStages,
		p.findReferencesTemplates,
		p.findContentReferences,
		p.findReferencesCode,
		p.findReferencesSettings,
	}
	for i := range funcs {
		if err = funcs[i](id, onFound); err != nil {
			return err
		}
	}
	return nil
}

func (p *Project) findReferencesStages(id string, onFound func(ref ContentReference)) error {
	defer tracing.NewRegion("Project.findReferencesStages").End()
	return p.findReferencesByType(id, "Stage",
		func(name string, src []byte) (ContentReference, error) {
			ref := ContentReference{
				Id:     name,
				Source: content_database.Stage{}.TypeName(),
			}
			var ss stages.StageJson
			if err := json.Unmarshal(src, &ss); err != nil {
				return ref, err
			}
			s := stages.Stage{}
			s.FromMinimized(ss)
			for i := range s.Entities {
				subs := p.findEntityRefs(&s.Entities[i], id)
				if len(subs) > 0 {
					ref.SubReference = append(ref.SubReference, subs...)
				}
			}
			if len(ref.SubReference) == 0 {
				return ContentReference{}, nil
			}
			return ref, nil
		}, onFound)
}

func (p *Project) findReferencesTemplates(id string, onFound func(ref ContentReference)) error {
	defer tracing.NewRegion("Project.findReferencesTemplates").End()
	return p.findReferencesByType(id, "Template",
		func(name string, src []byte) (ContentReference, error) {
			ref := ContentReference{
				Id:     name,
				Source: content_database.Template{}.TypeName(),
			}
			var desc stages.EntityDescription
			if err := json.Unmarshal(src, &desc); err != nil {
				return ref, err
			}
			ref.SubReference = p.findEntityRefs(&desc, id)
			if len(ref.SubReference) == 0 {
				return ContentReference{}, nil
			}
			return ref, nil
		}, onFound)
}

func (p *Project) findContentReferences(id string, onFound func(ContentReference)) error {
	target, _ := p.cacheDatabase.Read(id)
	for _, cc := range p.cacheDatabase.List() {
		if cc.Id() == id || cc.Missing {
			continue
		}
		switch cc.Config.Type {
		case "Stage", "Template", "Texture", "Font", "Sound", "Music", "Spv":
			continue
		}
		found := false
		if cc.Config.Mesh != nil {
			for _, sub := range cc.Config.Mesh.Submeshes {
				if sub.Material == id {
					found = true
				}
			}
			for _, path := range cc.Dependencies {
				if path == target.Path {
					found = true
				}
			}
			if target.Virtual && target.Config.LinkedId == cc.Id() {
				found = true
			}
		} else {
			data, err := p.fileSystem.ReadFile(cc.ContentPath())
			if err != nil {
				return err
			}
			if cc.Config.Type == "Atlas" {
				asset, key, part := strings.Cut(id, "#region=")
				def, err := content_database.DecodeAtlas(data, cc.Id())
				if err != nil {
					return err
				}
				found = !part && (asset == def.Sprite || asset == def.Texture)
				for _, input := range def.Inputs {
					if asset == input.ContentID && (!part || input.ID == key) || part && asset == def.Sprite && input.Baseline.ID == key {
						found = true
						break
					}
				}
			} else {
				found = bytes.Contains(data, []byte(id))
			}
		}
		if found {
			onFound(ContentReference{Id: cc.Id(), Name: cc.Config.Name, Source: cc.Config.Type})
		}
	}
	return nil
}

func (p *Project) findReferencesCode(id string, onFound func(ref ContentReference)) error {
	defer tracing.NewRegion("Project.findReferencesCode").End()
	scan := func(root fs.FS, dir, prefix string) error {
		return fs.WalkDir(root, dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if path == dir && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			data, err := fs.ReadFile(root, path)
			if err != nil {
				return err
			}
			if bytes.Contains(data, []byte(id)) {
				path = filepath.ToSlash(filepath.Join(prefix, path))
				onFound(ContentReference{Id: path, Name: filepath.Base(path), Source: path})
			}
			return nil
		})
	}
	if err := scan(p.fileSystem.FS(), project_file_system.ProjectCodeFolder, ""); err != nil {
		return err
	}
	if !p.fileSystem.Exists(project_file_system.EngineConfigFile) {
		return scan(p.fileSystem.FS(), project_file_system.KaijuSrcFolder, "")
	}
	root, err := p.fileSystem.EngineRoot()
	if err != nil {
		return err
	}
	engine, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer engine.Close()
	return scan(engine.FS(), ".", project_file_system.KaijuSrcFolder)
}

func (p *Project) findReferencesSettings(id string, onFound func(ref ContentReference)) error {
	if p.Settings.EntryPointStage == id || p.Settings.EditorSettings.LatestOpenStage == id {
		onFound(ContentReference{
			Id:     "ProjectSettings",
			Name:   "ProjectSettings",
			Source: "ProjectSettings",
		})
	}
	return nil
}

func (p *Project) findReferencesByType(id, kind string, do func(name string, src []byte) (ContentReference, error), onFound func(ref ContentReference)) error {
	defer tracing.NewRegion("Project.findReferencesByType").End()
	// Region references store the asset and region in separate binding fields.
	asset, _, _ := strings.Cut(id, "#region=")
	for _, entry := range p.cacheDatabase.List() {
		if entry.Config.Type != kind || entry.Id() == id || entry.Missing {
			continue
		}
		data, err := p.fileSystem.ReadFile(entry.ContentPath())
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte(asset)) {
			continue
		}
		r, err := do(entry.Id(), data)
		if err != nil {
			return err
		}
		if r.Id != "" {
			r.Name = entry.Config.Name
			onFound(r)
		}
	}
	return nil
}

func (p *Project) findEntityRefs(e *stages.EntityDescription, id string) []ContentReference {
	refs := []ContentReference{}
	sub := ContentReference{
		Id:     e.Id,
		Name:   e.Name,
		Source: "entity",
	}
	if e.Material == id {
		sub.SubReference = append(sub.SubReference, ContentReference{
			Id:     id,
			Name:   "<self>",
			Source: content_database.Material{}.TypeName(),
		})
	}
	for i := range e.Textures {
		if e.Textures[i] == id {
			sub.SubReference = append(sub.SubReference, ContentReference{
				Id:     id,
				Name:   "<self>",
				Source: content_database.Texture{}.TypeName(),
			})
		}
	}
	if e.Mesh == id || kaiju_mesh.ParseMeshRef(e.Mesh).Asset == id {
		sub.SubReference = append(sub.SubReference, ContentReference{
			Id:     id,
			Name:   "<self>",
			Source: content_database.Mesh{}.TypeName(),
		})
	}
	if e.TemplateId == id {
		sub.SubReference = append(sub.SubReference, ContentReference{
			Id:     id,
			Name:   "<self>",
			Source: content_database.Template{}.TypeName(),
		})
	}
	for i := range e.DataBinding {
		if b := &e.DataBinding[i]; b.RegistraionKey == sequence.BindingKey {
			raw, _ := b.Fields["Sequence"].(string)
			sequence.VisitReferences(raw, nil, func(key string) string {
				if key == id {
					sub.SubReference = append(sub.SubReference, ContentReference{Id: id, Name: "Sequence material", Source: "databind"})
				}
				return key
			})
		}
		if b := &e.DataBinding[i]; b.RegistraionKey == sprite.BindingKey() {
			asset, key, part := strings.Cut(id, "#region=")
			if part && asset != "" && key != "" && b.Fields["Sprite"] == asset && b.Fields["Region"] == key {
				sub.SubReference = append(sub.SubReference, ContentReference{Id: id, Name: "Region", Source: "databind"})
			}
		}
		for k, v := range e.DataBinding[i].Fields {
			if s, ok := dataBindingReferenceString(v); !ok || s != id {
				continue
			}
			if content, known := p.contentReferenceField(e.DataBinding[i].RegistraionKey, e.DataBinding[i].Version, k); content || !known {
				sub.SubReference = append(sub.SubReference, ContentReference{
					Id:     id,
					Name:   k,
					Source: "databind",
				})
			}
		}
	}
	if e.Id == id || len(sub.SubReference) > 0 {
		refs = append(refs, sub)
	}
	for i := range e.Children {
		cr := p.findEntityRefs(&e.Children[i], id)
		if len(cr) > 0 {
			refs = append(refs, cr...)
		}
	}
	return refs
}

// Missing bindings are possible references during search but must never be
// rewritten. A malformed default doesn't change the field's reference kind.
func (p *Project) contentReferenceField(key string, version int, fieldName string) (content, knownBinding bool) {
	g, ok := p.EntityDataBinding(key)
	if !ok {
		return false, false
	}
	schema, _ := g.ComponentSchema()
	field, known := schema.SavedField(version, fieldName)
	return field.Kind == component_schema.Content, known
}

func dataBindingReferenceString(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case engine.EntityId:
		return string(v), true
	default:
		return "", false
	}
}
