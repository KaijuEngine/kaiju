package graph

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

func valid(id string) bool {
	return id != "" && utf8.ValidString(id) && strings.TrimSpace(id) == id && strings.IndexFunc(id, unicode.IsControl) < 0
}

type endpoint struct{ node, port string }

func (g Graph) Validate() error {
	nodes := make(map[string]bool, len(g.Nodes))
	ports := map[endpoint]Port{}
	for _, n := range g.Nodes {
		if !valid(n.ID) || nodes[n.ID] {
			return fmt.Errorf("invalid or duplicate graph node %q", n.ID)
		}
		if n.Position.IsNaN() || n.Position.IsInf(0) {
			return fmt.Errorf("invalid graph position on %q", n.ID)
		}
		nodes[n.ID] = true
		for _, p := range n.Ports {
			key := endpoint{n.ID, p.ID}
			if _, ok := ports[key]; ok || !valid(p.ID) || !valid(p.Type) {
				return fmt.Errorf("invalid or duplicate port %q on %q", p.ID, n.ID)
			}
			ports[key] = p
		}
	}
	used := map[endpoint]bool{}
	edges := map[Connection]bool{}
	for _, c := range g.Connections {
		src, dst := endpoint{c.From, c.Output}, endpoint{c.To, c.Input}
		a, b := ports[src], ports[dst]
		switch {
		case a.ID == "" || b.ID == "":
			return fmt.Errorf("missing graph endpoint on %q.%s to %q.%s", c.From, c.Output, c.To, c.Input)
		case !a.Output || b.Output:
			return fmt.Errorf("expected output to input on %q.%s to %q.%s", c.From, c.Output, c.To, c.Input)
		case a.Type != b.Type:
			return fmt.Errorf("cannot connect %q to %q", a.Type, b.Type)
		case edges[c]:
			return fmt.Errorf("duplicate graph connection from %q.%s", c.From, c.Output)
		case !a.Multi && used[src] || !b.Multi && used[dst]:
			return fmt.Errorf("port already connected on %q.%s to %q.%s", c.From, c.Output, c.To, c.Input)
		}
		used[src], used[dst], edges[c] = true, true, true
	}
	return g.ValidateGroups(nodes)
}

// ValidateGroups permits checking annotations even in an incomplete graph.
func (g Graph) ValidateGroups(nodes map[string]bool) error {
	groups := map[string]bool{}
	for _, gr := range g.Groups {
		if !valid(gr.ID) || groups[gr.ID] || strings.TrimSpace(gr.Label) == "" || len(gr.Nodes) == 0 {
			return fmt.Errorf("invalid or duplicate graph group %q", gr.ID)
		}
		groups[gr.ID] = true
		seen := map[string]bool{}
		for _, id := range gr.Nodes {
			if !nodes[id] || seen[id] {
				return fmt.Errorf("group %q has missing or duplicate node %q", gr.ID, id)
			}
			seen[id] = true
		}
	}
	return nil
}

func (g *Graph) Connect(c Connection) error {
	next := *g
	next.Connections = append(slices.Clip(g.Connections), c)
	if err := next.Validate(); err != nil {
		return err
	}
	*g = next
	return nil
}

func (g *Graph) Disconnect(c Connection) bool {
	i := slices.Index(g.Connections, c)
	if i < 0 {
		return false
	}
	g.Connections = slices.Delete(g.Connections, i, i+1)
	return true
}

// Neighbors returns distinct input and output peers in connection order.
func (g Graph) Neighbors(id string) []string {
	var out []string
	seen := map[string]bool{id: true}
	for _, c := range g.Connections {
		var peer string
		switch id {
		case c.From:
			peer = c.To
		case c.To:
			peer = c.From
		default:
			continue
		}
		if !seen[peer] {
			out = append(out, peer)
			seen[peer] = true
		}
	}
	return out
}

