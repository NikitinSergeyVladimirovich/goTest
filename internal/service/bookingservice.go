package service

import (
	"context"
	"errors"
	"time"

	"test-backend-NikitinSergeyVladimirovich/internal/store"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// ConferenceClient creates an optional per-booking conference link (external service or mock).
type ConferenceClient interface {
	CreateLink(bookingID uuid.UUID) (string, error)
}

type BookingService struct {
	st          *store.Store
	conference  ConferenceClient
}

func NewBookingService(st *store.Store, conference ConferenceClient) *BookingService {
	return &BookingService{st: st, conference: conference}
}

var (
	ErrSlotNotFound      = errors.New("SLOT_NOT_FOUND")
	ErrSlotPast          = errors.New("SLOT_PAST")
	ErrSlotAlreadyBooked = errors.New("SLOT_ALREADY_BOOKED")
)

func (s *BookingService) Create(ctx context.Context, slotID, userID uuid.UUID, createConference bool) (*store.Booking, error) {
	tx, err := s.st.Pool().Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	sl, err := s.st.LockSlot(ctx, tx, slotID)
	if err != nil {
		return nil, err
	}
	if sl == nil {
		return nil, ErrSlotNotFound
	}
	now := time.Now().UTC()
	if sl.StartTime.Before(now) {
		return nil, ErrSlotPast
	}
	n, err := s.st.CountActiveBookingsForSlot(ctx, tx, slotID)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, ErrSlotAlreadyBooked
	}

	bid := uuid.New()
	b := store.Booking{
		ID:        bid,
		SlotID:    slotID,
		UserID:    userID,
		Status:    "active",
		CreatedAt: now,
	}
	if err := s.st.CreateBooking(ctx, tx, b); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrSlotAlreadyBooked
		}
		return nil, err
	}

	if createConference {
		link, err := s.conference.CreateLink(bid)
		if err != nil {
			return nil, err
		}
		if err := s.st.UpdateBookingConferenceLink(ctx, tx, bid, link); err != nil {
			return nil, err
		}
		b.ConferenceLink = &link
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &b, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
