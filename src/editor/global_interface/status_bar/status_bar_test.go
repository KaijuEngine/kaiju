package status_bar

import (
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_logging"
)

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
	if rows := logRows(b.entries[""], true); len(rows) != 2 || !strings.HasPrefix(rows[0].text, "×99 ") || !strings.Contains(rows[1].text, "id=b") {
		t.Fatal(rows)
	}
	if len(logRows(b.entries["info"], false)) != maxLogEntries {
		t.Fatal("uncollapsed messages lost")
	}
}
