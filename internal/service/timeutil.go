package service

import (
	"strings"
	"time"
)

func ParseHHMMUtc(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"15:04", "3:04"} {
		t, err := time.ParseInLocation(layout, s, time.UTC)
		if err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func SecondsFromMidnight(t time.Time) int {
	t = t.UTC()
	h := t.Hour()
	m := t.Minute()
	sec := t.Second()
	return h*3600 + m*60 + sec
}
