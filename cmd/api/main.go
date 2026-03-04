// @title           Withdrawal API
// @version         1.0
// @description     API для обработки запросов на вывод средств с поддержкой идемпотентности.
// @host            localhost:8080
// @BasePath        /
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization
// @description     Введите токен в формате: Bearer <token>
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/joho/godotenv/autoload"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	"github.com/p-repin/backend-test-assignment/internal/config"
	"github.com/p-repin/backend-test-assignment/internal/handler"
	"github.com/p-repin/backend-test-assignment/internal/repository/postgres"
	"github.com/p-repin/backend-test-assignment/internal/service"

	_ "github.com/p-repin/backend-test-assignment/docs"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("ошибка конфигурации", "error", err)
		os.Exit(1)
	}

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("ошибка подключения к БД", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(context.Background()); err != nil {
		slog.Error("БД недоступна", "error", err)
		os.Exit(1)
	}
	slog.Info("подключение к БД установлено")

	userRepo := postgres.NewUserRepo(pool)
	withdrawRepo := postgres.NewWithdrawalRepo(pool)
	idempRepo := postgres.NewIdempotencyRepo(pool)
	ledgerRepo := postgres.NewLedgerRepo(pool)

	svc := service.NewWithdrawalService(pool, userRepo, withdrawRepo, idempRepo, ledgerRepo)
	wh := handler.NewWithdrawalHandler(svc)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(slogMiddleware(logger))

	// Swagger UI — доступен без авторизации
	r.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	))

	r.Group(func(r chi.Router) {
		r.Use(handler.BearerAuth(cfg.APIToken))
		r.Post("/v1/withdrawals", wh.Create)
		r.Get("/v1/withdrawals/{id}", wh.Get)
		r.Post("/v1/withdrawals/{id}/confirm", wh.Confirm)
	})

	addr := fmt.Sprintf(":%s", cfg.Port)
	slog.Info("сервер запущен", "addr", addr, "swagger", fmt.Sprintf("http://localhost%s/swagger/index.html", addr))
	if err := http.ListenAndServe(addr, r); err != nil {
		slog.Error("ошибка сервера", "error", err)
		os.Exit(1)
	}
}

// slogMiddleware логирует каждый HTTP-запрос в структурированном формате.
func slogMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			logger.Info("запрос обработан",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}
