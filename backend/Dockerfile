# Build context is the REPOSITORY ROOT, not backend/. The backend module has a
# `replace` onto the shared readingday module, which lives outside backend/ —
# with a context scoped to backend/ that path is unreachable and `go mod
# download` fails. Keep docker-compose, GH Actions and Coolify pointed at the
# root.
#
#   docker build -f backend/Dockerfile .

# Build stage
FROM golang:1.25-alpine3.22 AS builder

WORKDIR /src

# Module files first so the dependency download stays cached across source edits.
COPY readingday/go.mod readingday/go.sum ./readingday/
COPY backend/go.mod backend/go.sum ./backend/

WORKDIR /src/backend

# Download dependencies with cache mount
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Copy source: the shared module and the service itself
COPY readingday/ /src/readingday/
COPY backend/ /src/backend/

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

# Copy the binary from builder
COPY --from=builder /src/backend/main .

# Expose port
EXPOSE 8080

CMD ["./main"]
