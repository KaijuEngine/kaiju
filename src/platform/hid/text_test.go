package hid

import "testing"

func TestCommittedText(t *testing.T) {
	k := NewKeyboard()
	var got string
	native := false
	id := k.AddTextKeyCallback(func(_ int, _ KeyState) { native = k.NativeText() }, func(s string) { got += s })
	k.NativeKeyDown(KeyboardKeyA)
	if !native || k.NativeText() {
		t.Fatal("native scope")
	}
	k.CommitUTF16(0x00f1)
	k.CommitUTF16(0xd83d)
	k.CommitUTF16(0xde00)
	k.CommitKeysym(0xfe53)
	k.CommitKeysym('a')
	k.CommitText("e\u0301\t\n\uf700")
	k.RemoveKeyCallback(id)
	k.CommitText("X")
	if got != "ñ😀ãé" {
		t.Fatal(got)
	}
}
