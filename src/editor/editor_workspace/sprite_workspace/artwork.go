package sprite_workspace

import (
	"fmt"
	"path"
	"strings"

	"kaijuengine.com/editor/authoring"
)

func (w *Workspace) artworkCommand(action string) {
	if action == "artworkCancel" {
		w.mode = ""
		w.artwork = nil
		w.refresh()
		return
	}
	if w.preview != nil || w.model != nil && w.model.Dirty() {
		w.status("Save or revert the open sprite before importing.")
		return
	}
	req := authoring.ArtworkRequest{Path: w.input("artworkPath")}
	if req.Path == "" && w.model != nil {
		req.Path = w.model.Path()
	}
	source := w.input("artworkSource")
	if source != "" {
		switch strings.ToLower(path.Ext(source)) {
		case ".psd", ".json":
			req.Source = source
		default:
			for _, name := range strings.Split(source, ",") {
				req.Images = append(req.Images, strings.TrimSpace(name))
			}
		}
	}
	files, cache := w.ed.ProjectFileSystem(), w.ed.Cache()
	if action == "artworkPreview" {
		w.artwork = nil
		w.text("artworkChanges", " ")
		preview, err := authoring.PreviewArtwork(files, cache, req)
		if err != nil {
			w.report(err)
			return
		}
		w.artwork = preview
		w.text("artworkChanges", artworkSummary(preview))
		w.status(fmt.Sprintf("Changes %d   Warnings %d   Review before applying.", len(preview.Changes), len(preview.Warnings)))
		return
	}
	if w.artwork == nil {
		w.status("Preview the import first.")
		return
	}
	req.Revision = w.artwork.Revision
	preview, err := authoring.PreviewArtwork(files, cache, req)
	if err != nil {
		w.report(err)
		return
	}
	model, err := preview.ApplyTo(files, cache)
	if err != nil {
		w.report(err)
		return
	}
	load, err := w.prepare(model, "")
	if err != nil {
		w.report(err)
		return
	}
	w.mode = ""
	w.artwork = nil
	if err = load(); err != nil {
		w.report(err)
		return
	}
	if len(preview.Added) > 0 {
		w.ed.Events().OnContentAdded.Execute(preview.Added)
	}
	id := model.Document().ContentID
	w.ed.Events().OnContentRefreshed.Execute([]string{id})
	w.ed.Events().OnContentChangesSaved.Execute(id)
	w.status("Imported " + model.Path())
}

func artworkSummary(p *authoring.ArtworkPreview) string {
	out := append([]string{}, p.Warnings...)
	for _, item := range p.Changes {
		s := item.Action + " " + item.Name
		if len(item.Fields) > 0 {
			s += " · " + strings.Join(item.Fields, ", ")
		}
		if len(item.Overrides) > 0 {
			s += " (kept " + strings.Join(item.Overrides, ", ") + ")"
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return "Up to date."
	}
	return strings.Join(out, "\n")
}
