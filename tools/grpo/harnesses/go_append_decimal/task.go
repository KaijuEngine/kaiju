package exercise

import (
	"fmt"
)

func AppendID(dst []byte, n int64) []byte { return append(dst, fmt.Sprint(n)...) }
