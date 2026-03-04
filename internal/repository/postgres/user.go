package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/p-repin/backend-test-assignment/internal/domain"
)

type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

// GetUserForUpdate блокирует строку пользователя через SELECT FOR UPDATE внутри транзакции.
// Конкурирующие транзакции для того же пользователя будут ждать завершения текущей.
func (r *UserRepo) GetUserForUpdate(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*domain.User, error) {
	row := tx.QueryRow(ctx,
		`SELECT id, balance::text, currency, created_at FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	)

	var u domain.User
	if err := row.Scan(&u.ID, &u.Balance, &u.Currency, &u.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

// DeductBalance списывает сумму с баланса пользователя внутри транзакции.
// Условие WHERE balance >= $1 гарантирует списание только при достаточном балансе.
// Если затронуто 0 строк — возвращает ErrInsufficientBalance.
func (r *UserRepo) DeductBalance(ctx context.Context, tx pgx.Tx, userID uuid.UUID, amount string) error {
	tag, err := tx.Exec(ctx,
		`UPDATE users SET balance = balance - $1 WHERE id = $2 AND balance >= $1`,
		amount, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrInsufficientBalance
	}
	return nil
}
