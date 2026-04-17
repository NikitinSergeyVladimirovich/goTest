package domain

import (
	"testing"
	"time"
)

func TestWeekdayAPI(t *testing.T) {
	// 2024-06-10 is Monday
	d := time.Date(2024, 6, 10, 12, 0, 0, 0, time.UTC)
	if got := WeekdayAPI(d); got != 1 {
		t.Fatalf("Monday: got %d want 1", got)
	}
	// Sunday
	sun := time.Date(2024, 6, 16, 0, 0, 0, 0, time.UTC)
	if got := WeekdayAPI(sun); got != 7 {
		t.Fatalf("Sunday: got %d want 7", got)
	}
}

func TestWindowsForDay_30Min(t *testing.T) {
	day := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC) // Monday
	days := []int{1}
	// 09:00 - 10:30 => slots 09:00-09:30, 09:30-10:00, 10:00-10:30 (3 slots)
	startSec := 9 * 3600
	endSec := 10*3600 + 30*60
	w := WindowsForDay(day, days, startSec, endSec)
	if len(w) != 3 {
		t.Fatalf("len=%d want 3", len(w))
	}
	if !w[0][0].Equal(time.Date(2024, 6, 10, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("first start: %v", w[0][0])
	}
}

func TestWindowsForDay_WrongWeekday(t *testing.T) {
	day := time.Date(2024, 6, 11, 0, 0, 0, 0, time.UTC) // Tuesday
	w := WindowsForDay(day, []int{1}, 0, 3600)
	if len(w) != 0 {
		t.Fatalf("expected empty, got %d windows", len(w))
	}
}
