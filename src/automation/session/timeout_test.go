package session

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type slowGameBatch struct{}

func (slowGameBatch) Call(string, Args) (any, error) {
	time.Sleep(35 * time.Second)
	return true, nil
}
func (slowGameBatch) Commit() error { return nil }

func TestExecuteTimeout(t *testing.T) {
	for _, tc := range []struct {
		name            string
		timeout, parent time.Duration
		wantTimeout     bool
	}{
		{"ordinary", 0, time.Minute, true},
		{"extended", time.Minute, time.Minute, false},
		{"shorter parent", time.Minute, time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := Session{Mode: "game", ExecuteTimeout: tc.timeout,
					Operations: []Operation{{Name: "game.state", Effect: Read}},
					Begin:      func(context.Context) Batch { return slowGameBatch{} }}
				ctx, cancel := context.WithTimeout(t.Context(), tc.parent)
				defer cancel()
				_, err := s.Handler()(ctx, "execute", json.RawMessage(`{"script":"return kaiju.game.state()", "timeoutSeconds":600}`))
				if (err != nil) != tc.wantTimeout || err != nil && !strings.Contains(err.Error(), "deadline exceeded") {
					t.Fatalf("execute err = %v, want timeout = %v", err, tc.wantTimeout)
				}
			})
		})
	}
}
