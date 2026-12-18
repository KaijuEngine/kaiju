package dialogue

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/engine/systems/graph"
	"kaijuengine.com/matrix"
)

var escapeScript = strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\r", "\\r", "\n", "\\n")

// ExportScript is a writer-friendly tab-separated interchange format. A
// record stays on a single line even when its text contains line breaks.
func (d Document) ExportScript() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	var b strings.Builder
	row := func(fields ...string) {
		for i, value := range fields {
			if i > 0 {
				b.WriteByte('\t')
			}
			escapeScript.WriteString(&b, value)
		}
		b.WriteByte('\n')
	}
	number := func(n matrix.Float) string { return fmt.Sprint(n) }
	row("dialogue", strconv.Itoa(d.Version), d.Start, d.Locale)
	for _, c := range d.Characters {
		row("character", c.ID, c.Name, c.Portrait)
	}
	for _, n := range d.Nodes {
		row("line", n.ID, n.Text, n.Character, n.Next, n.Condition, n.Else, n.Portrait, n.Voice, n.Sequence, n.Key, number(n.Position[0]), number(n.Position[1]), n.Comment)
		for _, c := range n.Choices {
			row("choice", c.ID, c.Text, c.Next, c.Condition, c.Key)
		}
	}
	for _, g := range d.Groups {
		row(append([]string{"group", g.ID, g.Label, g.Comment}, g.Nodes...)...)
	}
	for _, tag := range slices.Sorted(maps.Keys(d.Locales)) {
		row("locale", tag)
		table := d.Locales[tag]
		for _, key := range slices.Sorted(maps.Keys(table)) {
			row("text", key, table[key])
		}
	}
	return []byte(b.String()), nil
}

func scriptField(s string) (string, error) {
	if !strings.Contains(s, "\\") {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if i == len(s) {
			return "", errors.New("trailing backslash")
		}
		switch s[i] {
		case '\\':
			b.WriteByte('\\')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'n':
			b.WriteByte('\n')
		default:
			return "", fmt.Errorf("unknown escape %q", s[i])
		}
	}
	return b.String(), nil
}

// ImportScript accepts omitted trailing fields and comments beginning with #.
// Unknown records and extra fields fail instead of silently dropping metadata.
func ImportScript(data []byte) (Document, error) {
	if !utf8.Valid(data) {
		return Document{}, errors.New("expected UTF-8 dialogue script")
	}
	var d Document
	var current *Node
	var table map[string]string
	header := false
	bounds := map[string][2]int{"dialogue": {3, 4}, "character": {3, 4}, "line": {3, 14}, "choice": {3, 6}, "group": {5, 0}, "locale": {2, 2}, "text": {3, 3}}
	read := func(fields []string) error {
		kind := fields[0]
		if !header && kind != "dialogue" {
			return errors.New("expected dialogue header")
		}
		b, ok := bounds[kind]
		if !ok {
			return fmt.Errorf("unknown record %q", kind)
		}
		if len(fields) < b[0] || b[1] > 0 && len(fields) > b[1] {
			return fmt.Errorf("invalid number of fields on %s", kind)
		}
		for len(fields) < b[1] {
			fields = append(fields, "")
		}
		for i, s := range fields {
			v, err := scriptField(s)
			if err != nil {
				return err
			}
			fields[i] = v
		}
		if kind != "choice" {
			current = nil
		}
		if kind != "text" {
			table = nil
		}
		switch kind {
		case "dialogue":
			if header {
				return errors.New("duplicate dialogue header")
			}
			header = true
			version, err := strconv.Atoi(fields[1])
			if err != nil {
				return err
			}
			d.Version, d.Start, d.Locale = version, fields[2], fields[3]
		case "character":
			d.Characters = append(d.Characters, Character{ID: fields[1], Name: fields[2], Portrait: fields[3]})
		case "line":
			n := Node{ID: fields[1], Text: fields[2], Character: fields[3], Next: fields[4], Condition: fields[5], Else: fields[6], Portrait: fields[7], Voice: fields[8], Sequence: fields[9], Key: fields[10], Comment: fields[13]}
			for i, s := range fields[11:13] {
				if s != "" {
					value, err := strconv.ParseFloat(s, 64)
					if err != nil {
						return err
					}
					n.Position[i] = matrix.Float(value)
				}
			}
			d.Nodes = append(d.Nodes, n)
			current = &d.Nodes[len(d.Nodes)-1]
		case "choice":
			if current == nil {
				return errors.New("expected a line before choice")
			}
			current.Choices = append(current.Choices, Choice{ID: fields[1], Text: fields[2], Next: fields[3], Condition: fields[4], Key: fields[5]})
		case "group":
			d.Groups = append(d.Groups, graph.Group{ID: fields[1], Label: fields[2], Comment: fields[3], Nodes: slices.Clone(fields[4:])})
		case "locale":
			if d.Locales == nil {
				d.Locales = map[string]map[string]string{}
			}
			if d.Locales[fields[1]] != nil {
				return fmt.Errorf("duplicate locale %q", fields[1])
			}
			table = map[string]string{}
			d.Locales[fields[1]] = table
		case "text":
			if table == nil {
				return errors.New("expected a locale before text")
			}
			if _, ok := table[fields[1]]; ok {
				return fmt.Errorf("duplicate translation %q", fields[1])
			}
			table[fields[1]] = fields[2]
		}
		return nil
	}
	for i, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := read(strings.Split(line, "\t")); err != nil {
			return Document{}, fmt.Errorf("script line %d: %w", i+1, err)
		}
	}
	if err := d.Validate(); err != nil {
		return Document{}, err
	}
	return d, nil
}
