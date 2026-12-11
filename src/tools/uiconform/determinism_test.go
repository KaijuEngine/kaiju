package main

import (
	"kaijuengine.com/integration_testing/nescase"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNESCaptureDeterministicTwice(t *testing.T) {
	out := os.Getenv("NES_INTEGRATION_OUT")
	if out == "" {
		t.Skip("set NES_INTEGRATION_OUT to a freshly recorded native build")
	}
	out, e := filepath.Abs(out)
	if e != nil {
		t.Fatal(e)
	}
	t.Chdir("../..")
	c, _ := parseConfig([]string{"capture", "--out", out})
	c.out = out
	if e = validateBuild(c); e != nil {
		t.Fatal(e)
	}
	m, e := nescase.Load(c.suite)
	if e != nil {
		t.Fatal(e)
	}
	v, e := m.Case("buttons-default")
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(out, "cases", v.ID)
	if e = capture(c, v, dir); e != nil {
		t.Fatal(e)
	}
	first, e := readPNG(filepath.Join(dir, "engine.png"))
	if e != nil {
		t.Fatal(e)
	}
	var a, b map[string]any
	if e = jsonRead(filepath.Join(dir, "engine.json"), &a); e != nil {
		t.Fatal(e)
	}
	if e = capture(c, v, dir); e != nil {
		t.Fatal(e)
	}
	second, e := readPNG(filepath.Join(dir, "engine.png"))
	if e != nil {
		t.Fatal(e)
	}
	if e = jsonRead(filepath.Join(dir, "engine.json"), &b); e != nil {
		t.Fatal(e)
	}
	n, e := differentPixels(first, second)
	if e != nil || n != 0 {
		t.Fatalf("nondeterministic actual GPU pixels: %d %v", n, e)
	}
	if !reflect.DeepEqual(a["metrics"], b["metrics"]) {
		t.Fatal("native layout metrics changed between captures")
	}
	t.Log("two actual native captures: decoded pixels and layout metrics identical")
}
