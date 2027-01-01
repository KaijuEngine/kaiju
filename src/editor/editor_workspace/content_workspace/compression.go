// Copyright (c) 2015-present Brent Farris. MIT License.
package content_workspace

import (
	"context"
	"fmt"
	"image"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_theme"
	c "kaijuengine.com/editor/project/compression"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/textures"
)

const compressionUI = "editor/ui/overlay/compression.go.html"
const texturePageSize = 15
const previewKey = "editor/compression/compare"

type compressionDialog struct {
	size, pan, last      matrix.Vec2
	zoom                 matrix.Float
	ranked               bool
	savedNotice          string
	owner                *ContentWorkspace
	manager              ui.Manager
	doc                  *document.Document
	updateID             engine.UpdateId
	key                  hid.KeyCallbackId
	paused, confirmClose bool

	selected, target, scope, layer, view, notice, filter string
	split, page, mip                                     int
	policy                                               c.Policy

	changes             []c.Change
	rows                []c.Report
	current             c.Report
	active, busy, live  bool
	cancel              context.CancelFunc
	generation          int
	before, after       *image.NRGBA
	original, candidate textures.TextureData
}

func (w *ContentWorkspace) openCompression(e *document.Element) {
	scope, id := c.Project, ""
	if len(w.selectedContent) == 1 {
		selected := w.contentEntryId(w.selectedContent[0])
		if asset, err := w.cache.Read(selected); err == nil && asset.IsTexture() && !asset.Missing {
			id = selected
			if e != nil && e.Attribute("data-scope") == "texture" {
				scope = id
			}
		}
	}
	w.showCompression(id, scope)
}

func (w *ContentWorkspace) folderCompression(e *document.Element) {
	dir := e.Attribute("data-path")
	var id string
	for _, a := range w.cache.List() {
		if a.IsTexture() && !a.Missing && strings.HasPrefix(filepath.ToSlash(a.Path), dir+"/") {
			id = a.Id()
			break
		}
	}
	if id == "" {
		return
	}
	w.editor.BlurInterface()
	opts := []context_menu.ContextMenuOption{{Label: w.Host.Messages.Label("editor.content.configureTextureCompression", "Configure Texture Compression..."), Call: func() { w.showCompression(id, dir) }}}
	if _, err := context_menu.Show(w.Host, opts, w.Host.Window.Cursor.ScreenPosition(), w.editor.FocusInterface); err != nil {
		w.editor.FocusInterface()
		slog.Error("Texture compression menu", "error", err)
	}
}

func (w *ContentWorkspace) showCompression(id, scope string) {
	if w.compression != nil || w.settings != nil {
		return
	}
	w.tooltip.Hide()
	d := &compressionDialog{owner: w, selected: id, scope: scope, target: "web", layer: "web", view: "split", split: 50, zoom: 1}
	w.compression = d
	d.manager.Init(w.Host)
	d.updateID = w.Host.Updater.AddUpdate(d.update)
	d.key = w.Host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if key != hid.KeyboardKeyEscape || state != hid.KeyStateDown && state != hid.KeyStatePressedAndReleased || !d.active || d.paused || d.doc == nil {
			return
		}
		for _, e := range d.doc.GetElementsByTagName("select") {
			if e.UI.ToSelect().IsOpen() {
				return
			}
		}
		w.Host.RunNextFrame(func() { d.act("close", "") })
	})
	d.resume()
}

func (w *compressionDialog) resume() {
	if w.active {
		return
	}
	w.active = true
	w.owner.editor.BlurInterface()
	if w.before != nil && w.after != nil {
		w.draw()
		return
	}
	w.reload()
}

func (w *compressionDialog) report(err error, fallback string) {
	slog.Warn("Texture compression", "error", err)
	w.notice = compressionDiagnostic(w.owner.Host.Messages, err, fallback)
}

