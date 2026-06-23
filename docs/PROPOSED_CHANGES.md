# Proposed Changes

Список предлагаемых улучшений по итогам аудита безопасности и рефакторинга (2026-06-23).

---

## Безопасность

### SEC-1 — Убрать JWT из URL query parameter

**Файл:** `internal/ws/connection_handler.go`, `docs/API.md`

JWT токен, переданный через `?token=...`, попадает в server access-logs, browser history и Referer заголовки.

**Что сделать:**
- Принимать токен только через `Authorization: Bearer <token>` заголовок.
- Убрать ветку `r.URL.Query().Get("token")` из `extractPlayerID`.
- Обновить документацию в `docs/API.md`.

---

### SEC-2 — Включить SSL для базы данных в production

**Файл:** `.env`, `docs/API.md`

Дефолтный `DATABASE_URL` содержит `sslmode=disable`. В production трафик между сервером и PostgreSQL идёт в открытом виде.

**Что сделать:**
- В production устанавливать `DATABASE_URL` с `sslmode=require` или `sslmode=verify-full`.
- Добавить в `loadConfigFromEnv` предупреждение, если `sslmode=disable` и `ENV=production`.

```go
if isProduction && strings.Contains(dbURL, "sslmode=disable") {
    return nil, fmt.Errorf("sslmode=disable is not allowed in production")
}
```

---

### SEC-3 — Усилить требования к JWT_SECRET

**Файл:** `internal/util/config.go`

Дефолтный секрет `"your-secret-key-change-in-production"` (32 символа) используется в dev. Минимальная длина для HMAC-SHA256 должна быть 64 символа.

**Что сделать:**
- Поднять минимум с 32 до 64 символов.
- Добавить проверку энтропии (не допускать повторяющихся символов).

```go
if len(jwtSecret) < 64 {
    return nil, fmt.Errorf("JWT_SECRET must be at least 64 characters (got %d)", len(jwtSecret))
}
```

---

### SEC-4 — Аудит неудачных попыток входа

**Файл:** `internal/auth/handlers.go`

Неудачные попытки авторизации не логируются. Невозможно обнаружить brute-force атаки.

**Что сделать:**
- Логировать IP и хэш username (не сам username) при неудачном логине.
- Добавить счётчик `auth_failures_total` для Prometheus.

```go
// В LoginHandler после неудачной аутентификации:
util.LogWarn("Login failed", "ip", util.ClientIP(r, cfg.TrustProxy), "username_len", len(req.Username))
```

---

### SEC-5 — Повысить bcrypt cost

**Файл:** `internal/auth/user.go`

`bcrypt.DefaultCost` равен 10. На современном железе это ~100ms на хэш — приемлемо, но cost 12 (~400ms) значительно затрудняет offline brute-force при утечке базы.

**Что сделать:**
- Завести константу `bcryptCost = 12`.
- Применить при регистрации: `bcrypt.GenerateFromPassword([]byte(password), bcryptCost)`.
- Существующие хэши продолжают работать — bcrypt хранит cost внутри хэша.

---

### SEC-6 — HSTS заголовок за HTTPS-прокси

**Файл:** `internal/util/middleware.go`

`SecurityHeadersMiddleware` не добавляет `Strict-Transport-Security`, потому что приложение не знает, работает ли оно за TLS-терминатором.

**Что сделать:**
- Добавить опциональный параметр `behindTLS bool` в `SecurityHeadersMiddleware`.
- Если `true` — добавлять `Strict-Transport-Security: max-age=31536000; includeSubDomains`.
- Управлять через переменную окружения `HTTPS_BEHIND_PROXY=true`.

---

## Архитектура

### ARCH-1 — Разбить пакет `internal/ws` на подпакеты

**Файлы:** `internal/ws/` (20 файлов, ~3000 строк)

Пакет совмещает несовместимые обязанности: lifecycle соединений, маршрутизация сообщений, игровая логика, лобби, cleanup, IP-лимиты.

**Предлагаемая структура:**

```
internal/ws/
  connection/     — upgrade, auth, SafeConnect, lifecycle, IP limits
  handlers/       — маршрутизатор сообщений, по одному файлу на тип
  game/           — game state sync, turn timeout, persistGame
  lobby/          — broadcastLobby, GetLobbyPlayers
```

**Критерий готовности:** каждый подпакет можно тестировать независимо с mock-зависимостями.

---

### ARCH-2 — Repository pattern для `internal/db`

**Файл:** `internal/db/db.go` (~750 строк)

Все SQL-операции в одном файле. Нет интерфейсов — невозможно подменить в тестах без реальной БД.

**Предлагаемая структура:**

```go
type GameRepository interface {
    Load(ctx context.Context, gameID string) (*GameModel, error)
    Save(ctx context.Context, game *GameModel) error
    GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error)
    RemovePlayerFromGame(ctx context.Context, playerID, gameID string) error
}

type LobbyRepository interface {
    Upsert(ctx context.Context, playerID string, ready bool) error
    Remove(ctx context.Context, playerID string) error
    List(ctx context.Context) ([]LobbyEntry, error)
}
```

