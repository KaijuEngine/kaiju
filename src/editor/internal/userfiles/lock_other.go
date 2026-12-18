//go:build !windows

package userfiles

func Lock(string) (func(), error) { return func() {}, nil }
