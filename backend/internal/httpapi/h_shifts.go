package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"mes/internal/shift"
)

type shiftDTO struct {
	No    int    `json:"shift_no"`
	Name  string `json:"name"`
	Start string `json:"start"`
	End   string `json:"end"`
}

type scheduleDTO struct {
	EffectiveFrom string     `json:"effective_from"`
	Status        string     `json:"status"` // past | current | upcoming
	Shifts        []shiftDTO `json:"shifts"`
}

// loadSchedules jadvallarni effective_from bo'yicha o'sish tartibida yuklaydi.
func (s *Server) loadSchedules(ctx context.Context, q shift.Queryer) ([]shift.Schedule, error) {
	return shift.Load(ctx, q, s.Loc)
}

func (s *Server) today() time.Time {
	n := time.Now().In(s.Loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, s.Loc)
}

func shiftName(d shift.Def) string {
	if d.Name != "" {
		return d.Name
	}
	return itoa(int64(d.No)) + "-smena"
}

func (s *Server) currentShiftInfo(schedules []shift.Schedule) gin.H {
	no, planDate, start, end, ok := shift.Current(time.Now(), schedules, s.Loc)
	if !ok {
		return nil
	}
	name := itoa(int64(no)) + "-smena"
	if set, found := shift.ScheduleFor(planDate, schedules, s.Loc); found {
		for _, d := range set.Shifts {
			if d.No == no {
				name = shiftName(d)
			}
		}
	}
	return gin.H{"shift_no": no, "name": name, "plan_date": planDate.Format("2006-01-02"), "start": start, "end": end}
}

func (s *Server) shiftsGet(c *gin.Context) {
	schedules, err := s.loadSchedules(c.Request.Context(), s.DB)
	if err != nil {
		s.internal(c, err)
		return
	}
	today := s.today()
	currentEF := time.Time{}
	if set, ok := shift.ScheduleFor(today, schedules, s.Loc); ok {
		currentEF = set.EffectiveFrom
	}
	out := make([]scheduleDTO, 0, len(schedules))
	for _, sc := range schedules {
		status := "past"
		switch {
		case sc.EffectiveFrom.After(today):
			status = "upcoming"
		case sc.EffectiveFrom.Equal(currentEF):
			status = "current"
		}
		dto := scheduleDTO{EffectiveFrom: sc.EffectiveFrom.Format("2006-01-02"), Status: status}
		for _, d := range sc.Shifts {
			dto.Shifts = append(dto.Shifts, shiftDTO{No: d.No, Name: shiftName(d), Start: d.Start, End: d.End})
		}
		out = append(out, dto)
	}
	c.JSON(http.StatusOK, gin.H{"schedules": out, "current": s.currentShiftInfo(schedules), "today": today.Format("2006-01-02")})
}

func (s *Server) shiftCurrent(c *gin.Context) {
	schedules, err := s.loadSchedules(c.Request.Context(), s.DB)
	if err != nil {
		s.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"current": s.currentShiftInfo(schedules)})
}

type scheduleReq struct {
	EffectiveFrom string     `json:"effective_from"`
	Shifts        []shiftDTO `json:"shifts"`
}

func (s *Server) shiftScheduleSave(c *gin.Context) {
	var req scheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "So'rov noto'g'ri")
		return
	}
	ef, err := time.ParseInLocation("2006-01-02", req.EffectiveFrom, s.Loc)
	if err != nil {
		badRequest(c, "Kuchga kirish sanasi noto'g'ri")
		return
	}
	tomorrow := s.today().AddDate(0, 0, 1)
	if ef.Before(tomorrow) {
		badRequest(c, "Yangi jadval kamida ertangi kundan kuchga kirishi mumkin")
		return
	}
	defs := make([]shift.Def, 0, len(req.Shifts))
	for _, sh := range req.Shifts {
		st, err1 := shift.ParseClock(sh.Start)
		en, err2 := shift.ParseClock(sh.End)
		if err1 != nil || err2 != nil {
			badRequest(c, "Smena vaqti noto'g'ri (SS:DD)")
			return
		}
		defs = append(defs, shift.Def{No: sh.No, Name: trim(sh.Name), StartMin: st, EndMin: en, Start: shift.FormatClock(st), End: shift.FormatClock(en)})
	}
	if err := shift.Validate(defs); err != nil {
		badRequest(c, err.Error())
		return
	}

	ctx := c.Request.Context()
	caller := cur(c)
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM shift_schedules WHERE effective_from = $1`, ef.Format("2006-01-02")); err != nil {
			return err
		}
		for _, d := range defs {
			if _, err := tx.Exec(ctx,
				`INSERT INTO shift_schedules (effective_from, shift_no, start_time, end_time, name, created_by)
				 VALUES ($1, $2, $3::time, $4::time, $5, $6)`,
				ef.Format("2006-01-02"), d.No, d.Start, d.End, d.Name, caller.ID); err != nil {
				return err
			}
		}
		s.audit(ctx, tx, caller.ID, "shift.schedule.save", "shift_schedule", ef.Format("2006-01-02"), nil, req)
		return nil
	})
	if err != nil {
		s.internal(c, err)
		return
	}
	s.shiftsGet(c)
}

func (s *Server) shiftScheduleDelete(c *gin.Context) {
	ef, err := time.ParseInLocation("2006-01-02", c.Param("date"), s.Loc)
	if err != nil {
		badRequest(c, "Sana noto'g'ri")
		return
	}
	if !ef.After(s.today()) {
		badRequest(c, "Faqat hali kuchga kirmagan jadvalni bekor qilish mumkin")
		return
	}
	ctx := c.Request.Context()
	tag, err := s.DB.Exec(ctx, `DELETE FROM shift_schedules WHERE effective_from = $1`, ef.Format("2006-01-02"))
	if err != nil {
		s.internal(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(c, http.StatusNotFound, "Jadval topilmadi")
		return
	}
	s.audit(ctx, s.DB, cur(c).ID, "shift.schedule.delete", "shift_schedule", ef.Format("2006-01-02"), nil, nil)
	s.shiftsGet(c)
}
