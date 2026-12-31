SHELL := /bin/sh
IMAGE ?= labcontroller:local

OAPI := github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
GOLANGCI := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
GITLEAKS := github.com/zricethezav/gitleaks/v8@v8.30.1
GENERATED := backend/internal/contract frontend/src/api/generated frontend/src/routeTree.gen.ts

.PHONY: generate check-generated check static integration race browser image container-smoke security fuzz migrate check-secret-files check-staged-secrets check-history-secrets

generate:
	cd backend && go run $(OAPI) --config oapi-codegen.yaml ../api/openapi.yaml
	cd frontend && npm run generate

check-generated: generate
	@changes=$$(git status --porcelain --untracked-files=all -- $(GENERATED)) && test -z "$$changes" || { git status --short -- $(GENERATED); git diff -- $(GENERATED); exit 1; }

static:
	cd backend && test -z "$$(gofmt -l cmd internal)"
	cd backend && go vet ./...
	cd backend && go run $(GOLANGCI) run ./...
	cd backend && go run $(GOLANGCI) run --build-tags integration ./...
	cd frontend && npm run lint
	cd frontend && npm run typecheck

check: static
	cd backend && go test ./...
	cd frontend && npm test
	cd frontend && npm run build

integration:
	cd backend && go test -tags integration -count=1 ./...

race:
	cd backend && CGO_ENABLED=1 go test -race -tags integration -count=1 ./...

browser:
	./scripts/browser-test.sh

image:
	docker build --tag "$(IMAGE)" .

container-smoke: image
	./scripts/container-smoke.sh "$(IMAGE)"

check-secret-files:
	@ignored=$$(git ls-files -ci --exclude-standard) || exit 1; \
	if [ -n "$$ignored" ]; then printf '%s\n' 'Ignored paths must stay out of version control.' "$$ignored" >&2; exit 1; fi

check-staged-secrets: check-secret-files
	cd backend && go run $(GITLEAKS) git .. --pre-commit --staged --redact --no-banner --config ../.gitleaks.toml

check-history-secrets: check-secret-files
	cd backend && go run $(GITLEAKS) git .. --redact --no-banner --config ../.gitleaks.toml

security: check-history-secrets
	cd backend && go run $(GOVULNCHECK) ./...
	cd frontend && npm audit --audit-level=moderate

fuzz:
	cd backend && go test ./internal/web -run '^$$' -fuzz '^FuzzLoginJSON$$' -fuzztime 20s
	cd backend && go test ./internal/web -run '^$$' -fuzz '^FuzzRequestJSON$$' -fuzztime 20s

migrate:
	cd backend && go run ./cmd/migrate
