package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID        uuid.UUID
	Balance   string
	Currency  string
	CreatedAt time.Time
}
