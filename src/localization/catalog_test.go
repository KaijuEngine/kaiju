package localization

import (
	"html/template"
	"strings"
	"testing"
	"testing/fstest"
)

func sampleFS() fstest.MapFS {
	return fstest.MapFS{
		"config": {Data: []byte(`{"version":1,"default":"en","defaults":{"pt":"pt-BR"},"languages":[{"tag":"en","name":"English","file":"en"},{"tag":"pt-BR","name":"Português","file":"pt"},{"tag":"pt-PT","name":"Português PT","file":"ptPT"},{"tag":"pl","name":"Polski","file":"pl"}]}`)},
		"en":     {Data: []byte(`{"version":1,"locale":"en","messages":{"save":"Save","open":"{user} opened {name}","objects":{"one":"one","other":"{count} things"},"only":"English"}}`)},
		"pt":     {Data: []byte(`{"version":1,"locale":"pt-BR","messages":{"save":"Salvar","open":"{name}: {user}"}}`)},
		"ptPT":   {Data: []byte(`{"version":1,"locale":"pt-PT","messages":{"save":"Guardar"}}`)},
		"pl":     {Data: []byte(`{"version":1,"locale":"pl","messages":{"objects":{"few":"{count} rzeczy","other":"inne"}}}`)},
	}
}
func TestFormatLabel(t *testing.T) {
	var m *Messages
	args := Args{"name": "{user} 50%", "user": "Léa"}
	for _, standalone := range []*Messages{m, new(Messages)} {
		if got := standalone.FormatLabel("open", "{{{user}}} opened {name}", args); got != "{Léa} opened {user} 50%" {
			t.Fatal(got)
		}
	}
	m, err := Load(sampleFS(), "config")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetLocale("pt"); err != nil {
		t.Fatal(err)
	}
	if got := m.FormatLabel("open", "{user} opened {name}", args); got != "{user} 50%: Léa" {
		t.Fatal(got)
	}
}
func TestCatalog(t *testing.T) {
	a, err := Load(sampleFS(), "config")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Load(sampleFS(), "config")
	events := 0
	a.Changed.Add(func() { events++ })
	if a.SetLocale("pt-PT") != nil || a.SetLocale("pt-PT") != nil || a.SetLocale("?") == nil || events != 1 {
		t.Fatal(events)
	}
	if a.Text("save") != "Guardar" || a.Format("open", Args{"user": "A", "name": "B"}) != "B: A" || a.Text("only") != "English" || b.Text("save") != "Save" {
		t.Fatal("fallback or isolation")
	}
	for n, want := range []string{"0 things", "one", "2 things"} {
		if v := a.Plural("objects", n, nil); v != want {
			t.Fatal(v)
		}
	}
	a.SetLocale("pl")
	if a.Plural("objects", 2, nil) != "2 rzeczy" {
		t.Fatal("plural")
	}
	a.SetLocale("ja")
	if a.Text("save") != "Save" || a.Text("missing") != "[missing]" {
		t.Fatal("default")
	}
}
func TestPartialCatalog(t *testing.T) {
	m, err := Load(sampleFS(), "config")
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`"save":"one","save":"two"`, `"save":"bad","open":"{user}"`, `"only":" "`, `"objects":{"one":"x"}`, `"save":"{"`, `"unknown":"?"`} {
		if err := m.Override("en", []byte(`{"version":1,"locale":"en","messages":{`+body+`}}`)); err == nil || m.Text("save") != "Save" {
			t.Fatal(body)
		}
	}
	if err := m.Override("en", []byte(`{"version":1,"locale":"en","messages":{"save":"<script>"}}`)); err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	tmpl := template.Must(template.New("test").Funcs(m.TemplateFuncs()).Parse(`<p title="{{t "save"}}">{{tp "objects" 2}}</p>`))
	if err := tmpl.Execute(&buf, nil); err != nil || buf.String() != `<p title="&lt;script&gt;">2 things</p>` {
		t.Fatal(buf.String(), err)
	}
}

func TestRegistrationAndScriptFallback(t *testing.T) {
	files := sampleFS()
	files["config"].Data = []byte(`{"version":1,"default":"en","languages":[{"tag":"en","name":"English","file":"en"},{"tag":"sr-Latn","name":"Srpski","file":"sr"}]}`)
	files["sr"] = &fstest.MapFile{Data: []byte(`{"version":1,"locale":"sr-Latn","messages":{"save":"Sačuvaj","open":"{{{user}}} {name}"}}`)}
	m, err := Load(files, "config")
	if err != nil {
		t.Fatal(err)
	}
	if err = m.SetLocale("sr-Latn-RS"); err != nil || m.Text("save") != "Sačuvaj" || m.Format("open", Args{"name": "X", "user": "A"}) != "{A} X" {
		t.Fatal("script selection or brace escaping", err)
	}
	if err = m.SetLocale("sr-Cyrl-RS"); err != nil || m.Text("save") != "Save" {
		t.Fatal("unexpected fallback across scripts", err)
	}
}

func TestRejectedCatalogs(t *testing.T) {
	for _, body := range []string{`"save":12`, `"save":"{broken"`, `"objects":{"invalid":"?","other":"?"}`, `"save":"A","save":"B"`, `"save":`} {
		files := sampleFS()
		files["en"].Data = []byte(`{"version":1,"locale":"en","messages":{` + body + `}}`)
		if _, err := Load(files, "config"); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
	files := sampleFS()
	files["config"].Data = []byte(strings.Replace(string(files["config"].Data), `"pt":"pt-BR"`, `"pt":"pt-BR","pt-BR":"pt"`, 1))
	if _, err := Load(files, "config"); err == nil {
		t.Fatal("accepted cyclic defaults")
	}
}
