package dialogue_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/dialogue"
	"kaijuengine.com/engine/systems/graph"
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/matrix"
)

// Group labels are presentation metadata. Editing a membership never
// changes a flow edge or an existing group's stable ID.
func groupOf(d dialogue.Document, id string) string {
	for _, g := range d.Groups {
		if slices.Contains(g.Nodes, id) {
			return g.Label
		}
	}
	return ""
}
func setGroup(d *dialogue.Document, id, name string) {
	if groupOf(*d, id) == name {
		return
	}
	for i := range d.Groups {
		g := &d.Groups[i]
		g.Nodes = slices.DeleteFunc(g.Nodes, func(n string) bool { return n == id })
	}
	d.Groups = slices.DeleteFunc(d.Groups, func(g graph.Group) bool { return len(g.Nodes) == 0 })
	if name == "" {
		return
	}
	for i := range d.Groups {
		if d.Groups[i].Label == name {
			d.Groups[i].Nodes = append(d.Groups[i].Nodes, id)
			return
		}
	}
	idGroup := unused("group", func(key string) bool {
		return slices.ContainsFunc(d.Groups, func(g graph.Group) bool { return g.ID == key })
	})
	d.Groups = append(d.Groups, graph.Group{ID: idGroup, Label: name, Nodes: []string{id}})
}
func unused(base string, used func(string) bool) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s%d", base, n)
		if !used(name) {
			return name
		}
	}
}
func actorIndex(d dialogue.Document, id string) int {
	return slices.IndexFunc(d.Characters, func(c dialogue.Character) bool { return c.ID == id })
}

func (w *Workspace) apply() error {
	if !w.draft {
		return nil
	}
	d := w.file.Document.Clone()
	n, ok := d.Node(w.selected)
	if !ok {
		return errors.New("Select a node first.")
	}
	// Capture a multi-field edit in one undo entry. Allow dangling links
	// while writing a branch, but validate the entire graph before save.
	n.Text = w.element("lineText").UI.ToTextArea().Text()
	n.Condition = w.input("ifFlag")
	n.Comment = w.input("comment")
	n.Next = w.input("next")
	n.Else = w.input("else")
	n.Character = w.input("character")
	n.Portrait = w.input("linePortrait")
	n.Voice = w.input("voice")
	n.Sequence = w.input("sequence")
	n.Key = w.input("key")
	if len(n.Choices) > 0 {
		c := &n.Choices[w.choice]
		c.Text = w.element("response").UI.ToInput().Text()
		c.Next = w.input("choiceNext")
		c.Condition = w.input("choiceFlag")
		c.Key = w.input("choiceKey")
	}
	setGroup(&d, n.ID, w.input("group"))
	if i := actorIndex(d, w.actor); i >= 0 {
		d.Characters[i].Name = w.input("actorName")
		d.Characters[i].Portrait = w.input("actorPortrait")
	}
	d.Locale = w.input("defaultLocale")
	if w.tab == "locale" && w.locale != "" && w.key != "" {
		value := w.element("translation").UI.ToTextArea().Text()
		if value == "" {
			delete(d.Locales[w.locale], w.key)
		} else if value != d.Locales[w.locale][w.key] {
			putTranslation(&d, w.locale, w.key, value)
		}
	}
	w.replace(d)
	return nil
}

func putTranslation(d *dialogue.Document, lang, key, value string) {
	if d.Locales == nil {
		d.Locales = map[string]map[string]string{}
	}
	if d.Locales[lang] == nil {
		d.Locales[lang] = map[string]string{}
	}
	d.Locales[lang][key] = value
}

func (w *Workspace) addNode(d *dialogue.Document, kind string) error {
	name := w.input("newID")
	used := func(id string) bool { _, ok := d.Node(id); return ok }
	if name == "" {
		name = unused("line", used)
	}
	if !dialogue.ValidID(name) || used(name) {
		return errors.New("Choose a unique node ID without /, ! or @.")
	}
	node := dialogue.Node{ID: name, Text: "New line", Position: matrix.Vec2{0, matrix.Float(len(d.Nodes)) * 112}}
	if kind == "addIf" {
		node.Text = ""
		node.Condition = "flag"
	}
	from, _ := d.Node(w.selected)
	group := groupOf(*d, w.selected)
	var port string
	switch kind {
	case "extend":
		port = "next"
	case "extendElse":
		port = "else"
	}
	if port != "" {
		node.Position = from.Position.Add(matrix.Vec2{280, 0})
		if port == "else" {
			node.Position[1] += 112
		}
	}
	d.Nodes = append(d.Nodes, node)
	if port != "" {
		if err := d.Connect(w.selected, port, name); err != nil {
			return err
		}
		setGroup(d, node.ID, group)
	}
	w.field("newID", "")
	w.field("search", "")
	w.trail = append(w.trail, w.selected)
	w.selected = name
	w.choice = 0
	w.tab = "node"
	w.key = ""
	return nil
}

