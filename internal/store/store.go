package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

type Room struct {
	ID          uuid.UUID
	Name        string
	Description *string
	Capacity    *int32
	CreatedAt   time.Time
}

type Schedule struct {
	ID          uuid.UUID
	RoomID      uuid.UUID
	DaysOfWeek  []int
	StartTime   time.Time // reference wall time (UTC loc), only clock matters
	EndTime     time.Time
}

type Slot struct {
	ID        uuid.UUID
	RoomID    uuid.UUID
	StartTime time.Time
	EndTime   time.Time
}

type Booking struct {
	ID             uuid.UUID
	SlotID         uuid.UUID
	UserID         uuid.UUID
	Status         string
	ConferenceLink *string
	CreatedAt      time.Time
}

type AppUser struct {
	ID        uuid.UUID
	Email     string
	Password  string
	Role      string
	CreatedAt time.Time
}

func (s *Store) ListRooms(ctx context.Context) ([]Room, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, capacity, created_at
		FROM rooms ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Room
	for rows.Next() {
		var r Room
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &r.Capacity, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateRoom(ctx context.Context, name string, description *string, capacity *int32) (Room, error) {
	id := uuid.New()
	now := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO rooms (id, name, description, capacity, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		id, name, description, capacity, now)
	if err != nil {
		return Room{}, err
	}
	return Room{ID: id, Name: name, Description: description, Capacity: capacity, CreatedAt: now}, nil
}

func (s *Store) GetRoom(ctx context.Context, id uuid.UUID) (*Room, error) {
	var r Room
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, description, capacity, created_at FROM rooms WHERE id = $1`, id).
		Scan(&r.ID, &r.Name, &r.Description, &r.Capacity, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) GetScheduleByRoom(ctx context.Context, roomID uuid.UUID) (*Schedule, error) {
	var (
		id           uuid.UUID
		rid          uuid.UUID
		daysJSON     []byte
		stStr, etStr string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, room_id, days_of_week, start_time::text, end_time::text
		FROM schedules WHERE room_id = $1`, roomID).
		Scan(&id, &rid, &daysJSON, &stStr, &etStr)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var days []int
	if err := json.Unmarshal(daysJSON, &days); err != nil {
		return nil, err
	}
	st, err := parseTimeHHMMSS(stStr)
	if err != nil {
		return nil, err
	}
	et, err := parseTimeHHMMSS(etStr)
	if err != nil {
		return nil, err
	}
	return &Schedule{ID: id, RoomID: rid, DaysOfWeek: days, StartTime: st, EndTime: et}, nil
}

func parseTimeHHMMSS(s string) (time.Time, error) {
	s = trimTime(strings.TrimSpace(s))
	for _, layout := range []string{"15:04:05", "3:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("parse time: %q", s)
}

func trimTime(s string) string {
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return s[:i]
	}
	return s
}

func (s *Store) InsertSchedule(ctx context.Context, roomID uuid.UUID, days []int, startSec, endSec int) (Schedule, error) {
	id := uuid.New()
	daysJSON, err := json.Marshal(days)
	if err != nil {
		return Schedule{}, err
	}
	ref := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	st := ref.Add(time.Duration(startSec) * time.Second)
	et := ref.Add(time.Duration(endSec) * time.Second)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO schedules (id, room_id, days_of_week, start_time, end_time)
		VALUES ($1, $2, $3::jsonb, $4::time, $5::time)`,
		id, roomID, daysJSON, st.Format("15:04:05"), et.Format("15:04:05"))
	if err != nil {
		return Schedule{}, err
	}
	return Schedule{
		ID: id, RoomID: roomID, DaysOfWeek: days,
		StartTime: st, EndTime: et,
	}, nil
}

func (s *Store) UpsertSlot(ctx context.Context, slot Slot) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO slots (id, room_id, start_time, end_time)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (room_id, start_time) DO NOTHING`,
		slot.ID, slot.RoomID, slot.StartTime, slot.EndTime)
	return err
}

