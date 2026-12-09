package serial

import (
	"testing"
	"time"
)

func TestBuildExample(t *testing.T) {
	// REJA.md misoli: AB + 2026 (D) + oktyabr (A) + 27 (R) + 00001 + K
	d := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	got, err := Build("AB", d, 1, 'K')
	if err != nil || got != "ABDAR00001K" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestCodes(t *testing.T) {
	if c, _ := YearCode(2048); c != 'Z' {
		t.Fatal("2048")
	}
	if _, err := YearCode(2049); err == nil {
		t.Fatal("2049 xato bo'lishi kerak")
	}
	if MonthCode(9) != '9' || MonthCode(12) != 'C' || DayCode(9) != '9' || DayCode(31) != 'V' {
		t.Fatal("oy/kun kodlari")
	}
	if _, err := Build("AB", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 100000, 'A'); err == nil {
		t.Fatal("99999 dan oshishi xato")
	}
	s, _ := Build("AB", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 7, 0)
	if len(s) != 2+3+5+1 || s[len(s)-1] < 'A' || s[len(s)-1] > 'Z' {
		t.Fatalf("format: %s", s)
	}
}
