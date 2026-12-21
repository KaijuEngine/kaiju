package navigation

import (
	"fmt"
	"slices"
)

// Trace completes an offline search on this mesh. Each area describes the
// segment between consecutive points, including the shoreline crossings.
func (w *WorldMesh) Trace(from, to Position, profile string) ([]Position, []uint8, error) {
	id, err := w.Request(from, to, profile)
	if err != nil {
		return nil, nil, err
	}
	defer w.Cancel(id)
	ticket := w.requests[id]
	ticket.traceAreas = []uint8{}
	for ticket.job != nil && (ticket.job.status == Pending || ticket.job.status == Partial) && w.err == nil {
		w.Step(4096)
	}
	if w.err != nil {
		return nil, nil, w.err
	}
	r := w.Result(id)
	if r.Status != Ready || len(r.Points) == 0 || len(ticket.traceAreas) != len(r.Points)-1 {
		return nil, nil, fmt.Errorf("path is %s", r.Status)
	}
	return slices.Clone(r.Points), ticket.traceAreas, nil
}
