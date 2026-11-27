# schema-fetch: обновление схем НСПД одной командой

- **Дата:** 2026-11-27
- **Область:** автогенерация схем (`internal/autogen`)
- **Компоненты:** `internal/autogen`, `nspd`, `mise.toml`, `.github/workflows`

## Контекст

Снапшот схем был статическим: `go generate` пересобирал Go-код только из
закоммиченного `snapshot.json` и не видел изменений на сайте. Нужен был
управляемый способ снять актуальные слои и карточки с НСПД, не ломая
детерминизм генерации и не добавляя сетевые запросы в обычный CI.

## Что изменено

- `internal/autogen -fetch`: снимает `layers-theme-tree` и
  `geom-card-display-settings/{categoryId}`, собирает `snapshot.json`.
- Повторены правила `pynspd`: префикс `properties.options.`; фильтры (`-`,
  пусто, non-ASCII, пробелы); типы `text`/`href` → `str`, `number` → `float`,
  `date` → `datetime`, `_area` → `str|float`; `postfix` добавляется в заголовок.
- Fallback `geometryType`: из текущего снапшота по `layerId`, иначе `POLYGON`
  с предупреждением в `stderr`.
- Детерминизм: сортировка слоёв по `(categoryId, layerId)`, атомарная запись
  через временный файл.
- Флаги: `-fetch`, `-snapshot` (путь), `-rate` (по умолчанию 1 запрос/с,
  `0` отключает лимитер).
- `mise run schema-update` = `-fetch` + `go generate ./nspd`.
- Ручной workflow `schema-update` (`workflow_dispatch`): fetch → generate →
  test → PR.
- Тесты: `buildSnapshotFrom`, `parseCard`, `parseLayer`, детерминизм,
  round-trip снапшота.

## Что осталось / не затронуто

- Обычный CI проверяет только согласованность `snapshot.json` и
  сгенерированного кода (`-check`), но не изменения на сайте.
- Расписание не включено: IP GitHub Actions могут быть заблокированы НСПД;
  workflow запускается вручную.
- Схемы остаются срезом контракта: удалённые/переименованные поля — breaking
  change для типизированного доступа.

## Проверка

- `mise run test` — 5 пакетов ok, **79 тестов pass**.
- `mise run lint` — `golangci-lint` **0 issues**.
- `mise run check-generated` — сгенерированный код актуален.
- `go vet ./...` — чисто.
- `go run ./internal/autogen -h` — флаги `-fetch`, `-snapshot`, `-rate`,
  `-check`.
- `-fetch` против живого НСПД не запускался (чтобы не расходовать запросы).

## Риски

- **Средний:** `-fetch` делает ~37 запросов; rate limit снижает риск, но
  блокировка возможна.
- **Средний:** автообновление схем может принести breaking changes; нужен
  ревью diff и semver.
- **Низкий:** fallback `POLYGON` при отсутствии `geometryType` может исказить
  метаданные; предупреждение выводится в `stderr`.
