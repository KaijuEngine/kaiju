package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"os"
	"slices"
	"sync/atomic"
	"uuid"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/project/compression"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Jobs belong to the session, not the project. A single in-flight job keeps
// memory bounded and a completed report remains pageable until replaced.
type textureJob struct {
	id, revision string
	cancel       context.CancelFunc
	done         chan struct{}
	processed    atomic.Int64
	rows         []compression.Report
	err          error
}
type compressionArgs struct {
	Target, ID, JobID, Revision string
	Limit, Offset               int
	Async                       bool
	Changes                     []compression.Change
}

func pageReport(rows []compression.Report, q compressionArgs, revision string) (Args, error) {
	start := min(len(rows), max(q.Offset, 0))
	end := min(len(rows), start+q.Limit)
	var in, out, gpu, before int64
	review := 0
	for _, r := range rows {
		in += int64(r.Input)
		out += int64(r.Output)
		gpu += int64(r.GPU)
		before += int64(r.OriginalGPU)
		if r.Review {
			review++
		}
	}
	data := Args{"state": "complete", "total": len(rows), "revision": revision, "inputBytes": in, "outputBytes": out, "estimatedGPUBytes": gpu, "originalGPUBytes": before, "needsReview": review, "savedBytes": in - out, "estimatedGPUSavedBytes": before - gpu}
	if end < len(rows) {
		data["nextOffset"] = end
	}
	// Lua consumes ordinary string-keyed tables, not Go structs.
	raw, err := json.Marshal(rows[start:end])
	if err != nil {
		return nil, err
	}
	var records []any
	if err = json.Unmarshal(raw, &records); err != nil {
		return nil, err
	}
	data["rows"] = records
	return data, nil
}

func compressionOp(b *batch, name string, a Args) (any, error) {
	q := compressionArgs{Target: "web", Limit: 25}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &q); err != nil {
		return nil, err
	}
	if q.Limit < 1 || q.Limit > 200 || q.Offset < 0 || !slices.Contains(compression.Targets, q.Target) {
		return nil, errors.New("expected a supported target, nonnegative offset and limit 1..200")
	}
	if name == "compression.status" || name == "compression.cancel" {
		j := b.compressionJob
		if j == nil || q.JobID != j.id {
			return nil, errors.New("unknown compression job in this session")
		}
		if name == "compression.cancel" {
			j.cancel()
		}
		select {
		case <-j.done:
			if errors.Is(j.err, context.Canceled) {
				return Args{"state": "cancelled", "jobId": j.id}, nil
			}
			if j.err != nil {
				return nil, j.err
			}
			return pageReport(j.rows, q, j.revision)
		default:
			return Args{"state": "running", "jobId": j.id, "processed": j.processed.Load()}, nil
		}
	}
	if name == "compression.plan" && q.ID != "" {
		return nil, errors.New("use changes.scope to select affected textures in a plan")
	}
	if name == "compression.apply" {
		if err := b.independent(); err != nil {
			return nil, err
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return d.ApplyTexturePlan(q.Target, q.Revision, q.Changes)
		}
		return true, nil
	}
	p, err := compression.Load(b.doc.Files)
	if err != nil {
		return nil, err
	}
	rev := p.Revision
	assets := b.doc.Cache.List()
	if len(q.Changes) > 0 || name == "compression.plan" {
		if len(q.Changes) == 0 {
			return nil, errors.New("supply one or more changes")
		}
		p, rev, err = b.doc.TexturePlan(q.Target, q.Changes)
		if err != nil {
			return nil, err
		}
	}
	if name == "compression.analyze" && q.Async {
		if j := b.compressionJob; j != nil {
			select {
			case <-j.done:
			default:
				return nil, errors.New("cancel the running texture job first")
			}
		}
		root, err := os.OpenRoot(b.doc.Files.Name())
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithCancel(context.Background())
		j := &textureJob{id: uuid.NewV7().String(), revision: rev, cancel: cancel, done: make(chan struct{})}
		b.compressionJob = j
		go func() {
			defer close(j.done)
			defer root.Close()
			defer cancel()
			j.rows, j.err = compression.Analyze(ctx, &pfs.FileSystem{Root: root}, assets, p, q.Target, q.ID, true, func() { j.processed.Add(1) })
		}()
		return Args{"jobId": j.id, "state": "running"}, nil
	}
	if name == "compression.compare" && q.ID == "" {
		return nil, errors.New("texture id is required")
	}
	if name == "compression.compare" {
		match := false
		for _, a := range assets {
			if a.Id() == q.ID || a.Path == q.ID {
				match = true
				break
			}
		}
		if !match {
			return nil, errors.New("compare requires a single texture")
		}
	}
	rows, err := compression.Analyze(b.ctx, b.doc.Files, assets, p, q.Target, q.ID, name != "compression.inspect" && name != "compression.plan", nil)
	if err != nil {
		return nil, err
	}
	if name == "compression.plan" {
		current, err := compression.Load(b.doc.Files)
		if err != nil {
			return nil, err
		}
		byID := make(map[string]int)
		for i, v := range assets {
			byID[v.Id()] = i
		}
		rows = slices.DeleteFunc(rows, func(r compression.Report) bool {
			old := current.Resolve(assets[byID[r.ID]], q.Target)
			return maps.Equal(old.Values, r.Values) && maps.Equal(old.Sources, r.Sources)
		})
	}
	result, err := pageReport(rows, q, rev)
	if err != nil {
		return nil, err
	}
	if len(q.Changes) > 0 {
		result["changes"] = a["changes"]
	}
	if name == "compression.compare" {
		if len(rows) != 1 {
			return nil, errors.New("compare requires a single texture")
		}
		params := Args{"target": q.Target, "view": "split"}
		if len(q.Changes) > 0 {
			params["changes"] = a["changes"]
		}
		result["capture"] = Args{"target": "compression", "id": rows[0].ID, "parameters": params}
	}
	return result, nil
}

