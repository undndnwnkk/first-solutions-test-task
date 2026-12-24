# Тестовое задание "Простые решения"

[![CI](https://github.com/undndnwnkk/first-solutions-test-task/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/undndnwnkk/first-solutions-test-task/actions/workflows/ci.yml)
[![coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/undndnwnkk/first-solutions-test-task/badges/coverage.json)](https://github.com/undndnwnkk/first-solutions-test-task/actions/workflows/ci.yml)

> **In English:** a take-home assignment. A Go worker collects BTC and ETH index prices from the Deribit exchange every minute through an asynq queue on Redis and stores them in PostgreSQL. A separate API serves them. `make up` starts everything. The README is in Russian and explains each design decision, along with what I'd improve.

Сервис раз в минуту забирает индексные цены `btc_usd` и `eth_usd` с биржи [Deribit](https://docs.deribit.com/), сохраняет их в PostgreSQL и отдаёт через HTTP API

Тестовое задание выполнено на Go вместо Python

## Содержание

- [Возможности](#возможности)
- [Быстрый старт](#быстрый-старт)
- [API](#api)
- [Архитектура](#архитектура)
- [Конфигурация](#конфигурация)
- [Локальная разработка](#локальная-разработка)
- [Тесты и CI](#тесты-и-ci)
- [Design decisions](#design-decisions)
- [Использование ИИ](#использование-ии)
- [Что можно улучшить](#что-можно-улучшить)

## Возможности

- С заданной периодичностью идет сбор `btc_usd` и `eth_usd` с Deribit. По умолчанию раз в минуту, но периодичность можно поменять самому
- Хранение тикера, цены и UNIX-времени в PostgreSQL в одной таблице prices
- HTTP API из трёх GET-методов, указанных в тестовом задании, с обязательным параметром `ticker`
- Спецификация [OpenAPI 3.1](api/openapi.yaml) и Swagger UI
- Запуск всей системы одной командой через Docker Compose
- Unit-тесты, интеграционные тесты репозитория, GitHub Actions CI с линтерами, тестами и сборкой образа

## Быстрый старт

Запуск при помощи Docker Compose

```bash
git clone https://github.com/undndnwnkk/first-solutions-test-task.git
cd first-solutions-test-task
make up
```

Без `make` то же самое: `docker compose up -d --build`. Можно заполнить .env файл по примеру из .env.example, либо можно этого не делать, т.к. в коде выставлены настройки по умолчанию

Поднимутся пять контейнеров:

| Сервис | Что делает |
|---|---|
| `db` | PostgreSQL 17 |
| `redis` | брокер очереди задач |
| `migrate` | применяет миграции и завершается |
| `worker` | по расписанию собирает цены с Deribit |
| `api` | HTTP API на `localhost:8080` |

> Первый сбор цен происходит **через минуту** после старта, а не сразу. До этого `latest` вернёт 404, а списки будут пустыми

```bash
curl "localhost:8080/api/v1/prices/latest?ticker=btc_usd"
```
```json
{"ticker":"btc_usd","price":"60143.48","timestamp":1796201430}
```

Еще пара полезных команд:

```bash
make logs     # логи api и worker
make docs     # Swagger UI на http://localhost:8081
make down     # остановить
make reset    # остановить и удалить данные
```

## API

Полное описание: [api/openapi.yaml](api/openapi.yaml). Посмотреть его в браузере можно через `make docs`

| Метод | Путь | Параметры | Ответ |
|---|---|---|---|
| GET | `/api/v1/prices` | `ticker` | все цены по тикеру, от старых к новым |
| GET | `/api/v1/prices/latest` | `ticker` | последняя цена |
| GET | `/api/v1/prices/range` | `ticker`, `from`, `to` | цены за интервал `from <= timestamp <= to` |
| GET | `/health` | - | `{"status":"ok"}` |

Все параметры обязательны. `ticker` принимает значения из настройки `TICKERS` (по умолчанию стоят `btc_usd` и `eth_usd`). `from` и `to` задаются в UNIX-секундах, обе границы включаются в интервал

### Формат ответа

```bash
curl "localhost:8080/api/v1/prices?ticker=eth_usd"
```
```json
{
  "prices": [
    {"ticker": "eth_usd", "price": "1684.02", "timestamp": 1796200956},
    {"ticker": "eth_usd", "price": "1684.05", "timestamp": 1796201016}
  ]
}
```

```bash
curl "localhost:8080/api/v1/prices/range?ticker=btc_usd&from=1796200000&to=1796210000"
```
```json
{"prices": [{"ticker": "btc_usd", "price": "60155.55", "timestamp": 1796200956}]}
```

- `price` передаётся **строкой**, чтобы не терять точность (см. [Design decisions](#design-decisions))
- `timestamp` - UNIX-время в секундах, UTC
- Пустой результат - это `{"prices": []}` со статусом 200, а не ошибка

### Ошибки

Тело ошибки всегда такое: `{"error": "сообщение"}`

| Статус | Когда | Пример |
|---|---|---|
| 400 | нет обязательного параметра | `query parameter "ticker" is required` |
| 400 | тикер не из списка `TICKERS` | `unsupported ticker: "super_ticker"` |
| 400 | `from`/`to` не целое число или вне диапазона | `query parameter "from" must be a unix timestamp in seconds from 0 to 253402300799` |
| 400 | `from` больше `to` | `invalid time range: from 20 is after to 10` |
| 404 | у тикера ещё нет ни одной цены (только `latest`) | `get latest btc_usd price: price not found` |
| 405 | метод не GET | - |
| 500 | внутренняя ошибка | `internal server error`, подробности пишутся только в лог |

## Архитектура

![Архитектура](first-solutions.png)

`worker` и `api` - это два отдельных процесса, напрямую они друг с другом не общаются, общая у них только база

**Worker.** Scheduler раз в минуту кладет в Redis по задаче на каждый тикер, server их забирает, а `PriceCollector` идет в Deribit за ценой и сохраняет ее в базу. Если что-то упало, asynq повторит задачу с увеличивающейся задержкой

**API.** Хендлер разбирает параметры, `PriceQuery` проверяет тикер и интервал, репозиторий делает SELECT, и хендлер отдает результат в JSON

### Схема БД

```sql
CREATE TABLE prices (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticker     TEXT           NOT NULL,
    price      NUMERIC(20, 8) NOT NULL,
    fetched_at BIGINT         NOT NULL
);

CREATE INDEX idx_prices_ticker_fetched_at ON prices (ticker, fetched_at);
```

## Конфигурация

Все настройки задаются переменными окружения. Для локального запуска их удобно положить в `.env` (шаблон - [.env.example](.env.example)), Makefile подхватывает его автоматически. Но как я говорил ранее, это не обязательно

| Переменная | По умолчанию | Описание |
|---|---|---|
| `POSTGRES_DSN` | - | **обязательная**, строка подключения к PostgreSQL. В Docker собирается автоматически |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `TICKERS` | `btc_usd,eth_usd` | какие индексы собирать и отдавать через API |
| `LOG_LEVEL` | `INFO` | `DEBUG`, `INFO`, `WARN`, `ERROR` на выбор |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера |
| `HTTP_*_TIMEOUT` | | таймауты HTTP-сервера, значения можно посмотреть в .env.example |
| `DERIBIT_BASE_URL` | `https://www.deribit.com/api/v2` | базовый URL API Deribit |
| `DERIBIT_TIMEOUT` | `5s` | таймаут запроса к Deribit |
| `WORKER_SCHEDULE` | `@every 1m` | расписание сбора: cron-выражение или `@every <duration>` |
| `WORKER_CONCURRENCY` | `2` | сколько задач выполняется параллельно |
| `WORKER_TASK_TIMEOUT` | `30s` | максимальное время одной задачи |
| `WORKER_MAX_RETRY` | `3` | сколько раз повторять задачу при ошибке |
| `WORKER_RETRY_DELAY` | `5s` | шаг задержки между повторами: 5s, 10s, 15s |
| `WORKER_SHUTDOWN_TIMEOUT` | `10s` | сколько ждать текущие задачи при остановке |

Для docker-compose еще есть `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` (по умолчанию `prices`/`postgres`/`postgres`) и порты на хосте: `POSTGRES_PORT` (5432), `API_PORT` (8080), `DOCS_PORT` (8081)

## Локальная разработка

Если хочется запускать код без докера (Postgres и Redis все равно поднимаются в нем):

```bash
cp .env.example .env
make infra-up       # только db и redis
make migrate-up
make run-worker     # в одном терминале
make run-api        # в другом
```

Для этого нужны Go 1.26 и [goose](https://github.com/pressly/goose) v3.28.0, а для линтера golangci-lint v2.12.2. Перед коммитом я прогоняю `make check` (линтер, `go mod tidy`, тесты, сборка), все остальные цели можно посмотреть через `make help`

## Тесты и CI

```bash
make check              # lint + tidy + unit-тесты + сборка
make test-integration   # нужен запущенный Postgres (make infra-up)
```

Unit-тесты есть на конфиг, клиент Deribit, сервисы, обработчик задачи и HTTP-хендлеры. Клиент Deribit проверяется на `httptest`-сервере, так что реальная сеть для тестов не нужна, там же проверяются кривые ответы: HTML вместо JSON, `null`, ноль и отрицательная цена. В хендлерах сравнивается тело ответа целиком, плюс отдельно проверяется, что при 500 наружу не уходят подробности ошибки

Интеграционные тесты репозитория ходят в настоящий PostgreSQL. Каждый тест работает в транзакции, которая в конце откатывается, так что данные в базе не меняются

Отдельно я прогонял API через [Schemathesis](https://schemathesis.readthedocs.io/): он сам генерирует запросы по `openapi.yaml` и проверяет, что ответы совпадают со схемой. Так нашелся баг с переполнением времени, про него ниже

CI работает на GitHub Actions ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) и запускается на каждый пуш в `main` и на pull request. Три этапа: lint (golangci-lint, линтер спецификации Redocly и `go mod tidy`), test (unit-тесты с `-race` и интеграционные с Postgres в services) и build (`go build` и сборка Docker-образа). После тестов в `main` процент покрытия публикуется в ветку `badges`, откуда его берет бейдж coverage

## Design decisions

### Стек

**Go вместо Python.** Задание рассчитано на FastAPI, Celery и aiohttp. Но т.к. я Go-разработчик, то почитав про эти технологии, подобрал им аналоги на Go:

- **`net/http` вместо FastAPI.** Стандартный роутер умеет маршруты вида `GET /api/v1/prices`, сам отвечает 405 на чужие методы, и для трёх ручек сторонний фреймворк не нужен. Можно было бы использовать gin или chi, но я посчитал это для данной задачи излишеством
- **`net/http` вместо aiohttp** для клиента Deribit. В Go каждый запрос и так выполняется в своей горутине, отдельная асинхронная библиотека не нужна
- **[asynq](https://github.com/hibiken/asynq) вместо Celery.** Самой похожей на Celery по моему мнению является библиотека asynq: у нее брокер в Redis, есть ретраи, задачи по расписанию (`Scheduler`) и таймауты. Можно было также использовать `time.Ticker` из стандартной библиотеки Go, но в нем нет ретраев и он не переживает рестарт. Еще как вариант был River, он хранит очередь прямо в PostgreSQL, и тогда был бы шанс выполнить необязательное требование про 2 контейнера, но он уже меньше похож на Celery, поэтому итоговым выбором стал именно `asynq`

**5 контейнеров.** Так как я в любом случае вышел за требование про 2 контейнера, у меня их по итогу получилось 5: одноразовый `migrate`, который просто накатывает миграции, `db` с PostgreSQL, `redis` для работы `asynq`, а основное приложение я поделил на 2 контейнера, `api` и `worker`, так как у них разные нагрузки и для будущего масштабирования это удобно

### Данные

**`NUMERIC(20, 8)` и `shopspring/decimal` вместо `float64`.** Стандартный выбор при работе с деньгами, т.к. decimal всегда точнее float. По этой же причине в JSON цена отдается строкой, а не числом, иначе клиент на JS сам превратит ее во float

**`fetched_at BIGINT` вместо `TIMESTAMPTZ`.** Задание требует UNIX-время, так что храню просто число секунд, без всяких часовых поясов. Минус в том, что в `psql` время без `to_timestamp(fetched_at)` не прочитать. Сохраняется момент, когда цену получил наш сервис, а не время с биржи

**Индекс `(ticker, fetched_at)`** один на все три запроса: везде фильтр по тикеру и сортировка или диапазон по времени

**Миграции через [goose](https://github.com/pressly/goose)** в отдельном одноразовом контейнере, а не при старте приложения. Так сервисам не нужно конкурировать за миграции, а если миграции не поднимутся, то сервисы попросту не запустятся

### Сбор цен

**Отдельная задача на каждый тикер.** Если Deribit не ответил по `eth_usd`, это не мешает сохранить `btc_usd`, и ретраи у тикеров независимы друг от друга

**Ретраи.** До `WORKER_MAX_RETRY` повторов, задержка растет линейно: 5, 10, 15 секунд. Задачу с некорректным наполнением повторять бессмысленно, поэтому она сразу помечается `SkipRetry`

**At-least-once.** asynq гарантирует, что задача выполнится как минимум 1 раз, а если воркер упадет между записью в БД и подтверждением задачи, то задача выполнится еще раз и цена задублируется. От этого можно "защититься" уникальным индексом, чтобы повторная вставка просто ничего не делала, но я этого делать не стал, т.к. шанс такой ситуации очень мал

**Scheduler в одном экземпляре.** Если запустить двух воркеров, то задачи будут ставиться дважды, поэтому для горизонтального масштабирования стоит либо вынести scheduler в отдельный процесс (один на всех), либо ставить задачи с `asynq.Unique`

### API

**Белый список тикеров.** Тикеры берутся из конфига и проверяются в сервисе, а не в хендлере, потому что это бизнес-правило, а не HTTP. На неизвестный тикер API отвечает 400, а не пустым списком, иначе непонятно: такого тикера нет или по нему еще нет данных

**Диапазон `from`/`to` ограничен до конца 9999 года.** Это нашлось как раз Schemathesis'ом: если передать огромное число, `time.Time` переполнялся и запрос отклонялся как `from > to`

**Нет пагинации.** `GET /api/v1/prices` отдаёт всю историю, а при сборе раз в минуту это около 525 тысяч строк в год на тикер. Здесь я бы добавил пагинацию, например курсорную

### Код и инфраструктура

- **Без глобальных переменных.** Требование выполнено, в CI даже стоит линтер `gochecknoglobals`, который их ищет
- **Graceful shutdown.** По SIGTERM API доотвечает на текущие запросы, а воркер доделывает текущие задачи, таймауты на это настраиваются. В compose `stop_grace_period` больше этих таймаутов, чтобы докер не прибил процесс раньше времени
- **Fail fast.** При старте сразу пингуются Postgres и Redis, если чего-то нет, процесс падает с понятной ошибкой, а не висит мертвым
- **Логи в JSON** через `log/slog`, логи asynq тоже идут туда через небольшой адаптер

## Использование ИИ
Я использовал Claude Code для:
1) Автоматическое ревью перед коммитом на gitlab
2) Общался с ним по поводу выбора аналога Celery, собрав все за и против я выбрал asynq
3) Написание шаблонного CI и Makefile под мои технологии
4) Дописал 3 теста для проверки краевых случаев и тех, которые я не учел
5) Генерация шаблонных блоков README.md, которые я заполнил самостоятельно

Все остальное выполнял своими руками

## Что можно улучшить

- Пагинация в `GET /api/v1/prices`
- Уникальный индекс `(ticker, fetched_at)` против дублей при повторном выполнении задачи
- Метрики Prometheus: время ответа Deribit, количество ошибок и ретраев. Хотел добавить, но и так вылез за требование про 2 контейнера
- [testcontainers-go](https://golang.testcontainers.org/) для интеграционных тестов, чтобы не поднимать Postgres вручную
- CORS, чтобы в Swagger UI заработал Try it out (сейчас UI на другом порту и браузер блокирует запросы к API), ну и чтобы API можно было дергать с фронта
