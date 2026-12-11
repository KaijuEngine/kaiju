package main

import (
	"os/exec"
	"testing"
)

func TestNESReferenceUsesLocalAssetsOnly(t *testing.T) {
	b, e := exec.Command("node", "--test", "reference.test.mjs").CombinedOutput()
	t.Log(string(b))
	if e != nil {
		t.Fatal(e)
	}
}
