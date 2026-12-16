package editor

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/aidriver"
)

type checkpointOptions struct {
	dir       string
	update    bool
	tolerance float64
	onSaved   func(name string, png []byte)
}

func checkpointFlags(fs *flag.FlagSet) *checkpointOptions {
	c := new(checkpointOptions)
	fs.StringVar(&c.dir, "checkpoints", "", "compare gameplay checkpoints to baselines in DIR")
	fs.BoolVar(&c.update, "update-checkpoints", false, "explicitly create or replace gameplay baselines")
	fs.Float64Var(&c.tolerance, "checkpoint-tolerance", .01, "maximum normalized RGBA RMS for gameplay checkpoints (0..1)")
	return c
}

func (c *checkpointOptions) validate(cmd string, game bool) error {
	if math.IsNaN(c.tolerance) || c.tolerance < 0 || c.tolerance > 1 {
		return errors.New("checkpoint tolerance must be between 0 and 1")
	}
	if c.dir == "" {
		if c.update || c.tolerance != .01 {
			return errors.New("checkpoint options require --checkpoints DIR")
		}
		return nil
	}
	if cmd != "test" || !game {
		return errors.New("--checkpoints requires test with --attach or --launch")
	}
	return nil
}

// This is the only side of the connection with access to baseline files.
// An attached game supplies data, never paths or permission to update.
func (c *checkpointOptions) process(data any) error {
	return c.processRoot(nil, c.dir, data)
}

func (c *checkpointOptions) processRoot(parent *os.Root, dir string, data any) error {
	result, _ := data.(session.Args)
	records, _ := result["checkpoints"].(session.Args)
	if dir == "" {
		for _, v := range records {
			record, _ := v.(session.Args)
			delete(record, "png")
		}
		return nil
	}
	if len(records) == 0 || len(records) > aidriver.MaxCheckpoints {
		return errors.New("expected 1 to 16 game.checkpoint calls")
	}
	states := session.Args{}
	images := map[string][]byte{}
	regions := map[string]image.Rectangle{}
	seen := map[string]bool{}
	remaining := aidriver.MaxCheckpointBytes
	for name, v := range records {
		if !aidriver.ValidCheckpointName(name) || seen[strings.ToLower(name)] {
			return fmt.Errorf("invalid or duplicate checkpoint name %q", name)
		}
		seen[strings.ToLower(name)] = true
		record, _ := v.(session.Args)
		state, _ := record["state"].(session.Args)
		raw, _ := record["png"].(string)
		delete(record, "png")
		if len(state) == 0 || len(raw) == 0 || len(raw) > base64.StdEncoding.EncodedLen(remaining) {
			return fmt.Errorf("invalid or oversized checkpoint %q", name)
		}
		img, err := base64.StdEncoding.DecodeString(raw)
		remaining -= len(img)
		if err != nil || remaining < 0 {
			return fmt.Errorf("invalid or oversized checkpoint PNG %q", name)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(img))
		if err != nil || cfg.Width > aidriver.MaxCheckpointSide || cfg.Height > aidriver.MaxCheckpointSide {
			return fmt.Errorf("invalid image or dimensions for checkpoint %q", name)
		}
		if v, ok := state["region"]; ok {
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			var region aidriver.CheckpointRegion
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&region); err != nil {
				return fmt.Errorf("checkpoint %s region: %w", name, err)
			}
			regions[name], err = region.Bounds(cfg.Width, cfg.Height)
			if err != nil {
				return fmt.Errorf("checkpoint %s: %w", name, err)
			}
		}
		if c.update {
			if _, err = png.Decode(bytes.NewReader(img)); err != nil {
				return fmt.Errorf("checkpoint %q: %w", name, err)
			}
		}
		states[name] = state
		images[name] = img
	}
	manifest, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	if len(manifest) > 1<<20 {
		return errors.New("checkpoint state exceeds 1 MiB")
	}
	if c.update && parent == nil {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	var root *os.Root
	if parent != nil {
		root, err = parent.OpenRoot(dir)
	} else {
		root, err = os.OpenRoot(dir)
	}
	if err != nil {
		return fmt.Errorf("checkpoint directory (create baselines with --update-checkpoints): %w", err)
	}
	defer root.Close()
	if c.update {
		for name, img := range images {
			if err := writeCheckpoint(root, name+".png", img); err != nil {
				return err
			}
		}
		if err := writeCheckpoint(root, "checkpoints.json", manifest); err != nil {
			return err
		}
		if c.onSaved != nil {
			for name, img := range images {
				c.onSaved(name, img)
			}
		}
		return nil
	}
	baseline, err := readCheckpoint(root, "checkpoints.json", 1<<20)
	if err != nil {
		return fmt.Errorf("read baselines (create with --update-checkpoints): %w", err)
	}
	var expected session.Args
	decoder := json.NewDecoder(bytes.NewReader(baseline))
	decoder.UseNumber()
	if err := decoder.Decode(&expected); err != nil {
		return fmt.Errorf("invalid checkpoints.json: %w", err)
	}
	var failures []error
	for name := range expected {
		if _, ok := states[name]; !ok {
			failures = append(failures, fmt.Errorf("missing checkpoint %s", name))
		}
	}
	for name, img := range images {
		reference, err := readCheckpoint(root, name+".png", aidriver.MaxCheckpointBytes)
		var diff []byte
		record := records[name].(session.Args)
		if err == nil {
			var rms float64
			var changed int
			diff, rms, changed, err = automation.ComparePNGRegion(reference, img, regions[name])
			if err == nil {
				record["rms"] = rms
				record["changedPixels"] = changed
				if rms > c.tolerance {
					err = fmt.Errorf("RGBA RMS %.8g exceeds %.8g (%d changed pixels)", rms, c.tolerance, changed)
				}
			}
		}
		before, _ := json.Marshal(expected[name])
		after, _ := json.Marshal(states[name])
		if !equalCheckpointState(before, after) {
			err = errors.Join(err, errors.New("state mismatch (see checkpoints.actual.json)"))
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("checkpoint %s: %w", name, err), writeCheckpoint(root, name+".actual.png", img))
			if len(diff) > 0 {
				failures = append(failures, writeCheckpoint(root, name+".diff.png", diff))
			}
		}
	}
	if len(failures) > 0 {
		failures = append(failures, writeCheckpoint(root, "checkpoints.actual.json", manifest))
	}
	return errors.Join(failures...)
}

// A different camera basis can flip the sign bit of a zero matrix entry.
// Keep exact comparisons for labels, large integer IDs and all nonzero values.
func equalCheckpointState(before, after []byte) bool {
	if bytes.Equal(before, after) {
		return true
	}
	a := json.NewDecoder(bytes.NewReader(before))
	b := json.NewDecoder(bytes.NewReader(after))
	a.UseNumber()
	b.UseNumber()
	for {
		x, errX := a.Token()
		y, errY := b.Token()
		if errX != nil || errY != nil {
			return errX == io.EOF && errY == io.EOF
		}
		if x == json.Number("-0") {
			x = json.Number("0")
		}
		if y == json.Number("-0") {
			y = json.Number("0")
		}
		if x != y {
			return false
		}
	}
}

func readCheckpoint(root *os.Root, name string, maxBytes int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("checkpoint file %q too large", name)
	}
	return data, err
}

// Replace the directory entry instead of truncating a symlink or hard link.
func writeCheckpoint(root *os.Root, name string, data []byte) error {
	tmp := name + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		root.Remove(tmp)
	}
	return err
}
