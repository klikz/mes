//go:build !windows

package labelprint

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Ubuntu (Linux) serverda chop etish CUPS orqali: tayyor TSPL/ZPL "raw" topshiriq sifatida yuboriladi.

// cupsJobTimeout ichida navbatdan chiqmagan topshiriq xato hisoblanadi.
var cupsJobTimeout = 10 * time.Second

var cupsRequestID = regexp.MustCompile(`request id is \S+-(\d+) `)

var errNotLinuxPrint = errors.New("chop etish faqat Ubuntu yoki Windows serverda ishlaydi")

// PrinterReachable printer CUPS'da mavjud, yoqilgan va topshiriq qabul qilayotganini tekshiradi.
// Qurilmaning o'zi javob berishini faqat topshiriq yuborilgandan keyin bilish mumkin.
func PrinterReachable(printerName string) error {
	if runtime.GOOS != "linux" {
		return errNotLinuxPrint
	}
	state, err := runCups("lpstat", "-p", printerName)
	if err != nil {
		return err
	}
	if strings.Contains(state, " disabled since ") {
		return fmt.Errorf("printer CUPS'da to'xtatilgan (yoqish: cupsenable %s)", printerName)
	}
	accept, err := runCups("lpstat", "-a", printerName)
	if err != nil {
		return err
	}
	if strings.Contains(accept, " not accepting requests") {
		return fmt.Errorf("printer topshiriq qabul qilmayapti (yoqish: cupsaccept %s)", printerName)
	}
	return nil
}

// rawPrintWindows nomi umumiy kod uchun saqlangan; Linux'da CUPS'ga raw topshiriq yuboradi.
func rawPrintWindows(printerName, title, _ string, payload []byte) (uint32, error) {
	if runtime.GOOS != "linux" {
		return 0, errNotLinuxPrint
	}
	cmd := cupsCommand("lp", "-d", printerName, "-t", title, "-o", "raw")
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cupsOutput(cmd)
	if err != nil {
		return 0, err
	}
	m := cupsRequestID.FindStringSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("lp javobi tushunarsiz: %q", strings.TrimSpace(out))
	}
	id, err := strconv.ParseUint(m[1], 10, 32)
	return uint32(id), err
}

// cupsJobBlock lpstat -l natijasidan bitta topshiriqqa tegishli qismni ajratadi.
func cupsJobBlock(out, job string) (string, bool) {
	var block []string
	for _, line := range strings.Split(out, "\n") {
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		if len(block) > 0 {
			if !indented {
				break
			}
			block = append(block, line)
		} else if strings.HasPrefix(line, job+" ") {
			block = append(block, line)
		}
	}
	return strings.Join(block, "\n"), len(block) > 0
}

// waitCupsJob topshiriq printerga yuborib bo'linishini kutadi. Vaqtida tugamasa yoki bekor
// qilinsa xato qaytaradi (label chop etilgan deb hisoblanmasligi uchun).
func waitCupsJob(printerName string, jobID uint32) error {
	job := fmt.Sprintf("%s-%d", printerName, jobID)
	deadline := time.Now().Add(cupsJobTimeout)
	for {
		queued, err := runCups("lpstat", "-o", printerName)
		if err != nil {
			return fmt.Errorf("navbatni o'qib bo'lmadi: %w", err)
		}
		if _, waiting := cupsJobBlock(queued, job); !waiting {
			break
		}
		if !time.Now().Before(deadline) {
			_, _ = runCups("cancel", job)
			return fmt.Errorf("%w: job #%d navbatda qolib ketdi (printer o'chiq, ulanmagan yoki material yo'q)", errSpoolJobBlocked, jobID)
		}
		time.Sleep(100 * time.Millisecond)
	}

	done, err := runCups("lpstat", "-l", "-W", "completed", "-o", printerName)
	if err != nil {
		return nil // tarixni o'qib bo'lmasa, yuborilgan topshiriqni xato demaymiz
	}
	if block, ok := cupsJobBlock(done, job); ok && (strings.Contains(block, "canceled") || strings.Contains(block, "aborted")) {
		return fmt.Errorf("%w: job #%d CUPS tomonidan bekor qilindi", errSpoolJobBlocked, jobID)
	}
	return nil
}
