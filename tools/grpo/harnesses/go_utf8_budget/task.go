package exercise

import ()

func Prefix(s string, n int) string { return s[:min(len(s), max(0, n))] }
