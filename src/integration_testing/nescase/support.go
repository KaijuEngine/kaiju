package nescase

import "fmt"

type UnsupportedError struct{ Reason string }

func (e *UnsupportedError) Error() string { return fmt.Sprintf("BLOCKED: %s", e.Reason) }
func NativeSupport(c Case) error {
	for _, a := range c.Actions {
		switch a.Op {
		case "hover", "down", "up", "click", "focus", "blur", "set-checked", "assert-checked", "set-value", "dialog-open", "dialog-close", "class-add", "class-remove", "scroll", "resize", "key", "seek":
		default:
			return &UnsupportedError{Reason: "native action adapter not implemented: " + a.Op}
		}
	}
	return nil
}
