# gonspd

Go-клиент для [НСПД](https://nspd.gov.ru) — порт
[`pynspd`](https://github.com/yazmolod/pynspd) на Go.

Контракт — HTTP-протокол НСПД: эндпоинты, параметры, заголовки, коды ответов,
GeoJSON и приведение геометрии к `EPSG:4326`. Python-специфичное (CLI,
sync/async-пары, pydantic-дампы) не портировалось.

## Возможности

- Поиск по теме, одному или нескольким слоям; строгий `Find` с проверкой
  неоднозначности.
- Поиск в контуре (`SearchInContour`) и с автосплитом
  (`SearchInContourIter` → `iter.Seq2[Layer, error]`, дедупликация,
  `WithOnlyIntersects`).
- Поиск в точке и координатах через WMS `GetFeatureInfo`.
- Вкладки карточки объекта.
- Типизированные схемы: 63 слоя, 36 наборов `Options`, 215 полей
  (автогенерация из `snapshot.json`).
- Кэш ответов: память, файлы, SQLite, Redis.
- Ретраи, `Retry-After`, прокси, DNS-fallback на IP, опциональный rate limit.
- Геометрия: 6 типов, `Bounds`, `Intersects`, `ToMulti`, репроекция в `EPSG:4326`.

## Установка

```shell
go get github.com/lensgolda/gonspd/nspd
```

## Быстрый старт

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/lensgolda/gonspd/nspd"
)

func main() {
	client, err := nspd.NewClient(
		nspd.WithTimeout(30*time.Second),
		nspd.WithCacheDir(".nspd-cache"),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()
	feature, err := client.FindLandplot(ctx, "77:05:0001005:19")
	if err != nil {
		log.Fatal(err)
	}
	if feature == nil {
		log.Fatal("not found")
	}
	fmt.Println(feature.Properties.Options.CadNum, feature.Geometry.Type())
}
```

Методы `Find*` и `Search*` возвращают `nil` при отсутствии результата, а не
`ErrNotFound`.

## Поиск

```go
features, err := client.Search(ctx, "Москва Новочерёмушкинская улица 24 корпус 1", nspd.ThemeRealEstateObjects)

def, err := nspd.ByTitle("Здания")
buildings, err := client.SearchInLayer(ctx, "77:06:0002007:1014", def)

feats, err := client.SearchInLayers(ctx, "Обнинск", def1, def2)
```

### Контур

```go
import "github.com/lensgolda/gonspd/nspd/geometry"

contour := geometry.NewPolygon([][][2]float64{
	{{37.62381, 55.75345}, {37.62577, 55.75390}, {37.62448, 55.75278}, {37.62381, 55.75345}},
})

landplots, err := client.SearchLandplotsInContour(ctx, contour)

for layer, err := range client.SearchInContourIter(ctx, contour, def, nspd.WithOnlyIntersects(true)) {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(layer.LayerMeta().Title)
}
```

### Точка

```go
landplots, err := client.SearchLandplotsAtCoords(ctx, 55.787139958, 37.546440653)
```

### Вкладки

```go
links, err := client.TabLandLinks(ctx, feature) // принимает Feature и типизированные слои
objects, err := client.TabObjectsList(ctx, feature)
data, err := client.GetTabData(ctx, feature, nspd.TabLandParts)
```

## Кэш

По умолчанию кэш выключен. Варианты:

```go
nspd.WithCacheDir(".nspd-cache")
nspd.WithCache(nspd.NewMemoryStorage())

import (
	sqlitestore "github.com/lensgolda/gonspd/nspd/cache/sqlite"
	redisstore "github.com/lensgolda/gonspd/nspd/cache/redis"
)
nspd.WithCache(sqlitestore.MustNew("file:cache.db", 0))
nspd.WithCache(redisstore.MustNew("redis://localhost:6379", 0))
```

Кэшируются ответы `200`, `204`, `404`, `301`, `308`; ключ включает метод,
URL и тело запроса; попадание отмечается заголовком `X-NSPD-Cache: HIT`.

## Настройка

Аргументы конструктора читаются из `GONSPD_*`, если не отключено
`nspd.WithTrustEnv(false)`.

| Переменная | Опция | По умолчанию |
|---|---|---|
| `GONSPD_TIMEOUT` | `WithTimeout` | нет таймаута |
| `GONSPD_RETRIES` | `WithRetries` | `10` |
| `GONSPD_RETRY_ON_BLOCKED_IP` | `WithRetryOnBlockedIP` | `false` |
| `GONSPD_PROXY` | `WithProxy` | нет |
| `GONSPD_DNS_RESOLVE` | `WithDNSResolve` | `false` |
| `GONSPD_CACHE_DIR` | `WithCacheDir` | нет |
| `GONSPD_CACHE_TTL` | `WithCacheTTL` | нет |
| `GONSPD_RATE_LIMIT` | `WithRateLimit` | нет |

Значения вида `30` трактуются как секунды, также принимается `time.ParseDuration`
(`1m`).

## Ошибки

```go
if errors.Is(err, nspd.ErrNotFound) { ... }
if errors.Is(err, nspd.ErrTooBigContour) { ... }

var responseErr *nspd.ResponseError
if errors.As(err, &responseErr) {
	fmt.Println(responseErr.Response.StatusCode, responseErr.Details)
}
```

Сентинелы: `ErrNotFound`, `ErrBlockedIP`, `ErrTooManyRequests`, `ErrServer`,
`ErrResponse`, `ErrUnknownLayer`, `ErrAmbiguous`, `ErrTooBigContour`.

## Автогенерация схем

Данные (`internal/autogen/snapshot.json`) отделены от генератора:

```shell
mise run generate          # go generate ./nspd (офлайн, из снапшота)
mise run check-generated   # проверка актуальности для CI
```

Сгенерированные файлы: `nspd/options_autogen.go`, `nspd/layers_autogen.go`,
`nspd/layer_titles_autogen.go`.

### Обновление схем

`mise run generate` не ходит в НСПД — он лишь пересобирает код из снапшота.
Когда на сайте меняются слои или карточки, сначала обновите снапшот:

```shell
mise run schema-update   # go run ./internal/autogen -fetch && go generate ./nspd
mise run test
mise run lint
```

`-fetch` запрашивает:

- `GET /api/geoportal/v1/layers-theme-tree?themeId=1` — дерево слоёв;
- `GET /api/geoportal/v1/geom-card-display-settings/{categoryId}` — карточку
  для каждой категории.

По умолчанию не чаще одного запроса в секунду (`-rate 1`); `-rate 0` отключает
лимитер. Если в дереве нет `geometryType`, берётся значение из текущего
снапшота по `layerId`, иначе `POLYGON` с предупреждением в `stderr`. Запись
атомарная, порядок детерминированный (слои по `categoryId`/`layerId`).

Обычный CI проверяет только согласованность `snapshot.json` и сгенерированного
кода, но не изменения на сайте. Ручной workflow `schema-update` делает
`-fetch → generate → test → PR`; если GitHub Actions блокируется НСПД,
запускайте `mise run schema-update` локально или на self-hosted runner.

Обновление схем — обычный diff: удалённые/переименованные поля ломают
типизированный доступ, поэтому изменения ревьюятся и версионируются.

## Разработка

```shell
mise use go@1.27           # mise.toml уже в репозитории
mise run test              # go test ./...
mise run lint              # golangci-lint
mise run integration       # live-тесты НСПД (расходуют запросы)
```

## Отличия от pynspd

- Нет CLI.
- Один клиент вместо пары sync/async: `net/http` + `context.Context`.
- Нет `model_dump*`/pydantic: обычные Go-структуры и JSON-теги.
- Ошибки — через `errors.Is`/`errors.As`.
- Автогенерация из закоммиченного снапшота, без запросов к сайту.

## Лицензия

MIT, см. [LICENSE](LICENSE).
