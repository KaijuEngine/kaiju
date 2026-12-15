package authoring

import (
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/kui"
)

func TestUIStudioComponentNavigation(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Card.kui":{"id":"c"},"Base.css":{"id":"b"}}}`)
	write(t, root, "Content/Base.css", "body{color:red}")
	write(t, root, "Content/Card.kui", `<kui version="1"><prop name="name" type="string"/><body key="base"><div key="label">{name}</div></body></kui>`)
	d := open(t, root, "")
	parent := studioFixture(t, d, `<kui version="1"><prop name="crew" type="list"/><style src="b"></style><body key="root"><use key="row" repeat="crew" by="id" name="{item.name}" src="c"/></body></kui>`)
	data := map[string]any{"crew": []any{map[string]any{"id": "a", "name": "One"}, map[string]any{"id": "b", "name": "Two"}}}
	if err := parent.Patch(parent.Revision(), []StudioEdit{{Op: "attr", Key: "root", Name: "class", Value: "team"}}); err != nil {
		t.Fatal(err)
	}
	sample, err := kui.InstanceData(parent.Source(), data, parent.Resolve, "root/row[b]")
	if err != nil || sample["name"] != "Two" {
		t.Fatal(sample, err)
	}
	if _, err := kui.InstanceData(parent.Source(), data, parent.Resolve, "root/row[missing]"); err == nil {
		t.Fatal("missing instance returned data")
	}
	component, err := OpenStudio(d, "c")
	if err != nil {
		t.Fatal(err)
	}
	if err = component.Patch(component.Revision(), []StudioEdit{{Op: "text", Key: "label", Value: "Hello {name}"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = parent.WithComponent(d, component); err == nil {
		t.Fatal("unpublished changes accepted")
	}
	if _, err = component.Save(d, component.Revision()); err != nil {
		t.Fatal(err)
	}
	refreshed, err := parent.WithComponent(d, component)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.Revision() == parent.Revision() || !strings.Contains(refreshed.Source(), "team") {
		t.Fatal("lost parent draft")
	}
	if err = refreshed.Undo(refreshed.Revision()); err != nil || strings.Contains(refreshed.Source(), "team") {
		t.Fatal("lost history", err)
	}
	result, err := refreshed.Compile(d, data)
	if err != nil || !strings.Contains(result.HTML, "Hello Two") {
		t.Fatal(result, err)
	}
	write(t, root, "Content/Base.css", "body{color:blue}")
	if _, err := parent.WithComponent(d, component); err == nil {
		t.Fatal("accepted unrelated dependency change")
	}
}

func TestUIStudioNestedSave(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Parts.kui":{"id":"p"},"Badge.kui":{"id":"b"},"Ink.css":{"id":"ink"}}}`)
	write(t, root, "Content/Parts.kui", `<kui version="1"><prop name="label" type="string"/><body key="parts"><use key="badge" src="b" text="{label}"/></body></kui>`)
	const original = `<kui version="1"><prop name="text" type="string"/><body key="badge">{text}</body></kui>`
	write(t, root, "Content/Badge.kui", original)
	write(t, root, "Content/Ink.css", ".badge {color:blue}")
	d := open(t, root, "")
	parent := studioFixture(t, d, `<kui version="1"><body key="root"><use key="a" src="p" label="Rare"/><use key="z" src="p" label="Other"/></body></kui>`)
	parts, err := OpenStudio(d, "p")
	if err != nil {
		t.Fatal(err)
	}
	badge, err := OpenStudio(d, "b")
	if err != nil {
		t.Fatal(err)
	}
	revision := parent.Revision()
	set := func(source string) {
		t.Helper()
		if err := badge.Patch(badge.Revision(), []StudioEdit{{Op: "replace", Value: source}}); err != nil {
			t.Fatal(err)
		}
	}
	data := map[string]any{"label": "Rare"}
	set(strings.Replace(original, "<body", `<prop name="list" type="list"/><body`, 1))
	if err := parts.ValidateComponent(d, data, badge); err == nil || !strings.Contains(err.Error(), "list") {
		t.Fatal("accepted missing required field", err)
	}
	set(strings.Replace(original, `type="string"`, `type="enum" values="Rare Gold"`, 1))
	if err := parts.ValidateComponent(d, data, badge); err != nil {
		t.Fatal(err)
	}
	if err := parent.ValidateComponent(d, nil, parts, badge); err == nil {
		t.Fatal("accepted invalid value from another instance")
	}
	set(strings.Replace(original, "<body", `<style src="ink"></style><body`, 1))
	if err := parent.ValidateComponent(d, nil, parts, badge); err != nil {
		t.Fatal(err)
	}
	old, err := parent.Resolve("b")
	if err != nil || old != original || parent.Revision() != revision {
		t.Fatal("changed ancestor during preflight", err)
	}
	saved, err := OpenStudio(d, "b")
	if err != nil || saved.Source() != original {
		t.Fatal("changed disk during preflight", err)
	}
}
