package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// ContentGuidChange describes one committed change and the other assets it edits.
type ContentGuidChange struct {
	From, To string
	Affected []string
}

var guidStem = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var reservedGuid = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)

func normalizeGuid(from, input string) (string, error) {
	ext := filepath.Ext(from)
	stem := strings.TrimSuffix(input, ext)
	if !guidStem.MatchString(stem) || reservedGuid.MatchString(stem) {
		return "", fmt.Errorf("enter a valid ID using letters, numbers, hyphens or underscores and keep the original extension %q", ext)
	}
	return stem + ext, nil
}

func (p *Project) ChangeContentGuid(from, to string) error {
	_, err := p.ChangeContentGuidChecked(from, to, nil)
	return err
}

// ChangeContentGuidChecked lets live workspaces veto a prepared change before
// anything is written. The callback must not start another GUID change.
func (p *Project) ChangeContentGuidChecked(from, input string, check func(ContentGuidChange) error) (ContentGuidChange, error) {
	p.guidMu.Lock()
	defer p.guidMu.Unlock()
	var change ContentGuidChange
	cc, err := p.cacheDatabase.Read(from)
	if err != nil {
		return change, err
	}
	if input == from {
		return ContentGuidChange{From: from, To: from}, nil
	}
	to, err := normalizeGuid(from, input)
	if err != nil {
		return change, err
	}
	change.From, change.To = from, to
	if from == to {
		return change, nil
	}
	next := pfs.AsContentPath(filepath.Join(filepath.Dir(cc.ContentPath()), to))
	cfg := next.ToConfigPath().String()
	for _, path := range []string{next.String(), cfg} {
		if _, err := p.fileSystem.Lstat(path); err == nil {
			return change, fmt.Errorf("destination already exists: %s", path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return change, err
		}
	}
	entries, err := p.cacheDatabase.Snapshot()
	if err != nil {
		return change, err
	}
	var files []guidFile
	var blockers []string
	for _, entry := range entries {
		id := entry.Id()
		if strings.EqualFold(id, to) || entry.Config.LinkedId == to {
			return change, db.DuplicateIdError{Id: to}
		}
		own := id == from
		affected := false
		if own || entry.Config.LinkedId == from {
			dest := entry.Path
			if own {
				dest = cfg
			}
			edit := guidFile{path: entry.Path, dest: dest}
			if entry.Config.LinkedId == from {
				data, err := p.fileSystem.ReadFile(entry.Path)
				if err != nil {
					return change, err
				}
				var fields map[string]json.RawMessage
				if err = json.Unmarshal(data, &fields); err != nil {
					return change, err
				}
				if fields == nil {
					return change, fmt.Errorf("invalid configuration: %s", entry.Path)
				}
				fields["LinkedId"], _ = json.Marshal(to)
				edit.original = data
				edit.data, err = json.Marshal(fields)
				if err != nil {
					return change, err
				}
				affected = true
			}
			files = append(files, edit)
		}
		edit, blocked, err := p.guidReferenceEdit(entry, change)
		if err != nil {
			return change, fmt.Errorf("checking %s: %w", entry.ContentPath(), err)
		}
		if blocked {
			blockers = append(blockers, fmt.Sprintf("%s (%s, unsupported reference)", entry.ContentPath(), entry.Config.Type))
		}
		if own || edit.data != nil {
			edit.path = entry.ContentPath()
			edit.dest = edit.path
			if own {
				edit.dest = next.String()
			}
			files = append(files, edit)
			affected = true
		}
		if affected && !own {
			change.Affected = append(change.Affected, id)
		}
	}
	err = p.findReferencesCode(from, func(ref ContentReference) { blockers = append(blockers, ref.Id+" (source code)") })
	if err != nil {
		return change, err
	}
	if len(blockers) > 0 {
		sort.Strings(blockers)
		return change, fmt.Errorf("update these references manually before changing the ID:\n%s", strings.Join(blockers, "\n"))
	}
	settings := p.Settings
	if settings.EntryPointStage == from {
		settings.EntryPointStage = to
	}
	if settings.EditorSettings.LatestOpenStage == from {
		settings.EditorSettings.LatestOpenStage = to
	}
	if settings != p.Settings {
		data, err := json.Marshal(settings)
		if err != nil {
			return change, err
		}
		files = append(files, guidFile{path: pfs.ProjectConfigFile, dest: pfs.ProjectConfigFile, data: data})
	}
	if check != nil {
		if err := check(change); err != nil {
			return change, err
		}
	}
	err = commitGuidFiles(&p.fileSystem, files, func() error { return p.cacheDatabase.CommitGuid(from, cfg) })
	if err == nil && settings != p.Settings {
		p.Settings = settings
	}
	return change, err
}

// A nil replacement is a pure rename. Keep large binary assets on disk.
type guidFile struct {
	path, dest     string
	original, data []byte
	temp, backup   string
	installed      bool
}

func (e *guidFile) unchanged(root guidFS) error {
	if e.original == nil {
		return nil
	}
	data, err := root.ReadFile(e.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, e.original) {
		return fmt.Errorf("%s changed during the rename", e.path)
	}
	return nil
}
