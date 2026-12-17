package editor

import (
	"errors"
	"testing"
)

func TestAutoTestStartup(t *testing.T) {
	ed := &Editor{initializedWorkspaces: map[string]struct{}{"stage": {}, "content": {}}}
	build := make(chan error, 1)
	startup := autoTestStartup{build: build}
	check := func(want bool) {
		t.Helper()
		if ready, err := startup.ready(ed); err != nil || ready != want {
			t.Fatalf("ready = %v, %v, want %v, nil", ready, err, want)
		}
	}

	// Fast rendering must never let the test race ahead of the build.
	for range 120 {
		check(false)
	}
	build <- nil
	check(true)

	// A completed build stays ready while a stage restore or modal finishes.
	load := ed.stageView.Manager().BeginBindingLoad()
	check(false)
	if err := load.Prepare(nil); err != nil {
		t.Fatal(err)
	}
	if !load.Step(nil) {
		t.Fatal("empty stage did not finish loading")
	}
	ed.blurred = 1
	check(false)
	ed.blurred = 0
	check(true)
}

func TestAutoTestStartupFailure(t *testing.T) {
	ed := &Editor{initializedWorkspaces: map[string]struct{}{"stage": {}, "content": {}}}
	build := make(chan error, 1)
	failure := errors.New("compile failed")
	build <- failure
	startup := autoTestStartup{build: build}
	if ready, err := startup.ready(ed); ready || !errors.Is(err, failure) {
		t.Fatalf("expected build failure, got ready = %v, err = %v", ready, err)
	}
	delete(ed.initializedWorkspaces, "content")
	if ready, err := startup.ready(ed); ready || err == nil {
		t.Fatalf("expected missing workspace error, got ready = %v, err = %v", ready, err)
	}
}
