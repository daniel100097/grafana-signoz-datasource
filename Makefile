.PHONY: build backend test check up down integration live package

PLUGIN_ID := daniel100097-signoz-datasource
GOOS ?= linux
GOARCH ?= amd64

build:
	npm ci
	npm run build
	$(MAKE) backend

backend:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags='-s -w' -o dist/gpx_signoz_$(GOOS)_$(GOARCH) ./pkg

test:
	go test -race ./pkg/...
	npm test

check: test
	go vet ./pkg/...
	npm run typecheck
	npm run format:check

up:
	docker compose up --build -d --wait

down:
	docker compose down

integration:
	docker compose --profile test run --build --rm integration

live:
	docker compose --profile live up -d --wait grafana-live
	python3 tests/integration/live.py

package:
	python3 scripts/package.py
