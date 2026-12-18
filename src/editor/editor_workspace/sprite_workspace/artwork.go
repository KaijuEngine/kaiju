package sprite_workspace

import (
	"fmt"
	"path"
	"reflect"
	"strings"

	"kaijuengine.com/editor/authoring"
)

type artworkResult struct {
	preview *authoring.ArtworkPreview
	err     error
}

func (w *Workspace) pollArtwork() {
	select {
	case result := <-w.artJob:
		w.artJob = nil
		w.finishArtwork(result)
	default:
	}
}
func (w *Workspace) finishArtwork(result artworkResult) {
	if result.err != nil {
		w.report(result.err)
		return
	}
	w.artwork = result.preview
	w.showArtworkPage(0)
	w.status(fmt.Sprintf("Changes %d   Warnings %d   Review before applying.", len(w.artwork.Changes), len(w.artwork.Warnings)))
}
func (w *Workspace) artworkCommand(action string) {
	if action == "artworkNext" || action == "artworkPrev" {
		offset := 1
		if action == "artworkPrev" {
			offset = -1
		}
		w.showArtworkPage(w.artPage + offset)
		return
	}
	if action == "artworkCancel" {
		w.artJob = nil
		w.mode = ""
		w.artwork = nil
		w.refresh()
		return
	}
	if w.artJob != nil {
		w.status("Preparing preview. Cancel to discard.")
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
		w.showArtworkPage(0)
		w.artRequest = req
		// Preview reads a snapshot. Cancel or document switch drops the channel,
		// so a stale result can never update a different inspector or commit.
		if req.Source != "" || len(req.Images) >= 16 || len(req.Images) == 0 && w.doc.Artwork != nil && (w.doc.Artwork.Kind != "images" || len(w.doc.Artwork.Layers) >= 16) {
			job := make(chan artworkResult, 1)
			w.artJob = job
			w.status("Preparing preview. Cancel to discard.")
			go func() {
				p, err := authoring.PreviewArtwork(files, cache, req)
				job <- artworkResult{p, err}
			}()
		} else {
			p, err := authoring.PreviewArtwork(files, cache, req)
			w.finishArtwork(artworkResult{p, err})
		}
		return
	}
	if w.artwork == nil {
		w.status("Preview the import first.")
		return
	}
	if !reflect.DeepEqual(req, w.artRequest) {
		w.status("Import settings changed. Preview again.")
		return
	}
	// ApplyTo re-reads the source and verifies the preview revision before writing.
	preview := w.artwork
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

func (w *Workspace) showArtworkPage(page int) {
	if w.artwork == nil {
		w.el("artworkPages").UI.Hide()
		w.text("artworkChanges", " ")
		return
	}
	text, page, pages := artworkSummary(w.artwork, page)
	w.artPage = page
	w.text("artworkChanges", text)
	w.el("artworkPages").UI.SetVisibility(pages > 1)
	w.el("artworkPrev").UI.SetDisabled(page == 0)
	w.el("artworkNext").UI.SetDisabled(page+1 == pages)
	w.text("artworkCount", fmt.Sprintf("%d / %d", page+1, pages))
}
func artworkSummary(p *authoring.ArtworkPreview, page int) (string, int, int) {
	const size = 32
	total := len(p.Warnings) + len(p.Changes)
	pages := max(1, (total+size-1)/size)
	page = max(0, min(page, pages-1))
	var out []string
	for i := page * size; i < min(total, (page+1)*size); i++ {
		if i < len(p.Warnings) {
			out = append(out, p.Warnings[i])
			continue
		}
		item := p.Changes[i-len(p.Warnings)]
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
		return "Up to date.", 0, 1
	}
	return strings.Join(out, "\n"), page, pages
}
