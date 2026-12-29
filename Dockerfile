# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS ui
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/index.html web/tsconfig.json web/vite.config.ts ./
COPY web/src ./src
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd/subsonic-car ./cmd/subsonic-car
COPY internal ./internal
COPY web/embed*.go ./web/
COPY --from=ui /src/web/dist ./web/dist
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly \
    -buildvcs=false -trimpath -tags=embedui,container -ldflags='-s -w' \
    -o /out/subsonic-car ./cmd/subsonic-car && \
    install -d -m 0700 /out/volume/state

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/subsonic-car /subsonic-car
COPY --from=build --chown=10001:10001 --chmod=0700 /out/volume/ /data/
USER 10001:10001
ENV DATA_DIR=/data/state API_PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/subsonic-car", "healthcheck"]
ENTRYPOINT ["/subsonic-car"]
