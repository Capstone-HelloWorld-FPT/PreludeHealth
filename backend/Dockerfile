# Packages the release binary CI builds with `cargo build --release` (see .github/workflows/ci.yml),
# so Rust never compiles inside Docker. The base matches the CI runner (ubuntu-24.04-arm, as the server is ARM64) so the glibc
# the binary links against is always present: build the binary on that runner, not on a newer host.
FROM ubuntu:24.04
# tzdata: the scheduler resolves time zones (even UTC) from the system database.
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
RUN chown ubuntu:ubuntu /app
COPY --chown=ubuntu:ubuntu target/release/backend ./backend
COPY --chown=ubuntu:ubuntu storage ./storage
USER ubuntu

ENV APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000
EXPOSE 8000
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s CMD curl -fsS http://localhost:8000/up || exit 1

CMD ["sh", "-c", "./backend migrate --force && exec ./backend"]
