# Pinned: a new `latest` would throw away every cached build below.
FROM rust:1.99-trixie AS build
WORKDIR /app
COPY . .
# Cache cargo's target dir between deploys so only changed crates recompile. A cache mount isn't
# part of the image, so the binary is copied out in the same step...
RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/usr/local/cargo/git \
    --mount=type=cache,target=/app/target \
    cargo build --release --locked \
    && cp target/release/backend /usr/local/bin/backend

FROM debian:trixie-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local/bin/backend ./backend
COPY --from=build /app/storage ./storage

ENV APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000
EXPOSE 8000
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s CMD curl -fsS http://localhost:8000/up || exit 1

CMD ["sh", "-c", "./backend migrate --force && exec ./backend"]
