// Package graph contains renderer-independent graph editing primitives.
// Domain adapters own the payloads and decide whether cycles are meaningful.
package graph

import "kaijuengine.com/matrix"

type Graph struct {
	Nodes       []Node       `json:"nodes"`
	Connections []Connection `json:"connections,omitempty"`
	Groups      []Group      `json:"groups,omitempty"`
}

type Node struct {
	ID       string      `json:"id"`
	Label    string      `json:"label,omitempty"`
	Comment  string      `json:"comment,omitempty"`
	Position matrix.Vec2 `json:"position"`
	Ports    []Port      `json:"ports,omitempty"`
}

// A port accepts one connection by default. Multi accepts distinct peers.
type Port struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Output bool   `json:"output,omitempty"`
	Multi  bool   `json:"multi,omitempty"`
}
type Connection struct {
	From   string `json:"from"`
	Output string `json:"output"`
	To     string `json:"to"`
	Input  string `json:"input"`
}

type Group struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Comment string   `json:"comment,omitempty"`
	Nodes   []string `json:"nodes"`
}

// History stores snapshots supplied by the caller. Pass a clone when editing
// slices or maps in place. History belongs to the editor and never serializes.
type History[T any] struct {
	undo, redo []T
}

func (h *History[T]) Push(before T) { h.undo = append(h.undo, before); h.redo = nil }
func (h *History[T]) Undo(current T) (T, bool) {
	n := len(h.undo)
	if n == 0 {
		return current, false
	}
	h.redo = append(h.redo, current)
	next := h.undo[n-1]
	clear(h.undo[n-1:])
	h.undo = h.undo[:n-1]
	return next, true
}
func (h *History[T]) Redo(current T) (T, bool) {
	n := len(h.redo)
	if n == 0 {
		return current, false
	}
	h.undo = append(h.undo, current)
	next := h.redo[n-1]
	clear(h.redo[n-1:])
	h.redo = h.redo[:n-1]
	return next, true
}
func (h *History[T]) Clear()        { *h = History[T]{} }
func (h *History[T]) CanUndo() bool { return len(h.undo) > 0 }
func (h *History[T]) CanRedo() bool { return len(h.redo) > 0 }
