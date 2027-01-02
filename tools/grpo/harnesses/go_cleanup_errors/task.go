package exercise

import (
	"io"
)

func CloseAll(cs ...io.Closer) error {
	for i := len(cs) - 1; i >= 0; i-- {
		if cs[i] != nil {
			if e := cs[i].Close(); e != nil {
				return e
			}
		}
	}
	return nil
}
