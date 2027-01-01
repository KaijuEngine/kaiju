package status_bar

import (
	"kaijuengine.com/localization"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_logging"
)

func TestLogTracesFollowFilteredRows(t *testing.T) {
	rows := logRows([]editor_logging.Message{
		{Category: "info", Message: "ready"},
		{Category: "error", Message: "fail", Trace: "one"},
		{Category: "error", Message: "fail", Trace: "one"},
		{Category: "error", Message: "fail", Trace: "two"},
	}, true, nil)
	got := filterLogRows(rows, "fail")
	if len(got) != 2 || got[0].trace != "one" || got[1].trace != "two" {
		t.Fatal(got)
	}
}

func TestFilteredLogRetentionAndCollapse(t *testing.T) {
	b := StatusBar{entries: map[string][]editor_logging.Message{}}
	b.record("error", editor_logging.Message{Category: "error", Message: "missing"})
	msg := editor_logging.Message{Category: "debug", Message: "working", Data: map[string]string{"id": "a"}}
	for range maxLogEntries + 10 {
		b.record(logCategory(msg.Category), msg)
	}
	msg.Data = map[string]string{"id": "b"}
	b.record("info", msg)
	if len(b.entries["error"]) != 1 || len(b.entries["info"]) != maxLogEntries || len(b.entries[""]) != maxLogEntries {
		t.Fatal("severity buffers did not retain the expected messages")
	}
	if rows := logRows(b.entries[""], true, nil); len(rows) != 2 || !strings.HasPrefix(rows[0].text, "×99 ") || !strings.Contains(rows[1].text, "id=b") {
		t.Fatal(rows)
	}
	if len(logRows(b.entries["info"], false, nil)) != maxLogEntries {
		t.Fatal("uncollapsed messages lost")
	}
}

func TestLogCaptionsPreserveDiagnostics(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	const title = "project build failed"
	const reason = "unknown platform"
	const path = "Café/{build} 50%"
	original := editor_logging.Message{Message: title, Category: "error", Trace: "callsite", Data: map[string]string{"error": reason, "path": path}}
	entries := []editor_logging.Message{original, original}
	for _, lang := range m.Languages() {
		if err := m.SetLocale(lang.Tag); err != nil {
			t.Fatal(err)
		}
		if lang.Tag != "en" && logCaption(m, "skipping content thumbnail") == "skipping content thumbnail" {
			t.Fatalf("untranslated debug status in %s", lang.Tag)
		}
		rows := logRows(entries, true, m)
		if len(rows) != 1 || rows[0].trace != "callsite" || !strings.Contains(rows[0].text, path) || !strings.Contains(rows[0].text, logCaption(m, title)) || !strings.Contains(rows[0].text, logCaption(m, reason)) {
			t.Fatalf("%s: %+v", lang.Tag, rows)
		}
		if lang.Tag != "en" && (strings.Contains(rows[0].text, title) || strings.Contains(rows[0].text, reason) || strings.Contains(rows[0].text, "[editor.")) {
			t.Fatalf("untranslated %s: %v", lang.Tag, rows)
		}
		if entries[0].Message != title || entries[0].Data["error"] != reason {
			t.Fatal("localized log mutated source")
		}
	}
}
