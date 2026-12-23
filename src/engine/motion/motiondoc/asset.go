package motiondoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/engine/assets"
)

// Load reads a .kmotion by Content ID, including any linked compositions.
// The caller owns the returned Canvas and must close it on the host thread.
func Load(db assets.Database, id string, overrides map[string]any) (*Composition, error) {
	if db == nil || !assetID(id) {
		return nil, errors.New("motion: expected a database and Content ID")
	}
	data, err := db.Read(id)
	if err != nil {
		return nil, err
	}
	return CompileAsset(data, db, overrides)
}

func assetID(s string) bool {
	return s != "" && s != "." && len(s) <= 128 && !strings.ContainsAny(s, "/\\:\x00") && !strings.Contains(s, "..")
}

// CompileAsset compiles a versioned Content document. Images and linked
// documents are looked up by ID only. No frame scripts run during loading.
func CompileAsset(data []byte, db assets.Database, overrides map[string]any) (*Composition, error) {
	l := assetLoader{db: db}
	return l.compile(data, overrides)
}

// References validates a .kmotion without loading its dependencies and
// reports direct Content references in first-use order, excluding stock media.
func References(data []byte) (textures, motions []string, err error) {
	l := assetLoader{inspect: true}
	c, err := l.compile(data, nil)
	if err != nil {
		return nil, nil, err
	}
	c.Canvas.Close()
	return l.textures, l.motions, nil
}

// Upgrade makes an independent Content source from a legacy drawing. Reserve
// all authored IDs before assigning deterministic ones to anonymous objects.
// Never infer editable source from the sampled pose.
func Upgrade(data []byte) ([]byte, error) {
	d, err := Decode(data)
	if err != nil {
		return nil, err
	}
	if _, ok := d["version"]; !ok {
		c, err := BuildWithImages(d, assetID)
		if err != nil {
			return nil, err
		}
		c.Close()
		d["version"] = Version
		assignShapeIDs(d["shapes"])
		tracks, _ := d["tracks"].([]any)
		for i, v := range tracks {
			v.(map[string]any)["id"] = fmt.Sprintf("track%d", i+1)
		}
	}
	out, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(out) > 8<<20 {
		out, err = json.Marshal(d)
		if err != nil {
			return nil, err
		}
	}
	if _, _, err := References(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Reserve existing names throughout the validated tree first so a generated
// ID cannot shadow a later sibling or a nested script object.
func assignShapeIDs(items any) {
	used := map[string]bool{}
	var anonymous []map[string]any
	var collect func(any)
	collect = func(raw any) {
		shapes, _ := raw.([]any)
		for _, v := range shapes {
			s := v.(map[string]any)
			if id, ok := s["id"].(string); ok {
				used[id] = true
			} else {
				anonymous = append(anonymous, s)
			}
			collect(s["children"])
		}
	}
	collect(items)
	n := 0
	for _, s := range anonymous {
		for {
			n++
			id := fmt.Sprintf("shape%d", n)
			if !used[id] {
				s["id"] = id
				break
			}
		}
	}
}

type cachedSource struct {
	doc  Document
	size int
}

type assetLoader struct {
	db assets.Database
	// A playback instance retains decoded source for rebinding parameters.
	// resolve always makes a private copy before lowering or expanding IDs.
	documents                map[string]cachedSource
	inspect                  bool
	textures, motions, stack []string
	bytes, shapes            int
}

func (l *assetLoader) image(id string) bool {
	if l.inspect {
		if !slices.Contains(l.textures, id) {
			l.textures = append(l.textures, id)
		}
		return true
	}
	return l.db != nil && l.db.Exists(id)
}

func (l *assetLoader) compile(data []byte, overrides map[string]any) (*Composition, error) {
	d, meta, err := l.expand(data, overrides, "")
	if err != nil {
		return nil, err
	}
	if l.inspect && len(l.motions) > 0 {
		// With no explicit duration the last linked track may set the end.
		// Final timing bounds are checked when loading the linked sources.
		meta.Canvas, err = buildResolved(d, meta.Parameters, l.image)
	} else {
		err = meta.build(d, l.image)
	}
	if err != nil {
		return nil, err
	}
	meta.Canvas.SetAssets(l.db)
	return meta, nil
}
