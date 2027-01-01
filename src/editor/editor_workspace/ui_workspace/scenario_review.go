package ui_workspace

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/localization"
)

// ShareStudio is called on the editor thread. Receiving a proposal never
// changes the artist's source, current mode, viewport or sample data.
func (w *UIWorkspace) ShareStudio(p automation.StudioProposal) error {
	if len(w.sc.proposals) >= 8 {
		return errors.New("dismiss a proposal in UI Studio first (limit 8)")
	}
	for _, old := range w.sc.proposals {
		if p.Name == old.Name {
			return errors.New("a proposal with this name is already in Review")
		}
	}
	if err := w.checkProposal(p); err != nil {
		return err
	}
	w.sc.proposals = append(w.sc.proposals, p)
	w.refreshReview()
	w.status(w.Host.Messages.Format("editor.studio.infoProposalReceivedOpenReviewToInspect", localization.Args{"name": p.Name}))
	return nil
}

func (w *UIWorkspace) checkProposal(p automation.StudioProposal) error {
	snap, err := w.StudioSnapshot()
	if err != nil {
		return err
	}
	s := snap.Document
	if p.Document == nil || s.ID() != p.Document.ID() || s.Path() != p.Document.Path() || s.Revision() != p.Base || !reflect.DeepEqual(snap.Data, p.Data) {
		return errors.New("Screen or sample changed. Create a fresh proposal from ui.current.")
	}
	suite, err := automation.LoadStudioSuite(w.project().Files, s.ID())
	if err != nil {
		return err
	}
	if suite.Revision != p.SuiteRevision {
		return errors.New("Scenarios or protections changed. Refresh the proposal.")
	}
	if err := p.Document.Check(w.project()); err != nil {
		return err
	}
	return authoring.CheckStudioProtections(s.Source(), p.Document.Source(), suite.Protections)
}

func proposalIndices(text string, count int) ([]int, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var out []int
	for _, part := range strings.Split(text, ",") {
		i, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || i < 1 || i > count || slices.Contains(out, i) {
			return nil, errors.New("Use unique change numbers separated by commas, or clear the field for all changes.")
		}
		out = append(out, i)
	}
	return out, nil
}

func (w *UIWorkspace) reviewProposal(op string) error {
	i := w.scenarioIndex("scOffers")
	if i < 0 || i >= len(w.sc.proposals) {
		return errors.New("Select a shared proposal.")
	}
	p := w.sc.proposals[i]
	if op != "discard" {
		indices, err := proposalIndices(w.input("scIndices"), len(p.Changes))
		if err != nil {
			return err
		}
		snap, err := w.StudioSnapshot()
		if err != nil {
			return err
		}
		p.Document, err = p.Selected(snap.Document, indices)
		if err != nil {
			return err
		}
		if err := w.checkProposal(p); err != nil {
			return err
		}
		if op == "preview" {
			compiled, err := p.Document.Compile(w.project(), p.Data)
			if err != nil {
				return err
			}
			w.launchPreview(compiled, true)
			return nil
		}
		if err := w.ApplyStudio(p.Base, p.Document, p.Data); err != nil {
			return err
		}
	} else if w.shell.audition {
		w.render()
	}
	w.sc.proposals = slices.Delete(w.sc.proposals, i, i+1)
	w.setInput("scIndices", "")
	w.refreshReview()
	return nil
}
func (w *UIWorkspace) refreshReview() {
	var offers, locks []string
	for _, p := range w.sc.proposals {
		offers = append(offers, p.Name)
	}
	label := w.Host.Messages.Label("editor.studio.review", "Review")
	if len(offers) > 0 {
		label = fmt.Sprintf("%s (%d)", w.Host.Messages.Label("editor.studio.review", "Review"), len(offers))
	}
	w.label("scReview", label)
	selected := w.scenarioIndex("scOffers")
	if selected >= len(offers) {
		selected = 0
	}
	w.scenarioOptions("scOffers", offers, selected, w.Host.Messages.Label("editor.studio.reportOffers", "No proposals"))
	w.proposalDetails()
	for _, lock := range w.sc.suite.Protections {
		locks = append(locks, strings.TrimSpace(lock.Key+lock.Selector+"  "+lock.Property))
	}
	w.scenarioOptions("scLocks", locks, 0, w.Host.Messages.Label("editor.studio.reportLocks", "No protections"))
}
func (w *UIWorkspace) proposalDetails() {
	var b strings.Builder
	if i := w.scenarioIndex("scOffers"); i >= 0 && i < len(w.sc.proposals) {
		p := w.sc.proposals[i]
		if len(p.Changes) == 1 {
			fmt.Fprintln(&b, w.Host.Messages.Label("editor.studio.reportOneChange", "1 change"))
		} else {
			fmt.Fprintln(&b, w.Host.Messages.FormatLabel("editor.studio.reportChanges", "{total} changes", localization.Args{"total": len(p.Changes)}))
		}
		for n, c := range p.Changes {
			fmt.Fprintf(&b, "\n%d. %s   %s%s %s\n", n+1, studioTerm(w.Host.Messages, c.Kind), c.Key, c.Selector, c.Property)
			if !c.Added {
				fmt.Fprintln(&b, "- "+c.Before)
			}
			if !c.Removed {
				fmt.Fprintln(&b, "+ "+c.After)
			}
		}
	}
	view := w.element("scChanges").UI.ToTextArea()
	view.SetTextWithoutEvent(b.String())
	view.SetScrollY(0)
}
func (w *UIWorkspace) protect(add bool) error {
	if w.draft == nil || w.draft.ID() == "" {
		return errors.New("Save the screen before managing protections.")
	}
	suite := w.sc.suite
	locks := slices.Clone(suite.Protections)
	if add {
		p := authoring.StudioProtection{Selector: w.input("scSelector"), Property: w.input("scProperty")}
		if p.Selector == "" {
			p.Key = w.primary()
		}
		suite.Protections = append(locks, p)
		if err := authoring.ValidateStudioProtectionTargets(w.source.Text(), suite.Protections); err != nil {
			return err
		}
		return w.persistSuite(suite, w.sc.name)
	}
	i := w.scenarioIndex("scLocks")
	if i < 0 || i >= len(locks) {
		return errors.New("Select a protection to release.")
	}
	suite.Protections = slices.Delete(locks, i, i+1)
	return w.confirmReview(w.Host.Messages.Label("editor.studio.releaseProtection", "Release protection?"), w.element("scLocks").UI.ToSelect().Name(), w.Host.Messages.Label("editor.studio.release", "Release"), func() error { return w.persistSuite(suite, w.sc.name) })
}
