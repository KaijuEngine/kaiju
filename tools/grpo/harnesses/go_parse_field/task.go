package exercise

import (
	"fmt"
	"strconv"
)

type FieldError struct {
	Name  string
	Cause error
}

func (e *FieldError) Error() string { return e.Name + ": " + e.Cause.Error() }
func ParseField(k, s string) (int64, error) {
	v, e := strconv.ParseInt(s, 10, 64)
	if e != nil {
		return 0, fmt.Errorf("%s: %v", k, e)
	}
	return v, nil
}
