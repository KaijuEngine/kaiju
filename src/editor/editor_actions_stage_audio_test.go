package editor

import (
	"testing"

	"kaijuengine.com/editor/editor_action"
)

func TestStageAuthoringActionsAvailableToLiveAutomation(t *testing.T) {
	ed := &Editor{}
	ed.initializeActions()
	live := &liveAdapter{ed: ed}
	for _, id := range []editor_action.ActionID{
		ActionStageSpawnSound, ActionStageSpawnMusic, ActionStagePreviewAudio, ActionStageStopAudio, ActionStageAudioMonitor,
		ActionStageSpawnPatrol, ActionStageSpawnCover, ActionStageSpawnPickup,
		ActionStageSpawnReference, ActionStageCheckReferences,
	} {
		if _, ok := ed.actions.Registry().Registered(id); !ok {
			t.Fatalf("unregistered action %s", id)
		}
		if err := live.authorize(id); err != nil {
			t.Fatal(id, err)
		}
	}
}
