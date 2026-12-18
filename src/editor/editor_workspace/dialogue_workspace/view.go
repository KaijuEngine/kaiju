package dialogue_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/dialogue"
	"kaijuengine.com/engine/ui/markup/document"
)

type row struct {
	id, label string
	active    bool
}

func (w *Workspace) rows(container string, items []row) {
	list, template := w.element(container), w.element(container+"Row")
	for len(list.Children)-1 < len(items) {
		w.Doc.DuplicateElementWithoutApplyStyles(template)
	}
	for i, e := range list.Children[1:] {
		e.UI.SetVisibility(i < len(items))
		if i >= len(items) {
			continue
		}
		item := items[i]
		e.SetAttribute("data-list", container)
		e.SetAttribute("data-id", item.id)
		e.SetAttribute("title", item.label)
		e.InnerLabel().SetText(item.label)
		if item.active {
			w.Doc.SetElementClassesWithoutApply(e, "active")
		} else {
			w.Doc.SetElementClassesWithoutApply(e)
		}
	}
	w.Doc.ApplySubtreeStyles(list)
}
func (w *Workspace) follow(e *document.Element) {
	if err := w.apply(); err != nil {
		w.report(err)
		return
	}
	key := e.Attribute("data-id")
	switch e.Attribute("data-list") {
	case "replies":
		w.report(w.advance(key))
		return
	case "castList":
		w.actor = key
	case "languages":
		w.locale = key
		w.key = ""
	case "localKeys":
		w.key = key
	default:
		if key == "" {
			w.status(e.InnerLabel().Text())
			return
		}
		w.navigate(key)
		return
	}
	w.refresh()
}

func (w *Workspace) outline() {
	d := w.file.Document
	query := w.input("search")
	hits := map[string]bool{}
	if query != "" {
		for _, id := range d.Search(query) {
			hits[id] = true
		}
	}
	var items []row
	for _, n := range d.Nodes {
		if query != "" && !hits[n.ID] {
			continue
		}
		title := n.ID
		if n.ID == d.Start {
			title = "Start / " + title
		}
		if g := groupOf(d, n.ID); g != "" {
			title = g + " / " + title
		}
		if n.Condition != "" {
			title += "  [" + n.Condition + "]"
		}
		if len(n.Choices) > 0 {
			title += fmt.Sprintf("  (%d)", len(n.Choices))
		}
		items = append(items, row{n.ID, title, n.ID == w.selected})
	}
	w.text("total", fmt.Sprintf("Nodes   %d / %d", len(items), len(d.Nodes)))
	w.rows("nodeList", items)
}

func (w *Workspace) refresh() {
	d := w.file.Document
	loaded := w.Path() != ""
	if _, ok := d.Node(w.selected); !ok {
		w.selected = d.Start
	}
	if actorIndex(d, w.actor) < 0 && len(d.Characters) > 0 {
		w.actor = d.Characters[0].ID
	}
	w.indicator()
	w.outline()
	w.visible("exchange", loaded && w.exchange)
	w.visible("journey", loaded && w.view == "player")
	w.visible("tabs", loaded && w.view != "player")
	w.visible("flow", loaded && w.view == "flow")
	w.visible("player", loaded && w.view == "player")
	w.visible("audit", loaded && w.view == "audit")
	w.active("script", w.exchange)
	w.active("play", w.view == "player")
	w.active("check", w.view == "audit")
	for _, tab := range []string{"node", "cast", "locale"} {
		w.active(tab, w.tab == tab)
		w.visible(tab+"Panel", loaded && w.tab == tab && w.view != "player")
	}
	for _, id := range []string{"play", "script", "save", "check", "addLine", "addIf", "start", "revert"} {
		w.element(id).UI.SetDisabled(!loaded)
	}
	w.element("back").UI.SetDisabled(len(w.trail) == 0)
	w.visible("edit", loaded && w.view != "flow")
	w.element("paste").UI.SetDisabled(len(w.clipboard.Nodes) == 0)
	if !loaded {
		w.text("heading", "Open a dialogue or choose New to start.")
		return
	}
	n, ok := d.Node(w.selected)
	if !ok {
		return
	}
	title := w.file.Path
	if w.view == "player" {
		title = "Preview / " + w.line.ID
	}
	if w.view == "audit" {
		title = "Validation / " + w.file.Path
	}
	w.text("heading", title)
	w.text("nodeTitle", n.ID)
	w.element("makeStart").UI.SetDisabled(n.ID == d.Start)
	w.element("lineText").UI.ToTextArea().SetTextWithoutEvent(n.Text)
	line := n.Text != "" || n.Condition == "" || n.Voice != "" || n.Character != "" || n.Sequence != "" || n.Portrait != "" || n.Key != "" || len(n.Choices) > 0
	w.visible("lineText", line)
	w.visible("settings", line)
	w.visible("addChoice", n.Text != "")
	w.visible("extend", n.Next == "")
	w.visible("extendElse", n.Condition != "" && n.Else == "")
	w.visible("elseRow", n.Condition != "" || n.Else != "")
	w.text("thenLabel", "Next")
	if n.Condition != "" {
		w.text("thenLabel", "Then")
	}
	fields := map[string]string{"ifFlag": n.Condition, "comment": n.Comment, "next": n.Next, "else": n.Else, "key": n.Key, "voice": n.Voice,
		"linePortrait": n.Portrait, "character": n.Character, "sequence": n.Sequence, "group": groupOf(d, n.ID), "defaultLocale": d.Locale}
	w.visible("choiceEdit", len(n.Choices) > 0)
	w.choice = max(0, min(w.choice, len(n.Choices)-1))
	if len(n.Choices) > 0 {
		c := n.Choices[w.choice]
		w.text("choiceTitle", fmt.Sprintf("Choice %d / %d   %s", w.choice+1, len(n.Choices), c.ID))
		fields["response"] = c.Text
		fields["choiceNext"] = c.Next
		fields["choiceKey"] = c.Key
		fields["choiceFlag"] = c.Condition
	}
	for id, text := range fields {
		w.field(id, text)
	}
	w.branch(*n)
	w.cast(*n)
	w.languages(*n)
}

