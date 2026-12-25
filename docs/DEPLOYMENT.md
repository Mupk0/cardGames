# Развёртывание и наблюдение

Описан запуск **одного** экземпляра сервера: состояние соединений, блокировки партий и лимиты живут в памяти процесса, а при старте очищается лобби. Второй экземпляр на той же БД запускать нельзя.

## Docker Compose

Файл `compose.yaml` поднимает PostgreSQL, применяет миграции и запускает сервер вместе с собранным клиентом.

1. Добавьте секреты в `.env` рядом с `compose.yaml`:

   ```bash
   printf 'POSTGRES_PASSWORD=%s\nJWT_SECRET=%s\n' "$(openssl rand -hex 24)" "$(openssl rand -hex 32)" >> .env
   ```

   Выполните команду один раз: пароль БД задаётся при первом запуске и сам потом не меняется. Пароль БД должен состоять из букв и цифр: он подставляется в адрес подключения.

2. Для работы за HTTPS-прокси добавьте туда же:

   ```
   ALLOWED_ORIGINS=https://game.example.com
   HTTPS_ONLY=true
   TRUST_PROXY=1
   ```

3. Запустите:

   ```bash
   docker compose up -d --build --wait server
   ```

Сервер слушает только `127.0.0.1:8080`: наружу его должен отдавать прокси с HTTPS. Пример для Caddy, который сам получает сертификат и передаёт WebSocket:

```
game.example.com {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8080
}
```

`encode` сжимает ответы: сам сервер этого не делает. Кэшированием сервер управляет сам: файлы из `/assets/` браузер хранит год, а страницу каждый раз запрашивает заново, поэтому обновление видно сразу.

Не включайте `TRUST_PROXY`, если прокси нет: тогда клиент сможет подделать свой IP и обойти лимиты.

**Обновление:** получите новый код и повторите команду запуска, миграции применятся сами. При остановке сервер закрывает WebSocket с кодом 1012, дожидается сохранения начатых ходов (до 10 секунд), а клиенты переподключаются сами. Перед обновлением сделайте копию БД:

```bash
docker compose exec -T postgres pg_dump -U postgres -Fc cardgame > cardgame.dump
```

## Без Docker

Соберите `make build`, примените `make migrate` и запускайте `./server` из каталога, где лежит `web/dist`. Обязательные в production переменные — в [API.md](API.md#переменные-окружения).

## Соединения с БД

Сервер держит до `DB_MAX_OPEN_CONNS` (25) соединений и ещё одно для уведомлений о сессиях. Сумма по всем серверам должна быть меньше `max_connections` PostgreSQL (по умолчанию 100). Если под нагрузкой растёт `db_client_operation_duration_seconds_count{db_operation_name="sql.conn.prepare"}`, соединения открываются заново: увеличьте `DB_MAX_IDLE_CONNS`.

## Проверки состояния

| Адрес | Что значит `200` | Для чего |
|-------|------------------|----------|
| `/live` | Процесс отвечает. БД не проверяется. | Перезапуск зависшего процесса (liveness) |
| `/ready` | БД отвечает быстрее 2 секунд, иначе `503`. | Направлять ли запросы на сервер (readiness) |
| `/health` | То же, что `/ready`; прежнее имя. | Совместимость |

Не перезапускайте сервер по `/ready`: недоступную БД это не исправит, а партии прервёт.

## Логи

`LOG_LEVEL`: `debug`, `info` (по умолчанию), `warn` или `error`. При `ENV=production` логи пишутся в stdout в JSON. Подробнее — [STRUCTURED_LOGGING.md](STRUCTURED_LOGGING.md).

### Ошибки веб-клиента

Непредвиденные ошибки в браузере игроков попадают в лог сервера с текстом `Client error`: `category`, `client_message`, `stack`, `browser`. Сторонние сервисы не используются. Место ошибки в `stack` указано по собранному файлу, например `/assets/index-a1b2.js:1:2345`; исходную строку даёт карта `web/dist/assets/index-a1b2.js.map` той же сборки. Отключается через `CLIENT_ERROR_REPORTS=false`.

## Метрики

Выключены, пока не задан `METRICS_ADDR`, например `127.0.0.1:9090`. Метрики в формате Prometheus отдаются по `/metrics` на этом **отдельном** адресе: не открывайте его наружу. В `compose.yaml` он доступен только контейнерам той же сети (`server:9090`).

| Метрика | Что показывает |
|---------|----------------|
| `cardsgo_websocket_connections` | Открытые соединения |
| `cardsgo_websocket_refused_total{reason}` | Отказы в соединении: `auth` — вход не подтверждён, `ip_limit` — лимит на адрес |
| `cardsgo_websocket_slow_clients_total` | Соединения, закрытые из-за того, что клиент не успевал читать сообщения |
| `cardsgo_games_active` | Незавершённые партии в БД. Пропадает, если БД не отвечает |
| `cardsgo_games_started_total`, `cardsgo_games_finished_total` | Начатые и завершённые партии |
| `cardsgo_panics_total` | Перехваченные паники в сообщениях игроков и фоновых задачах. Каждая — ошибка в коде, стек записан в лог (`Panic recovered`) |
| `cardsgo_client_errors_total{category}` | Ошибки, о которых сообщил веб-клиент. Адрес открыт всем, поэтому число можно накрутить |
| `cardsgo_action_duration_seconds{action}` | Время обработки сообщения игрока вместе с сохранением. `give_up` включает намеренную паузу около 0,1 с |
| `http_server_request_duration_seconds{http_route,http_request_method,http_response_status_code}` | Запросы к `/api/`: число и время |
| `db_client_operation_duration_seconds{db_operation_name}` | Время операций с БД |
| `go_*`, `process_*` | Память, горутины, процессор |

Полезные запросы:

```promql
# 95 % ходов обрабатываются быстрее
histogram_quantile(0.95, sum by (le) (rate(cardsgo_action_duration_seconds_bucket{action=~"play_card|end_turn|pickup"}[5m])))

# неудачные входы в секунду
sum(rate(http_server_request_duration_seconds_count{http_route="/api/login",http_response_status_code="401"}[5m]))

# ошибки сервера в секунду
sum(rate(http_server_request_duration_seconds_count{http_response_status_code=~"5.."}[5m]))
```

## Трассировка

Выключена, пока не задан `OTEL_EXPORTER_OTLP_ENDPOINT` — адрес коллектора OpenTelemetry (OTLP по HTTP), например `http://localhost:4318`. Работают и остальные стандартные переменные: `OTEL_SERVICE_NAME`, `OTEL_TRACES_SAMPLER`, `OTEL_EXPORTER_OTLP_HEADERS`.

Трасса создаётся на каждый запрос к `/api/`, сообщение игрока и истёкший ход, внутри неё видны операции с БД. Значения параметров запросов в трассы не попадают. Заголовки трассировки от клиентов не учитываются. Под нагрузкой ограничьте долю трасс:

```
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```

В записи логов, относящиеся к сохранённой трассе, добавляется `trace_id`.
