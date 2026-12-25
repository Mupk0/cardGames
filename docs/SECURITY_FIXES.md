# Безопасность и связанные меры — сводка по текущему коду

Краткое описание того, что уже сделано в репозитории, и ссылок на файлы. Подробный контракт HTTP/WS см. **`docs/API.md`**.

## HTTP

### CORS и Origin

- Разрешённые источники из **`ALLOWED_ORIGINS`** (через запятую); по умолчанию localhost для dev.
- Реализация: `internal/util/middleware.go` (`CORSMiddleware`), маршрутизация в `cmd/server/main.go`.
- WebSocket: проверка `Origin` при апгрейде в `internal/ws/server.go` (`newUpgrader`).

### JWT (access) и сессия

- **`JWT_SECRET`**: минимум 32 символа; в **production** (`ENV` / `ENVIRONMENT` = `production`) недопустимы пустой секрет и прежнее значение из кода. Вне production без секрета берётся случайный, новый при каждом запуске — см. `internal/util/config.go`, `internal/auth/jwt.go`.
- **`JWT_SECRET_PREVIOUS`**: опционально, для перекрывающей ротации HMAC; валидатор учитывает заголовок токена **`kid`** (`current` / `previous`).
- Access JWT **короткоживущий** (по умолчанию 15 минут, **`ACCESS_TOKEN_TTL`** в секундах).
- В claims есть **`auth_sid`**; значение должно совпадать с **`users.auth_session_id`**. При новом логине и при выходе сессия инкрементируется (`internal/auth/session.go`), старые access для прежнего `auth_sid` сразу перестают приниматься. Текущее значение кэшируется в памяти на 30 секунд; логин и выход обновляют кэш немедленно, в других процессах — через `NOTIFY` (`internal/auth/session_listener.go`). Ручное изменение в БД подействует в течение 30 секунд. Через PgBouncer в режиме `transaction` уведомления не работают, остаётся тот же срок.
- Веб-клиент хранит access JWT **только в памяти**; после перезагрузки страницы он получает новый по refresh-cookie — `web/src/js/auth.ts`, `web/src/js/state.ts`.
- **`POST /api/refresh`**: обмен opaque **refresh_token** на новую пару access + refresh (ротация в БД). Заменённый токен действует ещё минуту, чтобы потерянный ответ не выкидывал игрока из аккаунта; новый вход и выход отзывают его сразу. Rate limit **60/мин/IP** — `cmd/server/main.go`, `internal/auth/handlers.go`, `internal/auth/refresh.go`.

- **Refresh-токен в cookie**: с `use_cookie: true` токен приходит только в cookie `refresh_token` (`HttpOnly`, `SameSite=Strict`, `Path=/api`, при `HTTPS_ONLY` ещё и `Secure`; **`COOKIE_SAMESITE`** меняет `SameSite`, если клиент на другом сайте). Запросы с cookie принимаются только с `Content-Type: application/json`, поэтому чужой сайт не может отправить их без разрешения CORS — `internal/auth/session_response.go`.
- **`POST /api/logout`** завершает сессию: отзывает все refresh-токены и access JWT пользователя, удаляет cookie.
- **Формы входа и регистрации** очищаются после входа и выхода: пароль не достаётся следующему человеку за компьютером — `web/src/js/auth.ts`.
- **Лишнее не публикуется**: в production нет Swagger UI, сервер не показывает список файлов, сборка клиента не содержит карт кода и отладочных сообщений консоли, `user_info` не содержит email.
- **Журнал в клиенте** выводит сообщения как текст (`web/src/js/utils.ts`).

### Пароли и вход

- bcrypt со стоимостью 12; более слабый хеш заменяется при успешном входе — `internal/auth/user.go`.
- Для несуществующего пользователя тоже выполняется bcrypt, чтобы время ответа не выдавало имена.
- В лог пишутся неудачные входы (с IP, без имени и пароля) и каждая выдача refresh-токена (`event`: `register`, `login`, `refresh`).

### Валидация входных данных

- **`internal/util/validation.go`**: карты, `game_id`, username, password.
- Использование: регистрация/пользователи (`internal/auth/user.go`), разбор WebSocket-сообщений (`internal/message/message.go`), игровые действия (`internal/play`).

### Rate limiting и тело запроса

- **`internal/util/ratelimit.go`**: лимиты на **`/api/register`**, **`/api/login`** (5/мин/IP), **`/api/refresh`** и **`/api/logout`** (60/мин/IP). IP: `RemoteAddr` или адрес из **`X-Forwarded-For`**, добавленный доверенным прокси, при **`TRUST_PROXY`** (число прокси, `true` = 1) — `internal/util/clientip.go`.
- **`MAX_REQUEST_BODY_SIZE`**: `http.MaxBytesReader` — `internal/util/middleware.go` (`MaxBodySizeMiddleware`); при превышении **413**.

