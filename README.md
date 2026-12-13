# ai-guard-gateway — шлюз к LLM с фокусом на безопасность

Слоёная архитектура (cmd / internal / pkg: delivery → service → provider)
+ защитный слой: аутентификация, лимиты, PII-маскирование, аудит.

## Что умеет (MVP)

- **API в формате OpenAI**: `POST /v1/chat/completions` (+ алиас `/chat/completions`).
- **Провайдеры** (фабрика по `PROVIDER`):
  - `mock` — эхо последнего сообщения, для тестов без ключей;
  - `openai` — api.openai.com;
  - `kimi` (алиас `moonshot`) — https://api.moonshot.cn/v1, Moonshot-совместимый API.
  Все реальные провайдеры идут через один OpenAI-совместимый клиент
  (`pkg/provider/openai.go`), различие — только base URL, который всегда
  можно переопределить через `UPSTREAM_BASE_URL`.
- **Guardrails-пайплайн** (интерфейс `Filter`): PII-фильтр маскирует email,
  телефоны РФ и карты в `user`/`system`-сообщениях до отправки провайдеру;
  `guardrails.ErrBlocked`/`BlockedError` — блокирующие фильтры: эвристики +
  ML-скорер (`InjectionFilter` + сайдкар `classifier/`) с режимами `log`/`block`.
- **Аутентификация**: `AUTH_MODE=static` (ключи из `API_KEYS`) или `db`
  (таблица `api_keys`; в БД только sha256-хеш, доступ через репозиторий).
- **Репозитории на go-jet**: `internal/repo` — типизированные запросы без
  ручных SQL-строк. Определения таблицы/колонок написаны вручную
  (эквивалент jet-генерации); при росте схемы можно переключиться на
  `jet`-генератор по живой базе.
- **Миграции**: `internal/migrations` — embedded .sql, применение в
  транзакции, журнал в `schema_migrations`. Запускаются при старте шлюза.
