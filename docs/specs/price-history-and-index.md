# Spec: Price History and the Ratoneando Inflation Index

Status (2026-12-31):
- **Recording is live in production** since 2026-10-07 (PR #9, #10): SQLite on a Railway volume at
  `/data`, `HISTORY_ENABLED=true`.
- **Serving history is live in the API** since 2026-10-08 (PR #11). The UI is in the web app's `main`,
  behind `VITE_PRICE_HISTORY`.
- **The index calculation is built** (`inflation/`, `cmd/compute_index`). Still missing: approving the
  basket, freezing its products from real data, and the scheduled basket job.

Items marked **[Decision]** need an answer from the owner. Items marked **[Estimate]** are rough
guesses, not measurements.

---

## 1. Summary

Today Ratoneando answers one question: "what does this cost right now, across stores?". Every
search scrapes the stores live and the results are thrown away after a cache expires.

This spec adds memory:

1. **Price history.** Record the prices the app already sees, per store product (SKU), and show
   users whether a price is unusually low or high compared with recent weeks.
2. **Ratoneando Inflation Index.** A monthly index built on a fixed basket of staple products, with
   two series: the average shopper and the "ratón" (cheapest store per item).

Price history is the foundation. The index reuses its storage and its collection job.

### Goals
- Start accumulating data as early as possible. History cannot be backfilled.
- Keep infrastructure cost close to zero: it must run inside the current $5 Railway plan.
- Never slow down or break search. History is an enhancement that fails open.
- Be honest in the UI about what the numbers do and do not include.

### Non-goals (for now)
- Price alerts and push notifications.
- Matching the same product across stores (EAN), or "concept" level products.
- Card, wallet and in-store promotions.
- Other countries.
- Anything user-specific (accounts, saved lists).

---

## 2. Current system (relevant facts)

- **Realtime lookup.** `GET /?q=` runs 8 scrapers in parallel (`controllers/normalized_scrapper.go`),
  keeps the products with every word of the query, sorts by unit price, and returns `products`, `failedScrapers` and
  `timestamp`.
- **Cache.** The whole response is cached in Redis by query string (`REDIS_CACHE_EXPIRATION`,
  default 28800 s, 8 hours). Nothing else is persisted. Redis has a 5 GB volume.
- **Product shape.** `products.Schema` has `id`, `source`, `name`, `link`, `image`, `price`, `unit`,
  `unitPrice`. The richer `ExtendedSchema` also has `listPrice`, `unavailable`, `unitFactor`, but
  `unit.CalculateUnitInfo` drops `listPrice` and `unitFactor` when it converts to `Schema`.
- **Unit price.** If no unit can be extracted, `unitPrice` falls back to the pack `price`
  (`unit/calculator.go`). So "unit price" is sometimes really pack price. The index has to handle that.
- **Unavailable products** are skipped in `cores/api/main.go` and leave zero-valued entries in the
  slice, which the filter then drops.
- **Hosting.** One Railway service for the API, one for Redis, $5 plan. The VTEX stores are
  queried without keys (`cores/vtex/helpers.go`).

---

## 3. Principles

1. **Track SKUs, not concepts.** A SKU is `(source, id)`, the store's own identifier. It is exact
   and stable. A "concept" such as "leche entera 1 L" is a fuzzy grouping and stays out of the
   storage layer. Concepts become a view on top of SKUs later.
2. **Store raw inputs, derive the rest.** Unit extraction changes over time. Store the product name
   and the price as the store reported them, plus the extractor's output, so numbers can be
   recomputed.
3. **History never blocks a search.** Recording is asynchronous. If the database is down, the search
   response simply omits history fields.
4. **Say less when unsure.** Show nothing when there are too few observations. Do not use words like
   "historic" without months of data behind them.
5. **Flag everything.** Backend recording and the UI each ship behind a flag, off by default.

---

## 4. Part A: Price history

### 4.1 Data model

SQLite, two tables.

```sql
CREATE TABLE sku (
  source      TEXT NOT NULL,
  id          TEXT NOT NULL,
  name        TEXT NOT NULL,        -- latest raw name, kept to re-run unit extraction
  link        TEXT,
  image       TEXT,
  unit        TEXT,                 -- extractor output, latest
  unit_factor REAL,                 -- extractor output, latest (needs plumbing, see 4.2)
  first_seen  INTEGER NOT NULL,     -- unix seconds
  last_seen   INTEGER NOT NULL,
  PRIMARY KEY (source, id)
);

CREATE TABLE observation (
  source     TEXT NOT NULL,
  id         TEXT NOT NULL,
  ts         INTEGER NOT NULL,      -- unix seconds
  price      REAL NOT NULL,
  list_price REAL,                  -- nullable, needs plumbing
  PRIMARY KEY (source, id, ts)
) WITHOUT ROWID;
```

No user identifiers, IP addresses or request metadata are stored.

### 4.2 Ingestion

**Where.** In `NormalizedScraper`, after the response is built on a cache miss, hand the filtered
products to a goroutine. Do not wait for it.

**What gets recorded.** Only products that passed the filter, so unrelated results never enter
the database.

**Rules per product**
- Skip empty `id` (the zero-valued entries left by unavailable products), `price <= 0`.
- Hold back a reading that is more than 3x above or below the last stored price (a "sanity bound",
  to keep a glitchy `$1` or `$900,000` out of the history). If the same odd price (within 2%) is
  seen 3 times, it is accepted as real; a normal reading in between resets the count. Implemented
  in `history/store.go`.
- Insert a row only if `price` or `list_price` changed since the last stored row, or if the last
  row is older than 24 hours (a heartbeat, so "unchanged" can be told apart from "not seen").
- Upsert `sku` with the latest name, link, image, unit, `last_seen`.
- The "last stored price" comes from one indexed read per product in SQLite (the primary key is
  `(source, id, ts)`). A Redis cache for it was dropped as unnecessary, and it keeps history
  independent of the Redis flushes in the cache workflow.

**Plumbing required.** `products.Schema` needs `ListPrice` and the unit factor carried through
`CalculateUnitInfo`. Both are internal; the public response only gains the history fields in 4.4.

**Search-driven only.** There is no scheduled refresh of popular queries. Popular queries already
refresh themselves: the response cache lasts 8 hours, so a busy query is re-scraped (and recorded)
up to three times a day by real traffic. A scheduled job would only add products that are searched
less than once a day, which are the least important ones. The consequence is that a product's
series is dense where users look and sparse elsewhere, which is the right bias for badges.

The one exception is the index: a fixed basket cannot depend on user traffic. A small scheduled job
for the basket queries is part of Part B (about 40 items across the supermarket chains, a few hundred
requests a night **[Estimate]**).

**Catalog by-product.** Because every recorded SKU keeps its name, link and image, the `sku` table
becomes a growing catalog of the products users actually look for. That is the seed for a future
in-house search or autocomplete, and for showing the last known price when a store's scraper is down.
It is a skewed catalog (what was searched), not a full crawl of the stores.

**Search terms** are not stored by this feature. PostHog already records every search
(`search_product`), and the owner can supply the top terms for choosing the basket.

**Failure behavior.** If recording fails, log and move on. If the database is unavailable at
startup, the API starts with history disabled.

### 4.3 Storage and operations

- **Engine:** SQLite via a pure-Go driver (`modernc.org/sqlite`), so the build stays CGO-free.
  WAL mode, single writer goroutine fed by a channel.
- **Where:** a Railway volume attached to the API service (mounted outside `/app`, e.g. `/data`).
  Volumes are mounted when the container starts, not at build time.
- **Backup (decided):** Railway's scheduled volume backups are **Pro-plan only**, so they are not
  available on the current Hobby plan. Instead the app writes a consistent copy with `VACUUM INTO`
  to `<db>.backup` one minute after every start and then every 24 hours, and the owner downloads it
  by hand: `railway volume files download /history.db.backup ./history-backup.db`. That copy sits
  on the same volume, so it protects against corruption, not against losing the volume, which is
  why the manual download matters. **Wiping a volume deletes it and any platform backups**, so
  never wipe it. A daily upload to Cloudflare R2, or Litestream, remains an option if manual
  downloads become a burden.
- **Size [Estimate]:** an observation is tens of bytes. 10,000 tracked SKUs changing roughly weekly
  is about 500,000 rows per year, around 30 MB. Railway bills volumes by the storage actually
  used (documented at $0.15 per GB per month), so this is pennies.
- **Trade-off:** one writer only, so no horizontal scaling of the API. I also believe a service
  with a volume gets a short downtime window on each deploy, but the docs pages I read do not
  confirm this, so test it.
- **Shutdown:** on SIGTERM the API finishes the requests in progress (up to 10 s), writes the queued
  readings and closes the database (up to 3 s), then exits with code 0. Railway's default is to wait
  **0 seconds** between SIGTERM and SIGKILL, so the service needs
  `RAILWAY_DEPLOYMENT_DRAINING_SECONDS=15` for any of this to be guaranteed.
- **Railway's database options.** The Railway template list offers PostgreSQL, Redis, MongoDB and
  MySQL. SQLite is not one of them: it is just a file on a volume.
  - **PostgreSQL** is the real alternative. No deploy-downtime question and richer queries for the
    index, but it is an extra service whose CPU and memory count against the plan's included usage.
    The Hobby plan includes $5 of usage and bills only the excess, so the question is how much
    headroom the account has today. That has not been measured.
  - **Redis** is ruled out for history. It is already used as a cache that can be
    flushed at any time, which would wipe the data.
  - **MongoDB and MySQL** offer no advantage over the two options above.
- **Retention:** keep everything for now. At the estimated size it is not a problem.

### 4.4 API

**Search response (implemented).** Each product may gain an optional `history` summary, computed
when the response is built (so it is cached with the response, up to 8 hours stale):

```json
{
  "id": "676752", "source": "carrefour", "price": 1939, "...": "...",
  "history": {
    "points": 41,
    "windowDays": 46,
    "typical": 2272,
    "low": 1799,
    "high": 2392,
    "changePct": -13.2,
    "changeDays": 30
  }
}
```

Definitions:
- The series is one price per UTC day over the last `HISTORY_WINDOW_DAYS` (default 60), carrying
  the last known price forward across days with no new reading. Days before the first known
  price are left out, so `windowDays` is the number of days actually covered.
- Today's point uses the price being shown right now, not the last stored one.
- `typical`: median of the daily series. `low` / `high`: min and max.
- `changePct`: change in percent between today and `changeDays` days ago, where `changeDays` is
  `min(30, days since the product was first seen)`. A young history therefore compares over a
  shorter period and says so.
- `points`: stored observations inside the window.
- The object is **omitted** unless there are at least `HISTORY_MIN_POINTS` (default 5)
  observations and the product was first seen at least `HISTORY_MIN_SPAN_DAYS` (default 14) days ago.
- The summary is read through a separate query-only connection pool; any error leaves the product
  without a summary and never fails the search.

**History endpoint (implemented).** `GET /history?source=&id=[&days=]` returns
`{ "source", "id", "name", "series": [{ "d": "2026-09-01", "p": 1850 }, ...] }`, `days` from 2 to
180 (default the window). It sends `Cache-Control: public, max-age=3600`, applies the same referer
rule as search in release mode, and answers 400 for bad parameters and 404 for unknown products or
when history is disabled. The web app fetches it only when the detail sheet opens.

### 4.5 User experience

- Search itself is unchanged: same input, same spinner, same order (unit price by default).
- **Badges.** A product shows a small badge only when it is worth mentioning:
  - at or near its lowest price in the window and clearly below typical: "Precio más bajo en N semanas";
  - price change of at least 8%: "▼ X% vs. el último mes" / "▲ X% este mes" for a full month of
    comparison, or "▼ X% en N días" / "▲ X% en N días" while the history is younger.
- **At most 3 badges per search**, ranked by size of the move; "lowest in weeks" outranks a plain drop.
- **Detail sheet** on tapping a badge: chart (about 60 days), low / typical / high, a note that
  prices exclude card, wallet and in-store promotions, and a link to the store.
- **Opt-in sort "Mejores ofertas"** may be added later. The default order never changes.
- **Inflation caveat.** In a high-inflation market a long-window "typical price" makes almost
  everything look expensive. The badge therefore uses a 30-day comparison, and wording avoids
  "histórico". A later improvement is to subtract the market-wide trend (see Part B).

### 4.6 Flags and configuration

- Backend: `HISTORY_ENABLED` (record and serve), `HISTORY_DB_PATH`, `HISTORY_WINDOW_DAYS` (60),
  `HISTORY_MIN_POINTS` (5), `HISTORY_MIN_SPAN_DAYS` (14), `PARTIAL_CACHE_EXPIRATION` (60 s, how long
  a response with failed stores stays cached).
- Frontend: `VITE_PRICE_HISTORY` shows badges and the sheet from API data; with it off the UI
  ignores the `history` objects the API sends. `VITE_PRICE_HISTORY_MOCK` replaces them with fake
  data for design work.

### 4.7 Metrics (via the existing PostHog setup)

- Badge impressions per search; taps on a badge (`results_open_price_history`, already added in the mock).
- Add-to-cart rate for badged vs. non-badged products.
- Return visits for users who opened a sheet.
- If sheet opens are close to zero after a few weeks, treat the feature as decoration.

---

## 5. Part B: Ratoneando Inflation Index

### 5.1 What is published

Two numbers a month, for Argentina only. Both compare the average of the month with the average of the month before.

- **Índice Ratón:** the 30 products people search the most in Ratoneando. Each one weighs its share of the searches from
  October to December 2026. The weights are fixed, so the index never moves because people search something else.
- **Our estimate of food:** food and drinks without alcohol, with the weights INDEC uses. It is an estimate of that
  group only, not of the general inflation, and is never presented as official or as a prediction.

Both come with the margin where 8 out of 10 draws fall if the products had been others of the same kind.

Tried and left out: the lowest unit price of each product. A single offer moved the whole month (December went from
-0.7% to +3.7% depending on how offers were treated).

### 5.2 How it is worked out (`inflation/`)

- **Stores:** Carrefour, Día, Más Online, and Disco, Jumbo and Vea, which count as one because they share the owner.
- **Products:** `inflation/basket.json` says which names are each product, its sizes and its weight.
- **Price of a day:** the last one seen. It is carried forward 14 days at most.
- **Price of a month:** the geometric mean of its days. It needs 7 days with a known price, and the product has to have been
  seen on 10 days of the last three months.
- **Change:** always the same product of the same store in both months, so what is new or missing is never a change.
  A change under -60% or over +150% is an error, and is left out.
- **Índice Ratón:** the mean of the products of each owner, the mean of the owners, and the 30 products by their weight.
- **Food:** products, stores, owners, items and groups, and then the groups by INDEC's weights (the December 2016 ones of
  the national index, from the methodology, by region). An item needs two owners and three products. Canned vegetables are
  20% of their group.
- Prices before 2026-10-09 are ignored: Vea was recording Jumbo's until the day before.

### 5.3 Every month

1. When a month is over, the API works it out by itself and writes it to its private logs (lines with `INFLATION`).
2. From the second day, `GET /inflation` returns it, and the web shows it. If something looks wrong it is not shown, the
   reason is in the logs, and the web stays with the month before. Something is wrong when there are prices for less than 27 of
   the 30 products or 95% of the weight of food, a change over 8%, or a margin over 4 points.
3. The reviewed month is added to the web (`src/utils/inflation-months.json`), with INDEC's number when it comes out, around the
   14th. From then on it never changes: a published estimate is not corrected afterwards.

`INFLATION_PRICES=prices.tsv.gz go test ./inflation -run Published -v` checks the published months with a copy of the prices.

### 5.4 Known limitations

- Online prices only: no card, wallet or in-store discounts, and no regions.
- Six stores are not the whole market, and prices are only recorded when someone searches for the product.
- November 2026 compares against an October that starts on the 9th.
- A pack that shrinks under the same store ID looks like no change, because only the latest size is stored.
- The total of food was close to INDEC's in November, but the groups were not: part of it is errors that cancel out.

---

## 6. Phases

| Phase | Scope | Exit criteria |
|---|---|---|
| 1. Collection | Schema, recording on cache miss, change-only logic, flag, volume + scheduled backup | Observations accumulating for a week with no effect on latency or errors |
| 2. Serve history | `history` fields in search, `/history` endpoint, real UI flag | Badges appear with real data; sheet chart loads lazily |
| 3. Basket | Unit-price audit, choose the products and their weights, `inflation/` | First month of internal numbers reviewed by hand |
| 4. Publish | Methodology page, public index and ratón series, INDEC comparison | Owner sign-off |

**[Estimate]** Phase 1 a few days, phase 2 several days (including the
move from mock to API), phases 3 and 4 depend mostly on decisions and on waiting for data.
Calendar time is dominated by data accumulation, not coding.

---

## 7. Risks

| Risk | Mitigation |
|---|---|
| A scraper returns wrong prices and they get stored | Sanity bounds, change audit log, pause the basket job when most stores fail, manual review of outliers |
| A store changes its product IDs | Monitor sudden mass appearance and disappearance of SKUs per store |
| A store changes its search and collection stops silently | The catalog as a second way in, plus a canary and alert (not yet scheduled) |
| Deploy downtime from the volume (unconfirmed) | Test it, accept it, or move to Postgres |
| Volume wiped by mistake (this deletes its backups too) | Treat the volume as untouchable; keep the nightly `VACUUM INTO` copy and consider an off-platform copy |
| Redis and SQLite disagree on "last price" | Redis is only a cache; SQLite is the source of truth, rebuilt on miss |
| Coverage is biased toward what users search | The index uses a fixed basket with its own scheduled job, not search traffic; history is only shown where there is enough data |
| Credibility of the index | Public methodology, audit trail, comparison with INDEC, internal-only until reviewed |
| Legal and terms-of-service exposure from collecting and republishing store prices | Not assessed in this spec. Review before the public launch |
| Region and branch effects on prices | Not verified. Check whether prices vary by postal code before publishing the index |

---

## 8. Open decisions

1. Basket: the owner will provide the most common search terms; the assistant proposes items from that list after the unit-price audit.
2. How to choose the frozen SKU per store for each item.
3. Sanity bounds for the index outliers (0.5 to 2.0?). The ingestion bound is decided and implemented (3x, confirmed after 3 sightings).
4. ~~SQLite vs. PostgreSQL~~ **Decided: SQLite on a Railway volume with scheduled volume backups.**
   PostgreSQL stays the fallback if deploy downtime or backups turn out to be a problem.
5. Does the "ratón" series lead the public messaging?
6. Does every product get a tappable "ver historial", or only the badged ones?

---

## 9. Later

Alerts ("avisame si baja de $X"), EAN-based cross-store matching and canonical products, fake-discount
detection using `list_price`, promotions and card discounts, per-concept price charts for a query,
shareable lists through the URL shortener, and other countries.
