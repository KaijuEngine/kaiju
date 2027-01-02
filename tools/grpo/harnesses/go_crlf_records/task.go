package exercise

import (
	"bufio"
	"io"
)

func Records(r io.Reader) ([]string, error) {
	s := bufio.NewScanner(r)
	var a []string
	for s.Scan() {
		a = append(a, s.Text())
	}
	return a, s.Err()
}
