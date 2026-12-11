package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/integration_testing/nescase"
)

func TestNESCompareKeepsUnsupportedCasesBlocked(t *testing.T) {
	for _, c := range []config{{backend: "webgpu"}, {backend: "vulkan"}} {
		r := compare(c, nescase.Manifest{}, nescase.Case{ID: "unsupported", DPR: 1, Actions: []nescase.Action{{Op: "unrecognized"}}}, t.TempDir(), nil)
		if r.Status != "BLOCKED" {
			t.Errorf("unsupported became %s: %s", r.Status, r.Error)
		}
	}
}

func TestComparePairRequiresIntactCaptures(t *testing.T) {
	dir := t.TempDir()
	v := nescase.Case{ID: "pair", Width: 2, Height: 1, DPR: 1}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.Set(1, 0, color.White)
	for _, name := range []string{"engine", "reference"} {
		path := filepath.Join(dir, name+".png")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, img)
		if closeErr := file.Close(); err != nil || closeErr != nil {
			t.Fatalf("write image: %v, close: %v", err, closeErr)
		}
		hash, err := hashFile(path)
		if err != nil {
			t.Fatal(err)
		}
		meta := map[string]any{"kind": "engine", "backend": "vulkan", "caseID": v.ID, "pngSHA256": hash, "status": "CAPTURED", "build": "test"}
		if name == "reference" {
			meta["kind"], meta["backend"] = "browser-reference", "chromium"
		}
		if err := jsonWrite(filepath.Join(dir, name+".json"), meta); err != nil {
			t.Fatal(err)
		}
	}
	c := config{backend: "vulkan", pair: true}
	if r := compare(c, nescase.Manifest{}, v, dir, nil); r.Status != "MATCH" {
		t.Fatal(r)
	}
	c.pair = false
	if r := compare(c, nescase.Manifest{}, v, dir, nil); r.Status != "AWAITING REVIEW" {
		t.Fatal(r)
	}
	c.pair = true
	// Even a PNG which decodes to exactly the same pixels must match its metadata.
	f, err := os.OpenFile(filepath.Join(dir, "engine.png"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write([]byte("altered"))
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatalf("alter image: %v, close: %v", err, closeErr)
	}
	if r := compare(c, nescase.Manifest{}, v, dir, nil); r.Status != "RED" {
		t.Fatal(r)
	}
}
