// Package authoring edits stage descriptions independently of a running
// renderer. The live editor supplies the same data from its stage manager.
package authoring

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"uuid"

	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

type Document struct {
	// GIJobs is supplied by a live editor to share cancellable work with MCP.
	GIJobs         *GIJobs
	GIPreview      *lighting.GIBake
	GIPlatform     string
	ProjectPPU     float32
	ProjectDisplay display.Settings
	KeepAssets     string
	// Live settings share immutable override maps with the editor.
	Lighting, SavedLighting lighting.Config
	// The live editor supplies its current snapshot. Offline scripts discover
	// components lazily, without persisting metadata in undo or stage data.
	Bindings project.ComponentBindings
	Stage    stages.Stage
	Name     string
	Cache    *db.Cache
	Files    *pfs.FileSystem
	source   *stageFile
	index    map[string]entitySlot
}

// Clones share the project's file handle and last saved revision. Undoing an
// edit must never rewind the revision used to detect external file changes.
type stageFile struct {
	path   string
	digest [sha256.Size]byte
}

// Open only reads existing project files. An empty selector uses the project's
// entry point, then the last open stage, then an unsaved blank stage.
func Open(root, selector string) (*Document, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	fs := &pfs.FileSystem{Root: r}
	d, err := openDocument(fs, selector)
	if err != nil {
		r.Close()
	}
	return d, err
}

func openDocument(fs *pfs.FileSystem, selector string) (*Document, error) {
	var config struct {
		Display         display.Settings
		PixelsPerUnit   *float32
		EntryPointStage string
		KeepAssets      string
		EditorSettings  struct{ LatestOpenStage string }
	}
	data, err := fs.ReadFile(pfs.ProjectConfigFile)
	if err != nil {
		return nil, fmt.Errorf("open Kaiju project: %w", err)
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("read project settings: %w", err)
	}
	cache, err := db.ReadSources(fs)
	if err != nil {
		return nil, err
	}
	d := &Document{KeepAssets: config.KeepAssets, Cache: cache, Files: fs, source: &stageFile{}, ProjectPPU: textures.DefaultPixelsPerUnit}
	d.ProjectDisplay = config.Display
	if config.PixelsPerUnit != nil {
		if !textures.ValidPPU(*config.PixelsPerUnit) {
			return nil, errors.New("pixels per unit must be finite and positive")
		}
		d.ProjectPPU = *config.PixelsPerUnit
	}
	if selector == "" {
		selector = config.EntryPointStage
	}
	if selector == "" {
		selector = config.EditorSettings.LatestOpenStage
	}
	if selector == "" {
		d.Stage.Id = uuid.NewV4().String()
		d.Name = "Main"
		return d, nil
	}
	cc, err := d.asset(selector, "Stage")
	if err != nil {
		return nil, err
	}
	data, err = fs.ReadFile(cc.Path)
	if err != nil {
		return nil, err
	}
	d.Stage, err = DecodeStage(data)
	if err != nil {
		return nil, fmt.Errorf("invalid stage %s: %w", cc.Path, err)
	}
	d.Stage.Id = cc.Id()
	d.Name = cc.Config.Name
	d.source.path = cc.Path
	d.source.digest = sha256.Sum256(data)
	return d, nil
}

func DecodeStage(data []byte) (stages.Stage, error) { return stages.DecodeJSON(data) }

// NavigationReader shares the resolved product cache for one geometry snapshot.
func (d *Document) NavigationReader() func(string) ([]byte, error) {
	if d.Files == nil || d.Cache == nil {
		return nil
	}
	return d.Cache.NavigationReader(d.Files)
}

// Close releases the handle opened by Open, once all clones are finished.
func (d *Document) Close() {
	if d.source != nil {
		d.Files.Close()
	}
}

// Save persists through the same content database path as the editor. Only
// the caller enforcing write permissions may invoke this method.
func (d *Document) Save() error {
	f := d.source
	if f == nil {
		return errors.New("save live stages through the editor")
	}
	raw, err := json.Marshal(d.Stage.ToMinimized())
	if err != nil {
		return err
	}
	release, err := acquireLock(d.Files.Root)
	if err != nil {
		return err
	}
	defer release()
	if f.path != "" {
		before, err := d.Files.ReadFile(f.path)
		if err != nil {
			return err
		}
		m, err := db.ReadManifest(d.Files, path.Dir(f.path))
		if err != nil {
			return err
		}
		id := m.Files[path.Base(f.path)].ID
		if sha256.Sum256(before) != f.digest || id != "" && id != d.Stage.Id {
			return fmt.Errorf("save conflict: %s changed on disk, reopen the stage", f.path)
		}
	}
	cc, err := db.SaveDocument(d.Name, d.Stage.Id, raw, db.Stage{}, d.Files, d.Cache)
	if err != nil {
		return err
	}
	d.Stage.Id, d.Name = cc.Id(), cc.Config.Name
	f.path = cc.Path
	data, err := d.Files.ReadFile(f.path)
	if err != nil {
		return err
	}
	f.digest = sha256.Sum256(data)
	if err := d.setEntryPoint(); err != nil {
		return fmt.Errorf("stage saved but project entry point update failed: %w", err)
	}
	return d.refreshDebugLocked()
}

// RefreshDebug reloads the committed sources. An import may have replaced a
// whole mesh family and the authoring snapshot deliberately uses raw sources.
func (d *Document) RefreshDebug() error {
	if d.source == nil {
		return nil
	}
	release, err := acquireLock(d.Files.Root)
	if err != nil {
		return err
	}
	defer release()
	return d.refreshDebugLocked()
}