---

### ARCH-3 — Struct-based JWTService вместо глобальных переменных

**Файл:** `internal/auth/jwt.go`

`jwtCurrentSecret`, `accessTokenTTL`, `currentKID` и т.д. — пакетные переменные, мутируемые через `InitJWT`. Это затрудняет тестирование и создаёт скрытую зависимость.

**Что сделать:**

```go
type JWTService struct {
    currentSecret  []byte
    previousSecret []byte
    accessTokenTTL time.Duration
    currentKID     string
    previousKID    string
}

func NewJWTService(opts JWTOptions) (*JWTService, error) { ... }
func (s *JWTService) GenerateToken(userID, username string, sid int64) (string, error) { ... }
func (s *JWTService) ValidateToken(token string) (*Claims, error) { ... }
```

---

### ARCH-4 — Передавать `WebSocketConfig` struct в `InitWebSocketConfig`

**Файл:** `internal/ws/ws.go`, `cmd/server/main.go`

`InitWebSocketConfig` принимает 7 позиционных аргументов — легко перепутать порядок при добавлении нового параметра.

**Что сделать:** принимать `WebSocketConfig` напрямую.

```go
func InitWebSocketConfig(cfg WebSocketConfig) {
    wsConfig = cfg
    wsConfig.PingPeriod = (cfg.PongWait * 9) / 10
}
```

---

## Производительность

### PERF-1 — Debounce для `broadcastLobby`

**Файл:** `internal/ws/ws.go`

При быстром входе/выходе нескольких игроков `broadcastLobby` вызывается подряд для каждого события, рассылая одинаковое состояние всем N подключённым клиентам.

**Что сделать:** добавить debounce 100–200ms.

```go
var lobbyBroadcastTimer *time.Timer
var lobbyBroadcastMu sync.Mutex

func scheduleBroadcastLobby(ctx context.Context) {
    lobbyBroadcastMu.Lock()
    defer lobbyBroadcastMu.Unlock()
    if lobbyBroadcastTimer != nil {
        lobbyBroadcastTimer.Stop()
    }
    lobbyBroadcastTimer = time.AfterFunc(150*time.Millisecond, func() {
        broadcastLobby(ctx)
    })
}
```

---

### PERF-2 — Вынести `updatePlayerStatistics` в background goroutine

**Файл:** `internal/ws/helper.go`

`updatePlayerStatistics` выполняется синхронно при завершении игры: 4–6 DB-запросов в hot path. При slow DB или network hiccup — задержка финального сообщения игрокам.

**Что сделать:**

```go
go func() {
    if err := updatePlayerStatistics(gameState, loserID); err != nil {
        util.LogError("updatePlayerStatistics failed", err)
    }
}()
```

Перед этим убедиться, что `gameState` не мутируется после передачи в горутину.

---

### PERF-3 — Per-game таймеры вместо глобального ticker

**Файл:** `internal/ws/turn_timeout.go`

Глобальный ticker проверяет все активные игры каждые N секунд. При большом числе игр — лишняя нагрузка. Кроме того, точность срабатывания зависит от интервала ticker.

**Что сделать:** при начале хода планировать `time.AfterFunc(turnTimeout, ...)` для конкретной игры и отменять его при смене хода.

---

### PERF-4 — Distributed rate limiter для multi-instance

**Файл:** `internal/util/ratelimit.go`

Текущий in-memory limiter не работает при горизонтальном масштабировании — каждый инстанс ведёт свой счётчик.

**Что сделать:** заменить на Redis-based limiter при переходе к multi-instance.

```go
// Зависимость: github.com/go-redis/redis_rate/v10
limiter := redis_rate.NewLimiter(rdb)
res, err := limiter.Allow(ctx, ip, redis_rate.PerMinute(5))
```

---

## Observability

### OBS-1 — Prometheus метрики

**Файл:** `cmd/server/main.go` (новый файл `internal/metrics/metrics.go`)

Нет метрик — невозможно настроить алерты и отслеживать деградацию.

**Минимальный набор:**

```go
var (
    ActiveConnections = prometheus.NewGauge(...)        // текущие WS-соединения
    MessagesTotal     = prometheus.NewCounterVec(...)   // сообщения по типу
    AuthAttemptsTotal = prometheus.NewCounterVec(...)   // login/register success/failure
    GameDuration      = prometheus.NewHistogram(...)    // длительность партии в секундах
    DBQueryDuration   = prometheus.NewHistogramVec(...) // латентность запросов к БД
)
```

Подключить `/metrics` эндпоинт через `promhttp.Handler()`.

---

### OBS-2 — Расширенный `/health` эндпоинт

**Файл:** `cmd/server/main.go`

`/health` возвращает только `"ok"` или `503`. Нет информации об uptime, версии, числе соединений.

**Что сделать:**

```go
type HealthResponse struct {
    Status      string `json:"status"`
    Database    bool   `json:"database"`
    Connections int    `json:"active_connections"`
    UptimeSec   int64  `json:"uptime_seconds"`
    Version     string `json:"version"`
}
```
