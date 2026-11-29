# Golang build image, cross-compiling for the target platform (arm64 on Lambda)
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build

ARG TARGETOS
ARG TARGETARCH

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go tool templ generate

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o main cmd/api/main.go

# Lambda Web Adapter, which proxies Lambda invocations to the HTTP server
FROM public.ecr.aws/awsguru/aws-lambda-adapter:0.9.1 AS adapter

# Production image
FROM alpine:3.22.2 AS prod

WORKDIR /app

COPY --from=adapter /lambda-adapter /opt/extensions/lambda-adapter
COPY --from=build /app/main /app/main

ENV PORT=8080
ENV AWS_LWA_PORT=8080
ENV AWS_LWA_READINESS_CHECK_PATH=/health

EXPOSE 8080
ENTRYPOINT ["./main"]
