package domain

import (
	"time"

	"github.com/google/uuid"
)

type LedgerEntry struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	WithdrawalID uuid.UUID
	Amount       string
	Type         string
	CreatedAt    time.Time
}
