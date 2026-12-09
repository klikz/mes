//go:build !windows

package labelprint

func cancelPrintJobByIDWin32Safe(_ string, _ int) error { return nil }
