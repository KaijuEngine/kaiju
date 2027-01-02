package exercise

import (
	"errors"
	"strings"
)

var ErrPair = errors.New("invalid pair")

func SplitPair(s string) (string, string, error) {
	k, v, ok := strings.Cut(s, "=")
	if !ok || k == "" {
		return "", "", ErrPair
	}
	return k, v, nil
}
