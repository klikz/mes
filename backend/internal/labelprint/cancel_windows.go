//go:build windows

package labelprint

func cancelPrintJobByIDWin32Safe(printerName string, jobID int) error {
	return cancelPrintJobByIDWin32(printerName, jobID)
}
