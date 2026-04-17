package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"test-backend-NikitinSergeyVladimirovich/internal/service"
	"test-backend-NikitinSergeyVladimirovich/internal/store"
)

type BookingDeps struct {
	Store      *store.Store
	BookingSvc *service.BookingService
}

func (d *BookingDeps) create(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "user") {
		return
	}
	uidStr, ok := userID(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
		return
	}
	userID, err := uuid.Parse(uidStr)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
		return
	}
	var body CreateBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid json")
		return
	}
	if body.SlotID == "" {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "slotId required")
		return
	}
	sid, err := uuid.Parse(body.SlotID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "slotId required")
		return
	}

	b, err := d.BookingSvc.Create(r.Context(), sid, userID, body.CreateConferenceLink)
	if err != nil {
		var ce *service.ConferenceUnavailableError
		if errors.As(err, &ce) {
			writeErr(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "conference service unavailable")
			return
		}
		switch {
		case errors.Is(err, service.ErrSlotNotFound):
			writeErr(w, http.StatusNotFound, "SLOT_NOT_FOUND", "slot not found")
		case errors.Is(err, service.ErrSlotPast):
			writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "slot is in the past")
		case errors.Is(err, service.ErrSlotAlreadyBooked):
			writeErr(w, http.StatusConflict, "SLOT_ALREADY_BOOKED", "slot is already booked")
		default:
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				writeErr(w, http.StatusConflict, "SLOT_ALREADY_BOOKED", "slot is already booked")
				return
			}
			writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"booking": serializeBooking(*b)})
}

func (d *BookingDeps) listAll(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "admin") {
		return
	}
	page := 1
	if ps := r.URL.Query().Get("page"); ps != "" {
		if p, err := strconv.Atoi(ps); err == nil && p > 0 {
			page = p
		}
	}
	pageSize := 20
	if ps := r.URL.Query().Get("pageSize"); ps != "" {
		if p, err := strconv.Atoi(ps); err == nil {
			pageSize = p
		}
	}
	if pageSize < 1 || pageSize > 100 {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid pageSize")
		return
	}
	items, err := d.Store.ListBookingsPaginated(r.Context(), page, pageSize)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	total, err := d.Store.CountBookings(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, b := range items {
		out = append(out, serializeBooking(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"bookings": out,
		"pagination": map[string]int{
			"page":       page,
			"pageSize":   pageSize,
			"total":      total,
		},
	})
}

func (d *BookingDeps) my(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "user") {
		return
	}
	uidStr, ok := userID(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
		return
	}
	userID, err := uuid.Parse(uidStr)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
		return
	}
	now := time.Now().UTC()
	items, err := d.Store.FindMineFuture(r.Context(), userID, now)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, b := range items {
		out = append(out, serializeBooking(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookings": out})
}

func (d *BookingDeps) cancel(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "user") {
		return
	}
	uidStr, ok := userID(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
		return
	}
	userUUID, err := uuid.Parse(uidStr)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
		return
	}
	bidStr := chi.URLParam(r, "bookingId")
	bid, err := uuid.Parse(bidStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid booking id")
		return
	}
	b, err := d.Store.GetBooking(r.Context(), bid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	if b == nil {
		writeErr(w, http.StatusNotFound, "BOOKING_NOT_FOUND", "booking not found")
		return
	}
	if b.UserID != userUUID {
		writeErr(w, http.StatusForbidden, "FORBIDDEN", "cannot cancel another user's booking")
		return
	}
	if b.Status == "cancelled" {
		writeJSON(w, http.StatusOK, map[string]any{"booking": serializeBooking(*b)})
		return
	}
	if err := d.Store.SetBookingCancelled(r.Context(), bid); err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	b.Status = "cancelled"
	writeJSON(w, http.StatusOK, map[string]any{"booking": serializeBooking(*b)})
}

func serializeBooking(b store.Booking) map[string]any {
	m := map[string]any{
		"id":        b.ID.String(),
		"slotId":    b.SlotID.String(),
		"userId":    b.UserID.String(),
		"status":    b.Status,
		"createdAt": b.CreatedAt.UTC().Format(time.RFC3339),
	}
	if b.ConferenceLink != nil {
		m["conferenceLink"] = *b.ConferenceLink
	} else {
		m["conferenceLink"] = nil
	}
	return m
}
