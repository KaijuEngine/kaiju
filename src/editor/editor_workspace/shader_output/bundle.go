// Package shader_output publishes validated shader builds to a project's
// content database. Shader Designer and Render Graph share one rollback path.
package shader_output

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
)

type Editor interface {
	ProjectFileSystem() *project_file_system.FileSystem
	Cache() *content_database.Cache
	Events() *editor_events.EditorEvents
}

type Bundle struct {
	root                  *project_file_system.FileSystem
	cache                 *content_database.Cache
	undo                  []func() error
	added, renamed, saved []string
}

// ValidateReload checks the pending stages before the database assigns new
// IDs. Compile uses the presence of the SPV references to select the stages.
func ValidateReload(cache *rendering.ShaderCache, data rendering.ShaderData) error {
	for _, stage := range shaderbuild.Stages(&data) {
		if stage.Path == "" {
			*stage.SPV = ""
		} else if *stage.SPV == "" {
			*stage.SPV = stage.Path + ".spv"
		}
	}
	return cache.ValidateReload(data.Compile())
}

// Publish defers editor notifications until all files and manifest entries are
// durable. On error it restores bytes, names and IDs in reverse order.
func Publish(ed Editor, write func(*Bundle) error) error {
	b := &Bundle{root: ed.ProjectFileSystem(), cache: ed.Cache()}
	if err := write(b); err != nil {
		for i := len(b.undo) - 1; i >= 0; i-- {
			err = errors.Join(err, b.undo[i]())
		}
		return err
	}
	events := ed.Events()
	if len(b.added) != 0 {
		events.OnContentAdded.Execute(b.added)
	}
	for _, id := range b.renamed {
		events.OnContentRenamed.Execute(id)
	}
	for _, id := range b.saved {
		events.OnContentChangesSaved.Execute(id)
	}
	return nil
}

// Source writes a generated source file outside the content database.
func (b *Bundle) Source(path string, data []byte) error {
	before, err := b.root.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		b.undo = append(b.undo, func() error {
			if err := b.root.Remove(path); !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		})
	case err != nil:
		return err
	default:
		b.undo = append(b.undo, func() error { return b.root.WriteFile(path, before, 0644) })
	}
	return b.root.WriteFile(path, data, 0644)
}

// Asset creates a new content entry or updates it in place. A blank name
// leaves an existing project's filename alone.
func (b *Bundle) Asset(id, name string, data []byte, cat content_database.ContentCategory) (string, error) {
	if id == "" {
		cc, err := content_database.SaveDocument(name, "", data, cat, b.root, b.cache)
		if err != nil {
			return "", err
		}
		id = cc.Id()
		b.added = append(b.added, id)
		b.undo = append(b.undo, func() error { return content_database.Delete(id, b.root, b.cache) })
	} else {
		cc, err := b.cache.Read(id)
		if err != nil {
			return "", err
		}
		if cc.Config.Type != cat.TypeName() || cc.Virtual || cc.Missing || cc.Product != "" {
			return "", fmt.Errorf("invalid %s output %q", cat.TypeName(), cc.Path)
		}
		before, err := b.root.ReadFile(cc.Path)
		if err != nil {
			return "", err
		}
		if name != "" && name != cc.Config.Name {
			oldName := cc.Config.Name
			if cc, err = b.cache.Rename(id, name, b.root); err != nil {
				return "", err
			}
			b.renamed = append(b.renamed, id)
			b.undo = append(b.undo, func() error {
				_, err := b.cache.Rename(id, oldName, b.root)
				return err
			})
		}
		if err := b.cache.WriteDocument(b.root, id, data); err != nil {
			return "", err
		}
		b.undo = append(b.undo, func() error { return b.root.WriteFile(cc.Path, before, 0644) })
	}
	b.saved = append(b.saved, id)
	return id, nil
}

// Shader writes the exact reflected bytes, then the document referring to
// their permanent content IDs. Only graph-owned outputs follow a graph rename.
func (b *Bundle) Shader(id, graphName string, data *rendering.ShaderData, binaries map[string][]byte) (string, error) {
	names := make(map[string]string)
	for _, stage := range shaderbuild.Stages(data) {
		if stage.Path == "" {
			// A removed stage may still be referenced by another asset.
			*stage.SPV = ""
			continue
		}
		if *stage.SPV != "" {
			if other := names[*stage.SPV]; other != "" {
				return "", fmt.Errorf("%s and %s share the same SPIR-V output %q", other, stage.Name, *stage.SPV)
			}
			names[*stage.SPV] = stage.Name
		}
		name := ""
		if graphName != "" {
			name = graphName + " " + stage.Name + " SPV"
		} else if *stage.SPV == "" {
			name = data.Name + " " + stage.Name + " SPV"
		}
		code := binaries[stage.Name]
		if len(code) == 0 {
			return "", fmt.Errorf("missing %s SPIR-V", stage.Name)
		}
		key, err := b.Asset(*stage.SPV, name, code, content_database.Spv{})
		if err != nil {
			return "", err
		}
		*stage.SPV = key
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	name := ""
	if graphName != "" {
		name = graphName + " Shader"
	} else if id == "" {
		name = data.Name
	}
	return b.Asset(id, name, raw, content_database.Shader{})
}