func compressionDiagnostic(messages *localization.Messages, err error, fallback string) string {
	text := err.Error()
	switch text {
	case "unsupported texture compression settings":
		return messages.Label("editor.content.compression.unsupported", "These texture compression settings are not supported.")
	case "scope and one or more settings required":
		return messages.Label("editor.content.compression.scope", "Choose a scope and at least one setting.")
	case "delivery belongs to the Web project settings":
		return messages.Label("editor.content.compression.web", "Configure delivery under the Web project settings.")
	case "texture settings changed, review again":
		return messages.Label("editor.content.compression.changed", "Texture settings changed. Review them again.")
	case "unsupported texture target", "unsupported build target":
		return messages.Label("editor.content.compression.target", "Unsupported texture target. Select a different platform.")
	case "select a texture ID", "texture not found":
		return messages.Label("editor.content.compression.select", "Select a texture to preview.")
	case "expected bc7 or astc":
		return messages.Label("editor.content.compression.encoding", "Choose BC7 or ASTC.")
	case "invalid mip":
		return messages.Label("editor.content.compression.mip", "Choose a valid mip level.")
	case "candidate contains only the base level":
		return messages.Label("editor.content.compression.baseOnly", "The candidate only has the base mip level.")
	case "preview needs RGBA8 pixels at the selected level":
		return messages.Label("editor.content.compression.rgba", "Preview requires RGBA8 pixels at the selected level.")
	}
	if name, ok := strings.CutPrefix(text, "missing texture ID or folder "); ok {
		return messages.FormatLabel("editor.content.compression.missing", "Texture ID or folder not found: {name}", localization.Args{"name": name})
	}
	if strings.HasPrefix(text, "unknown texture target ") {
		return messages.Label("editor.content.compression.target", "Unsupported texture target. Select a different platform.")
	}
	if detail, ok := strings.CutPrefix(text, "invalid compression "); ok {
		field, value, _ := strings.Cut(detail, " ")
		return messages.FormatLabel("editor.content.compression.invalid", "Invalid {field} setting: {value}.", localization.Args{"field": compressionCaption(messages, field), "value": value})
	}
	return fallback
}

func (w *compressionDialog) reload() {
	if len(w.changes) == 0 {
		p, err := c.Load(w.owner.pfs)
		if err != nil {
			w.report(err, w.owner.Host.Messages.Label("editor.content.compression.loadFailure", "Could not read compression settings. See the editor log."))
			w.draw()
			return
		}
		w.policy = p
	}
	w.scan(w.ranked)
}

func (w *compressionDialog) stop() {
	w.generation++
	w.busy = false
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
}

// A live comparison temporarily gives focus back to the editor. Keep
// the dialog state and decoded images so returning requires no new scan.
func (w *compressionDialog) suspend() {
	if !w.active {
		return
	}
	w.stop()
	w.active = false
	w.paused = false
	if w.doc != nil {
		w.doc.Deactivate()
	}
	w.owner.editor.FocusInterface()
}

func (w *compressionDialog) dismiss() {
	owner := w.owner
	if owner.compression != w {
		return
	}
	owner.EndTexturePreview()
	w.suspend()
	owner.compression = nil
	owner.Host.Window.Keyboard.RemoveKeyCallback(w.key)
	owner.Host.Updater.RemoveUpdate(&w.updateID)
	if w.doc != nil {
		w.doc.Destroy()
		w.doc = nil
	}
	w.manager.Shutdown()
}

func (w *compressionDialog) apply() error {
	p, err := w.policy.With(w.changes, w.owner.cache.List())
	if err != nil {
		return err
	}
	p, err = p.Save(w.owner.pfs)
	if err != nil {
		return err
	}
	old := w.policy
	old.Revision = p.Revision
	w.owner.compressionUndo = &old
	w.policy = p
	w.changes = nil
	return nil
}

type textureLine struct{ ID, Name, Size, State, Path string }
type compressionField struct{ Key, Label, Description, Source string }
type compressionPage struct {
	LossWarning, Suggestion                                                                   string
	ConfirmClose                                                                              bool
	Undo                                                                                      bool
	Targets                                                                                   []string
	Target, Status, Title, Summary, Metrics, Reason, Path, Rule, Preview, View, Layer, Filter string
	Rows                                                                                      []textureLine
	Fields                                                                                    []compressionField
	Dirty, Ready, Busy, Live                                                                  bool
	Suggest, Split, Page, Mip                                                                 int
}

