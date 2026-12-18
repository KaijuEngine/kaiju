// Package engine_entity_data_sequence binds typed sequences to Stage entities.
package engine_entity_data_sequence

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

type SequenceEntityData struct {
	Sequence string `tip:"Edit reusable property tracks and their playback settings in Animation."`
}

func init()              { engine.RegisterEntityData(SequenceEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(SequenceEntityData{}) }

// Initialize after ordinary Stage components, including physics and UI.
func (SequenceEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint + 100
}

func (d SequenceEntityData) Init(e *engine.Entity, h *engine.Host) {
	startSequence(d.Sequence, e, h)
}

// Presentation lets a KUI document or a project-specific UI host own its
// element lookup and layout. The runtime has no dependency on a UI toolkit.
type Presentation interface {
	ApplyPresentation(key, property string, progress matrix.Float) error
}

const presentationKey = "kaiju.sequence.presentation"

type presentationLink struct{ Presentation }

func BindPresentation(e *engine.Entity, p Presentation) func() {
	link := &presentationLink{p}
	e.AddNamedData(presentationKey, link)
	return func() {
		if link.Presentation == nil {
			return
		}
		e.RemoveNamedData(presentationKey, link)
		if r, ok := link.Presentation.(interface{ Restore() }); ok {
			r.Restore()
		}
		link.Presentation = nil
	}
}
