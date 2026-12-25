//go:build debug && editor

package content_workspace

// CompressionTestAction drives the same Content entry points as the UI.
func (w *ContentWorkspace) CompressionTestAction(k, v string) (string, bool) {
	switch k {
	case "open":
		w.openCompression(w.el("compressionBrowser"))
	case "inspect":
		w.focusContent(v)
		w.openCompression(w.el("textureCompression"))
	case "check":
		d := w.compression
		if d == nil || !d.active || !w.IsBlurred || d.live || d.view != "difference" || len(d.changes) != 1 || d.selected != v || d.scope != v || len(w.selectedContent) != 1 || w.contentEntryId(w.selectedContent[0]) != v {
			panic("comparison or selection lost on return")
		}
	case "closed":
		if w.compression != nil || w.IsBlurred || len(w.UnsavedChanges()) != 0 {
			panic("Content did not regain focus")
		}
		return "closed", true
	default:
		if k != "" {
			w.compression.act(k, v)
		}
	}
	d := w.compression
	if d == nil {
		return "closed", true
	}
	ready := !d.busy && d.before != nil && d.after != nil
	if k == "selected" {
		return d.selected, ready
	}
	if k == "close" && len(d.changes) > 0 && !d.confirmClose {
		panic("missing discard confirmation")
	}
	return d.notice, ready
}
