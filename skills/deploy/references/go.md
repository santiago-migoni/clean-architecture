# Deploy — Go

The complete, tested version of this code is [`examples/go`](../../../examples/go): the same application in every language. CI builds its image and calls it.

Files: `Dockerfile`, `.dockerignore` and `compose.yaml` at the module root (beside `go.mod`). The entry point is `cmd/api/main.go`; the composition root it starts is `internal/bootstrap/`.

## What the entry point needed

Nothing new. `cmd/api` already reads `DB_PATH` and `PORT` through `bootstrap.LoadSettings(os.Getenv)`, migrates through `bootstrap.New`, listens on every interface (`":" + port`) and drains the outboxes on a ticker. `modernc.org/sqlite` is pure Go, so the binary is built with `CGO_ENABLED=0` and runs on a distroless image with no shell; the migrations are embedded in the binary (`//go:embed`), so nothing but the binary is copied.

## Dockerfile

```dockerfile
# One image per entry point: each is a named final stage (`docker build --target api .`), built from its cmd/<app>.
# All of them share internal/; the image starts the entry point and nothing else. Configuration is not baked in: the
# environment sets DB_PATH and PORT, and internal/bootstrap/settings.go validates them at startup.

# modernc.org/sqlite is pure Go, so the binary is static (no cgo) and runs on distroless.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && mkdir /out/data

# The api entry point (cmd/api). Migrations run at startup (one replica, SQLite), and the outbox relay drains on a
# ticker in this process: its subscribers live on the in-process bus, so a separate worker would not see them.
FROM gcr.io/distroless/static-debian12:nonroot AS api
COPY --from=build /out/api /app/api
COPY --from=build --chown=nonroot:nonroot /out/data /data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/app/api"]
```

## .dockerignore

```text
# Only what the image builds: go.mod, go.sum, cmd/ and internal/. Never docs, local data or secrets.
*
!go.mod
!go.sum
!cmd/
!internal/
**/*_test.go
```

## compose.yaml

```yaml
# Local run of the api image: `docker compose up --build`. The configuration comes from here, not from the image.
services:
  api:
    build:
      context: .
      target: api
    environment:
      DB_PATH: /data/shop.db
      PORT: "8080"
    ports:
      - "8080:8080"
    volumes:
      - shop-data:/data

volumes:
  shop-data:
```

## Build and run

```bash
docker build --target api -t shop-api .
docker run --rm -p 8080:8080 -e DB_PATH=/data/shop.db -v shop-data:/data shop-api
docker compose up --build
```

## A second entry point (not in the example)

A `worker` that only drains the outboxes into an external broker is `cmd/worker/main.go`, built by the same build stage, with its own final stage:

```dockerfile
FROM build AS build-worker
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot AS worker
COPY --from=build-worker /out/worker /app/worker
ENTRYPOINT ["/app/worker"]
```

A `migrate` entry point (`cmd/migrate`: open the connection, run every module's migrations, exit) gets a stage the same way, and runs once before the api starts.
