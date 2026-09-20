# syntax=docker/dockerfile:1
ARG GRAFANA_VERSION=12.3.11
FROM node:22.22.0-bookworm AS frontend
WORKDIR /plugin
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN corepack enable
RUN --mount=type=cache,id=signoz-pnpm,target=/pnpm/store pnpm install --frozen-lockfile --store-dir /pnpm/store
COPY tsconfig.json vite.config.ts vitest.config.ts playwright.config.ts .oxlintrc.json .oxfmtrc.json ./
COPY src ./src
COPY tests/e2e ./tests/e2e
COPY README.md LICENSE ./
COPY docs/queries.md docs/architecture.md ./docs/
COPY provisioning/dashboards ./provisioning/dashboards
RUN pnpm check && pnpm build

FROM golang:1.26.5-bookworm AS backend
WORKDIR /plugin
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY pkg ./pkg
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go test -race -timeout 120s ./pkg/... && CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags='-s -w' -o /out/gpx_signoz_${TARGETOS}_${TARGETARCH} ./pkg

FROM grafana/grafana:${GRAFANA_VERSION}
COPY --from=frontend --chown=472:0 /plugin/dist /var/lib/grafana/plugins/daniel100097-signoz-datasource
COPY --from=backend --chown=472:0 /out/ /var/lib/grafana/plugins/daniel100097-signoz-datasource/