// ListAvailableSlotsForRoomDay mirrors PHP SlotRepository::findAvailableForRoomDay.
func (s *Store) ListAvailableSlotsForRoomDay(ctx context.Context, roomID uuid.UUID, dayStart, dayEnd, nowUTC time.Time) ([]Slot, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT s.id, s.room_id, s.start_time, s.end_time
		FROM slots s
		LEFT JOIN bookings b ON b.slot_id = s.id AND b.status = 'active'
		WHERE s.room_id = $1
		  AND s.start_time >= $2 AND s.start_time < $3
		  AND s.start_time >= $4
		  AND b.id IS NULL
		ORDER BY s.start_time ASC`,
		roomID, dayStart, dayEnd, nowUTC)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Slot
	for rows.Next() {
		var sl Slot
		if err := rows.Scan(&sl.ID, &sl.RoomID, &sl.StartTime, &sl.EndTime); err != nil {
			return nil, err
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

func (s *Store) GetSlot(ctx context.Context, id uuid.UUID) (*Slot, error) {
	var sl Slot
	err := s.pool.QueryRow(ctx, `SELECT id, room_id, start_time, end_time FROM slots WHERE id = $1`, id).
		Scan(&sl.ID, &sl.RoomID, &sl.StartTime, &sl.EndTime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sl, nil
}

func (s *Store) CountActiveBookingsForSlot(ctx context.Context, tx pgx.Tx, slotID uuid.UUID) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM bookings WHERE slot_id = $1 AND status = 'active'`, slotID).Scan(&n)
	return n, err
}

func (s *Store) CreateBooking(ctx context.Context, tx pgx.Tx, b Booking) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO bookings (id, slot_id, user_id, status, conference_link, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		b.ID, b.SlotID, b.UserID, b.Status, b.ConferenceLink, b.CreatedAt)
	return err
}

func (s *Store) UpdateBookingConferenceLink(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID, link string) error {
	_, err := tx.Exec(ctx, `UPDATE bookings SET conference_link = $2 WHERE id = $1`, bookingID, link)
	return err
}

func (s *Store) LockSlot(ctx context.Context, tx pgx.Tx, slotID uuid.UUID) (*Slot, error) {
	var sl Slot
	err := tx.QueryRow(ctx, `SELECT id, room_id, start_time, end_time FROM slots WHERE id = $1 FOR UPDATE`, slotID).
		Scan(&sl.ID, &sl.RoomID, &sl.StartTime, &sl.EndTime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sl, nil
}

func (s *Store) ListBookingsPaginated(ctx context.Context, page, pageSize int) ([]Booking, error) {
	offset := (page - 1) * pageSize
	rows, err := s.pool.Query(ctx, `
		SELECT id, slot_id, user_id, status, conference_link, created_at
		FROM bookings ORDER BY created_at DESC LIMIT $1 OFFSET $2`,
		pageSize, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBookings(rows)
}

func (s *Store) CountBookings(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM bookings`).Scan(&n)
	return n, err
}

func (s *Store) FindMineFuture(ctx context.Context, userID uuid.UUID, nowUTC time.Time) ([]Booking, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT b.id, b.slot_id, b.user_id, b.status, b.conference_link, b.created_at
		FROM bookings b
		INNER JOIN slots s ON s.id = b.slot_id
		WHERE b.user_id = $1 AND s.start_time >= $2
		ORDER BY s.start_time ASC`, userID, nowUTC)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBookings(rows)
}

func scanBookings(rows pgx.Rows) ([]Booking, error) {
	var out []Booking
	for rows.Next() {
		var b Booking
		if err := rows.Scan(&b.ID, &b.SlotID, &b.UserID, &b.Status, &b.ConferenceLink, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) GetBooking(ctx context.Context, id uuid.UUID) (*Booking, error) {
	var b Booking
	err := s.pool.QueryRow(ctx, `
		SELECT id, slot_id, user_id, status, conference_link, created_at FROM bookings WHERE id = $1`, id).
		Scan(&b.ID, &b.SlotID, &b.UserID, &b.Status, &b.ConferenceLink, &b.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) SetBookingCancelled(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE bookings SET status = 'cancelled' WHERE id = $1`, id)
	return err
}

func (s *Store) FindUserByEmail(ctx context.Context, email string) (*AppUser, error) {
	var u AppUser
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, password, role, created_at FROM app_users WHERE email = $1`, email).
		Scan(&u.ID, &u.Email, &u.Password, &u.Role, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) InsertUser(ctx context.Context, u AppUser) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_users (id, email, password, role, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		u.ID, u.Email, u.Password, u.Role, u.CreatedAt)
	return err
}

func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}
