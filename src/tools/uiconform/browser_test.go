package main

import (
	"os/exec"
	"testing"
)

func TestNESCDPMatchesResponsesByID(t *testing.T) {
	b, e := exec.Command("node", "--test", "browser.test.mjs", "cdp-endpoint.test.mjs").CombinedOutput()
	t.Log(string(b))
	if e != nil {
		t.Fatal(e)
	}
}