func (w *Workspace) mutate(id string) error {
	d := w.file.Document.Clone()
	n, ok := d.Node(w.selected)
	if !ok {
		return errors.New("Select a node.")
	}
	switch id {
	case "makeStart":
		d.Start = n.ID
	case "addLine", "addIf", "extend", "extendElse":
		if err := w.addNode(&d, id); err != nil {
			return err
		}
	case "delete":
		if d.Start == n.ID {
			return errors.New("Set a different start node first.")
		}
		for _, edge := range d.Graph().Connections {
			if edge.To == n.ID && edge.From != n.ID {
				return fmt.Errorf("Disconnect %s from %s first.", edge.From, n.ID)
			}
		}
		setGroup(&d, n.ID, "")
		d.Nodes = slices.DeleteFunc(d.Nodes, func(node dialogue.Node) bool { return node.ID == w.selected })
		w.selected = d.Start
		w.choice = 0
		w.key = ""
		w.trail = nil
	case "copy":
		w.clipboard = d.Copy([]string{n.ID})
		w.status("Copied " + n.ID)
		return nil
	case "paste":
		ids, err := d.Paste(w.clipboard, matrix.Vec2{24, 40})
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			w.selected = ids[0]
			w.choice = 0
			w.key = ""
			w.field("search", "")
		}
	case "addChoice":
		name := unused("choice", func(id string) bool {
			return slices.ContainsFunc(n.Choices, func(c dialogue.Choice) bool { return c.ID == id })
		})
		w.choice = len(n.Choices)
		n.Choices = append(n.Choices, dialogue.Choice{ID: name, Text: "New response"})
		w.tab = "node"
		w.key = ""
	case "dropChoice":
		n.Choices = slices.Delete(n.Choices, w.choice, w.choice+1)
		w.key = ""
	case "prevChoice", "nextChoice":
		if count := len(n.Choices); count > 0 {
			delta := 1
			if id == "prevChoice" {
				delta = -1
			}
			w.choice = (w.choice + delta + count) % count
		}
		return nil
	case "addActor":
		key := w.input("actorID")
		if !dialogue.ValidID(key) || actorIndex(d, key) >= 0 {
			return errors.New("Enter a unique character ID first.")
		}
		d.Characters = append(d.Characters, dialogue.Character{ID: key, Name: key})
		w.actor = key
		w.field("actorID", "")
	case "assignActor":
		n.Character = w.actor
		w.tab = "node"
	case "dropActor":
		for _, other := range d.Nodes {
			if other.Character == w.actor {
				return fmt.Errorf("Change the speaker on %s first.", other.ID)
			}
		}
		if i := actorIndex(d, w.actor); i >= 0 {
			d.Characters = slices.Delete(d.Characters, i, i+1)
		}
		w.actor = ""
	case "pickSequence":
		ids := []string{""}
		if view := w.ed.StageView(); view != nil && view.Manager() != nil {
			for _, e := range view.Manager().List() {
				for _, b := range e.DataBindings() {
					if b.Gen.RegisterKey == sequence.BindingKey {
						ids = append(ids, e.StageData.Description.Id)
						break
					}
				}
			}
		}
		if len(ids) == 1 {
			return errors.New("Add a sequence to the active Stage first.")
		}
		n.Sequence = ids[(slices.Index(ids, n.Sequence)+1)%len(ids)]
	case "setTranslation", "clearTranslation":
		if w.locale == "" || w.key == "" {
			return errors.New("Choose a language and text key.")
		}
		text := w.element("translation").UI.ToTextArea().Text()
		if id == "clearTranslation" || strings.TrimSpace(text) == "" {
			delete(d.Locales[w.locale], w.key)
		} else {
			putTranslation(&d, w.locale, w.key, text)
		}
	default:
		return fmt.Errorf("unknown Dialogue action %q", id)
	}
	w.replace(d)
	return nil
}
