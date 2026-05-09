# Веб-клиент: актуальная дорожная карта

Стек: **Vite 6**, **TypeScript**, точка входа `web/src/main.ts`, клиентский код в `web/src/js/**/*.ts`, виджеты в `web/src/widgets/`, типы в `web/src/gameTypes.ts` и `web/src/wsproto/`. Сборка и dev-сервер: `npm run dev` / `npm run build` в каталоге `web/`. Тесты: **Vitest** (`npm run test`).

Исторический черновик `web/FRONTEND_IMPROVEMENTS.md` описывал старый вариант на отдельных `.js` без сборщика; ниже — состояние по текущему репозиторию.

---

## Уже сделано (в коде)

| Направление | Где в репозитории |
|-------------|-------------------|
| Сборка и dev | `web/vite.config.ts`, `web/package.json` |
| TypeScript | все модули под `web/src/` |
| Toast вместо `alert()` | `web/src/js/notifications.ts` (в коде нет вызовов `alert()` для UX) |
| Централизованные ошибки | `web/src/js/errorHandler.ts` |
| Загрузка / блокировка кнопок | `web/src/js/loading.ts` |
| Валидация форм | `web/src/js/validation.ts` (+ тесты) |
| Конфиг из окружения Vite | `web/src/env.ts` |
| WebSocket и повтор подключения | `web/src/js/websocket.ts`, `web/src/js/websocketRetry.ts` |
| Состояние и наблюдатели | `web/src/js/state.ts`, `web/src/js/stateObservers.ts`, `web/src/js/uiStateObservers.ts` |
| Частичное обновление DOM (игра) | `web/src/js/gameUi/*.ts` (патчи стола, руки, HUD и т.д.) |
| Базовая a11y в разметке | `web/index.html` (skip-link, `main`, `aria-*` на ключевых блоках) |
| Юнит-тесты на часть логики | `web/src/js/*.test.ts`, `web/src/js/gameUi/*.test.ts` |

---

## Дальше (по приоритету смысла, не по «неделям»)

1. **Тесты:** расширить Vitest (критичные сценарии WS, рендер/патчи), при необходимости — контрактные тесты на парсинг сообщений (`wsMessageParse.ts`).
2. **E2E:** Playwright (или аналог) для входа, лобби, happy-path партии и реконнекта.
3. **A11y:** полный проход по интерактиву (фокус, роли, объявления динамики игры для screen reader), контраст — по мере дизайна.
4. **Мобильная вёрстка и тач:** доработка брейкпоинтов и жестов для карт (базовые стили: `web/src/styles.css`).
5. **Наблюдаемость:** опционально Sentry или аналог + лёгкие клиентские метрики (согласовать с приватностью).
6. **Продуктовые «полировки»:** i18n, тёмная/светлая тема, PWA, звук — по продуктовым приоритетам (объём большой, не блокирует ядро).

Серверные идеи (метрики, масштабирование, история партий) — в [RECOMMENDED_OPTIMIZATIONS.md](RECOMMENDED_OPTIMIZATIONS.md) и [IMPROVEMENTS.md](IMPROVEMENTS.md).

---

*Обновляйте этот файл при крупных изменениях фронта или закрытии пунктов.*
