//go:build !windows

package httpapi

func diskFree(_ string) (free, total uint64, ok bool) { return 0, 0, false }
