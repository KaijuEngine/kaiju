package automation

import (
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
)

var uiVariationMethods = []method{
	table("ui.variation", session.Command, "kaiju.ui.variation{name='Amber',revision=d.revision} stores the compiled private draft for review. Use a fresh name, optional data. Does not change ui.preview or the editor.", studioVariation),
	table("ui.variations", session.Read, "kaiju.ui.variations() lists private UI proposals and versions in this session.", studioVariation),
	table("ui.compare", session.Read, "kaiju.ui.compare{name='Amber'} lists authored differences from the proposal base. Optional against='Mint' to compare two proposals, or source=true for the exact pair.", studioVariation),
	table("ui.accept", session.Draft, "kaiju.ui.accept{name='Amber',version=v.version} restores a reviewed variation into a fresh private draft as one edit. Optional changes={1,3} selects numbered source changes from ui.compare. Follow with ui.apply for a live proposal, ui.preview, or an authorized ui.save.", studioVariation),
	table("ui.discard", session.Command, "kaiju.ui.discard{name='Amber',version=v.version} forgets a private proposal after a successful script.", studioVariation),
}

// StudioProposal crosses the live bridge as an independent working copy.
// Sharing never changes the artist's working document.
type StudioProposal struct {
	Name          string
	Document      *authoring.StudioDocument
	Base          string
	Data          Args
	Changes       []authoring.StudioChange
	SuiteRevision string
}

func (p StudioProposal) Selected(base *authoring.StudioDocument, indices []int) (*authoring.StudioDocument, error) {
	if base == nil || p.Document == nil || base.Revision() != p.Base || base.ID() != p.Document.ID() {
		return nil, errors.New("refresh the UI proposal before selecting changes")
	}
	if len(indices) == 0 {
		return p.Document.Clone(), nil
	}
	return authoring.SelectStudioChanges(base, p.Changes, indices)
}

type studioReviewBase struct {
	source, revision, suiteRevision string
	protections                     []authoring.StudioProtection
}

type uiVariation struct {
	draft   uiDraft
	version string
}

func (u *uiDraft) startReview(project *Document, doc *authoring.StudioDocument, data Args, editorBase string) error {
	suite, err := LoadStudioSuite(project.Files, doc.ID())
	if err != nil {
		return err
	}
	*u = uiDraft{doc: doc, data: data, editorBase: editorBase, review: studioReviewBase{doc.Source(), doc.Revision(), suite.Revision, suite.Protections}}
	return nil
}

func (u uiDraft) checkProtections(project *Document) error {
	suite, err := LoadStudioSuite(project.Files, u.doc.ID())
	if err != nil {
		return err
	}
	if suite.Revision != u.review.suiteRevision {
		return errors.New("UI suite changed, reopen the screen and review its protections")
	}
	return authoring.CheckStudioProtections(u.review.source, u.doc.Source(), suite.Protections)
}

func (w *workspace) uiVariationDraft(name string) (uiDraft, error) {
	v, ok := w.uiVariations[name]
	if !ok {
		return uiDraft{}, fmt.Errorf("unknown UI variation %q", name)
	}
	u := v.draft
	u.doc = u.doc.Clone()
	return u, nil
}

func (v uiVariation) info(name string) Args {
	info := v.draft.info()
	info["name"], info["version"], info["live"] = name, v.version, v.draft.editorBase != ""
	return info
}

