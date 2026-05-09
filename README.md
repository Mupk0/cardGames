# Бэкенд карточной игры (Go + PostgreSQL)

Сервер многопользовательской игры в **подкидного дурака**: в реальном времени через **WebSocket**, учёт пользователей, короткоживущий **JWT** и **refresh-токены**, сохранение состояния в **PostgreSQL**.

## Возможности

- Реализация правил подкидного дурака (фазы атака / защита / подбор, козырь, стол).
- WebSocket для лобби, матчмейкинга и игровых действий.
- REST: регистрация, вход, обновление пары токенов (`/api/refresh`), проверка здоровья, Swagger UI.
- PostgreSQL: пользователи, партии, лобби, статистика.
- Ограничение CORS, rate limit на auth и refresh, лимиты на частоту WS-сообщений и число соединений с IP, валидация входных данных, таймауты запросов к БД.
- Структурированные логи (`slog`), корректное завершение работы сервера.

## Документация в репозитории

| Файл | Содержание |
|------|------------|
| [docs/API.md](docs/API.md) | Контракт API: REST, WebSocket, форматы ответов, переменные окружения, сценарии интеграции. |
| [docs/websocket_messages.md](docs/websocket_messages.md) | Поля и типы сообщений WebSocket (клиент → сервер и сервер → клиент). |
| [docs/SECURITY_FIXES.md](docs/SECURITY_FIXES.md) | Меры безопасности и конфигурация, отражённые в коде. |
| [docs/STRUCTURED_LOGGING.md](docs/STRUCTURED_LOGGING.md) | Структурированное логирование и использование `internal/util/logger.go`. |
| [docs/IMPROVEMENTS.md](docs/IMPROVEMENTS.md) | Что уже сделано в проекте и какие направления развития остаются. |
| [docs/RECOMMENDED_OPTIMIZATIONS.md](docs/RECOMMENDED_OPTIMIZATIONS.md) | Дорожная карта: масштабирование, производительность, наблюдаемость, тесты. |
| [docs/CODE_REVIEW_IMPROVEMENTS.md](docs/CODE_REVIEW_IMPROVEMENTS.md) | Краткий обзор кодовой базы и приоритетные улучшения. |

Полное описание эндпоинтов и полей игры — в **`docs/API.md`**.

## Требования

