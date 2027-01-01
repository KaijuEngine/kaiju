package editor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"maps"
	"os"
	"slices"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine/aidriver"
	"kaijuengine.com/localization"
)

// Publish only the digests of this job's successful writes. The build directory
// is writable by the project, so matching a filename alone isn't sufficient.
type playtestArtifacts struct {
	root   *os.Root
	report [sha256.Size]byte
	final  [sha256.Size]byte
	frames map[string][sha256.Size]byte
}

// Authorize on the editor thread, then do all file I/O on the request goroutine.
func (l *liveAdapter) readPlaytest(ctx context.Context, args session.Args, capture bool) (mcp.Result, error) {
	v, err := l.main(ctx, func() (any, error) {
		return l.playtestJobs(args, capture)
	})
	if err != nil {
		return mcp.Result{}, err
	}
	return v.(playtestJobs).read(ctx, args, capture)
}

type playtestJobs struct {
	messages *localization.Messages
	current  buildJob
	baseline *buildJob
}

func (l *liveAdapter) playtestJobs(args session.Args, capture bool) (playtestJobs, error) {
	job, err := l.playtestJob(args["jobId"])
	if err != nil {
		return playtestJobs{}, err
	}
	jobs := playtestJobs{current: job, messages: l.ed.dialogMessages()}
	if id, ok := args["against"]; capture && ok {
		base, err := l.playtestJob(id)
		if err != nil {
			return playtestJobs{}, fmt.Errorf("baseline: %w", err)
		}
		jobs.baseline = &base
	}
	return jobs, nil
}

func (jobs playtestJobs) read(ctx context.Context, args session.Args, capture bool) (mcp.Result, error) {
	if _, sheet := args["checkpoints"]; capture && sheet {
		return jobs.sheet(ctx, args)
	}
	return jobs.current.readPlaytest(args, capture)
}

func (l *liveAdapter) playtestJob(arg any) (buildJob, error) {
	if err := l.authorize(ActionEditorRunPlaytest); err != nil {
		return buildJob{}, err
	}
	id, _ := arg.(string)
	if id == "" {
		return buildJob{}, errors.New("playtest requires jobId from editor.runPlaytest")
	}
	job, ok := l.ed.buildJobs.lookup(id)
	if !ok || job.action != ActionEditorRunPlaytest {
		return buildJob{}, errors.New("unknown or expired playtest job")
	}
	if job.State != "succeeded" && job.State != "failed" {
		return buildJob{}, errors.New("playtest still running, poll actions.status")
	}
	if job.artifacts == nil || job.artifacts.root == nil || job.artifacts.root != l.ed.ProjectFileSystem().Root {
		return buildJob{}, errors.New("playtest did not produce a report for this project, check actions.status")
	}
	return job, nil
}

func (job buildJob) readPlaytest(args session.Args, capture bool) (mcp.Result, error) {
	a := job.artifacts
	name, digest, limit := "report.json", a.report, int64(8<<20)
	meta := session.Args{"jobId": job.ID, "state": job.State}
	haveFinal := a.final != [sha256.Size]byte{}
	if capture {
		for key := range args {
			if key != "target" && key != "jobId" && key != "checkpoint" {
				return mcp.Result{}, errors.New("playtest capture expects jobId and optional checkpoint, or checkpoints for a sheet")
			}
		}
		meta["target"] = "playtest"
		if v, supplied := args["checkpoint"]; supplied {
			checkpoint, _ := v.(string)
			hash, ok := a.frames[checkpoint]
			if !ok || !aidriver.ValidCheckpointName(checkpoint) {
				return mcp.Result{}, errors.New("unknown checkpoint, inspect playtest.results for available names")
			}
			name, digest, limit = "frames/"+checkpoint+".png", hash, aidriver.MaxCheckpointBytes
			meta["checkpoint"] = checkpoint
		} else if haveFinal {
			name, digest, limit = "final.png", a.final, 72<<20 // 4096² RGBA8 plus PNG overhead
		} else {
			return mcp.Result{}, errors.New("no final image for this playtest")
		}
	} else if len(args) != 1 {
		return mcp.Result{}, errors.New("playtest.results accepts only jobId")
	}
	dir, err := a.root.OpenRoot("build/playtests/" + job.ID)
	if err != nil {
		return mcp.Result{}, err
	}
	defer dir.Close()
	info, err := dir.Lstat(name)
	if err != nil {
		return mcp.Result{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return mcp.Result{}, fmt.Errorf("invalid or oversized playtest artifact %s", name)
	}
	raw, err := readCheckpoint(dir, name, limit)
	if err != nil {
		return mcp.Result{}, err
	}
	if sha256.Sum256(raw) != digest {
		return mcp.Result{}, fmt.Errorf("playtest artifact %s changed since the job completed", name)
	}
	if !capture {
		names := slices.AppendSeq([]string{}, maps.Keys(a.frames))
		slices.Sort(names)
		meta["report"], meta["final"], meta["checkpoints"] = json.RawMessage(raw), haveFinal, names
		meta["captures"] = job.captureRequests(names, haveFinal, raw)
		return mcp.Result{Data: meta}, nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width > aidriver.MaxCheckpointSide || cfg.Height > aidriver.MaxCheckpointSide {
		return mcp.Result{}, fmt.Errorf("invalid or oversized playtest PNG %s", name)
	}
	meta["width"], meta["height"] = cfg.Width, cfg.Height
	return mcp.Result{Data: meta, PNG: raw}, nil
}
