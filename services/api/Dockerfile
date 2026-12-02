# syntax=docker/dockerfile:1
# Control-plane API. Build context is the repo root (the module replaces
# `openharness` with ../.. to share the spec package).
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY spec ./spec
COPY services/api/go.mod services/api/go.sum ./services/api/
RUN cd services/api && go mod download
COPY services/api ./services/api
ARG VERSION=dev
ARG COMMIT=unknown
RUN cd services/api && go test -count=1 ./... \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" -o /out/api .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/api", "--healthcheck"]
ENTRYPOINT ["/api"]
