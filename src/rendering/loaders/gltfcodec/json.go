// Copyright (c) 2015-present Brent Farris. MIT License.
package gltfcodec

import (
	"encoding/json"
	"math"
)

// valueInt accepts nonnegative JSON indices and lengths in Kaiju's signed
// 32-bit glTF range, whether decoded with UseNumber or supplied by a codec.
func valueInt(v any) int {
	var n int64
	switch x := v.(type) {
	case json.Number:
		i, err := x.Int64()
		if err != nil {
			f, err := x.Float64()
			if err != nil {
				return -1
			}
			return valueInt(f)
		}
		n = i
	case float64:
		n = int64(x)
		if float64(n) != x {
			return -1
		}
	case int:
		n = int64(x)
	default:
		return -1
	}
	if n < 0 || n > math.MaxInt32 {
		return -1
	}
	return int(n)
}

func atObject(array []any, index int) map[string]any {
	if index < 0 || index >= len(array) {
		return nil
	}
	obj, _ := array[index].(map[string]any)
	return obj
}
