// Copyright (c) 2015-present Brent Farris. MIT License.

package authoring

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"uuid"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/lighting"
)

// GIJobs holds at most one active job per editor or offline session. Workers
// own a private Stage snapshot, cache and file handle. Only the calling
// session can install a finished product into a lighting draft.
type GIJobs struct {
	mu      sync.Mutex
	current *GIJob
}

type GIJob struct {
	ID, Stage, Platform string
	Preview             bool
	owner               *GIJobs
	done                chan struct{}
	cancel              context.CancelFunc
	processed, total    atomic.Int64
	data                *lighting.GIBake
	err                 error
}

func (jobs *GIJobs) Current() *GIJob {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	return jobs.current
}

func (jobs *GIJobs) Shutdown() {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if j := jobs.current; j != nil {
		j.Cancel()
		<-j.done
		jobs.current = nil
	}
}

func (jobs *GIJobs) Start(d *Document, c lighting.Config, platform string, preview bool) (*GIJob, error) {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if j := jobs.current; j != nil && !j.Finished() {
		return nil, errors.New("a GI bake is already running, cancel it first")
	}
	if d.Files == nil || d.Stage.Id == "" || !lighting.ValidPlatform(platform) {
		return nil, errors.New("GI baking needs a saved Stage and a valid platform")
	}
	root, err := os.OpenRoot(d.Files.Name())
	if err != nil {
		return nil, err
	}
	copy := d.Clone()
	copy.Files = &pfs.FileSystem{Root: root}
	ctx, cancel := context.WithCancel(context.Background())
	j := &GIJob{ID: uuid.NewV7().String(), Stage: d.Stage.Id, Platform: platform, Preview: preview, owner: jobs, done: make(chan struct{}), cancel: cancel}
	jobs.current = j
	go func() {
		defer close(j.done)
		defer cancel()
		defer root.Close()
		copy.Cache, j.err = db.ReadSources(copy.Files)
		if j.err != nil {
			return
		}
		var out lighting.Config
		out, j.err = copy.BakeGI(ctx, c, platform, preview, func(done, total int) {
			j.total.Store(int64(total))
			j.processed.Store(int64(done))
		})
		if ctx.Err() != nil {
			j.err = ctx.Err()
		}
		if j.err == nil {
			j.data = out.GIFor(j.Stage, platform)
		}
	}()
	return j, nil
}

func (j *GIJob) Finished() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

func (j *GIJob) Cancel() { j.cancel() }

func (j *GIJob) Status() (state string, done, total int64, err error) {
	state = "running"
	if j.Finished() {
		state = "complete"
		err = j.err
		if errors.Is(err, context.Canceled) {
			state = "cancelled"
		} else if err != nil {
			state = "failed"
		}
	}
	return state, j.processed.Load(), j.total.Load(), err
}

// Apply merges only the affected Stage's product, preserving unrelated edits.
// CheckGI verifies fresh input fingerprints, including changes on disk.
func (j *GIJob) Apply(ctx context.Context, d *Document, c lighting.Config) (lighting.Config, error) {
	if !j.Finished() {
		return c, errors.New("GI job is still running")
	}
	if j.err != nil {
		return c, j.err
	}
	if j.Stage != d.Stage.Id || j.data == nil {
		return c, errors.New("GI job has no result for this Stage")
	}
	p := c.Resolve(j.Stage, j.Platform)
	p.BakedGI = p.BakedGI.Defaults(j.Platform)
	p.BakedGI.Enabled = true
	next := c.With(j.Stage, j.Platform, p, false).WithGI(j.Stage, j.Platform, j.data)
	if err := d.CheckGI(ctx, next, j.Platform); err != nil {
		return c, fmt.Errorf("discarded outdated GI job: %w", err)
	}
	// A newer preview may have the same inputs as a previous production
	// job. A matching fingerprint alone cannot establish which result won.
	if j.owner.Current() != j {
		return c, errors.New("discarded superseded GI job")
	}
	return next, nil
}
