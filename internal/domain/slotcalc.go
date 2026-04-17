package domain

import (
	"time"
)

// WeekdayAPI returns 1=Mon .. 7=Sun for a UTC instant.
func WeekdayAPI(t time.Time) int {
	t = t.UTC()
	w := int(t.Weekday()) // Sunday=0
	if w == 0 {
		return 7
	}
	return w
}

// WindowsForDay generates 30-minute slot windows for a UTC calendar day from schedule.
// daysOfWeek: 1..7. startSec/endSec are seconds from midnight UTC wall clock.
func WindowsForDay(dayUTC time.Time, daysOfWeek []int, startSec, endSec int) [][2]time.Time {
	if len(daysOfWeek) == 0 || endSec <= startSec {
		return nil
	}
	dayUTC = dayUTC.UTC()
	if !containsInt(daysOfWeek, WeekdayAPI(dayUTC)) {
		return nil
	}
	y, m, d := dayUTC.Date()
	loc := time.UTC
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	dayEnd := dayStart.Add(time.Duration(endSec) * time.Second)

	var out [][2]time.Time
	cursor := dayStart.Add(time.Duration(startSec) * time.Second)
	step := 30 * time.Minute
	for {
		t1 := cursor.Add(step)
		if t1.After(dayEnd) {
			break
		}
		out = append(out, [2]time.Time{cursor, t1})
		cursor = cursor.Add(step)
	}
	return out
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
