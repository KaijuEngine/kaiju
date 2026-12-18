package authoring

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"kaijuengine.com/editor/authoring/dialoguestudio"
	"kaijuengine.com/engine/systems/dialogue"
	"kaijuengine.com/engine/systems/visual2d"
)

func (d *Document) OpenDialogue(name string) (dialoguestudio.File, error) {
	if !dialoguestudio.Enabled(d.Files) {
		return dialoguestudio.File{}, errors.New("enable Dialogue in Settings > Plugins for this project")
	}
	return dialoguestudio.Open(d.Files, name)
}

// Dialogue scripts store stable IDs. Never substitute a similarly named
// entity or asset after a delete or reimport.
func (d *Document) CheckDialogue(doc dialogue.Document) []dialogue.Issue {
	return d.dialogueIssues(doc, nil)
}

func (d *Document) dialogueIssues(doc dialogue.Document, sequences map[string]bool) []dialogue.Issue {
	return doc.Diagnostics(func(kind, id string) bool {
		if kind == "sequence" {
			if sequences != nil {
				return sequences[id]
			}
			loc, err := d.find(id)
			if err != nil || loc.get().Id != id {
				return false
			}
			idx, err := sequenceIndex(loc.get())
			return err == nil && idx >= 0
		}
		if d.Cache == nil {
			return false
		}
		asset, region, part := strings.Cut(id, "#")
		cc, err := d.Cache.Read(asset)
		if err != nil || cc.Missing {
			return false
		}
		switch kind {
		case "voice":
			return !part && (cc.Config.Type == "Sound" || cc.Config.Type == "Music")
		case "portrait":
			if cc.Config.Type == "Texture" {
				return !part
			}
			if cc.Config.Type != "Sprite" {
				return false
			}
			if !part {
				return true
			}
			raw, err := d.spriteBytes(asset)
			if err != nil {
				return false
			}
			sheet, err := visual2d.DecodeSprite(raw, asset)
			if err != nil {
				return false
			}
			_, ok := sheet.Region(region)
			return ok
		}
		return false
	})
}

func (d *Document) SaveDialogue(f dialoguestudio.File) (dialoguestudio.File, error) {
	if !dialoguestudio.Enabled(d.Files) {
		return dialoguestudio.File{}, errors.New("enable Dialogue in Settings > Plugins for this project")
	}
	for _, issue := range d.CheckDialogue(f.Document) {
		if issue.Level == "error" {
			return dialoguestudio.File{}, fmt.Errorf("%s: %s", issue.Code, issue.Message)
		}
	}
	return dialoguestudio.Save(d.Files, f)
}

func (v *projectCheck) validateDialogues() {
	files := v.doc.Files
	dir, err := files.Open(dialoguestudio.Folder)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		v.issue(ValidationIssue{Path: dialoguestudio.Folder}, "dialogue.read", "%v", err)
		return
	}
	defer dir.Close()
	items, err := dir.ReadDir(-1)
	if err != nil {
		v.issue(ValidationIssue{Path: dialoguestudio.Folder}, "dialogue.read", "%v", err)
		return
	}
	for _, item := range items {
		if path.Ext(item.Name()) != ".dialogue" {
			continue
		}
		loc := ValidationIssue{Path: path.Join(dialoguestudio.Folder, item.Name())}
		f, err := dialoguestudio.Open(files, loc.Path)
		if err != nil {
			v.issue(loc, "dialogue.invalid", "%v", err)
			continue
		}
		for _, issue := range v.doc.dialogueIssues(f.Document, v.dialogueSequences) {
			if issue.Level == "error" {
				loc.Field = issue.Node
				v.issue(loc, "dialogue."+issue.Code, "%s", issue.Message)
			}
		}
		data, err := f.Document.Encode()
		if err == nil {
			_, err = dialogue.Decode(data)
		}
		if err != nil {
			v.issue(loc, "dialogue.roundTrip", "%v", err)
		} else {
			v.report.RoundTrips = append(v.report.RoundTrips, loc.Path)
		}
	}
}
