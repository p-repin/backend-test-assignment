package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/p-repin/backend-test-assignment/internal/domain"
)

type UserRepository interface {
	GetUserForUpdate(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*domain.User, error)
	DeductBalance(ctx context.Context, tx pgx.Tx, userID uuid.UUID, amount string) error
}

type WithdrawalRepository interface {
	CreateWithdrawal(ctx context.Context, tx pgx.Tx, w *domain.Withdrawal) error
	GetWithdrawalByID(ctx context.Context, id uuid.UUID) (*domain.Withdrawal, error)
	ConfirmWithdrawal(ctx context.Context, id uuid.UUID) error
}

type IdempotencyRepository interface {
	InsertOrGet(ctx context.Context, key, payloadHash string) (*domain.IdempotencyKey, bool, error)
	MarkCompleted(ctx context.Context, id string, response []byte) error
}

type LedgerRepository interface {
	CreateEntry(ctx context.Context, tx pgx.Tx, entry *domain.LedgerEntry) error
}
