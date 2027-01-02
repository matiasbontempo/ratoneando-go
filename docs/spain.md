# Spain beta

`country=es` is separate from Argentina, Colombia, Chile and Uruguay. It uses
the EUR shown by public product pages, not currency conversion. Search is
experimental: at most six candidate pages from each store, chosen using the
published product sitemap and the existing relevance filter. This does not
cover every product, all regions, all branches, postal codes, barcodes or
cart checkout. Online prices can vary by location or change after publication.

Enable selected sources for a beta environment only:

    EXTRA_STORES=es-froiz,es-gadis,es-aldi,es-ametller

Outside the Railway beta environment the four are off by default. The release/beta branch in Railway environment beta enables all four for testing, without changing production variables or the existing EXTRA_STORES list. Set SPAIN_BETA_AUTOSTORES=false there to return to explicitly selected EXTRA_STORES (including turning all four off). Existing countries are unchanged. The front end
names enabled sources from `/stores?country=es`. Remove a source from the
environment variable to stop requests and invalidate the source mix in search
cache keys.

## How it works

The same public JSON-LD reader handles four sites. It fetches robots.txt and
checks the permitted path before getting a sitemap or product. Only
same-host, explicitly patterned product sitemap and product paths are read;
no account, session, cart, internal API, proxy rotation or CAPTCHA bypass.
Sitemaps are cached for 12 hours and details for 30 minutes per process; the
existing API caches responses separately. One request at a time per store,
one second minimum between requests (respecting longer Crawl-delay), bounded
results, no retries on an access refusal, an hour cooldown for 401/403/429 or
recognizable challenge HTML. A cold search can take longer than normal VTEX
searches. For a public release, validate coverage, request latency and cache
freshness under load before enabling more traffic.

| Source | Public pages sampled Jan 2, 2027 |
|---|---|
| Froiz | robots, product sitemap, public product JSON-LD |
| Gadis | robots, product sitemap, public product JSON-LD |
| ALDI Spain | robots, product sitemap, public product JSON-LD and sales-unit label |
| Ametller Origen | robots, Spanish product sitemap, public product JSON-LD |

Product-page robots access is not permission to republish a catalogue.
The stores' terms may restrict extraction and public reuse; Ametller's
[legal notice](https://ametllerorigen.com/es/content/avislegal) expressly
restricts extraction/reuse. Keep this opt-in and review those terms before a
public rollout. The adapter exposes product names, public price, unit, source
link, and image links when supplied; it does not download or host images.

Excluded: Mercadona permits product and sitemap paths but the static product
HTML contains no price and its internal API is disallowed; DIA's sitemap
returned HTTP 403 and its search is disallowed; Alcampo's search returned
403 (do not work around blocks); other chains either blocked automated
requests or disallow search. A rendered UI may be considered later only for
public pages that work normally, without evading access restrictions.

## Verification

    go test ./...
    EXTRA_STORES=es-froiz,es-gadis,es-aldi,es-ametller go run ./cmd/verify_stores -country es arroz

The CLI actually visits the stores, so do not run it in a loop.
