package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"test-backend-NikitinSergeyVladimirovich/internal/auth"
	"test-backend-NikitinSergeyVladimirovich/internal/config"
	"test-backend-NikitinSergeyVladimirovich/internal/store"
)

type AuthDeps struct {
	Cfg   config.Config
	Store *store.Store
}

func (d *AuthDeps) dummyLogin(w http.ResponseWriter, r *http.Request) {
	var body DummyLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid json")
		return
	}
	var uid string
	switch body.Role {
	case "admin":
		uid = auth.AdminID
	case "user":
		uid = auth.UserID
	default:
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "role must be admin or user")
		return
	}
	tok, err := auth.CreateToken(d.Cfg.JWTSecret, uid, body.Role, 24*time.Hour)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": tok})
}

func (d *AuthDeps) register(w http.ResponseWriter, r *http.Request) {
	var body RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid json")
		return
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	if email == "" {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "valid email required")
		return
	}
	if !strings.Contains(email, "@") {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "valid email required")
		return
	}
	if len(body.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "password must be at least 6 characters")
		return
	}
	if body.Role != "admin" && body.Role != "user" {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "role must be admin or user")
		return
	}
	if u, _ := d.Store.FindUserByEmail(r.Context(), email); u != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "email already taken")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	u := store.AppUser{
		ID:        uuid.New(),
		Email:     email,
		Password:  string(hash),
		Role:      body.Role,
		CreatedAt: time.Now().UTC(),
	}
	if err := d.Store.InsertUser(r.Context(), u); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "email already taken")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user": map[string]any{
			"id":        u.ID.String(),
			"email":     u.Email,
			"role":      u.Role,
			"createdAt": u.CreatedAt.Format(time.RFC3339),
		},
	})
}

func (d *AuthDeps) login(w http.ResponseWriter, r *http.Request) {
	var body LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid json")
		return
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	if email == "" || body.Password == "" {
		writeErr(w, http.StatusBadRequest, "INVALID_REQUEST", "email and password required")
		return
	}
	u, err := d.Store.FindUserByEmail(r.Context(), email)
	if err != nil || u == nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(body.Password)) != nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials")
		return
	}
	tok, err := auth.CreateToken(d.Cfg.JWTSecret, u.ID.String(), u.Role, 24*time.Hour)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": tok})
}
