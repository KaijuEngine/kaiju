// Copyright (c) 2015-present Brent Farris. MIT License.
package gltf

import "fmt"

// Topology returns the renderer list topology after expanding strips, loops
// and fans. Empty selects the engine default triangle list.
func Topology(mode int) (string, error) {
	switch mode {
	case 0:
		return "Points", nil
	case 1, 2, 3:
		return "Lines", nil
	case 4, 5, 6:
		return "", nil
	}
	return "", fmt.Errorf("unsupported glTF primitive mode %d", mode)
}

func ListIndices(mode int, in []uint32) ([]uint32, error) {
	n := len(in)
	if _, err := Topology(mode); err != nil {
		return nil, err
	}
	if n < []int{1, 2, 2, 2, 3, 3, 3}[mode] {
		return nil, fmt.Errorf("too few vertices for glTF primitive mode %d", mode)
	}
	switch mode {
	case 1:
		if n%2 != 0 {
			return nil, fmt.Errorf("line list count %d must be even", n)
		}
	case 2, 3:
		out := make([]uint32, 0, n*2)
		for i := 1; i < n; i++ {
			out = append(out, in[i-1], in[i])
		}
		if mode == 2 {
			out = append(out, in[n-1], in[0])
		}
		return out, nil
	case 4:
		if n%3 != 0 {
			return nil, fmt.Errorf("glTF triangle list count %d must be a multiple of 3", n)
		}
	case 5, 6:
		out := make([]uint32, 0, (n-2)*3)
		for i := 2; i < n; i++ {
			a, b := in[i-2], in[i-1]
			if mode == 6 {
				a = in[0]
			} else if i%2 != 0 {
				a, b = b, a
			}
			out = append(out, a, b, in[i])
		}
		return out, nil
	}
	return in, nil
}
