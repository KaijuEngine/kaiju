package automation

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"sync"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/engine/motion/motionexport"
)

var motionJobMethods = []method{
	table("motion.status", session.Read, "kaiju.motion.status{jobId=id} returns state, completed, frames, path and error if failed. Only succeeded means the file is ready.", motionJobCall),
	table("motion.cancel", session.Save, "kaiju.motion.cancel{jobId=id} requests cancellation after script success. Poll motion.status until cleanup completes.", motionJobCall),
}

// Keep one worker per session and bounded terminal history. The worker owns
// a separate compiled canvas, so edits and captures need no rendering lock.
type motionJobs struct {
	mu      sync.Mutex
	closed  bool
	history []*motionJob
	workers sync.WaitGroup
}
type motionJob struct {
	id, path, state, message string
	completed, frames        int
	cancel                   context.CancelFunc
}

func (j *motionJob) info() Args {
	r := Args{"jobId": j.id, "path": j.path, "state": j.state, "completed": j.completed, "frames": j.frames}
	if j.message != "" {
		r["error"] = j.message
	}
	return r
}

func (j *motionJob) stop() {
	if j.state == "running" {
		j.state = "cancelling"
		j.cancel()
	}
}

func (jobs *motionJobs) shutdown() {
	jobs.mu.Lock()
	jobs.closed = true
	for _, j := range jobs.history {
		j.stop()
	}
	jobs.mu.Unlock()
	jobs.workers.Wait()
}

func motionJobCall(b *batch, name string, a Args) (any, error) {
	var opts struct{ JobID string }
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	jobs := &b.jobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	for _, j := range jobs.history {
		if j.id != opts.JobID {
			continue
		}
		if name == "motion.cancel" {
			if err := b.independent(); err != nil {
				return nil, err
			}
			b.publish = func() (any, error) {
				jobs.mu.Lock()
				defer jobs.mu.Unlock()
				if err := mcp.BeginCommit(b.ctx); err != nil {
					return nil, err
				}
				j.stop()
				return j.info(), nil
			}
		}
		return j.info(), nil
	}
	return nil, errors.New("unknown motion jobId in this session")
}

func (jobs *motionJobs) start(request context.Context, adapter Adapter, p *motionPreview, name string, opts motionexport.Options) (Args, error) {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if jobs.closed {
		return nil, errors.New("motion session has closed")
	}
	for _, j := range jobs.history {
		if j.cancel != nil {
			return nil, errors.New("a Motion export is already running in this session")
		}
	}
	doc := p.doc
	db, accept := motionAssets(doc)
	canvas, err := motiondoc.BuildWithImages(p.drawing, accept)
	if err != nil {
		return nil, err
	}
	if err = mcp.BeginCommit(request); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	j := &motionJob{id: rand.Text(), path: authoring.MotionDir + "/" + name, state: "running", frames: max(1, opts.Frames), cancel: cancel}
	jobs.history = append(jobs.history, j)
	if len(jobs.history) > 32 {
		jobs.history = jobs.history[1:]
	}
	jobs.workers.Go(func() {
		defer cancel()
		defer canvas.Close()
		canvas.SetAssets(db)
		progress := func(n int) { jobs.mu.Lock(); j.completed = n; jobs.mu.Unlock() }
		commit := func() error {
			if err := adapter.CheckProjectWrite(ctx, doc); err != nil {
				return err
			}
			jobs.mu.Lock()
			defer jobs.mu.Unlock()
			if err := ctx.Err(); err != nil {
				return err
			}
			j.state = "finalizing"
			return nil
		}
		_, err := doc.WriteMotion(func(root *os.Root) (Args, error) {
			_, err := motionexport.WriteWithProgress(ctx, canvas, root, name, opts, progress, commit)
			return nil, err
		})
		jobs.mu.Lock()
		defer jobs.mu.Unlock()
		j.cancel = nil
		switch {
		case err == nil:
			j.state = "succeeded"
		case errors.Is(ctx.Err(), context.Canceled):
			j.state = "cancelled"
			j.message = err.Error()
		default:
			j.state = "failed"
			j.message = err.Error()
		}
	})
	return j.info(), nil
}
