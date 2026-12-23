package present

import "testing"

func TestProgram(t *testing.T) {
	if _, err := program(); err != nil {
		t.Fatal(err)
	}
}