func (w *compressionDialog) scan(full bool) {
	w.stop()
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	gen, target, id, mip := w.generation, w.target, w.selected, w.mip
	assets := w.owner.cache.List()
	p, err := w.policy.With(w.changes, assets)
	if err != nil {
		w.report(err, w.owner.Host.Messages.Label("editor.content.compression.loadFailure", "Could not read compression settings. See the editor log."))
		w.draw()
		return
	}
	root, err := pfs.New(w.owner.pfs.Name())
	if err != nil {
		w.report(err, w.owner.Host.Messages.Label("editor.content.compression.loadFailure", "Could not read compression settings. See the editor log."))
		w.draw()
		return
	}
	cache := w.owner.cache
	changes := slices.Clone(w.changes)
	w.busy = true
	w.notice = w.owner.Host.Messages.Label("editor.content.readingProjectTextures", "Reading project textures")
	if full {
		w.notice = w.owner.Host.Messages.Label("editor.content.encodingCandidatesAndMeasuringQuality", "Encoding candidates and measuring quality")
	}
	w.before = nil
	w.after = nil
	w.draw()
	go func() {
		defer root.Close()
		rows, err := c.Analyze(ctx, &root, assets, p, target, "", full, nil)
		var r c.Report
		var src, dst []byte
		var a, b *image.NRGBA
		var orig, cand textures.TextureData
		if err == nil && len(rows) > 0 {
			if !slices.ContainsFunc(rows, func(v c.Report) bool { return v.ID == id }) {
				id = rows[0].ID
			}
			preview := c.Preview{ID: id, Target: target, Changes: changes}
			r, src, dst, err = preview.Candidate(ctx, &root, cache)
			if err == nil {
				a, err = c.Raster(src, mip)
			}
			if err == nil {
				b, err = c.Raster(dst, mip)
			}
			if err == nil {
				orig, err = textures.ReadImage(src, textures.InferFileFormat("", src))
			}
			if err == nil {
				cand, err = textures.ReadImage(dst, textures.InferFileFormat("", dst))
			}
		}
		if ctx.Err() != nil {
			return
		}
		w.owner.Host.RunOnMainThread(func() {
			if gen != w.generation || !w.active {
				return
			}
			w.busy = false
			w.notice = w.owner.Host.Messages.Label("editor.content.selectAnalyzeAllForAMeasuredRanking", "Select Analyze all for a measured ranking")
			if full {
				w.notice = w.owner.Host.Messages.Label("editor.content.rankedByBytesSaved", "Ranked by bytes saved")
			}
			if len(rows) == 0 {
				w.notice = w.owner.Host.Messages.Label("editor.content.noProjectTexturesFound", "No project textures found")
			}
			if err != nil {
				w.report(err, w.owner.Host.Messages.Label("editor.content.compression.analyzeFailure", "Could not analyze this texture. Check the source and editor log."))
			}
			w.ranked = full
			if w.current.ID == "" && id != "" {
				for i, item := range rows {
					if item.ID == id {
						w.page = i / texturePageSize
						break
					}
				}
			}
			w.rows = rows
			w.current = r
			w.selected = id
			w.before = a
			w.after = b
			w.original = orig
			w.candidate = cand
			if w.scope == "" {
				w.scope = id
			}
			w.draw()
		})
	}()
}

