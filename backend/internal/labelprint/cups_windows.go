//go:build windows

package labelprint

// Windows'da CUPS yo'q; navbat verifySpoolJob orqali tekshiriladi.
func waitCupsJob(_ string, _ uint32) error { return nil }
