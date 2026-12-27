// Copyright (c) 2015-present Brent Farris. MIT License.

// Package gpuid shares the desktop adapter override across graphics backends.
package gpuid

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// ID identifies a model. Two adapters of the same model can share an ID.
type ID struct {
	Vendor, Device uint32
}

func (id ID) String() string {
	return fmt.Sprintf("%04x:%04x", id.Vendor, id.Device)
}

// Requested returns nil for normal backend selection.
func Requested() (*ID, error) {
	switch runtime.GOOS {
	case "windows", "linux", "darwin":
		return parse(os.Getenv("KAIJU_GPU_ID"))
	}
	return nil, nil
}

func parse(value string) (*ID, error) {
	if value == "" {
		return nil, nil
	}
	vendor, device, _ := strings.Cut(value, ":")
	v, errV := strconv.ParseUint(vendor, 16, 32)
	d, errD := strconv.ParseUint(device, 16, 32)
	if errV != nil || errD != nil || len(vendor) > 8 || len(device) > 8 {
		return nil, fmt.Errorf("invalid KAIJU_GPU_ID %q (expected hexadecimal vendor:device)", value)
	}
	return &ID{Vendor: uint32(v), Device: uint32(d)}, nil
}