// Only the captions are localized. Scope paths, policy keys and option values
// are used by the compression policy and must round-trip without translation.
func compressionCaption(messages *localization.Messages, value string) string {
	switch value {
	case "project":
		return messages.Label("editor.project", "Project")
	case "inherit":
		return messages.Label("editor.content.inherit", "Inherit")
	case "all":
		return messages.Label("editor.content.allPlatforms", "All platforms")
	case "auto":
		return messages.Label("editor.content.auto", "Auto")
	case "original":
		return messages.Label("editor.content.original", "Original")
	case "candidate":
		return messages.Label("editor.content.candidate", "Candidate")
	case "normal":
		return messages.Label("editor.content.normalMap", "Normal map")
	case "quality":
		return messages.Label("editor.content.compression.quality", "Quality")
	case "priority":
		return messages.Label("editor.content.compression.priority", "Priority")
	case "format":
		return messages.Label("editor.content.compression.format", "Format")
	case "usage":
		return messages.Label("editor.content.compression.usage", "Usage")
	case "resolution":
		return messages.Label("editor.content.compression.resolution", "Resolution")
	case "mips":
		return messages.Label("editor.content.compression.mips", "Mips")
	case "delivery":
		return messages.Label("editor.content.compression.delivery", "Delivery")
	case "default":
		return messages.Label("editor.content.compression.default", "Default")
	case "lossless":
		return messages.Label("editor.content.compression.lossless", "Lossless")
	case "compact":
		return messages.Label("editor.content.compression.compact", "Compact")
	case "color":
		return messages.Label("editor.content.compression.color", "Color")
	case "mask":
		return messages.Label("editor.content.compression.mask", "Mask")
	case "data":
		return messages.Label("editor.content.compression.data", "Data")
	case "ui":
		return messages.Label("editor.content.compression.ui", "UI")
	case "mutable":
		return messages.Label("editor.content.compression.mutable", "Mutable")
	case "download":
		return messages.Label("editor.content.compression.download", "Download")
	case "memory":
		return messages.Label("editor.content.compression.memory", "Memory")
	case "performance":
		return messages.Label("editor.content.compression.performance", "Performance")
	case "full":
		return messages.Label("editor.content.compression.full", "Full")
	case "base":
		return messages.Label("editor.content.compression.base", "Base only")
	case "raster":
		return messages.Label("editor.content.compression.raster", "Raster")
	case "blocks":
		return messages.Label("editor.content.compression.blocks", "Blocks")
	case "universal":
		return messages.Label("editor.content.compression.universal", "Universal")
	case "specialized":
		return messages.Label("editor.content.compression.specialized", "Specialized")

	}
	return value
}

func compressionReason(messages *localization.Messages, reason string) string {
	switch reason {
	case "Preserve source format or precision":
		return messages.Label("editor.content.compression.preserve", "Preserve source format or precision")
	case "Sprite layout or nearest sampling needs original pixels":
		return messages.Label("editor.content.compression.sprite", "Sprite layout or nearest sampling needs original pixels")
	case "Missing or conflicting material bindings":
		return messages.Label("editor.content.compression.bindings", "Missing or conflicting material bindings")
	case "Preserve exact channels and dimensions":
		return messages.Label("editor.content.compression.channels", "Preserve exact channels and dimensions")
	case "Preserve alpha and exact output pixels":
		return messages.Label("editor.content.compression.alpha", "Preserve alpha and exact output pixels")
	case "Raster transfers fewer bytes than GPU blocks":
		return messages.Label("editor.content.compression.smaller", "Raster transfers fewer bytes than GPU blocks")
	case "BC7 and ASTC pass the quality checks":
		return messages.Label("editor.content.compression.passed", "BC7 and ASTC pass the quality checks")
	case "Block error exceeds the quality limit":
		return messages.Label("editor.content.compression.error", "Block error exceeds the quality limit")
	case "Smallest acceptable raster":
		return messages.Label("editor.content.compression.acceptable", "Smallest acceptable raster")
	case "Update the project SDK to load GPU blocks":
		return messages.Label("editor.content.compression.sdk", "Update the project SDK to load GPU blocks")

	}
	return reason
}

