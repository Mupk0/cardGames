# Развёртывание и наблюдение

Описан запуск **одного** экземпляра сервера: состояние соединений, блокировки партий и лимиты живут в памяти процесса, а при старте очищается лобби. Второй экземпляр на той же БД запускать нельзя.

## Сервер с Docker Compose

`compose.yaml` поднимает PostgreSQL, применяет миграции и запускает сервер вместе с собранным клиентом. `compose.prod.yaml` добавляет настройки production и ротацию логов. HTTPS принимает nginx, установленный на той же машине, и передаёт запросы на `127.0.0.1:8080`.

### Первый запуск

Нужны Linux с Docker и Compose, около 2 ГБ памяти для сборки, nginx и сертификат для домена.

1. Склонируйте репозиторий на сервер и создайте `.env`:

   ```bash
   cp -n deploy/env.production.example .env && chmod 600 .env
   ```

2. Заполните в нём `DOMAIN`, `POSTGRES_PASSWORD` и `JWT_SECRET`; команды для секретов указаны в самом файле. Пароль БД задаётся при первом запуске и сам потом не меняется. Он должен состоять из букв и цифр: он подставляется в адрес подключения.

3. Запустите игру и проверьте, что `curl http://127.0.0.1:8080/ready` отвечает `ok`:

   ```bash
   ./deploy/deploy.sh
   ```

4. Подключите nginx, указав свой домен:

   ```bash
   sed 's/game\.example\.com/ВАШ_ДОМЕН/g' deploy/nginx/cardsgo.conf | sudo tee /etc/nginx/conf.d/cardsgo.conf
   ```

   Проверьте в этом файле `ssl_certificate` и `ssl_certificate_key`: указаны пути Let's Encrypt. Если для домена уже есть блок `server` (его покажет `sudo nginx -T | grep -n server_name`), не оставляйте два: перенесите `location /` и `gzip` в существующий, а `map` положите рядом с ним, вне `server`. Затем:

   ```bash
   sudo nginx -t && sudo systemctl reload nginx
   ```

5. Проверьте `https://<домен>/ready`: ответ `ok`. Если сертификат от certbot, проверьте и его продление с новым конфигом: `sudo certbot renew --dry-run`.

Сам сервер слушает только `127.0.0.1:8080`, PostgreSQL и метрики наружу не опубликованы.

### Обновление

Та же команда `./deploy/deploy.sh`: она получает код текущей ветки, собирает образ, сохраняет копию БД, применяет миграции и перезапускает сервер. При остановке сервер закрывает WebSocket с кодом 1012, дожидается сохранения начатых ходов (до 10 секунд), а клиенты переподключаются сами. Ходы, начатые до перезапуска, получают полное время заново. На несколько секунд перезапуска nginx отвечает `502`.

Версия PostgreSQL задана в `compose.yaml` (17). Не меняйте старшую версию простой заменой числа: новый PostgreSQL не запустится на файлах прежнего, данные нужно переносить через резервную копию.

### Резервные копии

`./deploy/backup.sh` сохраняет БД в `backups/` и удаляет копии старше 14 дней (`BACKUP_DAYS`). Для ежедневных копий добавьте в `crontab -e`, указав свой путь:

```
0 4 * * * /opt/cardsgo/deploy/backup.sh
```

Копии лежат на том же диске: регулярно забирайте их на другую машину. Восстановление **заменяет текущие данные**:

```bash
docker compose stop server
docker compose exec -T postgres pg_restore -U postgres -d cardgame --clean --if-exists --single-transaction < backups/cardgame-ДАТА.dump
docker compose up -d --wait server
```

### Что должен делать прокси

Другой прокси вместо nginx должен передавать WebSocket (`/ws`), добавлять адрес клиента в `X-Forwarded-For` и сжимать ответы: сам сервер этого не делает. Если перед nginx стоит ещё один прокси, например Cloudflare, настройте в nginx `real_ip`, иначе лимиты на адрес станут общими для многих игроков. Кэшированием сервер управляет сам: файлы из `/assets/` браузер хранит год, а страницу каждый раз запрашивает заново.

`compose.prod.yaml` включает `TRUST_PROXY`. Не включайте его, если прокси нет: тогда клиент сможет подделать свой IP и обойти лимиты.

## Без Docker

Соберите `make build`, примените `make migrate` и запускайте `./server` из каталога, где лежит `web/dist`. Обязательные в production переменные — в [API.md](API.md#переменные-окружения).

## Клиент и API на разных хостах

Если API и WebSocket живут не там, где страница, задайте при сборке клиента (в `web/.env.production` или окружении) переменные Vite:

- `VITE_API_ORIGIN` — адрес API без завершающего слэша, например `https://api.example.com`. Пустое значение — тот же адрес, что у страницы.
- `VITE_WS_ORIGIN` — адрес WebSocket без пути, например `wss://api.example.com`. По умолчанию берётся хост страницы.

Если хосты на одном сайте (например, `game.example.com` и `api.example.com`), достаточно добавить адрес страницы в `ALLOWED_ORIGINS`. Для разных сайтов нужны настройки cookie из [API.md](API.md#post-apirefresh). CSP сервера разрешает соединения только с ним самим: если страницу отдаёт он же, а API находится на другом хосте, дополните политику в `internal/util/middleware.go`.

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

Непредвиденные ошибки в браузере игроков попадают в лог сервера с текстом `Client error`: `category`, `client_message`, `stack`, `browser`. Сторонние сервисы не используются. Место ошибки в `stack` указано по собранному файлу, например `/assets/index-a1b2.js:1:2345`; карта кода не публикуется, чтобы не раскрывать исходники. Чтобы найти исходную строку, соберите тот же коммит с картой в отдельную папку: `cd web && npx vite build --sourcemap --outDir /tmp/cardsgo-map`. Отключается через `CLIENT_ERROR_REPORTS=false`.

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
