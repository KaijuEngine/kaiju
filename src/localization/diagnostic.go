package localization

import (
	"errors"
	"fmt"
	"slices"
)

// Diagnostic keeps the source format and values available for localization
// at the UI boundary. Error always returns the original tool/log message.
type Diagnostic struct {
	Format string `json:"-"`
	Args   []any  `json:"-"`
	err    error
}

// Errorf is like fmt.Errorf, but retains the unformatted arguments so the
// editor can translate a diagnostic without parsing paths or user text.
// The caller's format is trusted source code, never a translation.
func Errorf(format string, args ...any) error {
	return &Diagnostic{Format: format, Args: slices.Clone(args), err: fmt.Errorf(format, args...)}
}

func (d *Diagnostic) Error() string { return d.err.Error() }

func (d *Diagnostic) Unwrap() error {
	if _, ok := d.err.(interface{ Unwrap() []error }); ok {
		// Keep the full tree traversable for formats with multiple %w verbs.
		return d.err
	}
	return errors.Unwrap(d.err)
}
