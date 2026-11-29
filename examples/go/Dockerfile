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
