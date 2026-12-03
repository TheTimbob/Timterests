# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
make build      # Run templ generate + go build (outputs binary at ./main)
make run        # Run the application (go run cmd/api/main.go)
make test       # Run all tests with verbose output (go test ./... -v)
make watch      # Live reload with air
make coverage   # Coverage report excluding generated _templ.go files
make clean      # Remove binary and tmp files
```

Run a single test:

```bash
go test ./cmd/web/ -run TestArticlesPageHandler -v
```

**Important**: `templ generate` must be run before building or testing when `.templ` files have changed. `make build` handles this automatically; running `go test` or `go build` directly will use stale generated files.

## Architecture

This is a personal blog and content management system built with Go, Templ, and HTMX.

### Request Flow

```
cmd/api/main.go → internal/server/server.go (NewServer)
                → internal/server/routes.go (RegisterRoutes)
                → cmd/web/*.go (handlers)
                → internal/storage/ (S3)
```

### Key Packages

- **`cmd/web/`** — HTTP handlers and Templ templates. Each content type has a `*.go` (handler logic), `*.templ` (template source), and generated `*_templ.go`. **Never edit `_templ.go` files directly.**
- **`internal/server/`** — HTTP server setup and route registration. Routes pass `storage.Storage` and `auth.Auth` into handlers. `RegisterRoutes` calls one `register*Routes` function per area (home, sections, admin, auth, site) on the standard library mux. Every pattern names its method (`GET /articles/{slug}`, `POST /admin/sections`), so handlers don't check it. Any other path or method gets the not-found page.
- **`internal/storage/`** — S3 storage. Each document is a `.yaml` metadata file plus a `.md` body, converted to HTML at read time.
- **`internal/model/`** — Shared `Document` struct (`title`, `subtitle`, `body`, `tags`) embedded by all content types via `yaml:",inline"`.
- **`internal/auth/`** — Cookie-based sessions (gorilla/sessions). Sign-in is Google via an Amazon Cognito user pool; `oidc.go` performs the handshake and admits only members of the pool's `admins` group. There is no user database.

### Content Types

Four content types all embed `model.Document`: `Article` (has `date`), `Project`, `ReadingList` (has `author`, `link`), `Letter`. Each is stored as a `.yaml` + `.md` pair under `{articles,projects,reading-list,letters}/` in the S3 bucket.

Each document's URL is its filename slug under its type, e.g. `/articles/building-timterests-2026-03-01`, from `Document.Slug()`. `list` is reserved for the list fragment, so the writer and upload reject it (`model.ValidateSlug`). The list position (`Document.ID`) shifts as documents are added, so never put it in a link.

### HTMX Pattern

One URL, one response. Handlers never branch on `HX-Request`, because CloudFront ignores `Vary` and would serve one variant for the other.

- **Navigation:** page-to-page links use `hx-boost` against the real full-page URLs (cards, nav and footer), so a click and a deep link get the same page. Forms are not boosted, including sign-out, which is a `POST /logout` form so no outside link can sign an admin out.
- **In-page updates:** each gets its own fragment route, and `hx-get` points at it: `/articles/list`, `/projects/list`, `/reading-list/list`, `/letters/list`, `/about/tab?tab=`, `/admin/documents/table` and `/writer/form`.
- **Public pages:** render the same for everyone. Admin controls live under `/admin/*`, and the nav shows admin links on admin pages only.

### Section Visibility

Each section (articles, projects, reading-list, about, letters) is `public` or `admin`, set in `settings/sections.yaml` in the bucket (`internal/sections`); `storage/testdata/settings/sections.yaml` is a sample. Only a section set to `public` is public: one left out of the file, or a missing or unreadable file, means admin-only. Home is not a section and is always public. Every server caches the file for 30 minutes. Toggle sections from the Sections form on `/admin` (`POST /admin/sections`). Saving updates that server at once; other servers pick it up within 30 minutes.

Routes go through `s.section(name, ...)`. An admin section returns 404 to everyone but an admin and is always `no-store`, so the edge never caches one response for the other. RSS follows articles.

A hidden section drops out of the nav, home cards and sitemap, and with no section public the nav bars are left out. Templates read the settings with `sections.FromContext(ctx)`, so a page depends on the settings, never on who is viewing. Letters work the same way: make them public and their pages render for everyone.

### Infrastructure

`infra/` is a separate Go module with the CDK app. `containerapp.NewContainerApp` builds two stacks in us-east-2. The registry stack holds the ECR repository, so the first image can be pushed before the function exists. The compute stack holds the arm64 `DockerImageFunction` with a function URL, read access to the bucket and to the parameters under the SSM path, a GitHub OIDC deploy role for `main`, and a monthly budget alert. The secrets (`SESSION_KEY`, `COGNITO_CLIENT_SECRET`, `ORIGIN_SECRET`) are SecureString parameters created by hand, so they never appear in a template. `infra/main.go` reads its settings from the deploying shell. The function runs `IMAGE_TAG`, so set it to the image CI last deployed or the deploy rolls the function back. Nothing in `infra/` deploys on its own.

### Storage

S3 is the only backend, in local dev too. Documents are streamed from the bucket into memory, and writes and deletes go straight to the bucket, with nothing on disk. An S3 failure returns an error page; there is no fallback. Only `images/` is served publicly, at `/storage/images/...`; every other prefix (letters, prompts, documents, settings) is private.

Tests use `internal/storage/storagetest`, an S3 stub backed by a directory. `storage/testdata/` holds the shared fixtures.

### Required Environment Variables

| Variable                         | Purpose                                                                          |
| -------------------------------- | -------------------------------------------------------------------------------- |
| `PORT`                           | HTTP server port                                                                 |
| `SESSION_NAME`                   | Session cookie name (public identifier, not a secret)                            |
| `SESSION_KEY`                    | Secret signing the session cookie; min 32 chars, server refuses to start if short |
| `AWS_BUCKET_NAME`                | S3 content bucket (required; server refuses to start without it)                 |
| `AWS_REGION`                     | Bucket's AWS region (required)                                                   |
| `GOATCOUNTER_URL`                | GoatCounter subdomain (e.g. `mysite.goatcounter.com`); omit to disable analytics |
| `SITE_URL`                       | Base URL for SEO (canonical, sitemap, OG tags) and the OAuth callback            |
| `COGNITO_DOMAIN`                 | Cognito hosted domain; used for the logout endpoint                              |
| `COGNITO_USER_POOL_ID`           | Cognito user pool ID; the OIDC issuer is derived from it                         |
| `COGNITO_CLIENT_ID`              | Cognito app client ID                                                            |
| `COGNITO_CLIENT_SECRET`          | Cognito app client secret                                                        |
| _(access control)_               | Membership of the `admins` group in the user pool, managed in the AWS console    |
| `SITE_NAME`                      | Site name shown in titles, banner, JSON-LD (default: `Timterests`)               |
| `SITE_SUBTITLE`                  | Banner subtitle (default: `Tim's interests`)                                     |
| `AUTHOR_NAME`                    | Author name for footer, JSON-LD, descriptions (default: `Tim Scott`)             |
| `SITE_DESCRIPTION`               | Fallback meta description                                                        |
| `REPO_URL`                       | GitHub repo URL for footer link                                                  |
| `FONTAWESOME_KIT_ID`             | FontAwesome kit ID; omit to disable icons                                        |
| `SSL_CERT_FILE` / `SSL_KEY_FILE` | Optional TLS; server falls back to HTTP if absent                                |
| `ORIGIN_SECRET`                  | CloudFront's `X-Origin-Secret` value; others get 403. Omit locally               |

Load via `.env` file — `godotenv/autoload` is imported in `internal/server/server.go`. See `.env.example` for all available variables.
