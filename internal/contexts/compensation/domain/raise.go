package domain

import (
	"strings"
	"time"
)

type RaiseCalendar struct {
	Start, End, Effective time.Time
}

// A fiscal year contains twelve complete calendar months.
func NewRaiseCalendar(from, through, effective string) (RaiseCalendar, error) {
	start, e1 := time.Parse(time.DateOnly, from)
	end, e2 := time.Parse(time.DateOnly, through)
	day, e3 := time.Parse(time.DateOnly, effective)
	if e1 != nil || e2 != nil || e3 != nil || start.Day() != 1 || !start.AddDate(1, 0, -1).Equal(end) {
		return RaiseCalendar{}, Invalid("fiscalFrom", "请填写十二个完整月的财年和调薪生效日")
	}
	return RaiseCalendar{start, end, day}, nil
}

// Cost rounds the part of the first month once per pool. All amounts are cents.
func (c RaiseCalendar) Cost(monthly int64) (fiscal, annual int64, err error) {
	if monthly <= 0 || monthly > 100_000_000_000_000 {
		return 0, 0, Invalid("monthlyCents", "月增资须为有效正数")
	}
	annual = monthly * 12
	if !c.Effective.After(c.Start) {
		return annual, annual, nil
	}
	if c.Effective.After(c.End) {
		return 0, annual, nil
	}
	day := c.Effective
	next := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	days := int64(next.AddDate(0, 0, -1).Day())
	left := days - int64(day.Day()) + 1
	whole := int64((c.End.Year()-day.Year())*12 + int(c.End.Month()-day.Month()))
	return monthly*whole + (monthly*left+days/2)/days, annual, nil
}

func ValidRaiseText(v string, limit int) bool {
	return strings.TrimSpace(v) != "" && strings.TrimSpace(v) == v && len([]rune(v)) <= limit
}
