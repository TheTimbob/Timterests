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

Content is read from and written to S3, including in local dev. Copy `.env.example` to `.env`, set `AWS_BUCKET_NAME` and `AWS_REGION`, and make AWS credentials available through the usual chain (an `AWS_PROFILE`, env vars or a role). Point it at a dev bucket rather than production if you don't want local edits to go live.

To work without AWS, set `LOCAL_STORAGE_DIR` to a folder laid out like the bucket instead. A copy of `storage/testdata` is a good start; copy it rather than pointing at it, because saves write to that folder. Tests run against the same in-process S3 stub.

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

## Deployment

The app runs on Lambda (arm64) behind CloudFront, using the [Lambda Web Adapter](https://github.com/awslabs/aws-lambda-web-adapter) so the same image still runs locally with `docker run`. See `docs/architecture/` for the AWS layout.

On CI success on `main`, `.github/workflows/deploy.yml` assumes the deploy role over GitHub OIDC (no AWS keys), pushes the image to ECR tagged with the commit SHA, updates the function and smoke tests `/health`, putting the previous image back if the smoke test fails. It only runs for pushes to this repo, never a fork's branch. The deploy role needs `lambda:GetFunction` and `lambda:UpdateFunctionCode` on the function, plus push to the repository. It reads these repository variables:

| Variable               | Purpose                         |
| ---------------------- | ------------------------------- |
| `AWS_DEPLOY_ROLE_ARN`  | OIDC deploy role                |
| `AWS_REGION`           | Region of the function and ECR  |
| `ECR_REPOSITORY`       | ECR repository name             |
| `LAMBDA_FUNCTION_NAME` | Function to update              |
| `SITE_URL`             | Public URL for the smoke test   |

The deploy only swaps the image. Configuration lives with the function:

- **Function environment:** `SSM_PARAMETER_PATH`, `AWS_BUCKET_NAME`, `SESSION_NAME`, `SITE_URL` and the non-secret `COGNITO_*` values. Lambda sets `AWS_REGION` itself, and the image sets `PORT`.
- **SSM Parameter Store** (`SecureString` under `SSM_PARAMETER_PATH`): `SESSION_KEY`, `COGNITO_CLIENT_SECRET` and `ORIGIN_SECRET`. Keep `PORT` out of it.

At startup the app loads every parameter under `SSM_PARAMETER_PATH` as an environment variable named after its last path segment, and exits if the call fails or finds nothing.
