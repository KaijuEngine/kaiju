package main

import (
	"testing"
)

func TestNESCLICaptureFailureNonzero(t *testing.T) {
	c, _ := parseConfig([]string{"capture", "--out", t.TempDir(), "--suite", "does-not-exist.json"})
	if e := execute(c); e == nil {
		t.Fatal("failed capture returned success")
	}
}
