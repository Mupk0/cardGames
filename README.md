# cardsGo — онлайн-«дурак» (Go + PostgreSQL + TypeScript)

Игра в дурака один на один в реальном времени: сервер на Go, веб-клиент на TypeScript, игровой обмен по **WebSocket**, состояние партий в **PostgreSQL**.

## Возможности

- Партии 1 на 1: атака, защита, подбор, козырь, добор, ничья, сдача, таймаут хода.
- Подбор соперника по рейтингу Elo.
- Переподключение к незавершённой партии, в том числе после перезапуска сервера.
- Регистрация и вход, короткий access JWT и одноразовые refresh-токены.
- Веб-клиент без UI-фреймворка: перетаскивание карт, русский и английский языки.
- REST только для авторизации и `/health`, Swagger UI, структурированные логи (`slog`).

## Особенности проекта

**Источник правды — база данных.** После каждого действия партия целиком (руки, колода, стол, фаза) сохраняется одной транзакцией. В памяти процесса лежит рабочая копия стола, она восстанавливается из БД. Правила описаны в [docs/STATE_CONTRACT.md](docs/STATE_CONTRACT.md).

**Сервер проверяет ходы сам.** Клиент шлёт намерение (`play_card`, `end_turn`, `pickup`), а сервер проверяет очередь, фазу, наличие карты и правила. Чужие карты не передаются, только их количество. Карты, выбранные для атаки, соперник увидит только после `end_turn`.

**Атака в два шага.** `play_card` добавляет карту в `pending_attacks`, `end_turn` выкладывает выбранное на стол. Если защитнику нечем бить ни одну карту, игра сразу переходит в фазу `pickup`.

**Действия партии идут по очереди.** У каждой партии своя блокировка: ход, сдача и таймаут не могут выполняться одновременно. При остановке сервер дожидается сохранения начатых ходов.

**Таймаут хода (30 с).** Фоновая проверка раз в секунду: защитник автоматически забирает карты, атакующий теряет ход. Три пропущенных хода подряд — поражение; если так же долго отсутствует и соперник, объявляется ничья.

**Подбор соперника.** Допустимая разница рейтинга начинается с 50 и растёт на 50 каждые 10 секунд ожидания, максимум 400. Пары пересчитываются каждые 2 секунды, а также когда кто-то подключается или меняет готовность. Стартовый рейтинг 1500, K = 48 для первых 20 партий и 32 дальше. Ничья рейтинг не меняет.

**Одна активная сессия на аккаунт.** Новый вход увеличивает `auth_session_id`: старые токены перестают работать, прежний сокет закрывается с кодом 4003. Refresh-токены хранятся в БД как SHA-256 и меняются при каждом обновлении.

**Защита от злоупотреблений.** Лимиты на вход, регистрацию и refresh, на частоту WS-сообщений и число соединений с одного IP, строгая проверка полей сообщений.

**Клиент обновляет только изменившиеся части экрана.** Состояние лежит в Proxy-хранилище с подписками, а `gameUi/*` пропускает перерисовку, если данные не изменились. Формат сообщений изолирован в `web/src/wsproto`.

**Рассчитан на один экземпляр сервера.** Соединения, кэши, лимиты и блокировка старта игры живут в памяти процесса, а при запуске сервер очищает лобби. Второй экземпляр на той же БД потребует доработок.

Известные проблемы и планы — в [docs/IMPROVEMENTS.md](docs/IMPROVEMENTS.md).

## Документация в репозитории

