package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring/dialoguestudio"
	"kaijuengine.com/engine/systems/dialogue"
)

var dialogueMethods = []method{
	table("dialogue.open", session.Read, "kaiju.dialogue.open{} reads the saved project dialogue, path and revision. Defaults to src/gameplay/dialogue/Main.dialogue. Enable Dialogue in Settings > Plugins first.", dialogueOperation),
	table("dialogue.validate", session.Read, "kaiju.dialogue.validate{document=doc} checks a draft or saved path against assets and active Stage sequences. Returns valid and issues, including unreachable nodes and missing translations.", dialogueOperation),
	table("dialogue.preview", session.Read, "kaiju.dialogue.preview{node='intro',choice='wait',locale='fr',flags={ticket=true}} follows a choice. Omit choice to inspect a line and omit node to start. Accepts document or path.", dialogueOperation),
	table("dialogue.export_script", session.Read, "kaiju.dialogue.export_script{path=path} returns editable UTF-8 script text including metadata. Accepts a document instead.", dialogueOperation),
	table("dialogue.import_script", session.Read, "kaiju.dialogue.import_script{script=text} returns a draft document without saving. Check dialogue.validate before saving.", dialogueOperation),
	table("dialogue.save", session.Save, "kaiju.dialogue.save{path=path,revision=revision,document=doc} saves a complete dialogue. Use the revision from dialogue.open or omit it for a new file. Requires project save permission.", dialogueOperation),
}

func dialogueOperation(b *batch, name string, args Args) (any, error) {
	if !dialoguestudio.Enabled(b.doc.Files) {
		return nil, errors.New("enable Dialogue in Settings > Plugins for this project")
	}
	var opt struct {
		Path, Revision, Node, Locale, Script string
		Choice                               *string
		Flags                                map[string]bool
		Document                             *dialogue.Document
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&opt); err != nil {
		return nil, err
	}
	if name == "dialogue.import_script" {
		return dialogue.ImportScript([]byte(opt.Script))
	}
	if opt.Path == "" {
		opt.Path = dialoguestudio.DefaultPath
	}
	if name == "dialogue.save" {
		if opt.Document == nil {
			return nil, errors.New("provide the complete dialogue document")
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
		f := dialoguestudio.File{Path: opt.Path, Revision: opt.Revision, Document: *opt.Document}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if guard, ok := b.a.(interface{ CheckDialogueWrite(string) error }); ok {
				if err := guard.CheckDialogueWrite(f.Path); err != nil {
					return nil, err
				}
			}
			saved, err := d.SaveDialogue(f)
			if err != nil {
				return nil, err
			}
			return Args{"path": saved.Path, "revision": saved.Revision}, nil
		}
		return true, nil
	}
	if name == "dialogue.open" || opt.Document == nil {
		file, err := b.doc.OpenDialogue(opt.Path)
		if err != nil {
			return nil, err
		}
		if name == "dialogue.open" {
			return file, nil
		}
		opt.Document = &file.Document
	}
	doc := opt.Document
	switch name {
	case "dialogue.validate":
		issues := b.doc.CheckDialogue(*doc)
		valid := true
		for _, issue := range issues {
			if issue.Level == "error" {
				valid = false
			}
		}
		return Args{"valid": valid, "issues": issues}, nil
	case "dialogue.preview":
		if opt.Choice != nil {
			return doc.Advance(opt.Node, *opt.Choice, opt.Locale, opt.Flags)
		}
		return doc.Line(opt.Node, opt.Locale, opt.Flags)
	case "dialogue.export_script":
		raw, err := doc.ExportScript()
		return string(raw), err
	}
	return nil, fmt.Errorf("unknown dialogue operation %q", name)
}
