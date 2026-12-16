package editor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/aidriver"
)

// @ cannot appear in a checkpoint name, including a checkpoint named final.
const finalFrame = "@final"

type frameRecord struct {
	State json.RawMessage `json:"state"`
}
type frameState struct {
	Tick   uint64
	Region *aidriver.CheckpointRegion
	HUD    *struct{ Passed bool }
}

func frameRecords(data json.RawMessage) map[string]frameRecord {
	var report struct {
		Result struct{ Checkpoints map[string]frameRecord }
	}
	// Failed builds and routes without checkpoints still have a valid report.
	if json.Unmarshal(data, &report) != nil {
		return nil
	}
	return report.Result.Checkpoints
}

func (job buildJob) frameRequest(name string) session.Args {
	args := session.Args{"target": "playtest", "jobId": job.ID}
	if name != finalFrame {
		args["checkpoint"] = name
	}
	return args
}

func (job buildJob) captureRequests(names []string, final bool, raw []byte) session.Args {
	frames := session.Args{}
	requests := session.Args{"frames": frames}
	if final {
		requests["final"] = job.frameRequest(finalFrame)
	}
	if len(names) > 0 {
		order := slices.Clone(names)
		ticks := map[string]uint64{}
		for name, record := range frameRecords(raw) {
			var s frameState
			if json.Unmarshal(record.State, &s) == nil {
				ticks[name] = s.Tick
			}
		}
		slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(ticks[a], ticks[b]) })
		for _, name := range names {
			frames[name] = job.frameRequest(name)
		}
		if final && len(order) < aidriver.MaxCheckpoints {
			order = append(order, finalFrame)
		}
		requests["sheet"] = session.Args{"target": "playtest", "jobId": job.ID, "checkpoints": order}
	}
	return requests
}

type sheetOptions struct {
	names     []string
	columns   int
	tolerance float64
}

func parseSheet(args session.Args, compare bool) (sheetOptions, error) {
	var o sheetOptions
	// MCP numbers and Lua integer literals have different Go representations.
	number := func(v any) float64 {
		switch n := v.(type) {
		case float64:
			return n
		case int64:
			return float64(n)
		}
		return -1
	}
	for key, v := range args {
		switch key {
		case "target", "jobId", "against":
		case "checkpoints":
			names, ok := v.([]any)
			if !ok || len(names) < 1 || len(names) > aidriver.MaxCheckpoints {
				return o, errors.New("checkpoints requires 1..16 names")
			}
			seen := map[string]bool{}
			for _, item := range names {
				name, _ := item.(string)
				if seen[name] || name != finalFrame && !aidriver.ValidCheckpointName(name) {
					return o, errors.New("use unique checkpoint names or @final")
				}
				seen[name] = true
				o.names = append(o.names, name)
			}
		case "columns":
			n := number(v)
			if compare || n < 1 || n > 4 || float64(int(n)) != n {
				return o, errors.New("columns must be 1..4 and omitted with against")
			}
			o.columns = int(n)
		case "maxError":
			n := number(v)
			if !compare || n < 0 || n > 1 {
				return o, errors.New("maxError requires against and normalized RMS in 0..1")
			}
			o.tolerance = n
		default:
			return o, fmt.Errorf("unsupported playtest sheet option %q", key)
		}
	}
	if o.columns == 0 {
		o.columns = 1
		for o.columns*o.columns < len(o.names) {
			o.columns++
		}
	}
	if compare {
		o.columns = 3
	}
	return o, nil
}

// Use the same root, job digest and PNG limits as individual captures. Never
// read the project-writable checkpoints.json as a source of trusted metadata.
func (job buildJob) records() (map[string]frameRecord, error) {
	report, err := job.readPlaytest(session.Args{"jobId": job.ID}, false)
	if err != nil {
		return nil, err
	}
	return frameRecords(report.Data.(session.Args)["report"].(json.RawMessage)), nil
}

const cellW, cellH = 448, 256

func drawFrame(dst *image.RGBA, index, columns int, raw []byte, label string) error {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	rect := img.Bounds()
	x, y := index%columns*cellW, index/columns*cellH
	scale := min(float64(cellW-8)/float64(rect.Dx()), float64(cellH-26)/float64(rect.Dy()))
	w, h := max(1, int(float64(rect.Dx())*scale)), max(1, int(float64(rect.Dy())*scale))
	left, top := x+(cellW-w)/2, y+22+(cellH-22-h)/2
	draw.ApproxBiLinear.Scale(dst, image.Rect(left, top, left+w, top+h), img, rect, draw.Src, nil)
	if len(label) > 62 {
		label = label[:59] + "..."
	}
	d := font.Drawer{Dst: dst, Src: image.White, Face: basicfont.Face7x13, Dot: fixed.P(x+6, y+16)}
	d.DrawString(label)
	return nil
}

