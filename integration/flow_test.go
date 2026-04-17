//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"test-backend-NikitinSergeyVladimirovich/internal/config"
	"test-backend-NikitinSergeyVladimirovich/internal/httpserver"
	"test-backend-NikitinSergeyVladimirovich/internal/service"
	"test-backend-NikitinSergeyVladimirovich/internal/store"
)

func TestIntegration_RoomScheduleBookingAndCancel(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("integration tests require DATABASE_URL (e.g. postgresql://app:app@127.0.0.1:15432/rooms?sslmode=disable)")
	}

	ctx := context.Background()
	pool, err := store.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("db connect: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := config.Config{
		Addr:               ":8080",
		DatabaseURL:        databaseURL,
		JWTSecret:          getenv("JWT_SECRET", "test-jwt-secret-integration"),
		SlotNamespaceUUID:  getenv("SLOT_NAMESPACE_UUID", "6ba7b810-9dad-11d1-80b4-00c04fd430c8"),
		ConferenceMockMode: getenv("CONFERENCE_MOCK_MODE", "ok"),
	}

	st := store.New(pool)
	slotSvc, err := service.NewSlotService(st, cfg.SlotNamespaceUUID)
	if err != nil {
		t.Fatalf("slot service: %v", err)
	}
	conf := &service.ConferenceMock{Mode: cfg.ConferenceMockMode}
	bookingSvc := service.NewBookingService(st, conf)
	r := httpserver.NewRouter(cfg, st, slotSvc, bookingSvc)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	adminTok := dummyLogin(t, srv, "admin")
	roomID := createRoom(t, srv, adminTok, "Integration Room "+time.Now().UTC().Format(time.RFC3339Nano))
	createSchedule(t, srv, adminTok, roomID)

	// Slots for tomorrow avoid flakiness when today's window has already ended.
	day := time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02")
	slotID := firstSlotID(t, srv, adminTok, roomID, day)

	userTok := dummyLogin(t, srv, "user")
	bookingID := createBooking(t, srv, userTok, slotID)
	cancelBooking(t, srv, userTok, bookingID)
	cancelBooking(t, srv, userTok, bookingID) // idempotent second cancel
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func dummyLogin(t *testing.T, srv *httptest.Server, role string) string {
	t.Helper()
	body := map[string]string{"role": role}
	code, raw := postJSON(t, srv, http.MethodPost, "/dummyLogin", "", body)
	if code != http.StatusOK {
		t.Fatalf("dummyLogin: status %d body %s", code, raw)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("dummyLogin decode: %v", err)
	}
	if out.Token == "" {
		t.Fatal("dummyLogin: empty token")
	}
	return out.Token
}

func createRoom(t *testing.T, srv *httptest.Server, token, name string) string {
	t.Helper()
	body := map[string]any{"name": name}
	code, raw := postJSON(t, srv, http.MethodPost, "/rooms/create", token, body)
	if code != http.StatusCreated {
		t.Fatalf("create room: status %d body %s", code, raw)
	}
	var out struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("create room decode: %v", err)
	}
	if out.Room.ID == "" {
		t.Fatal("create room: empty id")
	}
	return out.Room.ID
}

func createSchedule(t *testing.T, srv *httptest.Server, token, roomID string) {
	t.Helper()
	path := fmt.Sprintf("/rooms/%s/schedule/create", roomID)
	body := map[string]any{
		"daysOfWeek": []int{1, 2, 3, 4, 5, 6, 7},
		"startTime":  "09:00",
		"endTime":    "18:00",
	}
	code, raw := postJSON(t, srv, http.MethodPost, path, token, body)
	if code != http.StatusCreated {
		t.Fatalf("create schedule: status %d body %s", code, raw)
	}
}

func firstSlotID(t *testing.T, srv *httptest.Server, token, roomID, day string) string {
	t.Helper()
	path := fmt.Sprintf("/rooms/%s/slots/list?date=%s", roomID, day)
	code, raw := getJSON(t, srv, path, token)
	if code != http.StatusOK {
		t.Fatalf("list slots: status %d body %s", code, raw)
	}
	var out struct {
		Slots []struct {
			ID string `json:"id"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("list slots decode: %v", err)
	}
	if len(out.Slots) == 0 {
		t.Fatal("list slots: no slots (check schedule vs date)")
	}
	return out.Slots[0].ID
}

func createBooking(t *testing.T, srv *httptest.Server, token, slotID string) string {
	t.Helper()
	body := map[string]any{"slotId": slotID, "createConferenceLink": false}
	code, raw := postJSON(t, srv, http.MethodPost, "/bookings/create", token, body)
	if code != http.StatusCreated {
		t.Fatalf("create booking: status %d body %s", code, raw)
	}
	var out struct {
		Booking struct {
			ID string `json:"id"`
		} `json:"booking"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("create booking decode: %v", err)
	}
	if out.Booking.ID == "" {
		t.Fatal("create booking: empty id")
	}
	return out.Booking.ID
}

func cancelBooking(t *testing.T, srv *httptest.Server, token, bookingID string) {
	t.Helper()
	path := fmt.Sprintf("/bookings/%s/cancel", bookingID)
	code, raw := postJSON(t, srv, http.MethodPost, path, token, map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("cancel booking: status %d body %s", code, raw)
	}
	var out struct {
		Booking struct {
			Status string `json:"status"`
		} `json:"booking"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("cancel decode: %v", err)
	}
	if out.Booking.Status != "cancelled" {
		t.Fatalf("cancel booking: want status cancelled, got %q", out.Booking.Status)
	}
}

func postJSON(t *testing.T, srv *httptest.Server, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, srv.URL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if buf.Len() > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, raw
}

func getJSON(t *testing.T, srv *httptest.Server, path, token string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, raw
}
