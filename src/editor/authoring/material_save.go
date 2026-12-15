package authoring

import (
	"context"
	"errors"
	"path"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// CheckStudioPath rejects aliases before starting an expensive material build.
func (d *Document) CheckStudioPath(file string) error {
	if d == nil || d.Files == nil || d.Cache == nil {
		return errors.New("material assets require a project")
	}
	if !strings.HasPrefix(file, pfs.ContentFolder+"/") || path.Ext(file) != ".material" {
		return errors.New("expected a .material file under Content/")
	}
	return db.ValidateSourcePath(d.Files, file)
}

// WriteStudio compares the editable revision inside the project write lock.
// The native compiler runs outside this critical section and the editor thread.
func (d *Document) WriteStudio(ctx context.Context, file, id, base string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return err
		}
		defer release()
	}
	if err := d.CheckStudioPath(file); err != nil {
		return err
	}
	if base == "" {
		_, err := db.CreateDocumentAtWithID(d.Files, d.Cache, file, id, raw)
		return err
	}
	dir := path.Dir(file)
	key := db.ManifestPath(dir)
	d.Files.Lock(key)
	defer d.Files.Unlock(key)
	manifest, err := db.ReadManifest(d.Files, dir)
	if err != nil {
		return err
	}
	current, asset, source, err := d.OpenStudio(id)
	if err != nil {
		return err
	}
	if asset != id || source != file || manifest.Files[path.Base(file)].ID != id || ms.Revision(current) != base {
		return errors.New("material changed on disk, reopen it or save a copy")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return d.Cache.WriteDocument(d.Files, id, raw)
}
