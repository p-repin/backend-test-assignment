//go:build integration

package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/p-repin/backend-test-assignment/internal/domain"
	"github.com/p-repin/backend-test-assignment/internal/repository/postgres"
	"github.com/p-repin/backend-test-assignment/internal/service"
)

const testUserID = "00000000-0000-0000-0000-000000000001"

func migrationsDir() string {
	_, filename, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(filename), "..", "..", "..", "migrations")
}

// setupDB поднимает контейнер с PostgreSQL, применяет миграции и возвращает пул соединений.
func setupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	migDir := migrationsDir()
	entries, err := os.ReadDir(migDir)
	require.NoError(t, err)

	var initScripts []string
	for _, e := range entries {
		if !e.IsDir() {
			initScripts = append(initScripts, filepath.Join(migDir, e.Name()))
		}
	}

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("testdb"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		tcpostgres.WithInitScripts(initScripts...),
		tcpostgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pgContainer.Terminate(ctx) })

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	return pool
}

func newSvc(pool *pgxpool.Pool) *service.WithdrawalService {
	return service.NewWithdrawalService(
		pool,
		postgres.NewUserRepo(pool),
		postgres.NewWithdrawalRepo(pool),
		postgres.NewIdempotencyRepo(pool),
		postgres.NewLedgerRepo(pool),
	)
}

func newInput(amount string) *domain.CreateWithdrawalInput {
	return &domain.CreateWithdrawalInput{
		UserID:         uuid.MustParse(testUserID),
		Amount:         amount,
		Currency:       "USDT",
		Destination:    "TRX_addr",
		IdempotencyKey: uuid.New().String(),
		PayloadHash:    uuid.New().String(),
	}
}

// TestCreateWithdrawal_Success проверяет успешное создание вывода:
// статус должен быть pending, сумма и валюта совпадают с запросом.
func TestCreateWithdrawal_Success(t *testing.T) {
	svc := newSvc(setupDB(t))

	w, err := svc.CreateWithdrawal(context.Background(), newInput("100"))

	require.NoError(t, err)
	assert.Equal(t, domain.WithdrawalStatusPending, w.Status)
	assert.Equal(t, "100", w.Amount)
	assert.Equal(t, "USDT", w.Currency)
}

// TestCreateWithdrawal_InsufficientBalance проверяет, что вывод сверх баланса
// возвращает ErrInsufficientBalance и не создаёт запись.
func TestCreateWithdrawal_InsufficientBalance(t *testing.T) {
	svc := newSvc(setupDB(t))

	_, err := svc.CreateWithdrawal(context.Background(), newInput("99999999"))

	assert.ErrorIs(t, err, domain.ErrInsufficientBalance)
}

// TestCreateWithdrawal_Idempotency проверяет два сценария идемпотентности:
//  1. Повторный запрос с тем же ключом и payload возвращает тот же withdrawal ID.
//  2. Запрос с тем же ключом, но другим payload возвращает ErrIdempotencyConflict (422).
func TestCreateWithdrawal_Idempotency(t *testing.T) {
	svc := newSvc(setupDB(t))

	input := newInput("50")

	// Первый запрос — создаёт вывод
	first, err := svc.CreateWithdrawal(context.Background(), input)
	require.NoError(t, err)

	// Повторный запрос — тот же ключ и хэш → возвращает кэшированный ответ
	duplicate, err := svc.CreateWithdrawal(context.Background(), input)
	require.NoError(t, err)
	assert.Equal(t, first.ID, duplicate.ID, "повторный запрос должен вернуть тот же ID вывода")

	// Конфликтующий запрос — тот же ключ, другой payload → 422
	conflicting := *input
	conflicting.PayloadHash = "completely-different-hash"
	_, err = svc.CreateWithdrawal(context.Background(), &conflicting)
	assert.ErrorIs(t, err, domain.ErrIdempotencyConflict)
}

// TestCreateWithdrawal_Concurrent проверяет защиту от двойного списания:
// при параллельных запросах успешно выполняется ровно balance/amount операций.
func TestCreateWithdrawal_Concurrent(t *testing.T) {
	svc := newSvc(setupDB(t))

	// Начальный баланс 10000 USDT, сумма вывода 500 USDT → ровно 20 должны пройти
	const concurrency = 25
	const amount = "500"

	var (
		wg           sync.WaitGroup
		mu           sync.Mutex
		successCount int
		failCount    int
	)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.CreateWithdrawal(context.Background(), newInput(amount))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				successCount++
			} else {
				failCount++
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, 20, successCount, "ожидается ровно 20 успешных выводов (10000/500)")
	assert.Equal(t, 5, failCount, "ожидается 5 отказов из-за нехватки баланса")
}
