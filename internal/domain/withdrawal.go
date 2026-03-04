package domain

import (
	"time"

	"github.com/google/uuid"
)

type WithdrawalStatus string

const (
	WithdrawalStatusPending   WithdrawalStatus = "pending"
	WithdrawalStatusCompleted WithdrawalStatus = "completed"
	WithdrawalStatusFailed    WithdrawalStatus = "failed"
)

type Withdrawal struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	Amount           string
	Currency         string
	Destination      string
	Status           WithdrawalStatus
	IdempotencyKeyID uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type CreateWithdrawalInput struct {
	UserID         uuid.UUID
	Amount         string
	Currency       string
	Destination    string
	IdempotencyKey string
	PayloadHash    string
}
