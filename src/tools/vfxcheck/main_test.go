package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/vfx"
)

func TestLibrary(t *testing.T) {
	var out, stderr bytes.Buffer
	if run([]string{"-library", "-json"}, &out, &stderr) != 0 || bytes.Count(out.Bytes(), []byte("\n")) != len(vfx.Library()) {
		t.Fatal(stderr.String(), out.String())
	}
	out.Reset()
	if run([]string{"-library", "-expand", "double-pulse"}, &out, &stderr) != 0 || bytes.Contains(out.Bytes(), []byte("builtin/shockwave")) {
		t.Fatal(stderr.String(), out.String())
	}
	if run([]string{"-library", "missing"}, &out, &stderr) != 1 || run([]string{"-library", "-expand"}, &out, &stderr) != 2 {
		t.Fatal("expected invalid ID or ambiguous expansion to fail")
	}
}

func TestPlatform(t *testing.T) {
	var out, stderr bytes.Buffer
	if run([]string{"-library", "-platform", "mobile", "campfire"}, &out, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	e, err := vfx.Decode(out.Bytes())
	if err != nil || !bytes.Contains(out.Bytes(), []byte("builtin/smoke")) || e.Layers[2].Rate != 42 {
		t.Fatal(out.String(), err)
	}
	for _, args := range [][]string{{"-library", "-platform", "mobile"}, {"-library", "-platform", "mobile", "-expand", "campfire"}, {"-library", "-platform", "unknown", "campfire"}} {
		out.Reset()
		if run(args, &out, &stderr) == 0 || out.Len() != 0 {
			t.Fatal(args, out.String())
		}
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ok := write("flare.vfx", `{"version":1,"name":"Flare","layers":[{"name":"Spiral","recipe":"builtin/spiral","capacity":30}]}`)
	bad := write("bad.vfx", `{"version":1,"name":"Oops","layers":[{"name":"X","recipe":"unknown"}]}`)
	var out, stderr bytes.Buffer
	if code := run([]string{bad, ok}, &out, &stderr); code != 1 ||
		!bytes.Contains(stderr.Bytes(), []byte("unknown")) || !bytes.Contains(out.Bytes(), []byte("estimated peak 144")) {
		t.Fatal(code, stderr.String(), out.String())
	}
	out.Reset()
	if run([]string{"-expand", ok}, &out, &stderr) != 0 || bytes.Contains(out.Bytes(), []byte("recipe")) {
		t.Fatal(stderr.String(), out.String())
	}
	if _, err := vfx.Parse(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	var report vfx.Report
	if run([]string{"-json", ok}, &out, &stderr) != 0 || json.Unmarshal(out.Bytes(), &report) != nil || report.Capacity != 30 {
		t.Fatal(stderr.String(), out.String())
	}
}
