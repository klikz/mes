package shift

import (
	"testing"
	"time"
)

func tashkent(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		t.Skip("vaqt zonasi mavjud emas")
	}
	return loc
}

func defaultSchedule(loc *time.Location) []Schedule {
	return []Schedule{{
		EffectiveFrom: time.Date(2000, 1, 1, 0, 0, 0, 0, loc),
		Shifts: []Def{
			{No: 1, StartMin: 8 * 60, EndMin: 20 * 60},
			{No: 2, StartMin: 20 * 60, EndMin: 8 * 60},
		},
	}}
}

func TestCurrentDayAndNightShift(t *testing.T) {
	loc := tashkent(t)
	sch := defaultSchedule(loc)

	cases := []struct {
		at       time.Time
		wantNo   int
		wantDate string
	}{
		{time.Date(2026, 10, 27, 9, 0, 0, 0, loc), 1, "2026-10-27"},
		{time.Date(2026, 10, 27, 20, 0, 0, 0, loc), 2, "2026-10-27"},
		{time.Date(2026, 10, 28, 1, 30, 0, 0, loc), 2, "2026-10-27"}, // yarim tundan keyin: oldingi kun rejasi
		{time.Date(2026, 10, 28, 7, 59, 0, 0, loc), 2, "2026-10-27"},
		{time.Date(2026, 10, 28, 8, 0, 0, 0, loc), 1, "2026-10-28"},
	}
	for _, c := range cases {
		no, date, _, _, ok := Current(c.at, sch, loc)
		if !ok || no != c.wantNo || date.Format("2006-01-02") != c.wantDate {
			t.Errorf("%v: smena=%d sana=%s ok=%v, kutilgan smena=%d sana=%s", c.at, no, date.Format("2006-01-02"), ok, c.wantNo, c.wantDate)
		}
	}
}

func TestCurrentUsesScheduleByEffectiveDate(t *testing.T) {
	loc := tashkent(t)
	sch := defaultSchedule(loc)
	sch = append(sch, Schedule{
		EffectiveFrom: time.Date(2026, 11, 1, 0, 0, 0, 0, loc),
		Shifts: []Def{
			{No: 1, StartMin: 7 * 60, EndMin: 19 * 60},
			{No: 2, StartMin: 19 * 60, EndMin: 7 * 60},
		},
	})
	// 31-oktyabr: eski jadval, 07:30 hali tungi smena
	no, _, _, _, _ := Current(time.Date(2026, 10, 31, 7, 30, 0, 0, loc), sch, loc)
	if no != 2 {
		t.Errorf("eski jadvalda 07:30 da 2-smena kutilgan, olindi %d", no)
	}
	// 1-noyabr: yangi jadval, 07:30 da 1-smena
	no, _, _, _, _ = Current(time.Date(2026, 11, 1, 7, 30, 0, 0, loc), sch, loc)
	if no != 1 {
		t.Errorf("yangi jadvalda 07:30 da 1-smena kutilgan, olindi %d", no)
	}
}

func TestValidate(t *testing.T) {
	ok := []Def{{No: 1, StartMin: 480, EndMin: 1200}, {No: 2, StartMin: 1200, EndMin: 480}}
	if err := Validate(ok); err != nil {
		t.Errorf("to'g'ri jadval rad etildi: %v", err)
	}
	gap := []Def{{No: 1, StartMin: 480, EndMin: 1200}, {No: 2, StartMin: 1260, EndMin: 480}}
	if Validate(gap) == nil {
		t.Error("bo'shliq bor jadval qabul qilindi")
	}
	overlap := []Def{{No: 1, StartMin: 480, EndMin: 1260}, {No: 2, StartMin: 1200, EndMin: 480}}
	if Validate(overlap) == nil {
		t.Error("kesishuvchi jadval qabul qilindi")
	}
	if Validate([]Def{{No: 1, StartMin: 0, EndMin: 0}}) == nil {
		t.Error("bitta smenali jadval qabul qilindi")
	}
	three := []Def{{No: 1, StartMin: 360, EndMin: 840}, {No: 2, StartMin: 840, EndMin: 1320}, {No: 3, StartMin: 1320, EndMin: 360}}
	if err := Validate(three); err != nil {
		t.Errorf("3 smenali to'g'ri jadval rad etildi: %v", err)
	}
}
