// Package shift smena jadvalini hisoblaydi (REJA.md 3C): vaqtdan smena raqami va reja sanasini topish.
package shift

import (
	"fmt"
	"sort"
	"time"
)

// Def bitta smenaning kun ichidagi vaqt oralig'i (minutlarda, 0..1439).
type Def struct {
	No       int    `json:"shift_no"`
	Name     string `json:"name"`
	StartMin int    `json:"-"`
	EndMin   int    `json:"-"`
	Start    string `json:"start"`
	End      string `json:"end"`
}

// Schedule kuchga kirish sanasi bilan smenalar to'plami.
type Schedule struct {
	EffectiveFrom time.Time // mahalliy sana (00:00)
	Shifts        []Def
}

// Duration smena davomiyligi.
func (d Def) Duration() time.Duration {
	diff := d.EndMin - d.StartMin
	if diff <= 0 {
		diff += 24 * 60
	}
	return time.Duration(diff) * time.Minute
}

// Window planDate kuniga tegishli smenaning aniq boshlanish va tugash vaqti.
func (d Def) Window(planDate time.Time, loc *time.Location) (time.Time, time.Time) {
	y, m, day := planDate.In(loc).Date()
	start := time.Date(y, m, day, d.StartMin/60, d.StartMin%60, 0, 0, loc)
	return start, start.Add(d.Duration())
}

func ParseClock(s string) (int, error) {
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("vaqt noto'g'ri: %q", s)
	}
	return h*60 + m, nil
}

func FormatClock(min int) string {
	return fmt.Sprintf("%02d:%02d", min/60, min%60)
}

// Validate smenalar to'plamini tekshiradi: kamida 2 ta, hammasi 24 soatdan qisqa,
// kesishmaydi va bir-biriga ulanadi (bittasining tugashi keyingisining boshlanishiga teng).
func Validate(shifts []Def) error {
	if len(shifts) < 2 {
		return fmt.Errorf("kamida 2 ta smena bo'lishi kerak")
	}
	seen := map[int]bool{}
	for _, s := range shifts {
		if s.No < 1 {
			return fmt.Errorf("smena raqami noto'g'ri")
		}
		if seen[s.No] {
			return fmt.Errorf("%d-smena takrorlangan", s.No)
		}
		seen[s.No] = true
		if s.StartMin == s.EndMin {
			return fmt.Errorf("%d-smenaning boshlanishi va tugashi bir xil", s.No)
		}
	}
	sorted := append([]Def(nil), shifts...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartMin < sorted[j].StartMin })
	for i, s := range sorted {
		next := sorted[(i+1)%len(sorted)]
		if s.EndMin != next.StartMin {
			return fmt.Errorf("smenalar ulanishi kerak: %d-smena %s da tugaydi, keyingisi %s da boshlanadi",
				s.No, FormatClock(s.EndMin), FormatClock(next.StartMin))
		}
	}
	return nil
}

// Current vaqtga mos smenani topadi. schedules effective_from bo'yicha o'sish tartibida bo'lishi shart.
// Qaytaradi: smena raqami, reja sanasi (smena boshlangan kun), smena oynasi. Topilmasa ok=false.
func Current(at time.Time, schedules []Schedule, loc *time.Location) (no int, planDate time.Time, start, end time.Time, ok bool) {
	at = at.In(loc)
	today := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, loc)
	for _, offset := range []int{0, -1} {
		day := today.AddDate(0, 0, offset)
		set, found := ScheduleFor(day, schedules, loc)
		if !found {
			continue
		}
		for _, s := range set.Shifts {
			ws, we := s.Window(day, loc)
			if !at.Before(ws) && at.Before(we) {
				return s.No, day, ws, we, true
			}
		}
	}
	return 0, time.Time{}, time.Time{}, time.Time{}, false
}

// ScheduleFor reja sanasi uchun amal qiladigan jadvalni qaytaradi.
func ScheduleFor(day time.Time, schedules []Schedule, loc *time.Location) (Schedule, bool) {
	y, m, d := day.In(loc).Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	var found Schedule
	ok := false
	for _, s := range schedules {
		ef := time.Date(s.EffectiveFrom.Year(), s.EffectiveFrom.Month(), s.EffectiveFrom.Day(), 0, 0, 0, 0, loc)
		if !ef.After(dayStart) {
			found = s
			ok = true
		}
	}
	return found, ok
}