func studioVariation(b *batch, op string, a Args) (any, error) {
	name, _ := a["name"].(string)
	version, _ := a["version"].(string)
	switch op {
	case "ui.variations":
		if len(a) > 0 {
			return nil, errors.New("ui.variations takes no arguments")
		}
		list := []Args{}
		for _, name := range slices.Sorted(maps.Keys(b.uiVariations)) {
			list = append(list, b.uiVariations[name].info(name))
		}
		return list, nil
	case "ui.variation":
		if err := materialOptions(op, a, "name", "data"); err != nil {
			return nil, err
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
		if name == "" || strings.TrimSpace(name) != name || len(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return nil, errors.New("expected a UI variation name of 1..80 bytes")
		}
		if _, exists := b.uiVariations[name]; exists {
			return nil, errors.New("UI variation name already taken")
		}
		if len(b.uiVariations) >= 8 {
			return nil, errors.New("discard a UI variation first (limit 8)")
		}
		u := b.ui
		if u.doc == nil || a["revision"] != u.doc.Revision() {
			return nil, errors.New("open a draft and supply its current UI revision")
		}
		if raw, present := a["data"]; present {
			data, ok := raw.(Args)
			if !ok {
				return nil, errors.New("UI data must be an object")
			}
			u.data = data
		}
		if err := u.checkProtections(b.doc); err != nil {
			return nil, err
		}
		if _, err := u.doc.Compile(b.doc, u.data); err != nil {
			return nil, err
		}
		v := uiVariation{draft: u, version: rand.Text()}
		// A script can still fail serialization or abort. Publish only on commit.
		b.publish = func() (any, error) {
			if b.uiVariations == nil {
				b.uiVariations = map[string]uiVariation{}
			}
			b.uiVariations[name] = v
			return v.info(name), nil
		}
		return v.info(name), nil
	}
	v, ok := b.uiVariations[name]
	if !ok {
		return nil, fmt.Errorf("unknown UI variation %q", name)
	}
	if (op != "ui.compare" || a["version"] != nil) && version != v.version {
		return nil, errors.New("supply the reviewed UI variation version")
	}
	if op != "ui.compare" && op != "ui.accept" && len(a) != 2 {
		return nil, errors.New("expected a UI variation name and version")
	}
	if op == "ui.discard" {
		if err := b.independent(); err != nil {
			return nil, err
		}
		b.publish = func() (any, error) { delete(b.uiVariations, name); return true, nil }
		return true, nil
	}
	u, err := b.uiVariationDraft(name)
	if err != nil {
		return nil, err
	}
	if err = u.doc.Check(b.doc); err != nil {
		return nil, err
	}
	if err = u.checkProtections(b.doc); err != nil {
		return nil, err
	}
	switch op {
	case "ui.compare":
		var opts struct {
			Name, Version, Against string
			Source                 bool
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		before := u.review.source
		info := v.info(name)
		if opts.Against != "" {
			other, err := b.uiVariationDraft(opts.Against)
			if err != nil {
				return nil, err
			}
			if other.review.revision != u.review.revision || other.doc.ID() != u.doc.ID() || other.editorBase != u.editorBase {
				return nil, errors.New("UI proposals have different bases")
			}
			if err := other.doc.Check(b.doc); err != nil {
				return nil, err
			}
			if err := other.checkProtections(b.doc); err != nil {
				return nil, err
			}
			before = other.doc.Source()
			info["against"], info["againstVersion"] = opts.Against, b.uiVariations[opts.Against].version
		}
		changes, err := authoring.StudioChanges(before, u.doc.Source())
		if err != nil {
			return nil, err
		}
		info["changes"] = changes
		if opts.Source {
			info["before"], info["after"] = before, u.doc.Source()
		}
		return info, nil
	case "ui.accept":
		// Decode only after checking exact names. Go's JSON decoder accepts
		// "Changes", which must never silently turn a subset into full approval.
		for k := range a {
			if k != "name" && k != "version" && k != "changes" {
				return nil, fmt.Errorf("unexpected ui.accept option %q", k)
			}
		}
		var opts struct {
			Name, Version string
			Changes       []int
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if err := u.doc.CollapseReview(u.review.source, u.review.revision); err != nil {
			return nil, err
		}
		if _, partial := a["changes"]; partial {
			changes, err := authoring.StudioChanges(u.review.source, u.doc.Source())
			if err != nil {
				return nil, err
			}
			if b.ui.doc != nil {
				if b.ui.review.revision != u.review.revision || b.ui.editorBase != u.editorBase || b.ui.doc.ID() != u.doc.ID() {
					return nil, errors.New("selected UI changes need the same original draft")
				}
				u = b.ui
			} else if err := u.doc.Undo(u.doc.Revision()); err != nil {
				return nil, err
			}
			u.doc, err = authoring.SelectStudioChanges(u.doc, changes, opts.Changes)
			if err != nil {
				return nil, err
			}
			if err := u.checkProtections(b.doc); err != nil {
				return nil, err
			}
			if _, err := u.doc.Compile(b.doc, u.data); err != nil {
				return nil, err
			}
		} else if b.ui.doc != nil {
			return nil, errors.New("accept into a fresh UI draft")
		}
		b.ui = u
		return u.info(), nil
	case "ui.share":
		if err := b.independent(); err != nil {
			return nil, err
		}
		if u.editorBase == "" {
			return nil, errors.New("only variations from ui.current can be shared")
		}
		changes, err := authoring.StudioChanges(u.review.source, u.doc.Source())
		if err != nil {
			return nil, err
		}
		p := StudioProposal{Name: name, Document: u.doc, Base: u.editorBase, Data: u.data, Changes: changes, SuiteRevision: u.review.suiteRevision}
		b.action = op
		b.params = Args{"proposal": p}
		return v.info(name), nil
	}
	return nil, errors.New("unknown UI variation operation")
}