### Прочее HTTP

- **`GET /live`, `/ready`, `/health`** — `cmd/server/health.go`.
- **`/metrics`** — только на отдельном адресе `METRICS_ADDR`, по умолчанию выключены.
- **Заголовки** (`SecurityHeadersMiddleware`): CSP разрешает только скрипты и соединения своего сервера (для Swagger UI — отдельная, мягче), `X-Frame-Options`, `nosniff`; с **`HTTPS_ONLY=true`** — HSTS на год.
- **Таймауты сервера**: заголовки 10 с, запрос 30 с, ответ 60 с, простой 2 мин — `cmd/server/main.go`. На открытые WebSocket не влияют.
- **Статика**: раздаётся только `web/dist`; без сборки — ответ 503 с подсказкой.
- **`X-Request-ID`** — `RequestIDMiddleware` в `internal/util/middleware.go`. Id от клиента принимается, если в нём до 64 символов `[A-Za-z0-9._-]`. В логах WebSocket это `request_id` соединения, `action` — номер сообщения в нём.
- **БД**: в production `sslmode=disable` запрещён для удалённого хоста; для доверенной сети есть **`DB_ALLOW_PLAINTEXT=true`**.
- **`DB_QUERY_TIMEOUT`** — время каждой операции с БД: `DB.WithTimeout` в `internal/db/db.go`.

### Ошибки веб-клиента

- **`POST /api/client-errors`** (`internal/clienterrors`, `web/src/js/errorReport.ts`) принимает отчёты без входа: 10/мин/IP, до 16 КБ, длина полей в логе ограничена.
- **Отправляются** текст ошибки, стек, категория, название и основная версия браузера. Клиент вырезает из них email, UUID, JWT, домены, параметры адресов и строки в двойных кавычках (там бывают куски данных).
- **Не отправляются и не пишутся в лог** аккаунт, cookie, адрес страницы, полный `User-Agent`. IP используется только для лимита запросов.
- Одна страница отправляет не больше пяти разных ошибок. При включённом в браузере Global Privacy Control или Do Not Track ничего не отправляется.
- Ошибки сервера, не предназначенные для пользователя, клиент видит как `server_error` без подробностей — `internal/apperr`.

## WebSocket

- Аутентификация: одноразовый тикет из **`POST /api/ws-ticket`** (30 с, для браузера) или access JWT в `Authorization: Bearer`. JWT в адресе не принимается — `internal/ws/ticket.go`.
- **Лимит сообщений** на соединение: `golang.org/x/time/rate` в `internal/ws/connection.go` (настройки в `ws.Config`).
- **Размер сообщения** (`WS_MAX_MESSAGE_SIZE`) проверяется и после распаковки сжатого сообщения.
- **IPv6**: лимиты по IP считаются на подсеть `/64` (`util.LimitKey`), иначе их можно обойти сменой адреса. HTTP-лимитер помнит до 10 000 клиентов и при переполнении забывает того, кто дольше всех молчал, а не отказывает новым.
- **Лимит соединений с одного IP**: `internal/hub/hub.go`; IP согласован с HTTP при **`TRUST_PROXY`**.
- Коды закрытия приложения: **4001** — истёк access; **4002** — rate limit сообщений; **4003** — сессия завершена (выход, новый логин / другой `auth_sid`). Детали в `docs/API.md`.

## Конфигурация (переменные окружения)

Полный список и значения по умолчанию — **`internal/util/config.go`** и таблица в **`docs/API.md`**.

Ключевые: `DATABASE_URL`, `HTTP_ADDR`, `ALLOWED_ORIGINS`, `JWT_SECRET`, `JWT_SECRET_PREVIOUS`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `TRUST_PROXY`, `HTTPS_ONLY`, `COOKIE_SAMESITE`, `DB_ALLOW_PLAINTEXT`, `MAX_REQUEST_BODY_SIZE`, `DB_QUERY_TIMEOUT`, параметры WebSocket и лимитов (`WS_*`, `TURN_TIMEOUT_DURATION`).

## Документация и спека

- OpenAPI / Swagger UI: **`GET /swagger/`** (в production выключен), генерация: **`make swagger`** (`swagger/swagger.json` и др.).

## Проверки вручную (примеры)

```bash
curl -H "Origin: http://localhost:8080" http://localhost:8080/health
curl http://localhost:8080/health
```

Для rate limit и валидации auth см. примеры в **`docs/API.md`** (сценарии интеграции).