func (w *compressionDialog) draw() {
	if w.paused || !w.active && !w.live {
		return
	}
	r := w.current
	page := compressionPage{Targets: c.Targets, Target: w.target, Status: w.notice, Dirty: len(w.changes) > 0, Busy: w.busy, Ready: w.before != nil && w.after != nil, Live: w.live, Title: path.Base(filepath.ToSlash(r.Path)), Path: r.Path, Reason: r.Reason, View: w.view, Split: w.split, Layer: w.layer, Suggest: r.Suggest, Mip: w.mip, Filter: w.filter}
	messages := w.owner.Host.Messages
	page.ConfirmClose = w.confirmClose
	page.Undo = w.owner.compressionUndo != nil && !w.busy
	page.Rule = fmt.Sprintf("%d pending edits", len(w.changes))
	if len(w.changes) == 1 {
		page.Rule = "1 pending edit"
	}
	page.Metrics = fmt.Sprintf("%s / %s    %dx%d to %dx%d    %d mips    RMS %.2f", r.Usage, r.Encoding, r.Width, r.Height, r.OutputWidth, r.OutputHeight, r.MipLevels, r.Error.RMS)
	page.Preview = fmt.Sprintf("%.2f to %.2f MB     GPU %.2f to %.2f MB", float64(r.Input)/1e6, float64(r.Output)/1e6, float64(r.OriginalGPU)/1e6, float64(r.GPU)/1e6)
	page.LossWarning = page.Rule + " will be lost unless you apply your changes."
	page.Suggestion = fmt.Sprintf("Suggested size limit of %d px", r.Suggest)
	if messages != nil {
		page.Rule = messages.Plural("editor.content.compression.pending", len(w.changes), nil)
		page.LossWarning = messages.Plural("editor.content.compression.lose", len(w.changes), nil)
		page.Suggestion = messages.Format("editor.content.compression.suggest", localization.Args{"size": r.Suggest})
		page.Reason = compressionReason(messages, r.Reason)
		page.Metrics = messages.Format("editor.content.compression.metrics", localization.Args{
			"usage": compressionCaption(messages, r.Usage), "encoding": r.Encoding,
			"before": fmt.Sprintf("%dx%d", r.Width, r.Height), "after": fmt.Sprintf("%dx%d", r.OutputWidth, r.OutputHeight),
			"levels": r.MipLevels, "rms": fmt.Sprintf("%.2f", r.Error.RMS),
		})
		page.Preview = messages.Format("editor.content.compression.preview", localization.Args{
			"input": fmt.Sprintf("%.2f", float64(r.Input)/1e6), "output": fmt.Sprintf("%.2f", float64(r.Output)/1e6),
			"before": fmt.Sprintf("%.2f", float64(r.OriginalGPU)/1e6), "after": fmt.Sprintf("%.2f", float64(r.GPU)/1e6),
		})
	}
	var in, out, gpu int64
	review := 0
	for _, item := range w.rows {
		in += int64(item.Input)
		out += int64(item.Output)
		gpu += int64(item.GPU)
		if item.Review {
			review++
		}
		if w.filter == "review" && !item.Review || w.filter == "limits" && item.Suggest == 0 {
			continue
		}
		state := ""
		if item.ID == w.selected {
			state = "selected"
		}
		label := fmt.Sprintf("%.2f MB", float64(item.Output)/1e6)
		if item.Review {
			label = w.owner.Host.Messages.Label("editor.content.review", "Review")
		}
		page.Rows = append(page.Rows, textureLine{item.ID, path.Base(filepath.ToSlash(item.Path)), label, state, item.Path})
	}
	const count = texturePageSize
	w.page = max(0, min(w.page, (len(page.Rows)-1)/count))
	page.Page = w.page + 1
	page.Rows = page.Rows[w.page*count : min(len(page.Rows), (w.page+1)*count)]
	page.Summary = fmt.Sprintf("%d textures     %.1f to %.1f MB     GPU est. %.1f MB     %d for review", len(w.rows), float64(in)/1e6, float64(out)/1e6, float64(gpu)/1e6, review)
	if messages != nil {
		page.Summary = messages.Format("editor.content.compression.summary", localization.Args{
			"count": len(w.rows), "input": fmt.Sprintf("%.1f", float64(in)/1e6), "output": fmt.Sprintf("%.1f", float64(out)/1e6),
			"gpu": fmt.Sprintf("%.1f", float64(gpu)/1e6), "review": review,
		})
	}
	for _, k := range []string{"quality", "priority", "format", "usage", "resolution", "mips", "delivery"} {
		if k == "delivery" && (w.layer != "web" || w.scope != c.Project) {
			continue
		}
		scope, target, hasTarget := strings.Cut(r.Sources[k], " / ")
		source := scope
		if scope == c.Project || scope == "default" {
			source = compressionCaption(messages, scope)
		} else if w.selected != "" && scope == w.selected {
			source = messages.Label("editor.content.thisTexture", "This texture")
		}
		if hasTarget {
			source += " / " + compressionCaption(messages, target)
		}
		value := compressionCaption(messages, r.Values[k])
		description := value + " from " + source
		if messages != nil {
			description = messages.Format("editor.content.compression.source", localization.Args{"value": value, "source": source})
		}
		page.Fields = append(page.Fields, compressionField{k, compressionCaption(messages, k), description, source})
	}
	doc, err := markup.DocumentFromHTMLAsset(&w.manager, compressionUI, page, w.handlers())
	if err != nil {
		slog.Error("Compression dialog", "error", err)
		if w.doc == nil {
			w.dismiss()
		}
		return
	}
	if w.doc != nil {
		w.doc.Destroy()
	}
	w.doc = doc
	editor_theme.StyleNativeControls(doc)
	if w.live || w.confirmClose {
		return
	}
	fill := func(key string, options []string, value string) {
		el, ok := w.doc.GetElementById(key)
		if !ok {
			return
		}
		s := el.UI.ToSelect()
		for i, v := range options {
			name := v
			if key != "scope" || v == c.Project {
				name = compressionCaption(messages, v)
			} else if v == w.selected {
				name = messages.Label("editor.content.thisTexture", "This texture")
			}
			s.AddOption(name, v)
			if v == value {
				s.PickOptionWithoutEvent(i)
			}
		}
	}
	scopes := []string{c.Project}
	for d := path.Dir(filepath.ToSlash(r.Path)); d != "." && d != "/"; d = path.Dir(d) {
		scopes = append(scopes, d)
	}
	if w.selected != "" {
		scopes = append(scopes, w.selected)
	}
	if !w.busy && !slices.Contains(scopes, w.scope) {
		w.scope = c.Project
	}
	fill("scope", scopes, w.scope)
	fill("layer", []string{"all", w.target}, w.layer)
	p, _ := w.policy.With(w.changes, w.owner.cache.List())
	for _, f := range page.Fields {
		v := p.Rules[w.scope][w.layer][f.Key]
		if v == "" {
			v = "inherit"
		}
		fill(f.Key, append([]string{"inherit"}, c.Options[f.Key]...), v)
	}
	w.size = matrix.Vec2{}
}