func (w *Workspace) branch(n dialogue.Node) {
	d := w.file.Document
	g := d.Graph()
	var incoming, outgoing []row
	for _, edge := range g.Connections {
		if edge.To == n.ID {
			incoming = append(incoming, row{id: edge.From, label: edge.From + "   /   " + edge.Output + "   ->   " + n.ID})
		}
	}
	add := func(label, id string, selected bool) {
		target := "End"
		if id != "" {
			target = id
			if node, ok := d.Node(id); ok {
				if node.Text != "" {
					target += "   " + strings.Join(strings.Fields(node.Text), " ")
				} else {
					target += "   [" + node.Condition + "]"
				}
			} else {
				target += "   (missing)"
			}
		}
		outgoing = append(outgoing, row{id, label + "   ->   " + target, selected})
	}
	for i, c := range n.Choices {
		title := fmt.Sprintf("%d. %s", i+1, c.Text)
		if c.Condition != "" {
			title += "   [" + c.Condition + "]"
		}
		add(title, c.Next, i == w.choice)
	}
	if n.Condition != "" {
		add("Else", n.Else, false)
	}
	if n.Next != "" || len(n.Choices) == 0 {
		label := "Next"
		if n.Condition != "" {
			label = "If " + n.Condition
		}
		if len(n.Choices) > 0 {
			label = "Fallback"
		}
		add(label, n.Next, false)
	}
	w.rows("incoming", incoming)
	w.visible("incomingTitle", len(incoming) > 0)
	w.rows("outgoing", outgoing)
	summary := n.Character
	if summary == "" {
		summary = "Narration"
	}
	if n.Text == "" {
		summary = "Condition"
	}
	if n.Voice != "" {
		summary += "  /  Voice"
	}
	if n.Sequence != "" {
		summary += "  /  Sequence"
	}
	w.text("summary", summary)
}

func (w *Workspace) cast(n dialogue.Node) {
	d := w.file.Document
	var items []row
	for _, c := range d.Characters {
		items = append(items, row{c.ID, c.Name + "  /  " + c.ID, c.ID == w.actor})
	}
	w.rows("castList", items)
	index := actorIndex(d, w.actor)
	w.visible("actorEdit", index >= 0)
	w.element("assignActor").UI.SetDisabled(n.Text == "")
	if index >= 0 {
		c := d.Characters[index]
		w.field("actorName", c.Name)
		w.field("actorPortrait", c.Portrait)
	}
}

func (w *Workspace) languages(n dialogue.Node) {
	d := w.file.Document
	langs := slices.Sorted(maps.Keys(d.Locales))
	if w.locale == "" && len(langs) > 0 {
		w.locale = langs[0]
	}
	var items []row
	for _, lang := range langs {
		items = append(items, row{lang, lang, lang == w.locale})
	}
	w.rows("languages", items)
	w.field("language", w.locale)
	items = nil
	add := func(key, label string) {
		if d.Locales[w.locale][key] == "" {
			label = "* " + label
		}
		items = append(items, row{key, key + "   /   " + label, key == w.key})
	}
	if n.Text != "" {
		add(n.TextKey(), n.Text)
	}
	for _, c := range n.Choices {
		add(c.TextKey(n.ID), c.Text)
	}
	for _, c := range d.Characters {
		add("@"+c.ID, c.Name)
	}
	if !slices.ContainsFunc(items, func(item row) bool { return item.active }) {
		w.key = ""
		if len(items) > 0 {
			items[0].active = true
			w.key = items[0].id
		}
	}
	w.visible("localeEdit", w.locale != "" && w.key != "")
	w.rows("localKeys", items)
	w.text("translationTitle", w.locale+" / "+w.key)
	w.element("translation").UI.ToTextArea().SetTextWithoutEvent(d.Locales[w.locale][w.key])
}
