# Безопасность и связанные меры — сводка по текущему коду

Краткое описание того, что уже сделано в репозитории, и ссылок на файлы. Подробный контракт HTTP/WS см. **`docs/API.md`**.

## HTTP

### CORS и Origin

- Разрешённые источники из **`ALLOWED_ORIGINS`** (через запятую); по умолчанию localhost для dev.
- Реализация: `internal/util/middleware.go` (`CORSMiddleware`), маршрутизация в `cmd/server/main.go`.
- WebSocket: проверка `Origin` при апгрейде в `internal/ws/ws.go` (`InitWebSocketUpgrader`).

### JWT (access) и сессия

- **`JWT_SECRET`**: минимум 32 символа; в **production** (`ENV` / `ENVIRONMENT` = `production`) пустой секрет недопустим — см. `internal/util/config.go`, `internal/auth/jwt.go`.
- **`JWT_SECRET_PREVIOUS`**: опционально, для перекрывающей ротации HMAC; валидатор учитывает заголовок токена **`kid`** (`current` / `previous`).
- Access JWT **короткоживущий** (по умолчанию 15 минут, **`ACCESS_TOKEN_TTL`** в секундах).
- В claims есть **`auth_sid`**; значение должно совпадать с **`users.auth_session_id`**. При новом логине сессия инкрементируется (`internal/auth/session.go`), старые access для прежнего `auth_sid` сразу перестают приниматься. Текущее значение кэшируется в памяти на 30 секунд; новый логин обновляет кэш немедленно, а ручное изменение в БД подействует в течение этого времени.
- **`POST /api/refresh`**: обмен opaque **refresh_token** на новую пару access + refresh (ротация в БД). Rate limit **30/мин/IP** — `cmd/server/main.go`, `internal/auth/handlers.go`, `internal/auth/refresh.go`.

### Валидация входных данных

- **`internal/util/validation.go`**: карты, `game_id`, username, password.
- Использование: регистрация/пользователи (`internal/auth/user.go`), разбор WebSocket-сообщений (`internal/ws/validation.go`), игровые действия (`internal/ws/game_action_handler.go` и связанные обработчики).

### Rate limiting и тело запроса

- **`internal/util/ratelimit.go`**: лимиты на **`/api/register`**, **`/api/login`** (5/мин/IP), **`/api/refresh`** (30/мин/IP). IP: `RemoteAddr` или **`X-Forwarded-For`** при **`TRUST_PROXY=true`** (`SetRateLimitTrustProxy` в `main`).
- **`MAX_REQUEST_BODY_SIZE`**: `http.MaxBytesReader` — `internal/util/middleware.go` (`MaxBodySizeMiddleware`); при превышении **413**.

### Прочее HTTP

- **`GET /health`** — ping БД, `cmd/server/main.go`.
- **`X-Request-ID`** — `RequestIDMiddleware` в `internal/util/middleware.go`.
- **`DB_QUERY_TIMEOUT`** — контексты запросов: `internal/db/context.go`, использование в `internal/db/db.go`, auth, ws.

## WebSocket

- Аутентификация только **access JWT** (query или `Authorization: Bearer`).
- **Лимит сообщений** на соединение: `golang.org/x/time/rate` в `internal/ws/connection_handler.go` (конфиг из `InitWebSocketConfig` в `main`).
- **Лимит соединений с одного IP**: `internal/ws/ip_limit.go`; IP согласован с HTTP при **`TRUST_PROXY`**.
- Коды закрытия приложения: **4001** — истёк access; **4002** — rate limit сообщений; **4003** — замена сессии (новый логин / другой `auth_sid`). Детали в `docs/API.md`.

## Конфигурация (переменные окружения)

Полный список и значения по умолчанию — **`internal/util/config.go`** и таблица в **`docs/API.md`**.

Ключевые: `DATABASE_URL`, `HTTP_ADDR`, `ALLOWED_ORIGINS`, `JWT_SECRET`, `JWT_SECRET_PREVIOUS`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `TRUST_PROXY`, `MAX_REQUEST_BODY_SIZE`, `DB_QUERY_TIMEOUT`, параметры WebSocket и лимитов (`WS_*`, `TURN_TIMEOUT_DURATION`).

## Документация и спека

- OpenAPI / Swagger UI: **`GET /swagger/`**, генерация: **`make swagger`** (`swagger/swagger.json` и др.).

## Проверки вручную (примеры)

```bash
curl -H "Origin: http://localhost:8080" http://localhost:8080/health
curl http://localhost:8080/health
```

Для rate limit и валидации auth см. примеры в **`docs/API.md`** (сценарии интеграции).

## Опциональные следующие шаги

- Метрики (Prometheus), OpenTelemetry, расширенные health-эндпоинты — см. **`docs/RECOMMENDED_OPTIMIZATIONS.md`**.
