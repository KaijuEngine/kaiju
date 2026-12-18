package dialogue

import (
	"bytes"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/systems/graph"
	"kaijuengine.com/matrix"
)

func TestDialogueGuide(t *testing.T) {
	raw, err := os.ReadFile("../../../../docs/engine/dialogue.md")
	if err != nil {
		t.Fatal(err)
	}
	block := func(language string) []byte {
		t.Helper()
		_, rest, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "```"+language+"\n")
		example, _, closed := strings.Cut(rest, "\n```")
		if !ok || !closed {
			t.Fatalf("missing %s example", language)
		}
		return []byte(example)
	}
	doc, err := Decode(block("json"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := ImportScript(block("text"))
	if err != nil || !reflect.DeepEqual(doc, converted) {
		t.Fatal(err, converted)
	}
	line, err := doc.Advance("gate", "board", "fr-CA", map[string]bool{"ticket": true})
	if err != nil || line.Text != "Bienvenue à bord !" || line.ID != "aboard" {
		t.Fatal(err, line)
	}
}

func scene() Document {
	return Document{
		Version: Version, Start: "gate", Locale: "en",
		Characters: []Character{{ID: "a", Name: "Anna", Portrait: "portrait"}},
		Nodes: []Node{
			{ID: "gate", Condition: "met", Next: "again", Else: "welcome", Position: matrix.Vec2{1, -10.125}},
			{ID: "welcome", Text: "Hello\nworld\t!\r\nPaths \\ stay.", Character: "a", Comment: "Keep \"voice\"\\n literal", Voice: "greeting", Sequence: "wave", Position: matrix.Vec2{90, 5}, Choices: []Choice{
				{ID: "yes", Text: "Yes", Condition: "ticket", Next: "again"},
				{ID: "no", Text: "No", Condition: "!ticket", Key: "answer.no", Next: "wait"},
			}},
			{ID: "again", Text: "Welcome back", Key: "hello", Character: "a", Portrait: "smile", Next: "wait"},
			{ID: "wait", Text: "Wait", Condition: "!skip", Else: "again"},
		},
		Groups:  []graph.Group{{ID: "first", Label: "First meeting", Nodes: []string{"welcome", "again"}, Comment: "Station"}},
		Locales: map[string]map[string]string{"fr": {"@a": "Anne", "welcome": "Bonjour", "welcome/yes": "Oui", "answer.no": "Non", "hello": "Rebonjour", "wait": "Attends"}},
	}
}

func TestDialogueChoicesAndLocalization(t *testing.T) {
	d := scene()
	p, err := d.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if issues := d.Diagnostics(nil); len(issues) != 0 {
		t.Fatal(issues)
	}
	initial, err := p.Line("", "fr-CA", nil)
	if err != nil || initial.ID != "welcome" || initial.Name != "Anne" || initial.Text != "Bonjour" || initial.Voice != "greeting" || initial.Portrait != "portrait" || initial.Sequence != "wave" || len(initial.Choices) != 1 || initial.Choices[0].Text != "Non" || initial.End {
		t.Fatal(initial, err)
	}
	flags := map[string]bool{"ticket": true}
	if _, err := p.Advance("welcome", "no", "fr", flags); err == nil {
		t.Fatal("used a hidden choice")
	}
	if _, err := p.Advance("welcome", "", "fr", flags); err == nil {
		t.Fatal("skipped the choice")
	}
	again, err := p.Advance("welcome", "yes", "fr", flags)
	if err != nil || again.ID != "again" || again.Portrait != "smile" || again.Next != "wait" || again.Text != "Rebonjour" {
		t.Fatal(again, err)
	}
	direct, err := d.Line("", "fr", map[string]bool{"met": true})
	if err != nil || !reflect.DeepEqual(direct, again) {
		t.Fatal(direct, err)
	}
	last, err := d.Advance("again", "", "fr", nil)
	if err != nil || last.Text != "Attends" || !last.End || last.ID != "wait" {
		t.Fatal(last, err)
	}
	ended, err := p.Advance("wait", "", "en", nil)
	if err != nil || !ended.End || ended.ID != "" {
		t.Fatal("terminal link restarted", ended, err)
	}
	// The caller owns flags. A manual loop through a displayed line is valid.
	loop, err := p.Advance("again", "", "en", map[string]bool{"skip": true})
	if err != nil || loop.ID != "again" || loop.Text != "Welcome back" {
		t.Fatal(loop, err)
	}
	d.Nodes[1].Text = "different"
	d.Locales["fr"]["welcome"] = "changed"
	initial.Choices[0].ID = "changed"
	original, err := p.Line("", "fr", nil)
	if err != nil || original.Text != "Bonjour" || original.Choices[0].ID != "no" {
		t.Fatal("aliased playback", original, err)
	}
}

func TestDialogueScriptRoundTrip(t *testing.T) {
	d := scene()
	d.Nodes[0].Position[0] = matrix.Float(1.00000000031)
	raw, err := d.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(raw)
	if err != nil || !reflect.DeepEqual(d, decoded) {
		t.Fatal(err, decoded)
	}
	script, err := decoded.ExportScript()
	if err != nil || !bytes.Contains(script, []byte("line\twelcome\tHello\\nworld\\t!")) {
		t.Fatal(string(script), err)
	}
	windows := append([]byte("\ufeff# translated\r\n"), bytes.ReplaceAll(script, []byte("\n"), []byte("\r\n"))...)
	imported, err := ImportScript(windows)
	if err != nil || !reflect.DeepEqual(imported, d) {
		t.Fatal("round trip", err, string(script), imported)
	}
	if again, err := imported.ExportScript(); err != nil || !bytes.Equal(again, script) {
		t.Fatal("unstable export", err)
	}
	revised, err := ImportScript(bytes.ReplaceAll(script, []byte("Bonjour"), []byte("Salut")))
	d.Locales["fr"]["welcome"] = "Salut"
	if err != nil || !reflect.DeepEqual(revised, d) {
		t.Fatal("translation changed other metadata", revised, err)
	}
	short, err := ImportScript([]byte("dialogue\t1\tstart\nline\tstart\tHello"))
	if err != nil || short.Nodes[0].Text != "Hello" {
		t.Fatal(short, err)
	}
	const header = "dialogue\t1\tstart\nline\tstart\tHello\n"
	for _, bad := range []string{"unknown", "choice", "character\tx", "locale\tes\nlocale\tes", "text\tid\tmissing", "locale\tes\ntext\ta\tHola\ntext\ta\tHola", "line\tbranch\tbad\\q", "line\tstart\tagain", "choice\tbad\tgo\tdangling"} {
		if _, err := ImportScript([]byte(header + bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, bad := range []string{`{}`, `{"version":1,"start":"intro","nodes":[{"id":"intro","text":"OK","unknown":true}]}`, string(raw) + "{}"} {
		if _, err := Decode([]byte(bad)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestDialogueFallbackReachability(t *testing.T) {
	d := scene()
	d.Nodes = append(d.Nodes, Node{ID: "fallback", Text: "No options"})
	d.Nodes[1].Next = "fallback"
	check := func(shadowed bool) {
		t.Helper()
		issues := d.Diagnostics(nil)
		for _, code := range []string{"shadowed.next", "unreachable"} {
			if slices.ContainsFunc(issues, func(i Issue) bool { return i.Code == code }) != shadowed {
				t.Fatal("expected shadowed", shadowed, code, issues)
			}
		}
	}
	check(true)
	d.Nodes[1].Choices[1].Condition = ""
	check(true)
	d.Nodes[1].Choices[1].Condition = "alternative"
	check(false)
	line, err := d.Advance("welcome", "", "en", nil)
	if err != nil || line.ID != "fallback" {
		t.Fatal(line, err)
	}
}

func TestDialogueIssuesAndRecovery(t *testing.T) {
	d := scene()
	d.Nodes = append(d.Nodes, Node{ID: "orphan", Text: "Unused"})
	issues := d.Diagnostics(func(kind, id string) bool { return false })
	for _, code := range []string{"unreachable", "missing.translation", "missing.voice", "missing.sequence", "missing.portrait"} {
		if !slices.ContainsFunc(issues, func(i Issue) bool { return i.Code == code }) {
			t.Fatal("missing issue", code, issues)
		}
	}
	if err := d.Validate(); err != nil {
		t.Fatal("warnings prevented editing", err)
	}
	for _, mutate := range []func(*Document){
		func(d *Document) { d.Version++ },
		func(d *Document) { d.Start = "missing" },
		func(d *Document) { d.Nodes[0].Condition = "!!ticket" },
		func(d *Document) { d.Nodes[1].Character = "ghost" },
		func(d *Document) { d.Nodes[1].Choices[0].Next = "ghost" },
		func(d *Document) { d.Nodes[1].Choices[0].ID = "no" },
		func(d *Document) { d.Nodes[1].Position[0] = matrix.Inf(1) },
		func(d *Document) { d.Groups[0].Nodes[0] = "ghost" },
	} {
		broken := d.Clone()
		mutate(&broken)
		if _, err := broken.Encode(); err == nil {
			t.Fatal("saved invalid document")
		}
		if err := d.Validate(); err != nil {
			t.Fatal("mutation leaked into original", err)
		}
	}
	d.Nodes[0].Else = "gate"
	if _, err := d.Line("", "en", nil); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal("automatic cycle not detected", err)
	}
}

func TestDialogueGraphEditing(t *testing.T) {
	d := scene()
	if err := d.Graph().Validate(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Search("rebonjour"), []string{"again"}) || !slices.Equal(d.Search("station"), []string{"welcome", "again"}) {
		t.Fatal("localized search")
	}
	if err := d.Connect("welcome", "choice/yes", "wait"); err != nil {
		t.Fatal(err)
	}
	if err := d.Connect("welcome", "choice/yes", "missing"); err == nil || d.Nodes[1].Choices[0].Next != "wait" {
		t.Fatal("invalid replacement", err)
	}
	if err := d.Connect("welcome", "choice/yes", "again"); err != nil {
		t.Fatal(err)
	}
	clip := d.Copy([]string{"welcome", "again"})
	added, err := d.Paste(clip, matrix.Vec2{12, 4})
	if err != nil || len(added) != 2 {
		t.Fatal(added, err)
	}
	n, ok := d.Node(added[0])
	if !ok || n.Position != (matrix.Vec2{102, 9}) || n.Choices[0].Next != added[1] || n.Choices[1].Next != "" || len(d.Groups) != 2 || !slices.Equal(d.Groups[1].Nodes, added) {
		t.Fatal(n, added, d.Groups)
	}
	clip.Nodes[0].Choices[0].Text = "changed"
	line, err := d.Line(added[0], "fr", map[string]bool{"ticket": true})
	if err != nil || line.Text != "Bonjour" || line.Choices[0].Text != "Oui" {
		t.Fatal(line, err)
	}
	if terminal, err := d.Advance(added[0], "no", "fr", nil); err != nil || terminal.ID != "" || !terminal.End {
		t.Fatal("selection leaked external link", terminal, err)
	}
	prior := d.Clone()
	clip.Characters[0].Name = "different"
	if _, err := d.Paste(clip, matrix.Vec2{}); err == nil || !reflect.DeepEqual(prior, d) {
		t.Fatal("non-atomic paste", err)
	}
}
