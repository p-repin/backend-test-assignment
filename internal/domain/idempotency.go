package domain

import "time"

type IdempotencyStatus string

const (
	IdempotencyStatusProcessing IdempotencyStatus = "processing"
	IdempotencyStatusCompleted  IdempotencyStatus = "completed"
)

type IdempotencyKey struct {
	ID          string
	Key         string
	PayloadHash string
	Response    []byte
	Status      IdempotencyStatus
	CreatedAt   time.Time
}
