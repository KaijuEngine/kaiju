package gameplay

import (
	"kaijuengine.com/bootstrap"
	"testing"
)

func TestContract(t *testing.T) {
	var game bootstrap.GameInterface = &Game{}
	if game == nil {
		t.Fatal("interface")
	}
}
