package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
)

func TestEffectClipSamples(t *testing.T) {
	c := effectClip{width: 4, height: 2, frames: 19, start: 0.25, fps: 30, source: "Content/Fire.vfx"}
	frame := 0
	h := func(ctx context.Context, tool string, raw json.RawMessage) (mcp.Result, error) {
		var a struct {
			Target, Path           string
			Times                  []float64
			Width, Height, Columns int
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		if tool != "capture" || a.Target != "vfx" || a.Path != c.source || len(a.Times) > 16 {
			t.Fatal(a)
		}
		sheet := image.NewRGBA(image.Rect(0, 0, a.Width, a.Height))
		for i, at := range a.Times {
			if at != c.start+float64(frame)/30 {
				t.Fatal("wrong sample", at)
			}
			off := sheet.PixOffset(i%a.Columns*c.width, i/a.Columns*c.height)
			sheet.Pix[off], sheet.Pix[off+3] = byte(frame), 255
			frame++
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, sheet); err != nil {
			t.Fatal(err)
		}
		return mcp.Result{PNG: buf.Bytes()}, nil
	}
	var out bytes.Buffer
	if err := c.writeFrames(t.Context(), h, &out); err != nil {
		t.Fatal(err)
	}
	stride := c.width * c.height * 4
	if out.Len() != stride*c.frames {
		t.Fatal("wrong byte count", out.Len())
	}
	for i := range c.frames {
		if out.Bytes()[i*stride] != byte(i) {
			t.Fatal("wrong frame", i)
		}
	}
}

func TestEffectClipExport(t *testing.T) {
	if os.Getenv("KAIJU_TEST_FFMPEG") != "1" {
		t.Skip("set KAIJU_TEST_FFMPEG=1")
	}
	o := &automation.Offline{Current: &authoring.Document{}}
	h := automation.Session("headless", o, automation.Permissions{}).Handler()
	_, err := h(t.Context(), "execute", json.RawMessage(`{"script":"kaiju.vfx.create{recipe='builtin/campfire'};kaiju.vfx.preview{}"}`))
	if err != nil {
		t.Fatal(err)
	}
	c := effectClip{width: 320, height: 180, frames: 18, fps: 24, path: filepath.Join(t.TempDir(), "test.mp4")}
	if err := c.export(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(c.path)
	if err != nil || len(data) < 256 || string(data[4:8]) != "ftyp" || !bytes.Contains(data, []byte("mdat")) {
		t.Fatal("bad clip", len(data), err)
	}
	if err := c.export(t.Context(), h); err == nil {
		t.Fatal("overwrote a clip")
	}
}
