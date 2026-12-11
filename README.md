# WEARZ

Server-rendered storefront foundation for WEARZ, a contemporary Nigerian
casualwear label. Pages are built with Go, [Templ](https://templ.guide/), and
Tailwind CSS, then served by the same Go binary that exposes the health and
readiness endpoints.

The deployed server needs only the Go toolchain: HTML is compiled into Go and
production assets are embedded with `embed.FS`. Node.js, Tailwind, and the
Templ CLI are build-time tools, not production dependencies.

## Stack

- Go 1.27.3
- Chi router
- pgx / pgxpool for PostgreSQL
- Templ for server-rendered HTML
- Tailwind CSS 3.4 (build time only)
- Self-hosted Fraunces and Manrope WOFF2 fonts (SIL Open Font License)

## Local development

```sh
cp .env.example .env
# Set DATABASE_URL in .env, then:
go run ./cmd/server
```

The server listens on `PORT` (default `8080`). The database connection is not
required at startup; `/ready` reports whether PostgreSQL is reachable.

Routes:

- `/` — homepage
- `/women` — women's collection landing page
- `/men` — men's collection landing page
- `/assets/*` — embedded stylesheet, fonts, and favicon
- `/health` — liveness
- `/ready` — readiness

## Frontend assets

Two generated outputs are committed so a deploy never needs the generators:

- `internal/web/views/*_templ.go` — generated from `*.templ`
- `internal/web/static/app.css` — compiled from `tools/tailwind/input.css`

After changing `.templ` files or Tailwind classes, regenerate both:

```sh
# Templ CLI, pinned to the runtime version in go.mod
go install github.com/a-h/templ/cmd/templ@v0.3.1118

templ generate
npm --prefix tools/tailwind ci
npm --prefix tools/tailwind run build
```

`templ generate` must run from the repository root. The Tailwind build is
pinned by `tools/tailwind/package-lock.json` and scans the Templ views and
web Go files for class names.

Node.js is only needed to rebuild CSS. Do not run the Tailwind watcher in
production.

## Verification

```sh
templ generate
npm --prefix tools/tailwind ci
npm --prefix tools/tailwind run build

gofmt -w ./cmd ./internal
go test -count=1 ./...
go vet ./...
go build ./...
git diff --check
```

Asset tests cover MIME types, cache validators, conditional requests, HEAD
requests, unsupported methods, and path traversal. Page tests cover rendering,
active navigation, project-file 404s, and template failure handling.

## Deployment

`vercel.json` selects the Go framework. Because generated Go files and the
compiled stylesheet are committed, Vercel only needs the Go toolchain:

1. Download Go modules.
2. Build the server.
3. Run it with `DATABASE_URL` supplied by the environment.

Vercel must not be expected to serve `public/`. Assets are embedded in the Go
binary and served by the application at `/assets/*`, with explicit content
types, SHA-256 ETags, and cache headers. No client-side framework or JavaScript
is used.

Local `.env` files are ignored; only `.env.example` is committed. Never log or
template the database URL or other secrets.

## Current scope

Implemented: the homepage, responsive brand header and footer, collection entry
points, and honest `/women` and `/men` landing pages while the first pieces are
prepared.

Not implemented yet: product catalog and detail pages, prices, cart or
checkout, search, accounts, CMS, newsletter, and contact/social channels. The
collection pages do not pretend that shopping is available.