- **Rate limiting** per-key (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`).
- **Аудит** (`pkg/audit`): метаданные запросов в `request_logs` (PostgreSQL)
  или в stdout, если БД не задана.
- Ключ провайдера (`UPSTREAM_API_KEY`) никогда не покидает шлюз.

## Блокирующие фильтры: детекция промпт-инъекций

- **Эвристика** (`internal/guardrails/injection.go`): взвешенный скоринг правил
  в user-сообщениях — прямые оверрайды EN/RU, выуживание системного промпта,
  структурные маркеры (`<|im_start|>`, `</system>`), обфускация (zero-width,
  base64) и попытки эксфильтрации секретов (URL + ключ/пароль).
- **Два режима** (`GUARDRAILS_MODE`):
  - `log` (по умолчанию) — shadow mode: решения пишутся в аудит, запросы проходят;
  - `block` — при превышении порога `GUARDRAILS_INJECTION_THRESHOLD` (суммарный
    вес правил, по умолчанию 2.0) запрос отклоняется с 400 и перечнем правил.
- Системные промпты фильтр не сканирует (высокий риск ложных срабатываний);
  tool-выводы и RAG-контекст — следующий этап (indirect injection).
- Аудит: колонки `request_logs.blocked_reason` и `request_logs.guardrails_mode`
  (миграция `0002_guardrails.sql`).
- Следующий шаг по классификатору: Python-сайдкар с Llama Prompt Guard 2 86M
  (multilingual) и слияние эвристик с ML-скорингом.

## Блокирующие фильтры: детекция промпт-инъекций

- **Эвристика** (`internal/guardrails/injection.go`): взвешенный скоринг правил
  в user-сообщениях — прямые оверрайды EN/RU, выуживание системного промпта,
  структурные маркеры (`<|im_start|>`, `</system>`), обфускация (zero-width,
  base64) и попытки эксфильтрации секретов (URL + ключ/пароль).
- **Два режима** (`GUARDRAILS_MODE`):
  - `log` (по умолчанию) — shadow mode: решения пишутся в аудит, запросы проходят;
  - `block` — при превышении порога `GUARDRAILS_INJECTION_THRESHOLD` (суммарный
    вес правил, по умолчанию 2.0) запрос отклоняется с 400 и перечнем правил.
- Системные промпты фильтр не сканирует (высокий риск ложных срабатываний);
  tool-выводы и RAG-контекст — следующий этап (indirect injection).
- Аудит: колонки `request_logs.blocked_reason` и `request_logs.guardrails_mode`
  (миграция `0002_guardrails.sql`).
- Следующий шаг по классификатору: Python-сайдкар с Llama Prompt Guard 2 86M
  (multilingual) и слияние эвристик с ML-скорингом.

## Этап 2: ML-классификатор (Python-сайдкар)

- **Сайдкар `classifier/`**: FastAPI + transformers, `POST /classify` ->
  `{"score": 0..1}`. По умолчанию `meta-llama/Llama-Prompt-Guard-2-86M`
  (multilingual; нужен HF_TOKEN с принятой лицензией Llama Community License).
  Модель идёт к модели: `HF_MODEL_ID` можно заменить на
  `protectai/deberta-v3-base-prompt-injection-v2` (EN, Apache 2.0, без токена).
- **Режим STUB=1**: детерминированный заглушечный скорер без загрузки весов —
  для интеграционных тестов шлюза и CI без ML-зависимостей.
- **Слияние решений** (Go, `InjectionFilter.WithOracle`):
  - `score >= GUARDRAILS_INJECTION_ML_BLOCK` (0.9) — блокировка сразу (`ml_high`);
  - `0.5 <= score < mlBlock` — бонус к эвристическому весу:
    `bonus = (score - 0.5) / 0.4 * 2.0` (`ml_boost_<score>`), т.е. уверенная
    модель снижает порог эвристик;
  - ниже 0.5 — без эффекта.
- **Fail-open**: сайдкар недоступен или медленнее `INJECTION_CLASSIFIER_TIMEOUT_MS`
  (2 с) — работают эвристики. Circuit breaker: 5 подряд неудач открывают
  на 30 с, чтобы не долбить мёртвый сервис.
- Длинные тексты: окна по 512 токенов с перекрытием, максимум скоринга по окнам.
- Важно: детекторы не панацея — на агентских бенчмарках (AgentDojo) даже
  сильные модели дают ~69% детекции, поэтому block-режим стоит включать после
  накопления shadow-статистики.

## Структура

```
cmd/gateway/          точка входа: конфиг, миграции, провайдер, middleware, запуск
internal/config/      конфигурация из переменных окружения
internal/guardrails/  Filter-интерфейс, Pipeline, PII-фильтр,
                      эвристика промпт-инъекций + ML-скорер (BlockedError, Decision, MLOracle)
classifier/           Python-сайдкар ML-классификатора (FastAPI, STUB-режим),
                      эвристика промпт-инъекций (BlockedError, Decision)
internal/middleware/  аутентификация (static/db) и rate limit для gin
internal/migrations/  embedded .sql-миграции + мигратор
internal/repo/        репозитории на go-jet (api_keys)
internal/server/      module.go (сборка), service/ (бизнес-логика),
                      delivery/http/ (api/DTO, handler, routes)
pkg/audit/            аудит в PostgreSQL / stdout
pkg/provider/         интерфейс, mock, OpenAI-совместимый клиент, фабрика
```

## Быстрый старт

```bash
cp .env.example .env     # API_KEYS и (опционально) UPSTREAM_API_KEY + PROVIDER
docker compose up --build
curl http://localhost:8080/healthz
```

Локально:

```bash
go build -o bin/gateway ./cmd/gateway
API_KEYS=gw_dev_key_1 ./bin/gateway        # mock-провайдер
PROVIDER=kimi UPSTREAM_API_KEY=sk-... ./bin/gateway   # Kimi через Moonshot API
```

```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer gw_dev_key_1" \
  -H "Content-Type: application/json" \
  -d '{"model":"kimi-k2-instruct","messages":[{"role":"user","content":"Привет!"}]}'
```

## Переменные окружения

| Переменная | По умолчанию | Описание |
|---|---|---|
| `LISTEN_ADDR` | `:8080` | адрес прослушивания |
| `PROVIDER` | `openai` (если есть ключ) | `mock`, `openai`, `kimi` |
| `UPSTREAM_BASE_URL` | пресет провайдера | переопределение base URL |
| `UPSTREAM_API_KEY` | — | ключ провайдера; пусто → mock |
| `DATABASE_URL` | — | DSN PostgreSQL; пусто → аудит в stdout, auth=static |
| `AUTH_MODE` | `static` | `static` или `db` |
| `API_KEYS` | — | клиентские ключи для static-режима |
| `RATE_LIMIT_RPS` | `5` | запросов в секунду на ключ |
| `RATE_LIMIT_BURST` | `20` | всплеск на ключ |

## Добавление ключа в БД (db-режим)

```sql
SELECT encode(sha256(convert_to('ВАШ_КЛЮЧ', 'UTF8')), 'hex') AS key_hash;
INSERT INTO api_keys (id, key_hash, name) VALUES ('key-1', '...', 'demo');
```

## Проверено

- `go vet`, `go build`, `go test ./...` — без ошибок; тест проверяет SQL,
  собираемый go-jet для репозитория api_keys.
- Smoke-тест: 401 без/с неверным ключом; PII замаскирован до провайдера;
  rate limit при burst=2: 2×200, далее 429; аудит в stdout; оба пути
  (/v1/chat/completions и /chat/completions).

## Роадмап

1. Блокирующие фильтры: детекция промпт-инъекций (эвристики + классификатор).
2. Стриминг: `StreamChat` + SSE-эндпоинт.
3. Движок политик (YAML/Rego): модели, лимиты, домены.
4. Redis rate limit для нескольких реплик.
5. Роутинг по моделям: разные модели → разные провайдеры.
6. Red team-режим: корпуса атак против шлюза.
