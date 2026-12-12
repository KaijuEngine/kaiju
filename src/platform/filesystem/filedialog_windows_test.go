package filesystem

import (
	"testing"
	"unicode/utf16"
	"unsafe"
)

func TestDialogFilter(t *testing.T) {
	if unsafe.Sizeof(openFileNameW{}) != 152 {
		t.Fatal("incorrect OPENFILENAMEW size")
	}
	filter := dialogFilter([]DialogExtension{{"Files 🐉", ".txt"}, {"Image", ".png"}})
	if got := string(utf16.Decode(utf16WithTerminator(filter))); got != "Files 🐉\x00*.txt\x00Image\x00*.png\x00\x00" {
		t.Fatalf("filter %q", got)
	}
	if got := string(utf16.Decode(utf16WithTerminator(dialogFilter(nil)))); got != "All Files\x00*.*\x00\x00" {
		t.Fatalf("default %q", got)
	}
	if err := openSaveFileDialogWindow(".", "bad\x00name", nil, nil, nil, nil); err == nil {
		t.Fatal("accepted embedded NUL")
	}
}
