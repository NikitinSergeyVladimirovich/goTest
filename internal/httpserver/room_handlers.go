package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"test-backend-NikitinSergeyVladimirovich/internal/service"
	"test-backend-NikitinSergeyVladimirovich/internal/store"
)

type RoomDeps struct {
	Store   *store.Store
	SlotSvc *service.SlotService
}

func (d *RoomDeps) listRooms(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "admin", "user") {
		return
	}
	rooms, err := d.Store.ListRooms(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	out := make([]map[string]any, 0, len(rooms))
	for _, rm := range rooms {
		out = append(out, serializeRoom(rm))
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": out})
}

func (d *RoomDeps) createRoom(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "admin") {
		return
	}
	var body CreateRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid json")
		return
	}
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "name required")
		return
	}
	rm, err := d.Store.CreateRoom(r.Context(), body.Name, body.Description, body.Capacity)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"room": serializeRoom(rm)})
}

func (d *RoomDeps) createSchedule(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "admin") {
		return
	}
	ridStr := chi.URLParam(r, "roomId")
	rid, err := uuid.Parse(ridStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid room id")
		return
	}
	room, err := d.Store.GetRoom(r.Context(), rid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	if room == nil {
		writeErr(w, http.StatusNotFound, "ROOM_NOT_FOUND", "room not found")
		return
	}

	var body CreateScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid json")
		return
	}
	if len(body.DaysOfWeek) == 0 {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "daysOfWeek required")
		return
	}
	for _, day := range body.DaysOfWeek {
		if day < 1 || day > 7 {
			writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "daysOfWeek must be 1..7")
			return
		}
	}
	st, ok := service.ParseHHMMUtc(body.StartTime)
	if !ok {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid startTime or endTime")
		return
	}
	et, ok := service.ParseHHMMUtc(body.EndTime)
	if !ok {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid startTime or endTime")
		return
	}
	ss := service.SecondsFromMidnight(st)
	es := service.SecondsFromMidnight(et)
	if es <= ss {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "endTime must be after startTime")
		return
	}

	sch, err := d.Store.InsertSchedule(r.Context(), rid, body.DaysOfWeek, ss, es)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeErr(w, http.StatusConflict, "SCHEDULE_EXISTS", "schedule for this room already exists and cannot be changed")
			return
		}
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"schedule": map[string]any{
			"id":         sch.ID.String(),
			"roomId":     sch.RoomID.String(),
			"daysOfWeek": sch.DaysOfWeek,
			"startTime":  st.Format("15:04"),
			"endTime":    et.Format("15:04"),
		},
	})
}

func (d *RoomDeps) listSlots(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, "admin", "user") {
		return
	}
	ridStr := chi.URLParam(r, "roomId")
	rid, err := uuid.Parse(ridStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid room id")
		return
	}
	room, err := d.Store.GetRoom(r.Context(), rid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	if room == nil {
		writeErr(w, http.StatusNotFound, "ROOM_NOT_FOUND", "room not found")
		return
	}
	dateStr := r.URL.Query().Get("date")
	if dateStr == "" {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "date is required")
		return
	}
	day, err := time.ParseInLocation("2006-01-02", dateStr, time.UTC)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid date")
		return
	}
	now := time.Now().UTC()
	slots, err := d.SlotSvc.ListAvailableForRoomAndDate(r.Context(), room, day, now)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	out := make([]map[string]any, 0, len(slots))
	for _, s := range slots {
		out = append(out, map[string]any{
			"id":     s.ID.String(),
			"roomId": s.RoomID.String(),
			"start":  s.StartTime.UTC().Format(time.RFC3339),
			"end":    s.EndTime.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"slots": out})
}

func serializeRoom(rm store.Room) map[string]any {
	m := map[string]any{
		"id":   rm.ID.String(),
		"name": rm.Name,
	}
	if rm.Description != nil {
		m["description"] = *rm.Description
	} else {
		m["description"] = nil
	}
	if rm.Capacity != nil {
		m["capacity"] = *rm.Capacity
	} else {
		m["capacity"] = nil
	}
	m["createdAt"] = rm.CreatedAt.UTC().Format(time.RFC3339)
	return m
}