func (d *Document) refreshDebugLocked() error {
	var settings struct{ EntryPointStage string }
	data, err := d.Files.ReadFile(pfs.ProjectConfigFile)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return err
	}
	if err := db.RefreshDebugIndex(d.Files, stages.EntryPointAssetKey, settings.EntryPointStage); err != nil {
		return fmt.Errorf("content saved but debug assets are stale: %w", err)
	}
	return nil
}

// Preserve unrelated and future settings when filling an empty entry point.
func (d *Document) setEntryPoint() error {
	raw, err := d.Files.ReadFile(pfs.ProjectConfigFile)
	if err != nil {
		return err
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(raw, &settings); err != nil {
		return err
	}
	if settings == nil {
		return errors.New("expected project settings object")
	}
	key := "EntryPointStage"
	for name, v := range settings {
		if strings.EqualFold(name, key) {
			key = name
			var current string
			if err := json.Unmarshal(v, &current); err != nil {
				return err
			}
			if current != "" {
				return nil
			}
			break
		}
	}
	settings[key], err = json.Marshal(d.Stage.Id)
	if err != nil {
		return err
	}
	return d.writeProjectSettings(settings)
}

func (d *Document) writeProjectSettings(settings map[string]json.RawMessage) error {
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	temp := pfs.DatabaseFolder + "/.project-" + uuid.NewV4().String()
	if err = d.Files.WriteFile(temp, append(raw, '\n'), 0644); err != nil {
		return err
	}
	if err = d.Files.Rename(temp, pfs.ProjectConfigFile); err != nil {
		d.Files.Remove(temp)
	}
	return err
}

func (d *Document) Clone() *Document {
	next := *d
	next.index = nil
	next.Stage.Entities = cloneEntities(d.Stage.Entities)
	return &next
}

func cloneEntities(src []stages.EntityDescription) []stages.EntityDescription {
	list := slices.Clone(src)
	for i := range list {
		e := &list[i]
		e.Textures = slices.Clone(e.Textures)
		e.Children = cloneEntities(e.Children)
		// Runtime pointers are rebuilt from the serialized bindings by the host.
		e.RawDataBinding = nil
		e.DataBinding = slices.Clone(e.DataBinding)
		for j := range e.DataBinding {
			b := &e.DataBinding[j]
			if b.Fields != nil {
				b.Fields = cloneValue(b.Fields).(map[string]any)
			}
		}
		e.ShaderData = slices.Clone(e.ShaderData)
		for j := range e.ShaderData {
			e.ShaderData[j].Value = cloneValue(e.ShaderData[j].Value)
		}
	}
	return list
}

func cloneValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(val))
		for k, v := range val {
			m[k] = cloneValue(v)
		}
		return m
	case []any:
		out := make([]any, len(val))
		for i, v := range val {
			out[i] = cloneValue(v)
		}
		return out
	default:
		return val
	}
}

func (d *Document) asset(key, kind string) (db.CachedContent, error) {
	var found db.CachedContent
	if d.Cache == nil {
		return found, errors.New("project assets unavailable")
	}
	if key == "" {
		return found, errors.New("asset name or id required")
	}
	if cc, err := d.Cache.Read(key); err == nil && !cc.Missing && (kind == "" || cc.MatchesType(kind)) {
		return cc, nil
	}
	for _, cc := range d.Cache.List() {
		if cc.Missing || kind != "" && !cc.MatchesType(kind) {
			continue
		}
		// Embedded textures share their model's source path. Use their ID or
		// display name to address them, and reserve the path for the model.
		if cc.Config.Name == key || !cc.Virtual && (cc.Path == key || strings.TrimPrefix(cc.Path, pfs.ContentFolder+"/") == key) {
			if found.Id() != "" {
				return found, localization.Errorf("ambiguous asset %q, specify its ID", key)
			}
			found = cc
		}
	}
	if found.Id() == "" {
		return found, localization.Errorf("asset %q not found", key)
	}
	return found, nil
}

func assetInfo(cc db.CachedContent) map[string]any {
	return map[string]any{"id": cc.Id(), "name": cc.Config.Name, "path": cc.Path, "kind": cc.Config.Type, "missing": cc.Missing, "virtual": cc.Virtual, "dependencies": slices.Clone(cc.Dependencies)}
}

func (d *Document) PixelsPerUnit() float32 {
	if textures.ValidPPU(d.ProjectPPU) {
		return d.ProjectPPU
	}
	return textures.DefaultPixelsPerUnit
}

// SetProjectPPU changes just one field, preserving unknown settings and pending editor changes.
func (d *Document) SetProjectPPU(a args) (args, error) {
	v, ok := argFloat(a, "pixelsPerUnit")
	ppu := float32(v)
	if !ok || !textures.ValidPPU(ppu) {
		return nil, errors.New("pixelsPerUnit must be finite and positive")
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	raw, err := d.Files.ReadFile(pfs.ProjectConfigFile)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("expected project settings object")
	}
	previous := float32(textures.DefaultPixelsPerUnit)
	key := "PixelsPerUnit"
	for k, value := range fields {
		if strings.EqualFold(k, key) {
			key = k
			if err := json.Unmarshal(value, &previous); err != nil {
				return nil, err
			}
			break
		}
	}
	if previous != d.PixelsPerUnit() {
		return nil, errors.New("project PPU changed or has unsaved edits, reload and retry")
	}
	fields[key], err = json.Marshal(ppu)
	if err != nil {
		return nil, err
	}
	if err = d.writeProjectSettings(fields); err != nil {
		return nil, err
	}
	d.ProjectPPU = ppu
	return args{"pixelsPerUnit": ppu}, nil
}
