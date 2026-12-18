package dialogue

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/graph"
	"kaijuengine.com/matrix"
)

func (d Document) Clone() Document {
	d.Nodes = slices.Clone(d.Nodes)
	for i, n := range d.Nodes {
		d.Nodes[i].Choices = slices.Clone(n.Choices)
	}
	d.Characters = slices.Clone(d.Characters)
	d.Groups = graph.Graph{Groups: d.Groups}.Clone().Groups
	d.Locales = maps.Clone(d.Locales)
	for tag, table := range d.Locales {
		d.Locales[tag] = maps.Clone(table)
	}
	return d
}

func (d *Document) Connect(from, output, to string) error {
	n, ok := d.Node(from)
	if !ok {
		return fmt.Errorf("missing source %q", from)
	}
	if to != "" {
		g := d.Graph()
		g.Connections = slices.DeleteFunc(g.Connections, func(c graph.Connection) bool { return c.From == from && c.Output == output })
		if err := g.Connect(graph.Connection{From: from, Output: output, To: to, Input: "in"}); err != nil {
			return err
		}
	}
	switch output {
	case "next":
		n.Next = to
	case "else":
		if n.Condition == "" && to != "" {
			return fmt.Errorf("else needs a condition")
		}
		n.Else = to
	default:
		for i, c := range n.Choices {
			if output == "choice/"+c.ID {
				n.Choices[i].Next = to
				return nil
			}
		}
		return fmt.Errorf("missing branch %q", output)
	}
	return nil
}

func (d Document) Search(query string) []string {
	g := d.Graph()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return g.Search(q)
	}
	// Scan sparse translation tables once. A shared key can be used in
	// many lines and most tables will have only a few matching cells.
	translated := map[string]bool{}
	for _, table := range d.Locales {
		for key, text := range table {
			if strings.Contains(strings.ToLower(text), q) {
				translated[key] = true
			}
		}
	}
	names := map[string]string{}
	for _, c := range d.Characters {
		names[c.ID] = c.Name
	}
	for i, n := range d.Nodes {
		if translated[n.TextKey()] || translated["@"+n.Character] {
			g.Nodes[i].Label = q
			continue
		}
		var fields []string
		fields = append(fields, n.TextKey(), n.Text, n.Character, names[n.Character], n.Portrait, n.Voice, n.Sequence, n.Condition)
		for _, c := range n.Choices {
			if translated[c.TextKey(n.ID)] {
				fields = append(fields, q)
				break
			}
			fields = append(fields, c.ID, c.TextKey(n.ID), c.Text, c.Condition)
		}
		g.Nodes[i].Label = strings.Join(fields, "\n")
	}
	return g.Search(query)
}

func (d Document) Copy(ids []string) Document {
	clip := Document{Version: d.Version, Locale: d.Locale, Groups: d.Graph().Copy(ids).Groups}
	selected, chars, keys := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	link := func(id string) string {
		if selected[id] {
			return id
		}
		return ""
	}
	for _, n := range d.Nodes {
		if !selected[n.ID] {
			continue
		}
		if clip.Start == "" || n.ID == d.Start {
			clip.Start = n.ID
		}
		chars[n.Character] = true
		keys[n.TextKey()] = true
		n.Next, n.Else = link(n.Next), link(n.Else)
		n.Choices = slices.Clone(n.Choices)
		for i, c := range n.Choices {
			keys[c.TextKey(n.ID)] = true
			n.Choices[i].Next = link(c.Next)
		}
		clip.Nodes = append(clip.Nodes, n)
	}
	for _, c := range d.Characters {
		if chars[c.ID] {
			clip.Characters = append(clip.Characters, c)
			keys["@"+c.ID] = true
		}
	}
	if len(d.Locales) > 0 {
		clip.Locales = map[string]map[string]string{}
	}
	for tag, table := range d.Locales {
		dst := map[string]string{}
		for key, v := range table {
			if keys[key] {
				dst[key] = v
			}
		}
		clip.Locales[tag] = dst
	}
	return clip
}

func (d *Document) Paste(clip Document, offset matrix.Vec2) ([]string, error) {
	g := d.Graph()
	ids, err := g.Paste(clip.Graph(), offset)
	if err != nil {
		return nil, err
	}
	next := d.Clone()
	next.Groups = g.Groups
	existing := map[string]Character{}
	for _, c := range d.Characters {
		existing[c.ID] = c
	}
	for _, c := range clip.Characters {
		if prior, ok := existing[c.ID]; ok {
			if prior != c {
				return nil, fmt.Errorf("character %q has a different definition", c.ID)
			}
		} else {
			next.Characters = append(next.Characters, c)
		}
	}
	remap := map[string]string{}
	added := make([]string, 0, len(clip.Nodes))
	for _, n := range clip.Nodes {
		old := n.ID
		n.ID, n.Next, n.Else = ids[n.ID], ids[n.Next], ids[n.Else]
		n.Position = n.Position.Add(offset)
		n.Choices = slices.Clone(n.Choices)
		if n.Key == "" {
			remap[old] = n.ID
		}
		for i, c := range n.Choices {
			n.Choices[i].Next = ids[c.Next]
			if c.Key == "" {
				remap[c.TextKey(old)] = c.TextKey(n.ID)
			}
		}
		next.Nodes = append(next.Nodes, n)
		added = append(added, n.ID)
	}
	if next.Start == "" {
		next.Start = ids[clip.Start]
	}
	if next.Version == 0 {
		next.Version = Version
	}
	if next.Locales == nil && len(clip.Locales) > 0 {
		next.Locales = map[string]map[string]string{}
	}
	for tag, table := range clip.Locales {
		if next.Locales[tag] == nil {
			next.Locales[tag] = map[string]string{}
		}
		for key, v := range table {
			if k, ok := remap[key]; ok {
				key = k
			}
			if old, ok := next.Locales[tag][key]; ok && old != v {
				return nil, fmt.Errorf("conflicting %s translation for %q", tag, key)
			}
			next.Locales[tag][key] = v
		}
	}
	*d = next
	return added, nil
}