| Файл | Содержание |
|------|------------|
| [docs/API.md](docs/API.md) | Контракт API: REST, WebSocket, форматы ответов, переменные окружения, сценарии интеграции. |
| [docs/websocket_messages.md](docs/websocket_messages.md) | Поля и типы сообщений WebSocket (клиент → сервер и сервер → клиент). |
| [docs/SECURITY_FIXES.md](docs/SECURITY_FIXES.md) | Меры безопасности и конфигурация, отражённые в коде. |
| [docs/STRUCTURED_LOGGING.md](docs/STRUCTURED_LOGGING.md) | Структурированное логирование и использование `internal/util/logger.go`. |
| [docs/IMPROVEMENTS.md](docs/IMPROVEMENTS.md) | **Точки роста:** подтверждённые проблемы, приоритеты и порядок работ. |
| [docs/STATE_CONTRACT.md](docs/STATE_CONTRACT.md) | Что хранится в БД, что в памяти, как восстанавливается партия. |
| [docs/PROPOSED_CHANGES.md](docs/PROPOSED_CHANGES.md) | Предложения аудита с примерами кода: безопасность, архитектура, производительность. |
| [docs/FRONTEND_ROADMAP.md](docs/FRONTEND_ROADMAP.md) | Состояние и планы веб-клиента. |
| [docs/RECOMMENDED_OPTIMIZATIONS.md](docs/RECOMMENDED_OPTIMIZATIONS.md) | Дорожная карта: масштабирование, производительность, наблюдаемость, тесты. |
| [docs/CODE_REVIEW_IMPROVEMENTS.md](docs/CODE_REVIEW_IMPROVEMENTS.md) | Краткий обзор кодовой базы и приоритетные улучшения. |

Полное описание эндпоинтов и полей игры — в **`docs/API.md`**.

## Требования

- Go **1.25** или новее (см. `go.mod`)
- PostgreSQL **12+**; `setup.sh` ожидает роль `postgres` с паролем `postgres`
- Node.js и npm для веб-клиента (в CI используется Node 20)

Отдельно ставить [golang-migrate](https://github.com/golang-migrate/migrate) не нужно: `make migrate` запускает его через `go run` (при первом запуске нужна сеть).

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

**Вручную (в том числе Windows):**

```bash
createdb cardgame
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable'
make migrate
```

На сервере перед запуском примените миграции к той же БД, что указана в `DATABASE_URL`. Если установлен CLI `migrate`:

```bash
migrate -path migrations -database "$DATABASE_URL" up
```

Версия схемы хранится в таблице `schema_migrations`. Новые изменения схемы добавляйте парами файлов `NNNNNN_name.up.sql` / `NNNNNN_name.down.sql` в каталоге `migrations/` (см. [документацию golang-migrate](https://github.com/golang-migrate/migrate/blob/master/MIGRATIONS.md)).

### 3. Окружение (по желанию)

Для локального запуска ничего задавать не нужно. Сервер читает только переменные окружения и **не загружает `.env` сам**. Чтобы применить файл:

```bash
set -a; source .env; set +a
```

В production обязательны `ENV=production` и `JWT_SECRET` (не короче 32 символов).

По умолчанию: строка подключения `postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable`, сервер `0.0.0.0:8080`. Полный список переменных — в **`docs/API.md`** и `internal/util/config.go`.

### 4. Запуск

**Сервер и клиент вместе:**

```bash
make web-build
make run
```

Без `make web-build` сервер отдаёт исходники из `web/`, и интерфейс в браузере не заработает.

**Готовый бинарник** (запускать из корня репозитория, рядом нужен `web/dist`):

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
│   ├── integration/      # Интеграционные тесты (тег integration)
│   ├── lobby/            # Лобби, подбор пары и старт партий
│   ├── rating/           # Рейтинг Elo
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
make run                # go run ./cmd/server (фронт не собирает)
make dev              # air, если установлен
make test             # тесты Go без интеграционных
make test-integration # партии, лобби, вход и refresh на реальной БД (нужен DATABASE_URL с миграциями; сервер на этой БД остановите)
make web-verify       # npm ci, ESLint и Vitest
make go-verify        # все проверки Go, как в CI
make fmt              # gofmt
make vet              # go vet
make lint             # golangci-lint через go run (версия закреплена)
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

## Правила игры

Цель — избавиться от карт. Кто остался с картами, тот «дурак»; если карты закончились у обоих, это ничья. Карта бьётся старшей той же масти или козырем.

Реализация отличается от классического подкидного дурака:

| | В проекте | Обычно |
|---|---|---|
| Колода | 52 карты | 36 карт |
| Рука и добор | 5 карт | 6 карт |
| Игроков | ровно 2 | 2–6 |
| Первый ход | у того, кто дольше ждал в лобби | у обладателя младшего козыря |
| Подкидывание | только до `end_turn`, картами одного достоинства | и по ходу защиты |

Поле `winner` в `game_state` содержит id **проигравшего**, а при ничьей пустое.

## Лицензия

MIT (файл `LICENSE` в репозиторий пока не добавлен).
