package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ConferenceUnavailableError simulates external service failure (matches PHP ConferenceUnavailableException).
type ConferenceUnavailableError struct {
	Msg string
}

func (e *ConferenceUnavailableError) Error() string { return e.Msg }

// ConferenceMock is a test double for the external conference API (implements ConferenceClient).
type ConferenceMock struct {
	Mode string
}

func (c *ConferenceMock) CreateLink(bookingID uuid.UUID) (string, error) {
	mode := strings.TrimSpace(c.Mode)
	if mode == "" {
		mode = "ok"
	}
	switch mode {
	case "unavailable", "timeout":
		return "", &ConferenceUnavailableError{Msg: "conference service unavailable"}
	case "invalid":
		return "", &ConferenceUnavailableError{Msg: "invalid conference response"}
	case "slow":
		time.Sleep(400 * time.Millisecond)
		fallthrough
	default:
		return fmt.Sprintf("https://conference.example.test/join/%s", bookingID.String()), nil
	}
}
