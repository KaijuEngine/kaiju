// Package dialogue evaluates portable branching text. It has no project
// state, rendering or file system dependencies. The caller supplies flags,
// selects responses and decides how to present each returned cue.
package dialogue

import (
	"kaijuengine.com/engine/systems/graph"
	"kaijuengine.com/matrix"
)

const Version = 1

type Document struct {
	Version    int                          `json:"version"`
	Start      string                       `json:"start"`
	Locale     string                       `json:"locale,omitempty"`
	Characters []Character                  `json:"characters,omitempty"`
	Nodes      []Node                       `json:"nodes"`
	Locales    map[string]map[string]string `json:"locales,omitempty"`
	Groups     []graph.Group                `json:"groups,omitempty"`
}

type Character struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Portrait string `json:"portrait,omitempty"`
}

type Node struct {
	ID        string      `json:"id"`
	Text      string      `json:"text,omitempty"`
	Key       string      `json:"key,omitempty"`
	Character string      `json:"character,omitempty"`
	Portrait  string      `json:"portrait,omitempty"`
	Voice     string      `json:"voice,omitempty"`
	Sequence  string      `json:"sequence,omitempty"`
	Next      string      `json:"next,omitempty"`
	Condition string      `json:"condition,omitempty"`
	Else      string      `json:"else,omitempty"`
	Choices   []Choice    `json:"choices,omitempty"`
	Position  matrix.Vec2 `json:"position"`
	Comment   string      `json:"comment,omitempty"`
}

type Choice struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Key       string `json:"key,omitempty"`
	Condition string `json:"condition,omitempty"`
	Next      string `json:"next,omitempty"`
}

type Issue struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Node    string `json:"node,omitempty"`
	Message string `json:"message"`
}

type Resolver = func(kind, id string) bool

// Line is an evaluated step. An empty ID with End=true means playback is
// finished. A final visible line also has End=true and retains its text.
type Line struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	Character string   `json:"character,omitempty"`
	Name      string   `json:"name,omitempty"`
	Portrait  string   `json:"portrait,omitempty"`
	Voice     string   `json:"voice,omitempty"`
	Sequence  string   `json:"sequence,omitempty"`
	Next      string   `json:"next,omitempty"`
	Choices   []Choice `json:"choices,omitempty"`
	End       bool     `json:"end"`
}

func (d Document) Node(id string) (*Node, bool) {
	for i := range d.Nodes {
		if d.Nodes[i].ID == id {
			return &d.Nodes[i], true
		}
	}
	return nil, false
}
func (n Node) TextKey() string {
	if n.Key != "" {
		return n.Key
	}
	return n.ID
}
func (c Choice) TextKey(node string) string {
	if c.Key != "" {
		return c.Key
	}
	return node + "/" + c.ID
}
