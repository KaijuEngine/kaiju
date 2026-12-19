package automation

import (
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
)

func (b *batch) openAnimationVariant(r animationRequest, m *animationdoc.Document) (*animationdoc.Document, error) {
	if !r.Shared {
		return b.animationVariants.Open(r.Variation)
	}
	if m == nil {
		live, err := b.currentAnimation(b.ctx)
		if err != nil {
			return nil, err
		}
		m = live.asset.Model
	}
	return m.Variants.Open(r.Variation)
}

func (b *batch) analyzeAnimation(name string, d *animationDraft, r animationRequest) (any, error) {
	owner, overrides := d.owner, d.links
	if r.Owner != "" && r.Owner != owner {
		owner, overrides = r.Owner, nil
	}
	if r.Links != nil {
		overrides = r.Links
	}
	links, err := b.doc.AnimationAnalysisLinks(owner, overrides)
	if err != nil {
		return nil, err
	}
	opts := authoring.AnimationAnalysisOptions{Target: d.target, Point: d.point, Samples: r.Samples, Checks: r.Checks}
	if r.Point != nil {
		opts.Point = *r.Point
	}
	if r.Target != nil {
		opts.Target = animation.NormalizeTarget(*r.Target)
	}
	m := d.asset.Model
	if name == "animation.compare" {
		candidate, err := b.openAnimationVariant(r, m)
		if err != nil {
			return nil, err
		}
		return b.doc.CompareAnimations(b.ctx, m, candidate, links, opts)
	}
	if name == "animation.path" && owner == "" {
		return nil, errors.New("animation.path requires an owner")
	}
	report, err := b.doc.AnalyzeAnimation(b.ctx, m, links, opts)
	if err != nil {
		return nil, err
	}
	switch name {
	case "animation.check":
		return Args{"checks": report.Checks, "passed": report.Passed, "revision": m.Revision()}, nil
	case "animation.path":
		return Args{"path": report.Path, "distance": report.Distance, "peakSpeed": report.PeakSpeed, "revision": m.Revision()}, nil
	}
	return report, nil
}
