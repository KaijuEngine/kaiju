package renderdiag

import (
	"context"
	"errors"
	"testing"

	"kaijuengine.com/engine"
)

func TestLiveFramesLimits(t *testing.T) {
	for _, pair := range [][2]int{{-1, 2}, {241, 2}, {0, 0}, {0, 241}} {
		if _, _, err := LiveFrames(t.Context(), nil, pair[0], pair[1]); err == nil {
			t.Fatalf("accepted invalid profiling window %v", pair)
		}
	}
}

func TestLiveFramesCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := LiveFrames(ctx, nil, 0, 1); !errors.Is(err, context.Canceled) {
		t.Fatal("already canceled request should not access the host", err)
	}
	waiting := make(chan struct{})
	ctx, cancel = context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		close(waiting)
		_, _, err := LiveFrames(ctx, new(engine.Host), 0, 1)
		done <- err
	}()
	<-waiting
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal("canceled profile must return without a rendered frame", err)
	}
}