func (w *compressionDialog) handlers() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"act": func(e *document.Element) {
			k, v := e.Attribute("data-key"), e.Attribute("data-value")
			w.owner.Host.RunNextFrame(func() { w.act(k, v) })
		},
		"edit": func(e *document.Element) {
			k, v := e.Attribute("id"), e.UI.ToSelect().Value()
			w.owner.Host.RunNextFrame(func() { w.act(k, v) })
		},
	}
}

func (w *compressionDialog) act(k, v string) {
	if w.live {
		switch k {
		case "return":
			if err := w.owner.editor.SelectWorkspace(ID); err != nil {
				w.report(err, w.owner.Host.Messages.Label("editor.content.compression.previewFailure", "Could not open the texture preview. See the editor log."))
				w.draw()
			}
		case "show":
			data := w.original
			if v == "candidate" {
				data = w.candidate
			}
			if err := w.owner.Host.TextureCache().PreviewPixels(w.selected, data); err != nil {
				w.report(err, w.owner.Host.Messages.Label("editor.content.compression.previewFailure", "Could not open the texture preview. See the editor log."))
			} else {
				w.notice = compressionCaption(w.owner.Host.Messages, v)
			}
			w.draw()
		}
		return
	}
	if !w.active || w.paused {
		return
	}
	if w.confirmClose && k != "close" && k != "keep" && k != "drop" && k != "saveClose" {
		return
	}
	switch k {
	case "close":
		if len(w.changes) == 0 {
			w.dismiss()
			return
		}
		w.confirmClose = !w.confirmClose
	case "keep":
		w.confirmClose = false
	case "drop":
		w.dismiss()
		return
	case "target":
		w.target = v
		if w.layer != "all" {
			w.layer = v
		}
		w.rows = nil
		w.scan(false)
		return
	case "select":
		w.selected = v
		w.scope = v
		w.mip = 0
		w.zoom = 1
		w.pan = matrix.Vec2{}
		w.scan(w.ranked)
		return
	case "scope":
		w.scope = v
	case "layer":
		w.layer = v
	case "view":
		w.view = v
	case "filter":
		w.page = 0
		w.filter = v
	case "page":
		n, _ := strconv.Atoi(v)
		w.page += n
	case "split":
		n, _ := strconv.Atoi(v)
		w.split = max(0, min(100, w.split+n))
		w.view = "split"
	case "mip":
		n, _ := strconv.Atoi(v)
		w.mip = max(0, min(12, w.mip+n))
		w.scan(w.ranked)
		return
	case "analyze":
		w.scan(true)
		return
	case "cancel":
		w.stop()
		w.notice = w.owner.Host.Messages.Label("editor.content.cancelled", "Cancelled")
	case "discard":
		w.stop()
		w.changes = nil
		w.reload()
		return
	case "undo":
		if w.owner.compressionUndo == nil || w.busy || len(w.changes) > 0 {
			return
		}
		p, err := w.owner.compressionUndo.Save(w.owner.pfs)
		if err != nil {
			w.report(err, w.owner.Host.Messages.Label("editor.content.compression.saveFailure", "Could not save compression settings. See the editor log."))
			break
		}
		w.policy = p
		w.owner.compressionUndo = nil
		w.scan(false)
		return
	case "apply", "saveClose":
		if len(w.changes) == 0 || w.busy {
			return
		}
		w.confirmClose = false
		if err := w.apply(); err != nil {
			w.report(err, w.owner.Host.Messages.Label("editor.content.compression.saveFailure", "Could not save compression settings. See the editor log."))
			break
		}
		if k == "saveClose" {
			w.dismiss()
			return
		}
		w.notice = w.owner.Host.Messages.Label("editor.content.savedForTheNextBuild", "Saved for the next build")
	case "limit":
		for _, item := range w.rows {
			if item.Suggest == 0 || v == "one" && item.ID != w.selected {
				continue
			}
			w.changes = append(w.changes, c.Change{Scope: item.ID, Target: w.target, Set: c.Fields{"resolution": strconv.Itoa(item.Suggest)}})
		}
		w.scan(false)
		return
	case "live":
		if w.before == nil || w.after == nil {
			return
		}
		if err := w.owner.editor.SelectWorkspace(v); err != nil {
			w.report(err, w.owner.Host.Messages.Label("editor.content.compression.previewFailure", "Could not open the texture preview. See the editor log."))
			break
		}
		w.live = true
		w.savedNotice = w.notice
		w.act("show", "candidate")
		return
	default:
		if _, ok := c.Options[k]; !ok || v == "" {
			return
		}
		w.changes = append(w.changes, c.Change{Scope: w.scope, Target: w.layer, Set: c.Fields{k: v}})
		w.scan(false)
		return
	}
	w.draw()
}

func (owner *ContentWorkspace) EndTexturePreview() {
	w := owner.compression
	if w == nil || !w.live {
		return
	}
	w.live = false
	w.notice = w.savedNotice
	if err := w.owner.Host.TextureCache().ReloadTexture(w.selected, textures.TextureFilterLinear); err != nil {
		w.owner.Host.TextureCache().PreviewPixels(w.selected, w.original)
		slog.Warn("Restored texture from comparison snapshot", "error", err)
	}
	if w.doc != nil {
		w.doc.Deactivate()
	}
}