func (jobs playtestJobs) sheet(ctx context.Context, args session.Args) (mcp.Result, error) {
	compare := jobs.baseline != nil
	opts, err := parseSheet(args, compare)
	if err != nil {
		return mcp.Result{}, err
	}
	records, err := jobs.current.records()
	if err != nil {
		return mcp.Result{}, err
	}
	rows := (len(opts.names) + opts.columns - 1) / opts.columns
	meta := session.Args{"target": "playtest", "jobId": jobs.current.ID, "state": jobs.current.State, "columns": opts.columns}
	var baseline map[string]frameRecord
	if compare {
		baseline, err = jobs.baseline.records()
		if err != nil {
			return mcp.Result{}, err
		}
		rows = len(opts.names)
		meta["against"], meta["baselineState"], meta["maxError"] = jobs.baseline.ID, jobs.baseline.State, opts.tolerance
	}
	out := image.NewRGBA(image.Rect(0, 0, cellW*opts.columns, cellH*rows))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{24, 28, 36, 255}), image.Point{}, draw.Src)
	frames := []session.Args{}
	passed := jobs.current.State == "succeeded" && (!compare || jobs.baseline.State == "succeeded")
	for i, name := range opts.names {
		if err := ctx.Err(); err != nil {
			return mcp.Result{}, err
		}
		actual, err := jobs.current.readPlaytest(jobs.current.frameRequest(name), true)
		if err != nil {
			return mcp.Result{}, fmt.Errorf("%s: %w", name, err)
		}
		frame := actual.Data.(session.Args)
		label := fmt.Sprintf("%s  %dx%d", name, frame["width"], frame["height"])
		var s frameState
		if name != finalFrame {
			if err = json.Unmarshal(records[name].State, &s); err != nil {
				return mcp.Result{}, fmt.Errorf("missing or invalid checkpoint state for %s", name)
			}
			label += fmt.Sprintf("  tick %d", s.Tick)
			frame["tick"] = s.Tick
			if s.HUD != nil {
				frame["hudPassed"] = s.HUD.Passed
				if !s.HUD.Passed {
					label = "HUD FAIL  " + label
					passed = false
				}
			}
		}
		if !compare {
			if err = drawFrame(out, i, opts.columns, actual.PNG, label); err != nil {
				return mcp.Result{}, err
			}
		} else {
			base, err := jobs.baseline.readPlaytest(jobs.baseline.frameRequest(name), true)
			if err != nil {
				return mcp.Result{}, fmt.Errorf("baseline %s: %w", name, err)
			}
			region := image.Rectangle{}
			if s.Region != nil {
				region, err = s.Region.Bounds(frame["width"].(int), frame["height"].(int))
				if err != nil {
					return mcp.Result{}, err
				}
				frame["region"] = s.Region
			}
			diff, rms, changed, err := automation.ComparePNGRegion(base.PNG, actual.PNG, region)
			if err != nil {
				return mcp.Result{}, fmt.Errorf("compare %s: %w", name, err)
			}
			ok := rms <= opts.tolerance
			if name != finalFrame {
				same := equalCheckpointState(baseline[name].State, records[name].State)
				frame["stateMatch"] = same
				ok = ok && same
			}
			ok = ok && frame["hudPassed"] != false
			frame["rms"], frame["changedPixels"], frame["passed"] = rms, changed, ok
			passed = passed && ok
			status := "PASS"
			if !ok {
				status = "FAIL"
			}
			if frame["stateMatch"] == false {
				status += " state mismatch"
			}
			labels := []string{"Baseline  " + name, "Current  " + label, fmt.Sprintf("%s  RMS %.6f  %d changed pixels", status, rms, changed)}
			for j, raw := range [][]byte{base.PNG, actual.PNG, diff} {
				if err := drawFrame(out, 3*i+j, 3, raw, labels[j]); err != nil {
					return mcp.Result{}, err
				}
			}
		}
		frames = append(frames, frame)
	}
	meta["width"], meta["height"], meta["frames"], meta["passed"] = out.Bounds().Dx(), out.Bounds().Dy(), frames, passed
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Data: meta, PNG: buf.Bytes()}, nil
}
