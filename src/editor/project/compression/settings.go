// Copyright (c) 2015-present Brent Farris. MIT License.

package compression

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"uuid"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// One small, versioned file lets the inspector and automation commit a
// multi-folder batch atomically. File overrides follow stable asset IDs.
const SettingsPath = "database/texture_compression.json"
const Project = "project"

var Targets = []string{"web", "android", "ios", "windows", "linux", "darwin"}
var Options = map[string][]string{
	"quality":    {"auto", "lossless", "compact"},
	"usage":      {"auto", "color", "normal", "mask", "data", "ui", "mutable"},
	"priority":   {"auto", "download", "memory", "performance"},
	"resolution": {"original", "256", "512", "1024", "2048", "4096", "8192"},
	"mips":       {"full", "base"},
	"format":     {"auto", "raster", "blocks"},
	"delivery":   {"universal", "specialized"},
}

type Fields map[string]string
type Rules map[string]map[string]Fields
type Policy struct {
	Version  int    `json:"version"`
	Rules    Rules  `json:"rules"`
	Revision string `json:"-"`
}
type Change struct {
	Scope  string `json:"scope"`
	Target string `json:"target"`
	Set    Fields `json:"set"`
}
type Effective struct {
	Values  Fields `json:"values"`
	Sources Fields `json:"sources"`
}

func Load(root *pfs.FileSystem) (Policy, error) {
	p := Policy{Version: 1, Rules: Rules{}}
	raw, err := root.ReadFile(SettingsPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return p, err
	}
	if err == nil {
		if err = json.Unmarshal(raw, &p); err != nil {
			return p, err
		}
		if p.Version != 1 || p.Rules == nil {
			return p, errors.New("unsupported texture compression settings")
		}
		for scope, targets := range p.Rules {
			for t, fields := range targets {
				if err = (Change{scope, t, fields}).validate(); err != nil {
					return p, err
				}
			}
		}
	}
	p.Revision = fmt.Sprintf("%x", sha256.Sum256(raw))
	return p, nil
}

func (c Change) validate() error {
	if c.Scope == "" || len(c.Set) == 0 {
		return errors.New("scope and one or more settings required")
	}
	if c.Target != "all" && !slices.Contains(Targets, c.Target) {
		return fmt.Errorf("unknown texture target %q", c.Target)
	}
	for k, v := range c.Set {
		choices, ok := Options[k]
		if !ok || v != "inherit" && !slices.Contains(choices, v) {
			return fmt.Errorf("invalid compression %s %q", k, v)
		}
		if k == "delivery" && (c.Target != "web" || c.Scope != Project) {
			return errors.New("delivery belongs to the Web project settings")
		}
	}
	return nil
}
func (p Policy) With(changes []Change, assets []db.CachedContent) (Policy, error) {
	scopes := map[string]bool{Project: true}
	for _, a := range assets {
		if !a.IsTexture() || a.Missing {
			continue
		}
		scopes[a.Id()] = true
		for d := path.Dir(filepath.ToSlash(a.Path)); d != "." && d != "/"; d = path.Dir(d) {
			scopes[d] = true
		}
	}
	next := Policy{Version: 1, Rules: Rules{}, Revision: p.Revision}
	for k, v := range p.Rules {
		next.Rules[k] = map[string]Fields{}
		for t, f := range v {
			next.Rules[k][t] = Fields{}
			for field, value := range f {
				next.Rules[k][t][field] = value
			}
		}
	}
	for _, c := range changes {
		if err := c.validate(); err != nil {
			return p, err
		}
		if !scopes[c.Scope] {
			return p, fmt.Errorf("missing texture ID or folder %q", c.Scope)
		}
		if next.Rules[c.Scope] == nil {
			next.Rules[c.Scope] = map[string]Fields{}
		}
		ts := next.Rules[c.Scope]
		if ts[c.Target] == nil {
			ts[c.Target] = Fields{}
		}
		for k, v := range c.Set {
			if v == "inherit" {
				delete(ts[c.Target], k)
			} else {
				ts[c.Target][k] = v
			}
		}
		if len(ts[c.Target]) == 0 {
			delete(ts, c.Target)
		}
		if len(ts) == 0 {
			delete(next.Rules, c.Scope)
		}
	}
	return next, nil
}

func (p Policy) Save(root *pfs.FileSystem) (Policy, error) {
	root.Lock(SettingsPath)
	defer root.Unlock(SettingsPath)
	current, err := Load(root)
	if err != nil {
		return p, err
	}
	if p.Revision == "" || p.Revision != current.Revision {
		return p, errors.New("texture settings changed, review again")
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return p, err
	}
	raw = append(raw, '\n')
	temp := SettingsPath + "." + uuid.NewV7().String()
	if err = root.WriteFile(temp, raw, 0644); err != nil {
		return p, err
	}
	if err = root.Rename(temp, SettingsPath); err != nil {
		root.Remove(temp)
		return p, err
	}
	p.Revision = fmt.Sprintf("%x", sha256.Sum256(raw))
	return p, nil
}

func (p Policy) Resolve(a db.CachedContent, target string) Effective {
	e := Effective{Fields{"mips": "full", "resolution": "original", "priority": "auto", "usage": "auto", "quality": "auto", "format": "auto", "delivery": "universal"}, Fields{}}
	for k := range e.Values {
		e.Sources[k] = "default"
	}
	apply := func(scope string) {
		for _, t := range []string{"all", target} {
			for k, v := range p.Rules[scope][t] {
				e.Values[k] = v
				e.Sources[k] = scope + " / " + t
			}
		}
	}
	apply(Project)
	if a.Path != "" {
		var dir string
		for _, name := range strings.Split(path.Dir(filepath.ToSlash(a.Path)), "/") {
			dir = path.Join(dir, name)
			apply(dir)
		}
	}
	if a.Id() != "" {
		apply(a.Id())
	}
	if e.Values["priority"] == "auto" {
		switch target {
		case "web":
			e.Values["priority"] = "download"
		case "android", "ios":
			e.Values["priority"] = "memory"
		default:
			e.Values["priority"] = "performance"
		}
	}
	return e
}

func Uses(root *pfs.FileSystem, assets []db.CachedContent) map[string]string {
	uses := map[string]string{}
	for _, a := range assets {
		if a.Config.Type != "Material" || a.Missing {
			continue
		}
		raw, err := root.ReadFile(a.ContentPath())
		if err != nil {
			continue
		}
		var mat struct {
			Textures []struct{ Texture, Label string }
			Program  *struct{ VirtualTextures []json.RawMessage }
		}
		if json.Unmarshal(raw, &mat) != nil {
			continue
		}
		if mat.Program != nil {
			mat.Textures = mat.Textures[:max(0, len(mat.Textures)-2*len(mat.Program.VirtualTextures))]
		}
		for _, binding := range mat.Textures {
			id := binding.Texture
			usage := "unknown"
			switch strings.ToLower(binding.Label) {
			case "basemap", "basecolor", "albedo", "albedomap", "diffuse", "diffusemap", "emissivemap":
				usage = "color"
			case "normalmap", "normal":
				usage = "normal"
			case "ormmap", "roughnessmap", "metallicmap", "occlusionmap":
				usage = "mask"
			}
			if prev := uses[id]; prev != "" && prev != usage {
				usage = "mixed"
			}
			uses[id] = usage
		}
	}
	return uses
}
