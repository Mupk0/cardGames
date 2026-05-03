# Рекомендации по развитию проекта (актуальное состояние)

Многие пункты из ранних списков «что сделать» уже реализованы в коде. Ниже — что **уже есть** и что имеет смысл планировать **дальше**, без дублирования деталей из `docs/API.md` и `docs/SECURITY_FIXES.md`.

## Уже реализовано (кратко)

- Ограничение CORS и проверка `Origin` для WebSocket, настраиваемые источники (`ALLOWED_ORIGINS`).
- Сильный **`JWT_SECRET`**, короткоживущий **access JWT** с **`kid`**, опциональная ротация через **`JWT_SECRET_PREVIOUS`**, привязка к **`auth_session_id`** (`auth_sid` в claims).
- **Refresh-токены** (opaque), эндпоинт **`POST /api/refresh`**, ротация refresh в БД.
- Валидация username/password/cards/game_id; лимит тела HTTP; таймауты запросов к БД.
- Rate limit на **`/api/register`**, **`/api/login`** и **`/api/refresh`**.
- Лимит частоты **входящих WebSocket-сообщений** и лимит **числа WS-соединений с одного IP** (см. переменные окружения в `internal/util/config.go`).
- **`TRUST_PROXY`** для корректного IP за прокси.
- **`GET /health`**, **`X-Request-ID`**, graceful shutdown, structured logging (`slog` через `internal/util/logger.go`).
- OpenAPI: **`/swagger/`**, генерация `make swagger`.
- Подготовленные запросы БД, read-кэши, батчи где применимо.
- **Миграции БД:** [golang-migrate](https://github.com/golang-migrate/migrate), версия в `schema_migrations`, файлы в `migrations/*.up.sql` (см. `README.md`).

## Имеет смысл планировать отдельно

- **Тесты:** расширение покрытия за пределы `internal/game/game_test.go` (интеграционные сценарии WS + Postgres).
- **Метрики и трассировка:** Prometheus / OpenTelemetry (см. также `docs/RECOMMENDED_OPTIMIZATIONS.md`).
- **Горизонтальное масштабирование:** общий state для игр и согласованность кэшей (Redis, sticky sessions и т.д.) — см. `docs/RECOMMENDED_OPTIMIZATIONS.md`.

Исторические черновики рекомендаций без учёта текущего кода можно не использовать как источник правды; опирайтесь на этот файл, `API.md` и исходники.
