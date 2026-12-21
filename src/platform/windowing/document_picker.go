package windowing

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
)

// DocumentPicker provides asynchronous access to the Android and iOS system
// pickers and share sheets. Create one per window and use it on the window thread.
// Paths must be private files under the app's files or cache directory.
// Provider URIs and grants never become filesystem paths.
type DocumentPicker struct {
	start   func(string) error
	poll    func() (string, error)
	pending bool
}

// NewDocumentPicker returns nil on platforms without a document bridge.
// Desktop applications can use the filesystem dialogs instead.
func NewDocumentPicker(w *Window) *DocumentPicker {
	if w == nil {
		return nil
	}
	return newDocumentPicker(w)
}

type documentRequest struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Name  string `json:"name"`
	MIME  string `json:"mime"`
	Limit int64  `json:"limit"`
}

// Open copies a chosen document to an empty private staging file with a
// positive byte limit. The caller owns the staging file, including on failure.
// Use */* for files whose MIME type may be unknown to the provider.
func (p *DocumentPicker) Open(path, mime string, limit int64) error {
	if limit <= 0 {
		return errors.New("a positive document size limit is required")
	}
	return p.begin(documentRequest{Op: "open", Path: path, MIME: mime, Limit: limit})
}

// Create asks the user for a destination and copies a private file to it.
// Retain the source unmodified until Poll reports completion.
func (p *DocumentPicker) Create(path, name, mime string) error {
	return p.begin(documentRequest{Op: "create", Path: path, Name: name, MIME: mime})
}

// Share launches the system chooser with a read-only copy. Success means
// the chooser launched. The source may be removed after Poll completes.
func (p *DocumentPicker) Share(path, name, mime string) error {
	return p.begin(documentRequest{Op: "share", Path: path, Name: name, MIME: mime})
}

func (p *DocumentPicker) begin(request documentRequest) error {
	if p == nil {
		return errors.ErrUnsupported
	}
	if p.pending {
		return errors.New("a document request is already pending")
	}
	if !filepath.IsAbs(request.Path) || request.MIME == "" || request.Op != "open" && strings.TrimSpace(request.Name) == "" {
		return errors.New("invalid document path, MIME type or name")
	}
	b, err := json.Marshal(request)
	if err != nil {
		return err
	}
	if err = p.start(string(b)); err != nil {
		return err
	}
	p.pending = true
	return nil
}

// Poll returns done once per successful request submission, including
// failures and cancellation (context.Canceled). A provider's display name
// is untrusted metadata and must never be used directly as a local path.
func (p *DocumentPicker) Poll() (name string, done bool, err error) {
	if p == nil || !p.pending {
		return "", false, nil
	}
	raw, err := p.poll()
	if err == nil && raw == "" {
		return "", false, nil
	}
	p.pending = false
	if err != nil {
		return "", true, err
	}
	var result struct {
		Name     string `json:"name"`
		Error    string `json:"error"`
		Canceled bool   `json:"canceled"`
	}
	if err = json.Unmarshal([]byte(raw), &result); err != nil {
		return "", true, err
	}
	if result.Canceled {
		return "", true, context.Canceled
	}
	if result.Error != "" {
		return "", true, errors.New(result.Error)
	}
	return result.Name, true, nil
}
