// Package serial label seriya raqamini yasaydi (REJA.md 6.3):
// PREFIX + yil harfi + oy + kun + 5 xonali tartib raqami + tasodifiy harf.
package serial

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"
)

const (
	FirstYear  = 2024 // 'A'
	LastYear   = 2049 // 'Z' + 1: 2026 = 'D', 2048 = 'Z' (REJA: 2049 dan keyin qoida keyin belgilanadi)
	MaxCounter = 99999
)

// YearCode 2026 = D ... 2048 = Z.
func YearCode(year int) (byte, error) {
	if year < FirstYear || year >= LastYear {
		return 0, fmt.Errorf("yil kodi %d uchun aniqlanmagan (%d–%d oralig'i)", year, FirstYear, LastYear-1)
	}
	return byte('A' + (year - 2023)), nil
}

// MonthCode 1–9 raqam, 10 = A, 11 = B, 12 = C.
func MonthCode(m int) byte {
	if m <= 9 {
		return byte('0' + m)
	}
	return byte('A' + (m - 10))
}

// DayCode 1–9 raqam, 10 = A ... 31 = V.
func DayCode(d int) byte {
	if d <= 9 {
		return byte('0' + d)
	}
	return byte('A' + (d - 10))
}

func randomLetter() byte {
	n, err := rand.Int(rand.Reader, big.NewInt(26))
	if err != nil {
		return 'X'
	}
	return byte('A' + n.Int64())
}

// Build seriyani yig'adi; letter 0 bo'lsa tasodifiy harf tanlanadi.
func Build(prefix string, date time.Time, counter int, letter byte) (string, error) {
	if counter < 1 || counter > MaxCounter {
		return "", fmt.Errorf("kunlik tartib raqami chegarasidan chiqdi (%d)", counter)
	}
	yc, err := YearCode(date.Year())
	if err != nil {
		return "", err
	}
	if letter == 0 {
		letter = randomLetter()
	}
	return fmt.Sprintf("%s%c%c%c%05d%c", prefix, yc, MonthCode(int(date.Month())), DayCode(date.Day()), counter, letter), nil
}
