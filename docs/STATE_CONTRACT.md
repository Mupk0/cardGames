# Контракт согласованности состояния игры

База данных — единственный источник правды для игровых данных. После сбоя процесса состояние раздачи **полностью** восстанавливается из БД при следующем `LoadGame` (например, на реконнекте игрока). Этот документ перечисляет, какие поля гарантированно актуальны в БД, и какие живут только в памяти процесса.

## Поля, которые ВСЕГДА актуальны в БД

После каждого вызова `persistGame` (`internal/ws/helper.go`) в `games` и `game_players` гарантированно записаны следующие поля:

### Таблица `games`

| Колонка | Что это | In-memory соответствие |
|---|---|---|
| `current_round` | Номер текущей раздачи | `GameModel.CurrentRound` / `GameState.round` |
| `current_player` | ID игрока, чей сейчас ход | `GameModel.CurrentPlayerID` |
| `attacker_id` | ID атакующего | `GameModel.AttackerID` |
| `defender_id` | ID защитника | `GameModel.DefenderID` |
| `phase` | Фаза раздачи (attack / defend / pickup / finished) | `GameModel.Phase` |
| `trump_card` | Козырная карта | `GameModel.TrumpCard` |
| `deck` | Оставшаяся колода (JSONB-массив) | `GameModel.Deck` |
| `pending_attacks` | Карты, выбранные атакующим, но ещё не положенные на стол (JSONB-массив) | `GameState.pendingAttacks` |
| `discarded_cards` | Биткa | `GameModel.DiscardedCards` |
| `table_cards` | Стол: пары «атака → защита». Пустая защита (`""`) означает «карта на столе, но ещё не отбита» (JSONB-объект) | `GameState.attackCards` |
| `last_defend_attack` | Последняя успешно отбитая атака — нужно для семантики «подкидывания после защиты» | `GameState.lastDefendAttack` |
| `last_defend_card` | Карта, которой отбили `last_defend_attack` | `GameState.lastDefendCard` |
| `winner` | ID проигравшего (Дурак); пусто, если игра идёт; пусто и `finished=true` — ничья | `GameModel.WinnerID` |
| `finished` | Флаг завершения игры | `GameModel.Finished` |
| `turn_start_time` | UTC-момент начала текущего хода (для таймаута) | `GameModel.TurnStartTime` |
| `created_at` | UTC-момент создания игры | `GameModel.StartTime` |

### Таблица `game_players`

| Колонка | Что это |
|---|---|
| `hand` | Текущая рука каждого игрока (JSONB-массив карт) |

### Таблица `players`

| Колонка | Что это |
|---|---|
| `connected` | Флаг, который сбрасывается на `false` для всех игроков при старте процесса (`db.ResetAllConnections`) |

## Поля, живущие только в памяти процесса

Эти данные не персистятся и допустимо теряются при рестарте — они не затрагивают игровую механику или восстанавливаются автоматически:

- `connections` (`internal/ws/connection_handler.go`) — открытые WebSocket-соединения.
- `pendingDisconnects` — окно reconnect-grace для дисконнектнувшихся игроков.
- Лимиты по IP, токен-бакеты, тикеры таймаутов, `appCtx`.
- Read-через TTL-кэши (`internal/db/read_cache.go`, `internal/auth/cache.go`) — наполняются по обращениям после рестарта.
- `GameState.missedTurns` — счётчик пропущенных подряд ходов. После рестарта обнуляется: у игроков снова есть время вернуться.
- `GameState.round` — дубль `GameModel.CurrentRound`, восстанавливается из БД через `newGameStateFromModel`.

## Правила, которые делают контракт работоспособным

1. **Единственная точка сохранения из ws-обработчиков — `persistGame(ctx, gameID, gm)`** (`internal/ws/helper.go`). Прямой вызов `db.SaveGame` из пакета `ws` запрещён — `persistGame` под `gs.Lock()` снимает консистентный снапшот `attackCards` / `pendingAttacks` / `lastDefend*` в `GameModel` и только потом пишет в БД. Это исключает класс ошибок «забыл скопировать поле».

2. **Любая мутация `attackCards` / `pendingAttacks` / `lastDefendAttack` / `lastDefendCard` / `Hand` / `Phase` обязана завершиться вызовом `persistGame` до возврата управления игроку.** Все существующие обработчики (`phase_handler.go`, `end_turn_handler.go`, `game_action_handler.go`, `turn_timeout.go`) этому правилу следуют.

3. **Гидратация in-memory `GameState` из `GameModel` живёт в одном месте — `newGameStateFromModel`** (`internal/ws/helper.go`). Им пользуется `ensureGameStateInitialized`. Это гарантирует, что после рестарта первый же `LoadGame` восстанавливает стол ровно в том виде, в каком он был зафиксирован последним `persistGame`.

4. **Партия завершается только через `finishGame`** (`internal/ws/helper.go`): финальное состояние, победы, поражения и рейтинг пишутся одной транзакцией. Завершённая партия неизменяема: повторное сохранение возвращает `db.ErrGameFinished`, поэтому при одновременном завершении результат засчитывается один раз.

5. **Каждое действие выполняется под блокировкой партии** (`internal/ws/game_lock.go`). Блокировка берётся до загрузки партии из БД (`lockPlayerGame`, для таймаута — `tryLockGame`) и держится, пока результат не сохранён и не разослан. `broadcastGameState` вызывают только под ней и передают ей партию ровно в том виде, в каком она загружена или только что сохранена (повторно из БД она не читается), в остальных местах — `sendCurrentGameState`. Блокировка не реентерабельна и действует внутри одного процесса.

6. **Если сохранить не удалось, состояние в памяти сбрасывается** (`persistGame`, `finishGame`), и следующее действие начинается с того, что записано в БД.

7. **Создание новой игры (`internal/lobby/lobby.go`) — единственный легитимный вызов `db.SaveGame` вне пакета `ws`**, потому что in-memory `GameState` для игры ещё не существует и снимать с него нечего; `table_cards` запишется как `{}`.

## Что можно потерять при сбое процесса

- Действие игрока в момент `T`, отправленное по WS, но ещё не дошедшее до `persistGame` (упало между мутацией in-memory и коммитом транзакции). Это покрывается транзакционностью `SaveGame`: либо изменение полностью записано, либо его нет — частичных применений нет.
- Промежуточная запись в логах / метриках процесса.

Восстановление выглядит для клиента так: после реконнекта он получает `game_state` с тем самым столом, теми же `pending_attacks` (карты — только у атакующего, у защитника их количество) и тем же `last_defended_pair`, что были видны до обрыва.