func (g Graph) Reachable(start string) map[string]bool {
	edges := make(map[string][]string, len(g.Nodes))
	for _, c := range g.Connections {
		edges[c.From] = append(edges[c.From], c.To)
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	for i := 0; i < len(queue); i++ {
		for _, to := range edges[queue[i]] {
			if !seen[to] {
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}
	return seen
}

func (g Graph) Search(query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	match := func(text string) bool { return strings.Contains(strings.ToLower(text), q) }
	include := map[string]bool{}
	for _, gr := range g.Groups {
		if match(gr.ID) || match(gr.Label) || match(gr.Comment) {
			for _, id := range gr.Nodes {
				include[id] = true
			}
		}
	}
	var out []string
	for _, n := range g.Nodes {
		if include[n.ID] || match(n.ID) || match(n.Label) || match(n.Comment) {
			out = append(out, n.ID)
		}
	}
	return out
}

func (g Graph) Clone() Graph {
	g.Nodes = slices.Clone(g.Nodes)
	for i, n := range g.Nodes {
		g.Nodes[i].Ports = slices.Clone(n.Ports)
	}
	g.Connections = slices.Clone(g.Connections)
	g.Groups = slices.Clone(g.Groups)
	for i, gr := range g.Groups {
		g.Groups[i].Nodes = slices.Clone(gr.Nodes)
	}
	return g
}

// Copy retains internal connections and complete groups only. Wires leaving
// a selection cannot accidentally target similarly named destination nodes.
func (g Graph) Copy(ids []string) Graph {
	var out Graph
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	for _, n := range g.Nodes {
		if selected[n.ID] {
			out.Nodes = append(out.Nodes, n)
		}
	}
	for _, c := range g.Connections {
		if selected[c.From] && selected[c.To] {
			out.Connections = append(out.Connections, c)
		}
	}
	for _, gr := range g.Groups {
		if !slices.ContainsFunc(gr.Nodes, func(id string) bool { return !selected[id] }) {
			out.Groups = append(out.Groups, gr)
		}
	}
	return out.Clone()
}

func fresh(used map[string]bool, id string) string {
	candidate := id
	for i := 2; used[candidate]; i++ {
		candidate = fmt.Sprintf("%s-%d", id, i)
	}
	used[candidate] = true
	return candidate
}

// Paste is atomic and returns the source-to-destination node IDs for the
// domain-specific payload. Existing node and group IDs are never changed.
func (g *Graph) Paste(src Graph, offset matrix.Vec2) (map[string]string, error) {
	if len(src.Nodes) == 0 {
		return nil, errors.New("empty graph selection")
	}
	if err := src.Validate(); err != nil {
		return nil, err
	}
	next := g.Clone()
	used := map[string]bool{}
	for _, n := range next.Nodes {
		used[n.ID] = true
	}
	ids := map[string]string{}
	for _, n := range src.Nodes {
		id := fresh(used, n.ID)
		ids[n.ID], n.ID = id, id
		n.Position = n.Position.Add(offset)
		n.Ports = slices.Clone(n.Ports)
		next.Nodes = append(next.Nodes, n)
	}
	for _, c := range src.Connections {
		c.From, c.To = ids[c.From], ids[c.To]
		next.Connections = append(next.Connections, c)
	}
	clear(used)
	for _, gr := range next.Groups {
		used[gr.ID] = true
	}
	for _, gr := range src.Groups {
		gr.ID = fresh(used, gr.ID)
		gr.Nodes = slices.Clone(gr.Nodes)
		for i, id := range gr.Nodes {
			gr.Nodes[i] = ids[id]
		}
		next.Groups = append(next.Groups, gr)
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	*g = next
	return ids, nil
}

func (g Graph) Encode() ([]byte, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(g)
}

func Decode(data []byte) (Graph, error) {
	var g Graph
	if !json.Valid(data) || !utf8.Valid(data) || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return g, errors.New("expected graph JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return Graph{}, err
	}
	if err := g.Validate(); err != nil {
		return Graph{}, err
	}
	return g, nil
}
