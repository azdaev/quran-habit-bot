# Build context is the REPOSITORY ROOT, not bot/. The bot module has a
# `replace` onto the shared readingday module, which lives outside bot/ — with a
# context scoped to bot/ that path is unreachable and `go mod download` fails.
# Keep docker-compose, GH Actions and Coolify pointed at the root.
#
#   docker build -f bot/Dockerfile .

# Goose build stage - cached separately
FROM golang:1.25-alpine3.22 AS goose-builder

# goose ships drivers for every database it supports; we use exactly one.
# Excluding the rest and stripping debug info takes the binary from 52MB to 11MB,
# which is three times the bot's own binary saved on every pull.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go install \
      -tags "no_clickhouse,no_libsql,no_mssql,no_mysql,no_sqlite3,no_vertica,no_ydb,no_turso" \
      -ldflags="-s -w" \
      github.com/pressly/goose/v3/cmd/goose@v3.26.0

# Application build stage
FROM golang:1.25-alpine3.22 AS builder

WORKDIR /src

# Module files first so the dependency download stays cached across source edits.
COPY readingday/go.mod readingday/go.sum ./readingday/
COPY bot/go.mod bot/go.sum ./bot/

WORKDIR /src/bot

# Download dependencies with cache mount
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Copy source: the shared module and the service itself
COPY readingday/ /src/readingday/
COPY bot/ /src/bot/

# Build the application with cache mounts. -s -w drops the symbol table and
# DWARF; Go panics still print readable stacks because those come from runtime
# metadata, which the linker keeps.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o main ./cmd/main.go

# Runtime stage
FROM alpine:3.22

WORKDIR /app

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates tzdata

# Copy goose binary from goose-builder
COPY --from=goose-builder /go/bin/goose /usr/local/bin/goose

# Copy the bot binary from builder
COPY --from=builder /src/bot/main .

# Copy migrations directory (needed for goose)
COPY --from=builder /src/bot/migrations ./migrations

# Mushaf pages are deliberately NOT in this image. The source of truth for
# sending a page is the mushaf_file_ids table: the bot hands Telegram a cached
# file_id and never touches disk. The PNGs are seed-time input, not a runtime
# dependency, so shipping 141MB of them on every deploy bought nothing.
#
# To (re)seed after a token change, a restore from an old backup, or a new
# theme, run from a checkout that has the images:
#   ./main seed-mushaf --dir assets/mushaf_pages [--dark]
# See bot/internal/seed/mushaf.go.

CMD ["./main"]
