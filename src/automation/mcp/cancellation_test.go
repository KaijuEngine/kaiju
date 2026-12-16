package mcp

import (
	"context"
	"testing"
	"time"
)

func TestStageCommitAndNotification(t *testing.T) {
	for _, order := range []string{"cancel first", "commit first", "concurrent"} {
		t.Run(order, func(t *testing.T) {
			parent, notify, cleanup := cancellableRequest(t.Context())
			defer cleanup()
			ctx, cancel := context.WithTimeout(parent, time.Minute)
			defer cancel()
			var err error
			switch order {
			case "cancel first":
				notify()
				err = BeginCommit(ctx)
				if err != context.Canceled {
					t.Fatalf("commit after cancellation: %v", err)
				}
			case "commit first":
				err = BeginCommit(ctx)
				notify()
				if err != nil {
					t.Fatal(err)
				}
			case "concurrent":
				done := make(chan struct{})
				go func() { notify(); close(done) }()
				err = BeginCommit(ctx)
				<-done
			}
			if ctx.Err() != err || parent.Err() != err {
				t.Fatalf("commit=%v child=%v request=%v", err, ctx.Err(), parent.Err())
			}
		})
	}
}
