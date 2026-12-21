//go:build !windows || !amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package dxil

// Other targets don't ship Direct3D bytecode.
func Lookup([]byte) []byte     { return nil }
func LookupName(string) []byte { return nil }
