package service

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// SlotUUID matches PHP Uuid::uuid5(namespace, roomId.'|'.start->format('Y-m-d\TH:i:s.u\Z')).
func SlotUUID(namespace uuid.UUID, roomID uuid.UUID, start time.Time) uuid.UUID {
	name := SlotUUIDName(roomID, start)
	return uuid.NewSHA1(namespace, []byte(name))
}

func SlotUUIDName(roomID uuid.UUID, start time.Time) string {
	t := start.UTC()
	micro := t.Nanosecond() / 1000
	return roomID.String() + "|" + t.Format("2006-01-02T15:04:05") + fmt.Sprintf(".%06dZ", micro)
}
