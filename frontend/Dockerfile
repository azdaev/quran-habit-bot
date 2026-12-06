# Build stage
FROM node:20-alpine AS builder

WORKDIR /app

# Copy package files
COPY package*.json ./

# Install dependencies with npm ci (faster and more reliable for production)
RUN npm ci

# Copy source code
COPY . .

# Vite inlines this at build time (set in CI via build-arg or in .env for local docker build)
ARG VITE_API_URL
ENV VITE_API_URL=${VITE_API_URL}

RUN npm run build

# Production stage
#
# adapter-static emits plain files — the build output is ~113KB. Serving it from
# node:20-alpine plus `serve` cost ~148MB of runtime to deliver that, so the
# runner is a static file server instead. Caddy is already the stack's edge
# proxy, so this adds no new technology.
FROM caddy:2-alpine AS runner

COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=builder /app/build /srv

EXPOSE 3000

CMD ["caddy", "run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"]
