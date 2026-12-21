package editor

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"strconv"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_action"
)

func TestPreviewJobAccess(t *testing.T) {
	ed := new(Editor)
	ed.settings.MCP.APIKey = "local-key"
	const id = "run"
	server := httptest.NewServer(mcp.HTTPHandler(gameJobToken(ed.settings.MCP.APIKey, id), func(ctx context.Context, n string, a json.RawMessage) (mcp.Result, error) {
		if n != "capture" {
			t.Errorf("unexpected operation %s", n)
		}
		return mcp.Result{PNG: []byte("frame")}, nil
	}))
	defer server.Close()
	_, p, _ := net.SplitHostPort(server.Listener.Addr().String())
	port, _ := strconv.Atoi(p)
	job := buildJob{ID: id, State: "launching", AIDriver: true, Play: true, Port: port}
	ed.buildJobs.publish(job)
	if _, _, err := ed.liveGameClient(id); err == nil {
		t.Fatal("attached while launching")
	}
	job.State = "succeeded"
	ed.buildJobs.publish(job)
	ed.buildJobs.publish(buildJob{ID: "build", State: "succeeded"})
	ed.buildJobs.publish(buildJob{ID: "test", Profile: "default", State: "succeeded", AIDriver: true, Play: true, Port: port})
	for _, name := range []string{id, ""} {
		call, jobID, err := ed.liveGameClient(name)
		if err != nil || jobID != id {
			t.Fatal(jobID, err)
		}
		frame, err := call(context.Background(), "capture", nil)
		if err != nil || string(frame.PNG) != "frame" {
			t.Fatal(frame, err)
		}
	}
	for _, name := range []string{"unknown", "build", "test"} {
		if _, _, err := ed.liveGameClient(name); err == nil {
			t.Fatal("attached to invalid job", name)
		}
	}
	l := liveAdapter{ed: ed}
	if l.authorize(ActionStageRunPreview) == nil {
		t.Fatal("UI-only launch reachable through MCP")
	}
	for _, action := range []editor_action.ActionID{ActionStageLivePreview, ActionStagePreviewStatus, ActionStageStopPreview, ActionStagePreviewGuides, ActionStageCopyCamera, ActionStagePlayNavigation} {
		if err := l.authorize(action); err != nil {
			t.Fatal(action, err)
		}
	}
}
