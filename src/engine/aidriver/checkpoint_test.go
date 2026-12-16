package aidriver

import (
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/windowing"
)

func TestCheckpointClockAndEntities(t *testing.T) {
	h := engine.NewHost("checkpoint", nil, nil)
	h.Updater = engine.NewUpdater()
	h.LateUpdater = engine.NewUpdater()
	h.Physics().SetFixedTimeStep(.125)
	hero := engine.NewEntity(h.WorkGroup())
	hero.SetName("Velvet")
	h.SetEntityId(hero, "hero")
	h.AdvanceSimulation(.15)
	h.SetSimulationPaused(true)
	start := simulationState(h)
	h.StepSimulation()
	h.AdvanceSimulation(2)
	d := driver{host: h}
	tick := uint64(1)
	req := checkpointRequest{Entities: []string{"Velvet"}, Fields: []string{"active"}, Tick: &tick, Width: 1280, Height: 720}
	state, err := d.checkpointState(start, req, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	selected := state["entities"].(session.Args)["Velvet"].(session.Args)
	if state["tick"] != tick || len(selected) != 1 || selected["active"] != hero.IsActive() || state["camera"] == nil {
		t.Fatal(state)
	}
	if _, err := d.checkpointState(start, req, 640, 360); err == nil {
		t.Fatal("accepted changed framebuffer")
	}
	tick = 2
	if _, err := d.checkpointState(start, req, 1280, 720); err == nil {
		t.Fatal("accepted different tick")
	}
	tick = 1
	req.Region = &CheckpointRegion{X: 1000, Y: 600, Width: 280, Height: 120}
	if got, err := d.checkpointState(start, req, 1280, 720); err != nil || got["region"] != *req.Region {
		t.Fatal(got, err)
	}
	req.Region.X++
	if _, err := d.checkpointState(start, req, 1280, 720); err == nil {
		t.Fatal("accepted clipped rectangle")
	}
	req.Region = nil
	req.Fields = []string{"render"}
	rendered, err := d.checkpointState(start, req, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	diag := rendered["entities"].(session.Args)["Velvet"].(session.Args)["render"].(diagnostic)
	if diag.ID != "hero" || len(diag.Warnings) == 0 {
		t.Fatal(diag)
	}
	req.Entities = []string{"missing"}
	if _, err := d.checkpointState(start, req, 1280, 720); err == nil {
		t.Fatal("accepted missing entity")
	}
}

func TestCheckpointValidationAndReplay(t *testing.T) {
	// No renderer is needed. Every invalid request must fail before dispatch.
	h := NewSession(&engine.Host{Window: &windowing.Window{}}).Handler()
	for script, msg := range map[string]string{
		`kaiju.game.checkpoint{name="../bad"}`:                                                     "checkpoint name",
		`kaiju.game.checkpoint{name="good"}`:                                                       "game.pause",
		`kaiju.game.replay({{name="game.checkpoint", args={name="valid"}}})`:                       "game.pause",
		`kaiju.game.replay({{name="game.quit"}})`:                                                  "invalid recording",
		`kaiju.game.check_resolutions{name="a",sizes={{width=64,height=90}}}`:                      "game.pause",
		`kaiju.game.check_resolutions{name="a",sizes={{width=64,height=90},{width=64,height=90}}}`: "duplicate checkpoint",
		`kaiju.game.check_resolutions{name="a",sizes={{width=64,height=4097}}}`:                    "64..4096",
		`kaiju.game.check_resolutions{name="a",sizes={{width=64,height=90,unknown=true}}}`:         "unknown",
	} {
		raw, _ := json.Marshal(session.Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: %v", script, err)
		}
	}
}
