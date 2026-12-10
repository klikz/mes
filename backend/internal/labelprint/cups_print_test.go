//go:build linux

package labelprint

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// Haqiqiy CUPS navbati bilan sinov. CUPS_TEST_PRINTER navbati socket://127.0.0.1:CUPS_TEST_PORT ga qarashi kerak.
func TestCupsPrintLive(t *testing.T) {
	name, port := os.Getenv("CUPS_TEST_PRINTER"), os.Getenv("CUPS_TEST_PORT")
	if name == "" || port == "" {
		t.Skip("CUPS_TEST_PRINTER berilmagan")
	}
	job := Job{
		PrinterName: name, Language: PrintLanguageTSPL, Data: map[string]any{"serial": "TEST1"},
		Template: Template{WidthMm: 40, HeightMm: 20, DPI: 203, GapMm: 2, Definition: json.RawMessage(
			`{"elements":[{"type":"text","x":2,"y":2,"w":36,"h":8,"text":"Salom","font_size":4,"font_weight":"bold"}]}`)},
	}

	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		b, _ := io.ReadAll(c)
		c.Close()
		got <- b
	}()
	res, err := Print(job)
	if err != nil {
		t.Fatalf("chop etish: %v", err)
	}
	select {
	case b := <-got:
		t.Logf("job #%d, printer %d bayt oldi: %.40q", res.SpoolJobID, len(b), b)
	case <-time.After(5 * time.Second):
		t.Fatal("printerga ma'lumot kelmadi")
	}

	// printer o'chiq: xato qaytishi va navbat bo'sh qolishi kerak
	ln.Close()
	cupsJobTimeout = 3 * time.Second
	_, err = Print(job)
	if err == nil {
		t.Fatal("o'chiq printer uchun xato kutilgan")
	}
	t.Logf("o'chiq printer: %v", err)
	if q, _ := runCups("lpstat", "-o", name); q != "" {
		t.Errorf("navbatda topshiriq qoldi: %s", q)
	}
}