- Go **1.25** или новее (см. `go.mod`)
- PostgreSQL **12+** (нужен для индекса `INCLUDE` в миграциях)
- [golang-migrate](https://github.com/golang-migrate/migrate) CLI с драйвером PostgreSQL
- Git

Установка CLI миграций (один раз):

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

Убедитесь, что каталог с бинарником Go (`$(go env GOPATH)/bin` или `$(go env GOBIN)`) в `PATH`.

## Быстрый старт

### 1. PostgreSQL

**macOS (Homebrew):**

```bash
brew install postgresql@15
brew services start postgresql@15
```

**Ubuntu/Debian:**

```bash
sudo apt-get update
sudo apt-get install postgresql postgresql-contrib
sudo systemctl start postgresql
```

**Windows:** установка с [официального сайта PostgreSQL](https://www.postgresql.org/download/windows/).

### 2. База данных

**macOS / Linux:**

```bash
./setup.sh
```

**Windows:**

```powershell
.\setup.ps1
```

**Вручную:**

```bash
createdb cardgame
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable'
make migrate
```

На сервере перед запуском приложения примените миграции к той же БД, что указана в `DATABASE_URL`:

```bash
migrate -path migrations -database "$DATABASE_URL" up
```

Версия схемы хранится в таблице `schema_migrations`. Новые изменения схемы добавляйте парами файлов `NNNNNN_name.up.sql` / `NNNNNN_name.down.sql` в каталоге `migrations/` (см. [документацию golang-migrate](https://github.com/golang-migrate/migrate/blob/master/MIGRATIONS.md)). Старые пошаговые SQL лежат в [docs/migrations-archive/](docs/migrations-archive/) только для истории.

### 3. Окружение (по желанию)

При наличии файла `.env.example` можно скопировать его в `.env` и поправить значения.

По умолчанию: строка подключения `postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable`, сервер `0.0.0.0:8080`. Полный список переменных — в **`docs/API.md`** и `internal/util/config.go`.

### 4. Запуск

**Разработка:**

```bash
go run ./cmd/server
```

**Сборка:**

```bash
make build
./server
```

Сервер слушает адрес из `HTTP_ADDR` (по умолчанию `http://localhost:8080`). Интерактивная спецификация REST: **`http://localhost:8080/swagger/`**. Регенерация OpenAPI: `make swagger`.

## REST (кратко)

- `GET /health` — проверка доступности и БД.
- `POST /api/register`, `POST /api/login` — в ответе поля `token` (access JWT), `refresh_token`, `user_id`, `username`.
- `POST /api/refresh` — тело `{"refresh_token":"..."}`, новая пара токенов.

Игра и лобби — **только через WebSocket** `GET /ws` с access JWT в query `?token=...` или в заголовке `Authorization: Bearer ...`. Подробности и коды закрытия сокета — в **`docs/API.md`**.

## Структура проекта

```
.
├── cmd/server/           # Точка входа, маршруты HTTP
├── internal/
│   ├── auth/             # JWT, refresh, HTTP-обработчики
│   ├── db/               # Работа с БД, кэши, подготовленные запросы
│   ├── game/             # Правила игры
│   ├── lobby/            # Лобби и старт партий
│   ├── util/             # Конфиг, middleware, логи, валидация, rate limit
│   └── ws/               # WebSocket: соединение, лобби, ходы, таймауты
├── migrations/           # golang-migrate: *.up.sql / *.down.sql
├── swagger/              # Сгенерированный OpenAPI (make swagger)
├── web/                  # Веб-клиент: Vite + TypeScript → web/dist (раздаётся Go, если dist есть)
└── docs/                 # Документация (ссылки выше)
```

## Разработка

```bash
make migrate            # применить миграции (нужен migrate в PATH, см. выше)
make migrate-version    # текущая версия миграций (golang-migrate)
make migrate-down       # откатить последнюю миграцию
make migrate-status     # список таблиц (psql)
make web-build          # собрать фронт в web/dist (Node/npm)
make build              # web-build + собрать бинарник server
make run                # при отсутствии web/dist — web-build, затем go run ./cmd/server
make dev              # air, если установлен
make test             # go test ./...
make fmt              # gofmt
make vet              # go vet
make lint             # golangci-lint, если установлен
make swagger          # обновить swagger/
```

Фронтенд в режиме разработки (HMR): в одном терминале `go run ./cmd/server` (или `make run`), в другом — `cd web && npm install && npm run dev` и открыть **http://localhost:5173** (запросы к API и WebSocket проксируются на сервер по умолчанию `127.0.0.1:8080`).

**Продакшен-сборка фронта (`npm run build` в `web/`):** если API и WebSocket живут на другом хосте, задайте переменные Vite (в `.env.production` или окружении CI):

- `VITE_API_ORIGIN` — полный HTTP(S)-origin без завершающего слэша, например `https://api.example.com`. К нему дописываются пути `/api/...`. Пустое значение — тот же origin, что у страницы (удобно, когда статика и API с одного хоста).
- `VITE_WS_ORIGIN` — origin для WebSocket без пути, например `wss://api.example.com`; к нему добавляется `/ws?token=...`. Если не задано, используется `ws(s)://` + `location.host` страницы.

```bash
make clean-db   # осторожно: удаляет таблицы
make setup      # БД и миграции
```

## Производительность и безопасность (кратко)

Кэш чтения пользователей, батчи обновлений, пул буферов для JSON, подготовленные запросы, индексы в миграциях. CORS, лимиты тел запросов, таймауты SQL, rate limit, лимиты WebSocket — см. **`docs/SECURITY_FIXES.md`** и **`docs/API.md`**.

## Правила игры (подкидной дурак)

Цель — избавиться от карт; проигравший с картами в конце — «дурак». Козырь бьёт немасть; защита старшей картой той же масти или козырем; можно взять стол (`pickup`) или сдаться (`give_up`). После раунда добор из колоды до шести карт у игроков, пока колода не пуста. Подробности фаз в коде `internal/game` и в **`docs/API.md`** (поле `phase` в `game_state`).

## Лицензия

MIT
