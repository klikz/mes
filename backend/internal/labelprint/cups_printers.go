package labelprint

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Ubuntu (Linux) serverda printerlar CUPS'dan olinadi.

// runCups CUPS buyrug'ini ingliz tilida (LC_ALL=C) ishga tushiradi, chunki natija matni tahlil qilinadi.
func runCups(name string, args ...string) (string, error) {
	return cupsOutput(cupsCommand(name, args...))
}

func cupsCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANGUAGE=C")
	return cmd
}

func cupsOutput(cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if msg := strings.TrimSpace(string(exit.Stderr)); msg != "" {
			err = errors.New(msg)
		}
	}
	return string(out), err
}

// listCupsPrinters tizimga o'rnatilgan (CUPS'ga qo'shilgan) printerlarni qaytaradi.
func listCupsPrinters() ([]LocalPrinter, error) {
	out, err := runCups("lpstat", "-v")
	if err != nil {
		// printer qo'shilmagan bo'lsa lpstat xato kodi bilan chiqadi: bu bo'sh ro'yxat
		if strings.Contains(err.Error(), "No destinations added") {
			return []LocalPrinter{}, nil
		}
		return nil, fmt.Errorf("CUPS'dan printerlar ro'yxatini olishda xatolik: %w", err)
	}

	// standart printer belgilanmagan yoki aniqlab bo'lmasa, bo'sh qoladi
	def := ""
	if d, err := runCups("lpstat", "-d"); err == nil {
		if _, name, ok := strings.Cut(d, "system default destination:"); ok {
			def = strings.TrimSpace(name)
		}
	}

	printers := []LocalPrinter{}
	for _, line := range strings.Split(out, "\n") {
		// "device for NOMI: usb://..."
		rest, ok := strings.CutPrefix(line, "device for ")
		if !ok {
			continue
		}
		name, _, ok := strings.Cut(rest, ": ")
		if !ok {
			continue
		}
		printers = append(printers, LocalPrinter{Name: name, IsDefault: name == def})
	}
	return printers, nil
}

// cupsPrinterModel printer drayveri (model) nomini qaytaradi; aniqlab bo'lmasa bo'sh.
func cupsPrinterModel(printerName string) string {
	out, err := runCups("lpoptions", "-p", printerName)
	if err != nil {
		return ""
	}
	_, rest, ok := strings.Cut(out, "printer-make-and-model=")
	if !ok {
		return ""
	}
	if quoted, ok := strings.CutPrefix(rest, "'"); ok {
		model, _, _ := strings.Cut(quoted, "'")
		return model
	}
	model, _, _ := strings.Cut(rest, " ")
	return strings.TrimSpace(model)
}

// detectCupsLanguage model va printer nomi bo'yicha chop etish tilini aniqlaydi.
func detectCupsLanguage(printerName string) (language, driverName, reason string) {
	driverName = cupsPrinterModel(printerName)
	blob := strings.ToLower(driverName + " | " + printerName)
	if keyword, ok := matchGprinterOrXPrinter(strings.ToLower(driverName), strings.ToLower(printerName)); ok {
		return PrintLanguageTSPL, driverName, "Gprinter/XPrinter: " + keyword
	}
	if keyword, ok := matchDriverKeyword(blob, []string{"zpl", "zebra", "zdesigner"}); ok {
		return PrintLanguageZPL, driverName, "Zebra drayveri: " + keyword
	}
	if keyword, ok := matchDriverKeyword(blob, []string{"tspl", "tsc", "godex", "argox"}); ok {
		return PrintLanguageTSPL, driverName, "TSPL drayveri: " + keyword
	}
	return PrintLanguageGDI, driverName, "drayver: " + defaultText(driverName, "noma'lum") + " — GDI"
}
