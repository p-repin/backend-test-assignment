package service

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/p-repin/backend-test-assignment/internal/domain"
	"github.com/p-repin/backend-test-assignment/internal/repository"
)

type WithdrawalService struct {
	pool         *pgxpool.Pool
	userRepo     repository.UserRepository
	withdrawRepo repository.WithdrawalRepository
	idempRepo    repository.IdempotencyRepository
	ledgerRepo   repository.LedgerRepository
}

func NewWithdrawalService(
	pool *pgxpool.Pool,
	userRepo repository.UserRepository,
	withdrawRepo repository.WithdrawalRepository,
	idempRepo repository.IdempotencyRepository,
	ledgerRepo repository.LedgerRepository,
) *WithdrawalService {
	return &WithdrawalService{
		pool:         pool,
		userRepo:     userRepo,
		withdrawRepo: withdrawRepo,
		idempRepo:    idempRepo,
		ledgerRepo:   ledgerRepo,
	}
}

// CreateWithdrawal — точка входа для создания вывода.
//
// Порядок выполнения:
//  1. Атомарно захватываем слот идемпотентности (INSERT ON CONFLICT DO NOTHING)
//  2. Если не владелец — возвращаем кэшированный ответ или ошибку конфликта
//  3. Если владелец — запускаем транзакцию: блокируем пользователя, списываем баланс, создаём вывод и запись в леджере
//  4. Сохраняем ответ в idempotency_keys и помечаем ключ как завершённый
func (s *WithdrawalService) CreateWithdrawal(ctx context.Context, input *domain.CreateWithdrawalInput) (*domain.Withdrawal, error) {
	// Шаг 1: проверка идемпотентности
	ikey, isOwner, err := s.idempRepo.InsertOrGet(ctx, input.IdempotencyKey, input.PayloadHash)
	if err != nil {
		return nil, err
	}

	if !isOwner {
		if ikey.PayloadHash != input.PayloadHash {
			return nil, domain.ErrIdempotencyConflict
		}
		if ikey.Status == domain.IdempotencyStatusCompleted {
			// Возвращаем закэшированный ответ — повторный запрос получает тот же результат
			var cached domain.Withdrawal
			if err := json.Unmarshal(ikey.Response, &cached); err != nil {
				return nil, err
			}
			return &cached, nil
		}
		// Другой запрос с тем же ключом ещё обрабатывается
		return nil, domain.ErrIdempotencyProcessing
	}

	// Шаг 2: выполняем бизнес-логику в транзакции
	result, err := s.runWithdrawalTx(ctx, input, ikey.ID)
	if err != nil {
		return nil, err
	}

	// Шаг 3: кэшируем ответ и помечаем ключ как завершённый
	responseBytes, err := json.Marshal(result)
	if err == nil {
		_ = s.idempRepo.MarkCompleted(ctx, ikey.ID, responseBytes)
	}

	return result, nil
}

// runWithdrawalTx выполняет транзакционную часть создания вывода:
//  1. SELECT user FOR UPDATE — блокирует строку, предотвращая двойное списание
//  2. INSERT withdrawal
//  3. UPDATE balance — возвращает ErrInsufficientBalance при нехватке средств
//  4. INSERT ledger entry
func (s *WithdrawalService) runWithdrawalTx(
	ctx context.Context,
	input *domain.CreateWithdrawalInput,
	idempKeyID string,
) (*domain.Withdrawal, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Блокируем строку пользователя — конкурирующие запросы встанут в очередь здесь
	_, err = s.userRepo.GetUserForUpdate(ctx, tx, input.UserID)
	if err != nil {
		return nil, err
	}

	w := &domain.Withdrawal{
		ID:               uuid.New(),
		UserID:           input.UserID,
		Amount:           input.Amount,
		Currency:         input.Currency,
		Destination:      input.Destination,
		Status:           domain.WithdrawalStatusPending,
		IdempotencyKeyID: uuid.MustParse(idempKeyID),
	}

	if err := s.withdrawRepo.CreateWithdrawal(ctx, tx, w); err != nil {
		return nil, err
	}

	// Списываем баланс — защищено блокировкой FOR UPDATE выше
	if err := s.userRepo.DeductBalance(ctx, tx, input.UserID, input.Amount); err != nil {
		return nil, err
	}

	ledgerEntry := &domain.LedgerEntry{
		ID:           uuid.New(),
		UserID:       input.UserID,
		WithdrawalID: w.ID,
		Amount:       input.Amount,
		Type:         "debit",
	}
	if err := s.ledgerRepo.CreateEntry(ctx, tx, ledgerEntry); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return w, nil
}

// GetWithdrawal возвращает вывод по идентификатору.
func (s *WithdrawalService) GetWithdrawal(ctx context.Context, id uuid.UUID) (*domain.Withdrawal, error) {
	return s.withdrawRepo.GetWithdrawalByID(ctx, id)
}

// ConfirmWithdrawal переводит вывод из статуса pending в completed.
func (s *WithdrawalService) ConfirmWithdrawal(ctx context.Context, id uuid.UUID) (*domain.Withdrawal, error) {
	if err := s.withdrawRepo.ConfirmWithdrawal(ctx, id); err != nil {
		return nil, err
	}
	return s.withdrawRepo.GetWithdrawalByID(ctx, id)
}
