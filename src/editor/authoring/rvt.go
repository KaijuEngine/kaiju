package authoring

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

type RVTSource struct {
	ID          string   `json:"id"`
	Path        string   `json:"path"`
	Revision    string   `json:"revision"`
	Settings    vt.Asset `json:"settings"`
	BakedLevels int      `json:"bakedLevels"`
	BakedBytes  int      `json:"bakedBytes"`
	BakeIssue   string   `json:"bakeIssue,omitempty"`
}

func (d *Document) checkRVTPath(file string) error {
	if d == nil || d.Files == nil || d.Cache == nil {
		return errors.New("RVT assets require an open project")
	}
	if !strings.HasPrefix(file, "Content/") || path.Ext(file) != ".rvt" {
		return errors.New("expected a .rvt path under Content/")
	}
	return db.ValidateSourcePath(d.Files, file)
}

func (d *Document) OpenRVT(file, id string) (RVTSource, error) {
	if file == "" && id == "" {
		return RVTSource{Settings: vt.DefaultAsset()}, nil
	}
	if file != "" && id != "" {
		return RVTSource{}, errors.New("use one RVT path or ID")
	}
	if d == nil || d.Files == nil || d.Cache == nil {
		return RVTSource{}, errors.New("RVT assets require a project")
	}
	cc, err := d.asset(file+id, "RVT")
	if err != nil {
		return RVTSource{}, err
	}
	if cc.Virtual || cc.Product != "" || file != "" && file != cc.Path || id != "" && id != cc.Id() {
		return RVTSource{}, errors.New("expected exact RVT source path or ID")
	}
	if err := d.checkRVTPath(cc.Path); err != nil {
		return RVTSource{}, err
	}
	raw, err := d.Files.ReadFile(cc.Path)
	if err != nil {
		return RVTSource{}, err
	}
	cfg, err := vt.DecodeAsset(raw)
	if err != nil {
		return RVTSource{}, err
	}
	bake, err := db.ReadRVTBake(d.Files, cc.Id())
	if err != nil {
		return RVTSource{}, err
	}
	src := RVTSource{ID: cc.Id(), Path: cc.Path, Revision: rvtRevision(raw, bake), Settings: cfg, BakedBytes: len(bake)}
	if bake != nil {
		if src.BakedLevels, err = terrainvt.BakeInfo(bake); err != nil {
			src.BakeIssue = err.Error()
		}
	}
	return src, nil
}

func rvtRevision(raw, bake []byte) string {
	revision := fmt.Sprintf("%x", sha256.Sum256(raw))
	if bake != nil {
		revision += fmt.Sprintf("-%x", sha256.Sum256(bake))
	}
	return revision
}

// SaveRVT uses the same optimistic revision check for Content and automation.
func (d *Document) SaveRVT(ctx context.Context, src RVTSource) (args, error) {
	if err := d.checkRVTPath(src.Path); err != nil {
		return nil, err
	}
	if (src.ID == "") != (src.Revision == "") {
		return nil, errors.New("editing requires an RVT ID and source revision")
	}
	src.Settings.AlignBorder()
	raw, err := vt.EncodeAsset(src.Settings)
	if err != nil {
		return nil, err
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := args{"path": src.Path, "kind": "RVT", "revision": fmt.Sprintf("%x", sha256.Sum256(raw))}
	if src.ID == "" {
		cc, err := db.CreateDocumentAt(d.Files, d.Cache, src.Path, raw)
		if err != nil {
			return nil, err
		}
		out["id"], out["ids"] = cc.Id(), []string{cc.Id()}
		return out, nil
	}
	dir := path.Dir(src.Path)
	key := db.ManifestPath(dir)
	d.Files.Lock(key)
	defer d.Files.Unlock(key)
	manifest, err := db.ReadManifest(d.Files, dir)
	if err != nil {
		return nil, err
	}
	current, err := d.OpenRVT("", src.ID)
	if err != nil || current.Path != src.Path || current.Revision != src.Revision || manifest.Files[path.Base(src.Path)].ID != src.ID {
		return nil, errors.New("RVT source moved or changed, reopen before saving")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, suffix, ok := strings.Cut(current.Revision, "-"); ok {
		out["revision"] = out["revision"].(string) + "-" + suffix
	}
	if err := d.Cache.WriteDocument(d.Files, src.ID, raw); err != nil {
		return nil, err
	}
	out["id"], out["updated"] = src.ID, true
	return out, nil
}

// FitRVT accepts either explicit Stage selection IDs or a published terrain
// root. World bounds include transformed descendants. A margin is useful for
// flat writers and for receivers on the boundary.
func (d *Document) FitRVT(id string, selection []string, terrain string, padding matrix.Float) (args, error) {
	if (len(selection) == 0) == (terrain == "") {
		return nil, errors.New("choose selection or a terrain root")
	}
	if padding < 0 || matrix.IsInf(padding, 0) || matrix.IsNaN(padding) {
		return nil, errors.New("expected finite nonnegative padding")
	}
	l, err := d.find(id)
	if err != nil {
		return nil, err
	}
	volume := false
	for _, binding := range l.get().DataBinding {
		if binding.RegistraionKey == response.RVTVolumeKey() {
			volume = true
			break
		}
	}
	if !volume {
		return nil, errors.New("select an entity with an RVTVolume component")
	}
	if terrain != "" {
		selection = []string{terrain}
	}
	var lo, hi matrix.Vec3
	for i, input := range selection {
		b, err := d.StageBounds(args{"id": input})
		if err != nil {
			return nil, err
		}
		a, z := b["min"].(matrix.Vec3), b["max"].(matrix.Vec3)
		if i == 0 {
			lo, hi = a, z
			continue
		}
		for j := range 3 {
			lo[j] = min(lo[j], a[j])
			hi[j] = max(hi[j], z[j])
		}
	}
	size := matrix.NewVec3XYZ(padding)
	lo, hi = lo.Subtract(size), hi.Add(size)
	config := args{"Minimum": lo, "Maximum": hi}
	if _, err = d.Call("stage.set", args{"id": l.id(), "components": args{"rvtVolume": config}}); err != nil {
		return nil, err
	}
	return args{"id": l.id(), "min": lo, "max": hi}, nil
}
