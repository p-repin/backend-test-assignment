package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/p-repin/backend-test-assignment/internal/domain"
)

type WithdrawalRepo struct {
	pool *pgxpool.Pool
}

func NewWithdrawalRepo(pool *pgxpool.Pool) *WithdrawalRepo {
	return &WithdrawalRepo{pool: pool}
}

// CreateWithdrawal вставляет новую запись о выводе внутри переданной транзакции.
func (r *WithdrawalRepo) CreateWithdrawal(ctx context.Context, tx pgx.Tx, w *domain.Withdrawal) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO withdrawals (id, user_id, amount, currency, destination, status, idempotency_key_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		w.ID, w.UserID, w.Amount, w.Currency, w.Destination, w.Status, w.IdempotencyKeyID,
	)
	return err
}

// ConfirmWithdrawal переводит вывод из pending в completed и обновляет updated_at.
// Если вывод не найден или уже не в статусе pending — возвращает соответствующую ошибку.
func (r *WithdrawalRepo) ConfirmWithdrawal(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE withdrawals
		 SET status = 'completed', updated_at = NOW()
		 WHERE id = $1 AND status = 'pending'`,
		id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// Проверяем: запись не существует или уже не pending
		var exists bool
		err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM withdrawals WHERE id = $1)`, id).Scan(&exists)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrNotFound
		}
		return domain.ErrInvalidStatus
	}
	return nil
}

// GetWithdrawalByID возвращает вывод по первичному ключу.
func (r *WithdrawalRepo) GetWithdrawalByID(ctx context.Context, id uuid.UUID) (*domain.Withdrawal, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, user_id, amount::text, currency, destination, status, idempotency_key_id, created_at, updated_at
		 FROM withdrawals WHERE id = $1`,
		id,
	)

	var w domain.Withdrawal
	if err := row.Scan(
		&w.ID, &w.UserID, &w.Amount, &w.Currency, &w.Destination,
		&w.Status, &w.IdempotencyKeyID, &w.CreatedAt, &w.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &w, nil
}
