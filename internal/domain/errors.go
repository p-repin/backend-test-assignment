package domain

import "errors"

var (
	ErrNotFound              = errors.New("not found")
	ErrInsufficientBalance   = errors.New("insufficient balance")
	ErrIdempotencyConflict   = errors.New("idempotency key conflict: same key, different payload")
	ErrIdempotencyProcessing = errors.New("idempotency key is still processing")
	ErrInvalidAmount         = errors.New("amount must be greater than zero")
	ErrInvalidCurrency       = errors.New("currency must be USDT")
	ErrInvalidStatus         = errors.New("withdrawal is not in pending status")
)
