package editor

import (
	"bytes"
	"encoding/base64"
	"flag"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
)

func checkpointFixture(t *testing.T, name string, tick int, red byte) session.Args {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.Pix[0], img.Pix[3] = red, 255
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	return session.Args{"checkpoints": session.Args{name: session.Args{
		"state": session.Args{"tick": tick, "width": 2, "height": 1},
		"png":   base64.StdEncoding.EncodeToString(raw.Bytes()),
	}}}
}

func TestCheckpointCameraSignedZero(t *testing.T) {
	before := []byte(`{"view":[-0,0],"name":"-0","tick":9007199254740992}`)
	if !equalCheckpointState(before, []byte(`{"view":[0,-0],"name":"-0","tick":9007199254740992}`)) {
		t.Fatal("signed camera zeros changed the checkpoint")
	}
	for _, after := range []string{
		`{"view":[0,0],"name":"0","tick":9007199254740992}`,
		`{"view":[0,0],"name":"-0","tick":9007199254740993}`,
		`{"view":[0,1e-9],"name":"-0","tick":9007199254740992}`,
	} {
		if equalCheckpointState(before, []byte(after)) {
			t.Fatal("missed checkpoint difference", after)
		}
	}
}

func TestGameplayCheckpointBaselines(t *testing.T) {
	dir := t.TempDir()
	c := checkpointOptions{dir: dir, tolerance: .01}
	check := func(tick int, red byte, msg string) {
		t.Helper()
		err := c.process(checkpointFixture(t, "vault", tick, red))
		if (msg == "" && err != nil) || (msg != "" && (err == nil || !strings.Contains(err.Error(), msg))) {
			t.Fatalf("want %q, got %v", msg, err)
		}
	}
	check(10, 20, "--update-checkpoints")
	c.update = true
	check(10, 20, "")
	c.update = false
	check(10, 21, "")
	check(11, 20, "state mismatch")
	check(10, 220, "exceeds")
	for _, file := range []string{"vault.actual.png", "vault.diff.png", "checkpoints.actual.json"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	c.tolerance = 0
	check(10, 20, "")
	check(10, 21, "exceeds")
	c.update = true
	check(11, 220, "")
	c.update = false
	check(11, 220, "")
	if err := c.process(checkpointFixture(t, "other", 11, 220)); err == nil || !strings.Contains(err.Error(), "missing checkpoint vault") {
		t.Fatal(err)
	}
}

func TestGameplayCheckpointOutputBoundary(t *testing.T) {
	c := checkpointFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	data := checkpointFixture(t, "vault", 2, 0)
	if err := c.process(data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["checkpoints"].(session.Args)["vault"].(session.Args)["png"]; ok {
		t.Fatal("printed PNG")
	}
	c.update = true
	if c.validate("test", true) == nil {
		t.Fatal("update without --checkpoints")
	}
	c.dir = t.TempDir()
	if c.validate("run", true) == nil || c.validate("test", false) == nil {
		t.Fatal("accepted wrong mode")
	}
	for _, name := range []string{"../a", "a/b", `a\b`, "C:abs", "img.actual", ""} {
		if err := c.process(checkpointFixture(t, name, 1, 1)); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	c.tolerance = math.NaN()
	if c.validate("test", true) == nil {
		t.Fatal("NaN tolerance")
	}
}

func TestCheckpointUpdatePreservesLinkedFile(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "baselines")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(base, "other.png")
	if err := os.WriteFile(original, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, filepath.Join(dir, "vault.png")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	opts := checkpointOptions{dir: dir, update: true}
	if err := opts.process(checkpointFixture(t, "vault", 3, 4)); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(original); err != nil || string(got) != "keep" {
		t.Fatalf("modified linked file %q: %v", got, err)
	}
	bad := checkpointFixture(t, "vault", 4, 5)
	record := bad["checkpoints"].(session.Args)["vault"].(session.Args)
	pngData, _ := base64.StdEncoding.DecodeString(record["png"].(string))
	record["png"] = base64.StdEncoding.EncodeToString(pngData[:len(pngData)-8])
	if err := opts.process(bad); err == nil {
		t.Fatal("updated baseline with a truncated image")
	}
	opts.update = false
	if err := opts.process(checkpointFixture(t, "vault", 3, 4)); err != nil {
		t.Fatal("baseline was changed:", err)
	}
}
