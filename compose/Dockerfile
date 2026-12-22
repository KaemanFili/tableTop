FROM golang:1.27.1-alpine3.24 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal ./internal
COPY templates ./templates
COPY plugins/bundled.go ./plugins/
COPY plugins/builtin/4 ./plugins/builtin/4

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tabletop .
RUN mkdir -p /runtime/data /runtime/tmp && \
    chown 10001:10001 /runtime/data && chmod 1777 /runtime/tmp

FROM scratch AS runtime
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build --chown=10001:10001 /out/tabletop /app/tabletop
COPY --from=build --chown=10001:10001 /runtime/data /app/data
COPY --from=build /runtime/tmp /tmp
COPY static ./static

USER 10001:10001
EXPOSE 18080
VOLUME ["/app/data"]
ENTRYPOINT ["/app/tabletop"]

# For hosts supplying Daggerheart and Pathfinder via a private mount.
FROM runtime AS current-catalogs
COPY plugins/builtin/4 ./plugins/builtin/4
COPY plugins/dnd-5e/5 ./plugins/dnd-5e/5

# Include all bundled catalogs. Mount older versions needed by pinned tables separately.
FROM current-catalogs AS bundled
COPY plugins/daggerheart/9 ./plugins/daggerheart/9
COPY plugins/pathfinder-2e/7 ./plugins/pathfinder-2e/7
