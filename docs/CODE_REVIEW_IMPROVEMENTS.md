# Обзор кодовой базы и направления улучшений

**Дата актуализации:** май 2026  
**Стек:** Go, PostgreSQL, WebSocket, JWT + refresh, Swagger.

## Краткая оценка

Проект с чётким разделением пакетов (`cmd/server`, `internal/auth`, `internal/db`, `internal/ws`, `internal/game`, `internal/util`, `internal/lobby`). Уже закрыты многие классические риски: CORS, сильный секрет JWT, валидация входа, таймауты БД, лимит тела HTTP, rate limit на auth/refresh, лимиты на WS (сообщения и число соединений с IP), structured logging, graceful shutdown, prepared statements.

## Где по-прежнему есть смысл вкладываться

### Тестирование

- Сейчас основной автоматический тест — логика игры (`internal/game/game_test.go`).
- **Рекомендация:** интеграционные тесты (Postgres + happy path WebSocket), юнит-тесты валидации сообщений (`internal/ws/validation.go`) и критичных путей `internal/db`.

### Согласованность состояния при конкуренции

- In-memory состояние игр и БД синхронизируются по мере развития кода; при параллельных таймаутах хода и действиях игроков возможны гонки.
- **Идея:** оптимистичные версии/блокировки на уровне строки игры или явная сериализация обновлений по `game_id` (оценить после профилирования).

### Наблюдаемость

- Логи есть; метрик мало / нет публичного `/metrics`.
- **Идея:** Prometheus (латентность HTTP, число WS, длительность запросов к БД) — см. `docs/RECOMMENDED_OPTIMIZATIONS.md`.

### Makefile / CI

- В `Makefile` есть `test`, `fmt`, `vet`, `lint`, `swagger`.
- **Идея:** в CI гонять `go test ./...`, при желании `golangci-lint`, `govulncheck`, проверку что `make swagger` не меняет закоммиченные файлы без необходимости.

## Устаревшие замечания

Следующие темы из старых ревью **уже закрыты** в коде и не должны дублироваться как «текущая проблема»: необходимость CORS по списку, секрет JWT из env, валидация, rate limit на логин/регистрацию, health, request ID, context/timeouts для БД, graceful shutdown, structured logging, отдельные файлы обработчиков WS, refresh-токены и короткий access JWT.

Детальный контракт API: **`docs/API.md`**. Сообщения WebSocket: **`docs/websocket_messages.md`**.
