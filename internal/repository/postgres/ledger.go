package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/p-repin/backend-test-assignment/internal/domain"
)

type LedgerRepo struct {
	pool *pgxpool.Pool
}

func NewLedgerRepo(pool *pgxpool.Pool) *LedgerRepo {
	return &LedgerRepo{pool: pool}
}

// CreateEntry вставляет запись в леджер внутри переданной транзакции.
func (r *LedgerRepo) CreateEntry(ctx context.Context, tx pgx.Tx, entry *domain.LedgerEntry) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO ledger_entries (id, user_id, withdrawal_id, amount, type)
		 VALUES ($1, $2, $3, $4, $5)`,
		entry.ID, entry.UserID, entry.WithdrawalID, entry.Amount, entry.Type,
	)
	return err
}
