package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/p-repin/backend-test-assignment/internal/domain"
	"github.com/p-repin/backend-test-assignment/internal/service"
)

// WithdrawalServicer — интерфейс сервисного слоя, используется для подмены в тестах.
type WithdrawalServicer interface {
	CreateWithdrawal(ctx context.Context, input *domain.CreateWithdrawalInput) (*domain.Withdrawal, error)
	GetWithdrawal(ctx context.Context, id uuid.UUID) (*domain.Withdrawal, error)
	ConfirmWithdrawal(ctx context.Context, id uuid.UUID) (*domain.Withdrawal, error)
}

type WithdrawalHandler struct {
	svc WithdrawalServicer
}

func NewWithdrawalHandler(svc *service.WithdrawalService) *WithdrawalHandler {
	return &WithdrawalHandler{svc: svc}
}

type createWithdrawalRequest struct {
	UserID      string `json:"user_id"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Destination string `json:"destination"`
}

// Create обрабатывает POST /v1/withdrawals
//
//	@Summary		Create a withdrawal
//	@Tags			withdrawals
//	@Accept			json
//	@Produce		json
//	@Param			Idempotency-Key	header		string					true	"Уникальная строка от клиента, например UUID. Повторный запрос с тем же ключом вернёт тот же результат без дублирования."
//	@Param			body			body		createWithdrawalRequest	true	"Request body"
//	@Success		201				{object}	WithdrawalResponse
//	@Failure		400				{object}	ErrorResponse
//	@Failure		401				{object}	ErrorResponse
//	@Failure		409				{object}	ErrorResponse
//	@Failure		422				{object}	ErrorResponse
//	@Router			/v1/withdrawals [post]
//	@Security		BearerAuth
func (h *WithdrawalHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Читаем тело до парсинга JSON — хэш должен покрывать точные байты от клиента.
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "failed to read request body")
		return
	}

	idempKey := r.Header.Get("Idempotency-Key")
	if idempKey == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "Idempotency-Key header is required")
		return
	}

	hash := sha256.Sum256(rawBody)
	payloadHash := hex.EncodeToString(hash[:])

	var req createWithdrawalRequest
	if err := json.Unmarshal(rawBody, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}

	if err := validateCreateRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "user_id must be a valid UUID")
		return
	}

	input := &domain.CreateWithdrawalInput{
		UserID:         userID,
		Amount:         req.Amount,
		Currency:       req.Currency,
		Destination:    req.Destination,
		IdempotencyKey: idempKey,
		PayloadHash:    payloadHash,
	}

	withdrawal, err := h.svc.CreateWithdrawal(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidAmount):
			writeError(w, http.StatusBadRequest, "INVALID_AMOUNT", err.Error())
		case errors.Is(err, domain.ErrInvalidCurrency):
			writeError(w, http.StatusBadRequest, "INVALID_CURRENCY", err.Error())
		case errors.Is(err, domain.ErrInsufficientBalance):
			writeError(w, http.StatusConflict, "INSUFFICIENT_BALANCE", err.Error())
		case errors.Is(err, domain.ErrIdempotencyConflict):
			writeError(w, http.StatusUnprocessableEntity, "IDEMPOTENCY_CONFLICT", err.Error())
		case errors.Is(err, domain.ErrIdempotencyProcessing):
			writeError(w, http.StatusConflict, "PROCESSING", "a request with this idempotency key is still in progress")
		case errors.Is(err, domain.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		}
		return
	}

	writeJSON(w, http.StatusCreated, toResponse(withdrawal))
}

// Get обрабатывает GET /v1/withdrawals/{id}
//
//	@Summary		Get a withdrawal by ID
//	@Tags			withdrawals
//	@Produce		json
//	@Param			id	path		string	true	"Withdrawal UUID"
//	@Success		200	{object}	WithdrawalResponse
//	@Failure		400	{object}	ErrorResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Router			/v1/withdrawals/{id} [get]
//	@Security		BearerAuth
func (h *WithdrawalHandler) Get(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "id must be a valid UUID")
		return
	}

	withdrawal, err := h.svc.GetWithdrawal(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "withdrawal not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	writeJSON(w, http.StatusOK, toResponse(withdrawal))
}

// Confirm обрабатывает POST /v1/withdrawals/{id}/confirm
//
//	@Summary		Confirm a withdrawal
//	@Tags			withdrawals
//	@Produce		json
//	@Param			id	path		string	true	"Withdrawal UUID"
//	@Success		200	{object}	WithdrawalResponse
//	@Failure		400	{object}	ErrorResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Failure		409	{object}	ErrorResponse
//	@Router			/v1/withdrawals/{id}/confirm [post]
//	@Security		BearerAuth
func (h *WithdrawalHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "id must be a valid UUID")
		return
	}

	withdrawal, err := h.svc.ConfirmWithdrawal(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "withdrawal not found")
		case errors.Is(err, domain.ErrInvalidStatus):
			writeError(w, http.StatusConflict, "INVALID_STATUS", "withdrawal is not in pending status")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		}
		return
	}

	writeJSON(w, http.StatusOK, toResponse(withdrawal))
}

func validateCreateRequest(req *createWithdrawalRequest) error {
	if req.Destination == "" {
		return errors.New("destination is required")
	}
	if req.Currency != "USDT" {
		return domain.ErrInvalidCurrency
	}
	amt, err := decimal.NewFromString(req.Amount)
	if err != nil || !amt.IsPositive() {
		return domain.ErrInvalidAmount
	}
	return nil
}

func toResponse(w *domain.Withdrawal) *WithdrawalResponse {
	return &WithdrawalResponse{
		ID:          w.ID.String(),
		UserID:      w.UserID.String(),
		Amount:      w.Amount,
		Currency:    w.Currency,
		Destination: w.Destination,
		Status:      string(w.Status),
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
}
