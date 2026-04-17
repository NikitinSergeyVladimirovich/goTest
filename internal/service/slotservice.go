package service

import (
	"context"
	"time"

	"test-backend-NikitinSergeyVladimirovich/internal/domain"
	"test-backend-NikitinSergeyVladimirovich/internal/store"

	"github.com/google/uuid"
)

type SlotService struct {
	st        *store.Store
	namespace uuid.UUID
}

func NewSlotService(st *store.Store, namespaceUUID string) (*SlotService, error) {
	ns, err := uuid.Parse(namespaceUUID)
	if err != nil {
		return nil, err
	}
	return &SlotService{st: st, namespace: ns}, nil
}

// ListAvailableForRoomAndDate materializes slots for the UTC day and returns available ones.
func (s *SlotService) ListAvailableForRoomAndDate(ctx context.Context, room *store.Room, dayUTC, nowUTC time.Time) ([]store.Slot, error) {
	sch, err := s.st.GetScheduleByRoom(ctx, room.ID)
	if err != nil {
		return nil, err
	}
	if sch == nil {
		return nil, nil
	}

	startSec := SecondsFromMidnight(sch.StartTime)
	endSec := SecondsFromMidnight(sch.EndTime)
	windows := domain.WindowsForDay(dayUTC, sch.DaysOfWeek, startSec, endSec)
	for _, w := range windows {
		id := SlotUUID(s.namespace, room.ID, w[0])
		sl := store.Slot{ID: id, RoomID: room.ID, StartTime: w[0], EndTime: w[1]}
		if err := s.st.UpsertSlot(ctx, sl); err != nil {
			return nil, err
		}
	}

	y, m, d := dayUTC.Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)

	return s.st.ListAvailableSlotsForRoomDay(ctx, room.ID, dayStart, dayEnd, nowUTC)
}
