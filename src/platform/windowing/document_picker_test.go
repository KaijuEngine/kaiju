package windowing

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestDocumentPickerLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staged")
	var started []documentRequest
	var reply string
	picker := &DocumentPicker{
		start: func(s string) error {
			var r documentRequest
			if err := json.Unmarshal([]byte(s), &r); err != nil {
				return err
			}
			started = append(started, r)
			return nil
		},
		poll: func() (string, error) { return reply, nil },
	}
	if err := picker.Open(path, "*/*", 128); err != nil {
		t.Fatal(err)
	}
	if err := picker.Create(path, "test.pxl", "application/octet-stream"); err == nil {
		t.Fatal("accepted concurrent picker")
	}
	if _, done, err := picker.Poll(); done || err != nil {
		t.Fatal("premature completion")
	}
	reply = `{"name":"水 🐳.pxl","canceled":false,"error":""}`
	if name, done, err := picker.Poll(); !done || err != nil || name != "水 🐳.pxl" {
		t.Fatal(name, done, err)
	}
	if _, done, _ := picker.Poll(); done {
		t.Fatal("duplicate completion")
	}
	if err := picker.Create(path, "水 🐳.pxl", "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	reply = `{"canceled":true}`
	if _, done, err := picker.Poll(); !done || !errors.Is(err, context.Canceled) {
		t.Fatal(done, err)
	}
	if err := picker.Share(path, "preview.png", "image/png"); err != nil {
		t.Fatal(err)
	}
	reply = `{"error":"access denied"}`
	if _, done, err := picker.Poll(); !done || err == nil || err.Error() != "access denied" {
		t.Fatal(done, err)
	}
	if len(started) != 3 || started[0].Op != "open" || started[0].Limit != 128 || started[1].Op != "create" || started[1].Name != "水 🐳.pxl" || started[2].Op != "share" || started[2].MIME != "image/png" || started[2].Path != path {
		t.Fatal(started)
	}
}

func TestDocumentPickerErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := NewDocumentPicker(nil).Share(path, "file", "*/*"); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatal(err)
	}
	failure := errors.New("missing activity")
	calls := 0
	picker := &DocumentPicker{start: func(string) error { calls++; return failure }}
	if picker.Open(path, "*/*", 0) == nil || picker.Create("relative", "file", "*/*") == nil || picker.Share(path, "", "image/png") == nil || calls != 0 {
		t.Fatal("invalid request reached activity")
	}
	if err := picker.Open(path, "*/*", 1); !errors.Is(err, failure) || picker.pending {
		t.Fatal(err)
	}
	picker.start = func(string) error { return nil }
	for _, poll := range []func() (string, error){
		func() (string, error) { return "", failure },
		func() (string, error) { return "{", nil },
	} {
		picker.poll = poll
		if err := picker.Open(path, "*/*", 1); err != nil {
			t.Fatal(err)
		}
		if _, ready, err := picker.Poll(); !ready || err == nil || picker.pending {
			t.Fatal(ready, err)
		}
	}
}
