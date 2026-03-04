package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/p-repin/backend-test-assignment/internal/domain"
)

type IdempotencyRepo struct {
	pool *pgxpool.Pool
}

func NewIdempotencyRepo(pool *pgxpool.Pool) *IdempotencyRepo {
	return &IdempotencyRepo{pool: pool}
}

// InsertOrGet атомарно захватывает или получает слот идемпотентности.
//
// Механизм:
//  1. INSERT ... ON CONFLICT DO NOTHING — побеждает ровно один из конкурирующих запросов
//  2. SELECT строки обратно — работает как для победителя, так и для проигравших
//
// Возвращает (запись, isOwner, ошибка).
// isOwner=true — этот вызов вставил строку и должен выполнить бизнес-логику.
// isOwner=false — ключ уже существовал; вызывающий должен проверить Status и PayloadHash.
func (r *IdempotencyRepo) InsertOrGet(ctx context.Context, key, payloadHash string) (*domain.IdempotencyKey, bool, error) {
	tag, err := r.pool.Exec(ctx,
		`INSERT INTO idempotency_keys (key, payload_hash, status)
		 VALUES ($1, $2, 'processing')
		 ON CONFLICT (key) DO NOTHING`,
		key, payloadHash,
	)
	if err != nil {
		return nil, false, err
	}
	isOwner := tag.RowsAffected() == 1

	row := r.pool.QueryRow(ctx,
		`SELECT id, key, payload_hash, response, status, created_at
		 FROM idempotency_keys WHERE key = $1`,
		key,
	)

	var ik domain.IdempotencyKey
	var responseBytes []byte
	if err := row.Scan(&ik.ID, &ik.Key, &ik.PayloadHash, &responseBytes, &ik.Status, &ik.CreatedAt); err != nil {
		return nil, false, err
	}
	ik.Response = responseBytes

	return &ik, isOwner, nil
}

// MarkCompleted переводит ключ в статус completed и сохраняет JSON-ответ.
func (r *IdempotencyRepo) MarkCompleted(ctx context.Context, id string, response []byte) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE idempotency_keys SET status = 'completed', response = $1 WHERE id = $2`,
		response, id,
	)
	return err
}
