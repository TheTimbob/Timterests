# timterests

Personal blog to cover topics that I am interested in.
Tools and platforms utized for this project:

- Go
- Templ
- HTMX
- Docker
- AWS
- GitHub Actions

## Getting Started

These instructions will get you a copy of the project up and running on
your local machine for development and testing purposes. See deployment for notes on how to deploy the project on a live system.

Content is read from and written to S3, including in local dev. Copy `.env.example` to `.env`, set `AWS_BUCKET_NAME` and `AWS_REGION`, and make AWS credentials available through the usual chain (an `AWS_PROFILE`, env vars or a role). Point it at a dev bucket rather than production if you don't want local edits to go live. Tests don't need AWS: they run against an in-process S3 stub.

Every URL returns one response, so CloudFront can cache public pages. Links use `hx-boost` against full-page URLs, and in-page updates such as filters and tabs have their own fragment routes (`/articles/list`, `/about/tab`). Public pages render the same whether or not you're signed in, and admin controls live under `/admin`.

## MakeFile

Run build make command with tests

```bash
make all
```

Build the application

```bash
make build
```

Run the application

```bash
make run
```

Create DB container

```bash
make docker-run
```

Shutdown DB Container

```bash
make docker-down
```

DB Integrations Test:

```bash
make itest
```

Live reload the application:

```bash
make watch
```

Run the test suite:

```bash
make test
```

Clean up binary from the last build:

```bash
make clean
```

Regenerate the architecture diagrams in `docs/architecture/` (needs Graphviz and uv):

```bash
make diagrams
```
