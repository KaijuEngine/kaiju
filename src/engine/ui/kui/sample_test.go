package kui

import (
	"strings"
	"testing"
)

func TestSampleDataRequiredOnly(t *testing.T) {
	const source = `<kui version="1">
		<prop name="title" type="string"/>
		<prop name="count" type="integer"/>
		<prop name="score" type="number"/>
		<prop name="visible" type="bool"/>
		<prop name="level" type="enum" values="Very high, Low"/>
		<prop name="icon" type="texture"/>
		<prop name="empty" type="string" default=""/>
		<prop name="enabled" type="bool" default="false"/>
		<prop name="mode" type="enum" values="a,b" default="b"/>
		<prop name="size" type="integer" default="42"/>
		<body key="root"><div key="panel" if="visible">{title} {count} {score} {level} {mode} {size}{empty}</div>
		<img key="image" src="{icon}"/><div key="hidden" if="enabled">unexpected</div></body></kui>`
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	data := doc.SampleData(func() string { return "texture-id" })
	if len(data) != 6 || data["icon"] != "texture-id" {
		t.Fatalf("unexpected sample %v", data)
	}
	out, err := Compile(source, data, nil)
	if err != nil || !strings.Contains(out.HTML, "title 0 0 Very high b 42") || strings.Contains(out.HTML, "unexpected") {
		t.Fatal(out, err)
	}
	if _, err := Compile(source, nil, nil); err == nil {
		t.Fatal("runtime inputs must still be required")
	}
	if _, exists := doc.SampleData(nil)["icon"]; exists {
		t.Fatal("generated a nonexistent texture")
	}
}

func TestSampleDataNestedBindings(t *testing.T) {
	const source = `<kui version="1">
		<prop name="profile" type="object"/><prop name="entries" type="list"/>
		<body key="root">
			<div key="user" if="profile.enabled">{profile.name.first}</div>
			<div key="entry" repeat="entries" by="meta.key" if="item.active">
				<input key="check" type="checkbox" checked="{item.marked}"/>
				<img key="avatar" src="{item.icon}"/>
				<div key="detail" repeat="item.details" by="code">{item.description}</div>
				<span key="outer">{item.caption}</span>
			</div>
		</body></kui>`
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	data := doc.SampleData(func() string { return "picture" })
	out, err := Compile(source, data, nil)
	if err != nil || len(out.Nodes) != 7 || !strings.Contains(out.HTML, "description") || !strings.Contains(out.HTML, "caption") {
		t.Fatal(data, out, err)
	}
}
