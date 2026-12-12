//go:build !android

package windowing

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
)

// XSETTINGS entries are 4-byte aligned, including string payloads. The
// property belongs to another client, so validate each span before slicing.
func xSettingsScale(data []byte) (float32, string) {
	if len(data) < 12 {
		return 0, ""
	}
	var order binary.ByteOrder
	switch data[0] {
	case 0:
		order = binary.LittleEndian
	case 1:
		order = binary.BigEndian
	default:
		return 0, ""
	}
	count := order.Uint32(data[8:])
	data = data[12:]
	var scale, dpi int32
	for range count {
		if len(data) < 4 {
			return 0, ""
		}
		kind, n := data[0], int(order.Uint16(data[2:]))
		offset := 4 + ((n + 3) &^ 3) + 4 // skip the change serial
		if len(data) < offset+4 {
			return 0, ""
		}
		name := string(data[4 : 4+n])
		data = data[offset:]
		size := 4
		switch kind {
		case 0:
			value := int32(order.Uint32(data))
			switch name {
			case "Gdk/WindowScalingFactor":
				scale = value
			case "Xft/DPI":
				dpi = value
			}
		case 1:
			length := order.Uint32(data)
			if uint64(length) > uint64(len(data)-4) {
				return 0, ""
			}
			size += (int(length) + 3) &^ 3
		case 2:
			size = 8
		default:
			return 0, ""
		}
		if len(data) < size {
			return 0, ""
		}
		data = data[size:]
	}
	if scale > 0 {
		return float32(scale), "Gdk/WindowScalingFactor"
	}
	if dpi > 0 {
		return float32(dpi) / (1024 * 96), "Xft/DPI"
	}
	return 0, ""
}

func xResourceScale(data []byte) float32 {
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(key) == "Xft.dpi" {
			dpi, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
			if err == nil && dpi > 0 && dpi <= math.MaxFloat32 && float32(dpi)/96 > 0 {
				return float32(dpi) / 96
			}
		}
	}
	return 0
}
