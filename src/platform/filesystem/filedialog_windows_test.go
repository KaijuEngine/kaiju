package filesystem

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestDialogFilter(t *testing.T) {
	o := DialogOptions{Extensions: []DialogExtension{{"Files 🐉", ".txt"}, {"Image", ".png"}}}
	filters, err := windowsFilters(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(filters) != 3 || windows.UTF16PtrToString(filters[0].pattern) != "*.txt;*.png" ||
		windows.UTF16PtrToString(filters[1].name) != "Files 🐉" || windows.UTF16PtrToString(filters[2].pattern) != "*.png" {
		t.Fatal("expected combined and named filters")
	}
	unexpected := func() { t.Fatal("unexpected callback on failure") }
	if err := OpenSaveFileDialogWindow(".", "bad\x00name", nil, func(string) { unexpected() }, unexpected, nil); err == nil {
		t.Fatal("accepted embedded NUL")
	}
	if DialogAvailable(DialogOptions{Mode: DialogOpenFileOrFolder}) {
		t.Fatal("Windows requires separate file and folder dialogs")
	}
}
