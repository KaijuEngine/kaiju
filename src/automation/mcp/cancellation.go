package mcp

import (
	"context"
	"sync"
)

type cancellationKey struct{}

// A cancellation notification and the point of no return of a write must
// agree on a winner. A notification after that point must not suppress the
// response and leave a client assuming that an applied edit was discarded.
type requestCancellation struct {
	mu         sync.Mutex
	committing bool
	cancel     context.CancelFunc
}

func cancellableRequest(parent context.Context) (context.Context, context.CancelFunc, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	state := &requestCancellation{cancel: cancel}
	return context.WithValue(ctx, cancellationKey{}, state), state.notify, cancel
}

func (r *requestCancellation) notify() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.committing {
		r.cancel()
	}
}

// BeginCommit claims the write for the current request. Call this at the
// last reversible step, after validation and before saving or committing.
func BeginCommit(ctx context.Context) error {
	r, _ := ctx.Value(cancellationKey{}).(*requestCancellation)
	if r == nil {
		return ctx.Err()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	r.committing = true
	return nil
}
