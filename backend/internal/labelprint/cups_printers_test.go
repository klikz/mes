//go:build !windows

package labelprint

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeCups PATH'ga soxta lpstat/lpoptions qo'yadi.
func fakeCups(t *testing.T, lpstat, lpoptions string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"lpstat": lpstat, "lpoptions": lpoptions} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestListCupsPrinters(t *testing.T) {
	fakeCups(t, `if [ "$1" = "-d" ]; then
echo "system default destination: Gainscha_GS3405T"
else
echo "device for Gainscha_GS3405T: socket://192.168.1.50:9100"
echo "device for Zebra-ZD420: usb://Zebra/ZD420?serial=1"
fi`, "")
	got, err := listCupsPrinters()
	if err != nil {
		t.Fatal(err)
	}
	want := []LocalPrinter{{Name: "Gainscha_GS3405T", IsDefault: true}, {Name: "Zebra-ZD420"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListCupsPrintersEmptyAndError(t *testing.T) {
	fakeCups(t, `echo "lpstat: No destinations added." >&2; exit 1`, "")
	got, err := listCupsPrinters()
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("bo'sh ro'yxat kutilgan: %+v, %v", got, err)
	}
	fakeCups(t, `echo "lpstat: Scheduler is not running." >&2; exit 1`, "")
	if _, err := listCupsPrinters(); err == nil {
		t.Fatal("xato kutilgan")
	}
}

func TestDetectCupsLanguage(t *testing.T) {
	for model, want := range map[string]string{
		"Zebra ZPL Label Printer": PrintLanguageZPL,
		"TSC TE200":               PrintLanguageTSPL,
		"Local Raw Printer":       PrintLanguageGDI,
	} {
		fakeCups(t, "", `echo "copies=1 printer-make-and-model='`+model+`' printer-state=3"`)
		lang, driver, _ := detectCupsLanguage("label1")
		if lang != want || driver != model {
			t.Errorf("%s: til=%s drayver=%q", model, lang, driver)
		}
	}
}
