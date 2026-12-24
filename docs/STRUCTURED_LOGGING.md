# Структурированное логирование

Проект использует стандартный пакет **`log/slog`** через обёртки в `internal/util/logger.go` (раньше в коде активнее использовался пакет `log`).

## Статус внедрения

- **`internal/util/logger.go`** — инициализация (`InitLogger`), вызовы `LogInfo`, `LogWarn`, `LogError`, `LogDebug`.
- **`cmd/server/main.go`** — точка входа.
- **`internal/db/db.go`** — слой базы данных.
- **`internal/ws`**, **`internal/hub`** — WebSocket: подключение, разбор сообщений, отправка.
- **`internal/play`** — ходы, таймауты, очистка памяти.
- **`internal/lobby`** — лобби и подбор соперника.
- **`internal/auth/handlers.go`** — аутентификация.

**Формат вывода:** при пустом `ENV` или `ENV` = `development` — **текст**; для остальных значений (например `production`) — **JSON**. См. `InitLogger` в `internal/util/logger.go`.

## Использование

Пары «ключ — значение» передаются variadic-аргументами после текста сообщения:

```go
util.LogInfo("Server starting", "addr", cfg.HTTPAddr)
util.LogError("Database connection failed", err, "dsn", dsn)
util.LogWarn("Rate limit exceeded", "ip", ip)
util.LogDebug("Processing request", "request_id", requestID)
```

## Уровни логов

- **Error** — ошибки, требующие внимания.
- **Warn** — предупреждения.
- **Info** — обычные информационные сообщения (уровень по умолчанию в текущей настройке обработчика).
- **Debug** — отладочные сообщения.

## Формат на выходе

- **Разработка** — текст, удобный для чтения в консоли.
- **Продакшен** — JSON для систем сбора и разбора логов.
