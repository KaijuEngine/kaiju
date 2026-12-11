package main

import "testing"

func TestNESCLIRejectsUnknownFlags(t *testing.T) {
	if _, err := parseConfig([]string{"capture", "--mystery"}); err == nil {
		t.Fatal("unknown CLI flag accepted")
	}
}
