package windowing

// TextEdit describes a committed edit from a system keyboard. Text is
// delivered as Unicode strings, independent of the physical key layout.
type TextEdit uint8

const (
	TextInsert TextEdit = iota
	TextBackspace
	TextDone
	TextDismiss
)

// TextInputTarget receives edits on the window thread. Use a pointer as the
// target so ending an old field's session cannot dismiss a newer field.
type TextInputTarget interface {
	ApplyTextEdit(action TextEdit, text string)
}
