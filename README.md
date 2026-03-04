# Withdrawal API

## Быстрый старт

```bash
cp .env.example .env
docker compose up --build
```

После запуска:
- API: `http://localhost:8080`
- Swagger UI: `http://localhost:8080/swagger/index.html`

## Проверка через Swagger UI

1. Открыть `http://localhost:8080/swagger/index.html`
2. Нажать кнопку **Authorize** (замок в правом верхнем углу)
3. В поле **Value** ввести (именно с префиксом `Bearer `):
   ```
   Bearer secret-token-123
   ```
4. Нажать **Authorize** → **Close**
5. Все эндпоинты теперь доступны для вызова прямо из браузера

> Тестовый пользователь создаётся автоматически:
> `id: 00000000-0000-0000-0000-000000000001`, баланс: `10000 USDT`

## Эндпоинты

Все запросы требуют заголовок `Authorization: Bearer <token>`.
Токен задаётся в `.env` переменной `API_TOKEN` (по умолчанию `secret-token-123`).

### POST /v1/withdrawals — создать запрос на вывод

**Обязательные заголовки:**
- `Authorization: Bearer <token>`
- `Idempotency-Key: <уникальная строка>` — генерируется на стороне клиента, например UUID. Повторный запрос с тем же ключом вернёт тот же результат без создания дубликата. Можно использовать любую уникальную строку: `550e8400-e29b-41d4-a716-446655440000` или `my-request-001`.

**Тело запроса:**
```json
{
  "user_id": "00000000-0000-0000-0000-000000000001",
  "amount": "100",
  "currency": "USDT",
  "destination": "TRX_адрес"
}
```

| Статус | Описание |
|--------|----------|
| 201 | Вывод создан |
| 400 | Невалидные данные (amount ≤ 0, currency ≠ USDT, отсутствуют поля) |
| 401 | Неверный или отсутствующий токен |
| 404 | Пользователь не найден |
| 409 | Недостаточно средств |
| 422 | Тот же `Idempotency-Key` использован с другим payload |

### POST /v1/withdrawals/{id}/confirm — подтвердить вывод

Переводит вывод из статуса `pending` в `completed`.

| Статус | Описание |
|--------|----------|
| 200 | Вывод подтверждён |
| 400 | Невалидный UUID |
| 401 | Неверный токен |
| 404 | Вывод не найден |
| 409 | Вывод уже не в статусе pending |

### GET /v1/withdrawals/{id} — получить вывод по ID

| Статус | Описание |
|--------|----------|
| 200 | Вывод найден |
| 400 | Невалидный UUID |
| 401 | Неверный токен |
| 404 | Вывод не найден |

### Пример (curl)

```bash
curl -X POST http://localhost:8080/v1/withdrawals \
  -H "Authorization: Bearer secret-token-123" \
  -H "Idempotency-Key: unique-key-001" \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "00000000-0000-0000-0000-000000000001",
    "amount": "100",
    "currency": "USDT",
    "destination": "TRX_адрес"
  }'
```

## Тесты

Требуется Docker (тесты поднимают PostgreSQL через testcontainers).

```bash
go test ./internal/repository/integration/... -tags integration -v
```

## Архитектурные решения

### Идемпотентность

Реализована на уровне БД через `INSERT ... ON CONFLICT DO NOTHING`:

- Перед выполнением бизнес-логики вставляем строку в `idempotency_keys` со статусом `processing`
- UNIQUE-индекс на поле `key` гарантирует, что только один из конкурирующих запросов выиграет вставку
- Повторный запрос с тем же ключом и тем же payload получает закэшированный ответ
- Повторный запрос с тем же ключом, но другим payload возвращает 422

Для обнаружения конфликта payload вычисляется SHA-256 хэш от сырого тела запроса (до парсинга JSON) и сохраняется рядом с ключом.

### Защита от двойного списания

Баланс защищён пессимистичной блокировкой на уровне строки:

```sql
BEGIN;
SELECT balance FROM users WHERE id = $1 FOR UPDATE;
UPDATE users SET balance = balance - $1 WHERE id = $2 AND balance >= $1;
COMMIT;
```

`SELECT FOR UPDATE` сериализует конкурирующие транзакции для одного пользователя — второй запрос видит уже списанный баланс. Условие `WHERE balance >= $1` является дополнительным страховочным уровнем помимо блокировки.

### Structured Logging

Используется стандартная библиотека `log/slog` (Go 1.21+) с JSON-форматом. Каждый HTTP-запрос логируется с полями `method`, `path`, `status`, `bytes`, `request_id`.

Пример лога:
```json
{"time":"2026-03-04T12:00:00Z","level":"INFO","msg":"запрос обработан","method":"POST","path":"/v1/withdrawals","status":201,"bytes":142,"request_id":"abc123"}
```

### Схема БД

```
users            — аккаунты пользователей с балансом
withdrawals      — записи о выводах, статусы: pending → completed | failed
idempotency_keys — слоты идемпотентности с закэшированным JSON-ответом
ledger_entries   — иммутабельная запись каждого дебета
```

Суммы хранятся как `NUMERIC(20, 8)` и передаются в JSON строкой — без float для финансовых расчётов.
