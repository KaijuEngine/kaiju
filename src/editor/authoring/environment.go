package authoring

import (
	"fmt"
	"path"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/lighting"
)

// LightingAsset is a source import into a draft. Probe zero selects the world
// environment. The resulting profile is self-contained in the exported game.
type LightingAsset struct {
	Path   string `json:"path"`
	Probe  int    `json:"probe"`
	Remove bool   `json:"remove"`
}

func (d *Document) ImportLighting(p lighting.Profile, asset LightingAsset, lut bool) (lighting.Profile, error) {
	if asset.Probe < 0 || asset.Probe > len(p.Reflections.Probes) || lut && asset.Probe != 0 {
		return p, fmt.Errorf("invalid lighting probe index")
	}
	if asset.Remove == (asset.Path != "") {
		return p, fmt.Errorf("supply either path or remove=true")
	}
	ext, bake, target := ".hdr", lighting.BakeWorldHDR, &p.Reflections.Map
	if lut {
		ext, bake, target = ".cube", lighting.BakeCube, &p.Post.LUT
	} else if asset.Probe != 0 {
		bake = lighting.BakeHDR
		target = &p.Reflections.Probes[asset.Probe-1].Map
	}
	if asset.Remove {
		*target = ""
	} else {
		if d.Files == nil || !strings.HasPrefix(asset.Path, pfs.ContentFolder+"/") || !strings.EqualFold(path.Ext(asset.Path), ext) {
			return p, fmt.Errorf("expected a %s file under Content/", ext)
		}
		if err := db.ValidateSourcePath(d.Files, asset.Path); err != nil {
			return p, err
		}
		f, err := d.Files.Open(asset.Path)
		if err != nil {
			return p, err
		}
		defer f.Close()
		data, err := bake(f)
		if err != nil {
			return p, err
		}
		*target = data
	}
	return p, p.Validate()
}
