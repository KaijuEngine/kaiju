package authoring

import "context"

// AtTime samples in clip seconds just like animation.sample, including
// paused and locked entities. The returned snapshot has independent poses.
func (d *Document) AtTime(ctx context.Context, seconds float64) (*Document, error) {
	if _, err := timelineSeconds(seconds); err != nil {
		return nil, err
	}
	out := d.Clone()
	var err error
	visit(&out.Stage.Entities, nil, func(l *location) bool {
		if err = ctx.Err(); err != nil {
			return false
		}
		e := l.get()
		if idx, seqErr := sequenceIndex(e); seqErr != nil {
			err = seqErr
			return false
		} else if idx >= 0 {
			if err = out.SampleSequence(e.Id, seconds); err != nil {
				return false
			}
		}
		var idx int
		idx, err = timelineIndex(e)
		if err != nil || idx < 0 {
			return err == nil
		}
		clip, readErr := readTimeline(e.DataBinding[idx])
		if readErr != nil {
			err = readErr
			return false
		}
		sampler, compileErr := clip.Compile()
		if compileErr != nil {
			err = compileErr
			return false
		}
		pose := sampler.Sample(seconds)
		e.Position, e.Rotation, e.Scale = pose.Position, pose.Rotation, pose.Scale
		return true
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
