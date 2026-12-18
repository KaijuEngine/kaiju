package dialogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"kaijuengine.com/engine/systems/graph"
)

func Decode(raw []byte) (Document, error) {
	if !json.Valid(raw) || !utf8.Valid(raw) {
		return Document{}, errors.New("expected UTF-8 dialogue JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d Document
	if err := dec.Decode(&d); err != nil {
		return Document{}, err
	}
	if err := d.Validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}

func (d Document) Encode() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(d, "", "  ")
}

func (d Document) Validate() error {
	for _, issue := range d.diagnostics(nil, false) {
		if issue.Level == "error" {
			return errors.New(issue.Message)
		}
	}
	return nil
}

func ValidID(id string) bool {
	return id != "" && utf8.ValidString(id) && strings.TrimSpace(id) == id && !strings.ContainsAny(id, "/!@") && strings.IndexFunc(id, unicode.IsControl) < 0
}

func (d Document) Diagnostics(resolve Resolver) []Issue {
	return d.diagnostics(resolve, true)
}

func (d Document) diagnostics(resolve Resolver, warnings bool) []Issue {
	issues := []Issue{}
	issue := func(level, code, node, format string, args ...any) {
		issues = append(issues, Issue{level, code, node, fmt.Sprintf(format, args...)})
	}
	check := func(kind, id, node string) {
		if id != "" && resolve != nil && !resolve(kind, id) {
			issue("error", "missing."+kind, node, "missing %s reference %q", kind, id)
		}
	}
	if d.Version != Version {
		issue("error", "version", "", "unsupported dialogue version %d", d.Version)
	}
	if d.Locale != "" && !ValidID(d.Locale) {
		issue("error", "locale", "", "invalid default locale %q", d.Locale)
	}
	chars := map[string]bool{}
	for _, c := range d.Characters {
		if !ValidID(c.ID) || chars[c.ID] || strings.TrimSpace(c.Name) == "" {
			issue("error", "character", "", "invalid or duplicate character %q", c.ID)
		}
		chars[c.ID] = true
		check("portrait", c.Portrait, "")
	}
	nodes := map[string]bool{}
	for _, n := range d.Nodes {
		if !ValidID(n.ID) || nodes[n.ID] {
			issue("error", "node", n.ID, "invalid or duplicate node %q", n.ID)
		}
		nodes[n.ID] = true
	}
	if d.Start == "" || !nodes[d.Start] {
		issue("error", "start", "", "missing start node %q", d.Start)
	}
	keys := map[string]string{}
	key := func(id, node string) {
		if id == "" || strings.TrimSpace(id) != id || strings.IndexFunc(id, unicode.IsControl) >= 0 {
			issue("error", "key", node, "invalid text key %q", id)
		}
		keys[id] = node
	}
	condition := func(flag, node string) {
		if flag != "" && !ValidID(strings.TrimPrefix(flag, "!")) {
			issue("error", "condition", node, "invalid condition %q on %q", flag, node)
		}
	}
	link := func(id, node string) {
		if id != "" && !nodes[id] {
			issue("error", "missing.node", node, "node %q links to missing node %q", node, id)
		}
	}
	for _, n := range d.Nodes {
		if n.Position.IsNaN() || n.Position.IsInf(0) {
			issue("error", "position", n.ID, "invalid node position %q", n.ID)
		}
		if n.Character != "" && !chars[n.Character] {
			issue("error", "missing.character", n.ID, "missing character %q", n.Character)
		}
		check("portrait", n.Portrait, n.ID)
		check("voice", n.Voice, n.ID)
		check("sequence", n.Sequence, n.ID)
		condition(n.Condition, n.ID)
		link(n.Next, n.ID)
		link(n.Else, n.ID)
		if n.Else != "" && n.Condition == "" {
			issue("error", "condition", n.ID, "else without a condition on %q", n.ID)
		}
		if strings.TrimSpace(n.Text) == "" {
			if n.Condition == "" || len(n.Choices) > 0 || n.Character != "" || n.Voice != "" || n.Portrait != "" || n.Sequence != "" || n.Key != "" {
				issue("error", "text", n.ID, "node %q requires text or a standalone condition", n.ID)
			}
		} else {
			key(n.TextKey(), n.ID)
		}
		ids := map[string]bool{}
		for _, c := range n.Choices {
			if !ValidID(c.ID) || ids[c.ID] || strings.TrimSpace(c.Text) == "" {
				issue("error", "choice", n.ID, "invalid or duplicate choice %q on %q", c.ID, n.ID)
			}
			ids[c.ID] = true
			condition(c.Condition, n.ID)
			link(c.Next, n.ID)
			key(c.TextKey(n.ID), n.ID)
		}
	}
	g := graph.Graph{Groups: d.Groups}
	if err := g.ValidateGroups(nodes); err != nil {
		issue("error", "group", "", "%s", err)
	}
	if warnings && nodes[d.Start] {
		g = d.Graph()
		// A fallback can never run if there is always a visible choice.
		// Retain the link for editing, but exclude it from reachability.
		shadowed := map[string]bool{}
		for _, n := range d.Nodes {
			if n.Next == "" || len(n.Choices) == 0 {
				continue
			}
			conditions := map[string]bool{}
			for _, c := range n.Choices {
				name, negate := strings.CutPrefix(c.Condition, "!")
				if prior, ok := conditions[name]; c.Condition == "" || ok && prior != negate {
					shadowed[n.ID] = true
					issue("warning", "shadowed.next", n.ID, "a choice is always available on %q, so next cannot run", n.ID)
					break
				}
				conditions[name] = negate
			}
		}
		g.Connections = slices.DeleteFunc(g.Connections, func(c graph.Connection) bool {
			return c.Output == "next" && shadowed[c.From]
		})
		reached := g.Reachable(d.Start)
		for _, n := range d.Nodes {
			if !reached[n.ID] {
				issue("warning", "unreachable", n.ID, "unreachable node %q", n.ID)
			}
		}
	}
	var ids []string
	if warnings {
		ids = slices.Sorted(maps.Keys(keys))
	}
	// Sparse localization tables can have millions of missing cells. Report
	// a bounded number of examples, still checking every locale's structure.
	const maxMissing = 256
	missing := 0
	for _, locale := range slices.Sorted(maps.Keys(d.Locales)) {
		table := d.Locales[locale]
		if !ValidID(locale) || table == nil {
			issue("error", "locale", "", "invalid locale %q", locale)
			continue
		}
		for _, id := range ids {
			if missing > maxMissing {
				break
			}
			if strings.TrimSpace(table[id]) == "" {
				missing++
				if missing > maxMissing {
					issue("warning", "missing.translation", "", "more than %d translations missing", maxMissing)
					break
				}
				issue("warning", "missing.translation", keys[id], "missing %s translation for %q", locale, id)
			}
		}
	}
	return issues
}

// Graph projects links into typed flow ports while leaving editable text
// and asset IDs in the document. Input ports accept converging branches.
func (d Document) Graph() graph.Graph {
	var g graph.Graph
	g.Groups = graph.Graph{Groups: d.Groups}.Clone().Groups
	for _, n := range d.Nodes {
		node := graph.Node{ID: n.ID, Label: n.Text, Position: n.Position, Comment: n.Comment, Ports: []graph.Port{{ID: "in", Type: "flow", Multi: true}}}
		if node.Label == "" {
			node.Label = n.Condition
		}
		add := func(port, to string) {
			node.Ports = append(node.Ports, graph.Port{ID: port, Type: "flow", Output: true})
			if to != "" {
				g.Connections = append(g.Connections, graph.Connection{From: n.ID, Output: port, To: to, Input: "in"})
			}
		}
		add("next", n.Next)
		if n.Condition != "" || n.Else != "" {
			add("else", n.Else)
		}
		for _, c := range n.Choices {
			add("choice/"+c.ID, c.Next)
		}
		g.Nodes = append(g.Nodes, node)
	}
	return g
}