type textureOverride struct{}

func applyTextureOverride(ctx context.Context, r *productionRequest) {
	r.Compression, _ = ctx.Value(textureOverride{}).(*compression.Preview)
}

func (w *workspace) compressionCapture(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	var q struct {
		compression.Preview
		View, Scene string
		Split, Mip  int
	}
	q.Split = 50
	q.Target = "web"
	q.View = "split"
	data, err := json.Marshal(a["parameters"])
	if err != nil {
		return empty, err
	}
	if err = json.Unmarshal(data, &q); err != nil {
		return empty, err
	}
	q.ID, _ = a["id"].(string)
	if q.ID == "" || !slices.Contains([]string{"split", "candidate", "original", "difference"}, q.View) || q.Split < 0 || q.Split > 100 {
		return empty, errors.New("select a texture ID, comparison view and split 0..100")
	}
	size := struct{ Width, Height int }{768, 512}
	data, err = json.Marshal(a)
	if err != nil {
		return empty, err
	}
	if err = json.Unmarshal(data, &size); err != nil || size.Width < 1 || size.Height < 1 || size.Width > 2048 || size.Height > 2048 {
		return empty, errors.New("preview size must be 1..2048")
	}
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	r, src, dst, err := q.Candidate(ctx, d.Files, d.Cache)
	if err != nil {
		return empty, err
	}
	var before, after image.Image
	switch q.Scene {
	case "", "texture":
		before, err = compression.Raster(src, q.Mip)
		if err == nil {
			after, err = compression.Raster(dst, q.Mip)
		}
	case "stage", "studio":
		opts := maps.Clone(a)
		delete(opts, "parameters")
		delete(opts, "id")
		opts["width"], opts["height"] = size.Width, size.Height
		render := func(ctx context.Context) (image.Image, error) {
			var frame mcp.Result
			var e error
			if q.Scene == "studio" {
				opts["target"] = "studio"
				frame, e = w.captureStudio(ctx, opts)
			} else {
				opts["target"] = "production"
				frame, e = w.renderStage(ctx, d, opts)
			}
			if e != nil {
				return nil, e
			}
			return png.Decode(bytes.NewReader(frame.PNG))
		}
		before, err = render(ctx)
		if err == nil {
			after, err = render(context.WithValue(ctx, textureOverride{}, &q.Preview))
		}
	default:
		return empty, fmt.Errorf("unknown comparison scene %q", q.Scene)
	}
	if err != nil {
		return empty, err
	}
	return encodeSheet(ctx, compression.Composite(before, after, size.Width, size.Height, q.Split, q.View), Args{"id": r.ID, "target": "compression", "view": q.View, "encoding": r.Encoding, "renderer": "host preview", "scene": q.Scene})
}
