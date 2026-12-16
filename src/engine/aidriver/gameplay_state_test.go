package aidriver

import "testing"

type stateProvider map[string]any

func (s stateProvider) PlaytestState() map[string]any { return s }
func TestGameplaySnapshot(t *testing.T) {
	s := stateProvider{"keys": 2}
	data := gameplaySnapshot(s)
	s["keys"] = 1
	if string(data) != `{"keys":2}` {
		t.Fatal(string(data))
	}
	if gameplaySnapshot(nil) != nil || gameplaySnapshot(stateProvider{"x": make(chan int)}) != nil {
		t.Fatal("invalid provider")
	}
}
