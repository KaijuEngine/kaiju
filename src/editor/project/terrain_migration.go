package project

import (
	"errors"
	"fmt"
	"io/fs"

	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

// MigrateTerrainSources promotes pre-Content documents once, after the editor
// acquires its project lock. Only exact copies can retire a legacy source.
// A failure on one document must not prevent opening the rest of the project.
func (p *Project) MigrateTerrainSources() error {
	root := p.fileSystem.Root
	legacy, err := terrain.LegacyPaths(root)
	if err != nil || len(legacy) == 0 {
		return err
	}

	// Match by the document ID used by published Stage objects, never by
	// filename or Content GUID. A previous import may already have moved.
	existing := make(map[string][]string)
	for _, cc := range p.cacheDatabase.ListByType((db.Terrain{}).TypeName()) {
		if !cc.Missing {
			if id, err := terrain.SourceID(root, cc.Path); err == nil {
				existing[id] = append(existing[id], cc.Path)
			}
		}
	}

	var failures []error
	for _, src := range legacy {
		if err := p.migrateTerrainSource(src, existing); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", src, err))
		}
	}
	return errors.Join(failures...)
}

func (p *Project) migrateTerrainSource(src string, existing map[string][]string) error {
	files := &p.fileSystem
	if err := db.ValidateSourcePath(files, src); err != nil {
		return err
	}
	backup := src + ".migrated"
	if _, err := files.Lstat(backup); err == nil {
		return fmt.Errorf("a prior migration backup exists at %s", backup)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if info, err := files.Stat(src); err != nil {
		return err
	} else if info.Size() > terrain.MaxSourceBytes {
		return fmt.Errorf("terrain source exceeds %d bytes", terrain.MaxSourceBytes)
	}
	id, err := terrain.SourceID(files.Root, src)
	if err != nil {
		return err
	}
	switch matches := existing[id]; len(matches) {
	case 0:
		data, err := files.ReadFile(src)
		if err != nil {
			return err
		}
		// Register the exact original bytes and a separate Content ID.
		// CreateDocumentAt rejects occupied filenames and reserved IDs.
		dest := terrain.DefaultPath(terrain.SourceName(src))
		if _, err := db.CreateDocumentAt(files, &p.cacheDatabase, dest, data); err != nil {
			return fmt.Errorf("create %s: %w", dest, err)
		}
		existing[id] = []string{dest}
		return terrain.ArchiveLegacy(files.Root, src, dest)
	case 1:
		// Resume an interrupted migration without replacing the asset,
		// changing its Content GUID, or installing a second copy.
		return terrain.ArchiveLegacy(files.Root, src, matches[0])
	default:
		return fmt.Errorf("multiple terrain assets share document ID %s: %v", id, matches)
	}
}
