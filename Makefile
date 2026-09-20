.PHONY: build backend test check lint format up down integration live package

PLUGIN_ID := daniel100097-signoz-datasource
GOOS ?= linux
GOARCH ?= amd64
BIN_EXT := $(if $(filter windows,$(GOOS)),.exe,)

build:
	pnpm install --frozen-lockfile
	pnpm build
	$(MAKE) backend

backend:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags='-s -w' -o dist/gpx_signoz_$(GOOS)_$(GOARCH)$(BIN_EXT) ./pkg

test:
	go test -race ./pkg/...
	pnpm test

check: test
	go vet ./pkg/...
	pnpm lint
	pnpm typecheck
	pnpm format:check

lint:
	pnpm lint

format:
	pnpm format

up:
	docker compose up --build -d --wait

down:
	docker compose down

integration:
	docker compose --profile test run --build --rm integration

live:
	docker compose --profile live up --build -d --wait grafana-live
	docker compose --profile test run --no-deps --rm -e GRAFANA_LIVE_URL=http://grafana-live:3000 integration python /tests/live.py

package:
	python3 scripts/package.py
