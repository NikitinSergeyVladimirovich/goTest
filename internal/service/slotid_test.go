package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSlotUUID_Deterministic(t *testing.T) {
	ns := uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	room := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	start := time.Date(2024, 6, 10, 9, 0, 0, 0, time.UTC)
	a := SlotUUID(ns, room, start)
	b := SlotUUID(ns, room, start)
	if a != b {
		t.Fatal("not deterministic")
	}
}
