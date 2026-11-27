# pynspd-go-rewrite: Go-клиент НСПД с сохранением протокола

- **Дата:** 2026-11-27
- **Область:** Go-библиотека `nspd` (HTTP-клиент, схемы, поиск, кэш, автогенерация)
- **Компоненты:** `nspd`, `nspd/geometry`, `nspd/cache/sqlite`, `nspd/cache/redis`, `internal/autogen`

## Контекст

Исходная библиотека `pynspd` (~5000 строк Python) реализует HTTP-протокол НСПД:
поиск по теме/слою, контур и точку, вкладки карточек, валидацию GeoJSON и
типизированные схемы слоёв. Задача — переписать её на Go в `gonspd`, сохранив
контракт именно с НСПД (эндпоинты, параметры, заголовки, коды ответов, CRS), но
с идиоматичным Go API. Python-специфичное (CLI, sync/async-пары, pydantic)
исключено по решению.

## Что изменено

Добавлено:

- `nspd/client.go`, `nspd/http.go`, `nspd/errors.go` — клиент, ретраи, маппинг
  статусов, прокси, DNS-fallback, `GONSPD_*`, `slog`, `errors.Is/As`.
- `nspd/cache.go`, `nspd/cache/sqlite`, `nspd/cache/redis` — кэш
  (`Storage`, memory/file/sqlite/redis), `RoundTripper`, TTL, `X-NSPD-Cache`.
- `nspd/geometry` — 6 типов GeoJSON, `Bounds`, `Intersects`, `ToMulti`,
  репроекция в `EPSG:4326` через `wgs84`; orb не протекает в публичный API.
- `nspd/properties.go`, `nspd/feature.go`, `nspd/layer_meta.go` — схемы,
  `Options` с `Extra`, `Date`, `FlexFloat`, `ID`, реестр слоёв, `Cast`.
- `nspd/api_search.go`, `api_contour.go`, `api_point.go`, `api_tabs.go`,
  `api_shortcuts.go` — поиск, контур (`iter.Seq2`), точка (WMS), вкладки,
  шорткаты.
- `internal/autogen` — снапшот (63 слоя, 36 `Options`, 215 полей) и генератор
  на `go:generate` + `text/template` + `go/format`, режим `-check`.
- `nspd/options_autogen.go`, `layers_autogen.go`, `layer_titles_autogen.go`.
- `.github/workflows/ci.yml`, задачи `mise.toml`, интеграционные тесты под
  тегом `integration`.

| Было (pynspd) | Стало (gonspd) |
|---|---|
| `Nspd` + `AsyncNspd` + `unasync` | один `nspd.Client` + `context.Context` |
| pydantic-модели и `model_dump*` | Go-структуры и JSON-теги |
| shapely/pyproj | orb + wgs84, свой `Geometry` |
| httpx/hishel/ua-generator | net/http, свой кэш, список UA |
| Jinja-автоген с сайта | снапшот + `text/template` |
| typer/geopandas CLI | не портирован |

## Что осталось / не затронуто

- Контракт НСПД сохранён: пути, параметры, заголовки `Host`/`Referer`/
  `User-Agent`, статусы 403/404/429/5xx, `400104`, репроекция
  `EPSG:3857 → 4326`, snake_case в `options`.
- Не портированы: CLI, sync/async-дублирование, `model_dump*`/
  `model_dump_human_readable`, живой autogen-скрипт с сайта.
- `pynspd/` остаётся источником для переписывания и исключён из git.

## Зависимости

| Добавлено | Причина |
|---|---|
| `github.com/paulmach/orb` | геометрия без cgo |
| `github.com/wroge/wgs84` | репроекция EPSG→4326 без cgo |
| `modernc.org/sqlite` | опциональный SQLite-кэш без cgo |
| `github.com/redis/go-redis/v9` | опциональный Redis-кэш |

## Проверка

- `mise run test` — 5 пакетов ok, 70 тестов pass.
- `mise run lint` — `golangci-lint` 0 issues.
- `mise run check-generated` — сгенерированный код актуален.
- `go vet ./...` — чисто; `go vet -tags=integration ./nspd` — чисто.
- `go test -tags=integration -run '^$' ./nspd` — интеграционные тесты
  компилируются, сеть не используется.
- Внешних запросов к НСПД при разработке не выполнялось, кроме одного
  сохранённого ответа (`nspd/testdata/search_mashino.json`).

## Риски

- **Средний:** статический снапшот схем устаревает при изменениях НСПД;
  перегенерация — `internal/autogen` (данные отделены). Live-fetch пока нет.
- **Средний:** проверка SSL отключена (`InsecureSkipVerify`) — требование
  самоподписанной цепочки НСПД; компенсируется только транспортом.
- **Средний:** репроекция ограничена кодами, известными `wgs84`; 3857/4326
  покрыты, экзотический EPSG вернёт ошибку (интерфейс `Reprojector` для замены).
- **Низкий:** `Intersects` — планиметрический по lon/lat; топология пересечений
  корректна, метрика — нет.
- **Низкий:** формат ключей и кэша отличается от hishel; кэш не разделяется с
  `pynspd`.
- **Средний:** НСПД может блокировать IP при интенсивных запросах; rate limit
  опционален, по умолчанию поведение как в `pynspd`.
