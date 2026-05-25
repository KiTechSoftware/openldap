# -----------------------------------------
# Stage 1: Build Go binaries
# -----------------------------------------
FROM golang:1.26-bookworm AS builder

WORKDIR /src
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY ./src .

# Build ldappy CLI and API binaries
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/ldappy ./cmd/cli
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/ldappy_api ./cmd/api


# -----------------------------------------
# Stage 2: Runtime
# -----------------------------------------
FROM debian:trixie-slim AS final

LABEL org.opencontainers.image.title="openldap" \
      org.opencontainers.image.description="Unified API + CLI + slapd stack" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/kitechsoftware/openldap" \
      org.opencontainers.image.version="0.5.1"

ENV DEBIAN_FRONTEND=noninteractive

# Copy binaries from builder
COPY --from=builder /out/ldappy /usr/local/bin/ldappy
COPY --from=builder /out/ldappy_api /usr/local/bin/ldappy_api

RUN mkdir -p /opt/supervisor/
# Copy configs and scripts
COPY docker/supervisord.template /opt/supervisor/supervisord.template
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
COPY scripts/healthcheck.sh /usr/local/bin/healthcheck.sh
COPY scripts/configure-tls.sh /usr/local/bin/configure-tls.sh
COPY scripts/secret-env.sh /usr/local/lib/secret-env.sh
COPY docker/schema/ /usr/share/ldappy/schema.d/

RUN chmod +x /usr/local/bin/ldappy /usr/local/bin/ldappy_api /usr/local/bin/entrypoint.sh /usr/local/bin/healthcheck.sh /usr/local/bin/configure-tls.sh

# Install dependencies: OpenLDAP, supervisor, utils
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    slapd ldap-utils ca-certificates openssl procps supervisor tini gosu && \
    rm -rf /var/lib/apt/lists/* && \
    mkdir -p /var/log/supervisor /var/log/ldap /var/log/ldappy /etc/ldappy /etc/ssl/ldap && \
    mkdir -p /usr/share/ldappy/defaults && \
    cp -a /etc/ldap/slapd.d /usr/share/ldappy/defaults/slapd.d && \
    cp -a /var/lib/ldap /usr/share/ldappy/defaults/ldap && \
    chown -R openldap:openldap /var/log/ldap /var/log/ldappy /etc/ldappy /etc/ssl/ldap

# Expose ports
EXPOSE 389 636 8080

VOLUME ["/var/lib/ldap", "/etc/ldap/slapd.d", "/etc/ldappy", "/etc/ssl/ldap"]

# Healthcheck for LDAP availability (basic anonymous check first, then authenticated if credentials available)
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD /usr/local/bin/healthcheck.sh combined || exit 1

# Use tini for signal forwarding and clean shutdown
ENTRYPOINT ["/usr/bin/tini", "--"]

# Entrypoint launches your init logic (starts slapd, then supervisor)
CMD ["/usr/local/bin/entrypoint.sh"]
