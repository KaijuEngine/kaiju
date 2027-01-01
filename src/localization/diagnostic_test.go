package localization

import (
	"errors"
	"fmt"
	"testing"
)

func TestDiagnosticPreservesCauseAndArguments(t *testing.T) {
	cause := errors.New("missing texture")
	const format = "asset %q: %w"
	args := []any{"Café 50% {input}", cause}
	expected := fmt.Errorf(format, args...).Error()
	err := Errorf(format, args...)
	args[0] = "changed"
	var d *Diagnostic
	if !errors.As(err, &d) || d.Format != format || d.Args[0] == args[0] || err.Error() != expected || errors.Unwrap(err) != cause {
		t.Fatalf("diagnostic changed: %#v", err)
	}
	other := errors.New("invalid shader")
	multi := Errorf("%w / %w", cause, other)
	if !errors.Is(multi, cause) || !errors.Is(multi, other) {
		t.Fatal(multi)
	}
}
