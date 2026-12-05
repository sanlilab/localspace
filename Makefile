# Development tasks. Needs Go 1.27, golangci-lint 2.15 (brew install golangci-lint), Node 24, pnpm 12 and, for the
# documentation, Vale 3.29 (brew install vale).

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
# The dashboard: a Vite app the ui module embeds from its dist/.
DASHBOARD := internal/modules/ui/dashboard
# The documentation site: Starlight, deployed to GitHub Pages.
DOCS := docs
# The prose Vale checks against Simplified Technical English (.vale.ini).
PROSE := README.md CONTRIBUTING.md $(DOCS)/src/content internal/guide/use.md internal/guide/template.md internal/modules/mcp/instructions.md

.PHONY: help build dashboard docs docs-dev docs-cli docs-lint check-docs types test test-integration lint dupes fmt check check-go check-dashboard vuln tidy generate proto hooks release

## help: list the targets
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## //'

## build: build bin/localspace and its bin/lo link, with the dashboard, and the pm2 engine plugin bin/lo-plugin-pm2
build: dashboard
	go build -ldflags "$(LDFLAGS)" -o bin/localspace ./cmd/localspace
	ln -sf localspace bin/lo
	go build -o bin/lo-plugin-pm2 ./cmd/lo-plugin-pm2

# The official plugins and the platforms lo and they are released for. The plugins are Unix only: a plugin is not
# built for the Windows platforms, and a Windows file ends with .exe.
PLUGINS := pm2
PLATFORMS := darwin_arm64 darwin_amd64 linux_arm64 linux_amd64 windows_amd64 windows_arm64

## release: build lo, with the dashboard, and every official plugin for every platform into dist/, with checksums.txt (the release workflow runs it for a tag)
release: dashboard
	rm -rf dist && mkdir -p dist
	for p in $(PLATFORMS); do \
		export GOOS=$${p%_*} GOARCH=$${p#*_} CGO_ENABLED=0; \
		ext=; plugins="$(PLUGINS)"; if [ "$$GOOS" = windows ]; then ext=.exe; plugins=; fi; \
		go build -trimpath -ldflags "$(LDFLAGS)" -o dist/localspace_$$p$$ext ./cmd/localspace || exit 1; \
		for name in $$plugins; do \
			go build -trimpath -o dist/lo-plugin-$${name}_$$p ./cmd/lo-plugin-$$name || exit 1; \
		done; \
	done
	cd dist && shasum -a 256 localspace_* lo-plugin-* > checksums.txt

$(DASHBOARD)/node_modules: $(DASHBOARD)/package.json $(DASHBOARD)/pnpm-lock.yaml
	cd $(DASHBOARD) && pnpm install --frozen-lockfile
	touch $(DASHBOARD)/node_modules

## dashboard: build the dashboard into internal/modules/ui/dashboard/dist, which the binary embeds (.gitkeep keeps the directory in git)
dashboard: $(DASHBOARD)/node_modules
	cd $(DASHBOARD) && pnpm build
	touch $(DASHBOARD)/dist/.gitkeep

$(DOCS)/node_modules: $(DOCS)/package.json $(DOCS)/pnpm-lock.yaml
	cd $(DOCS) && pnpm install --frozen-lockfile
	touch $(DOCS)/node_modules

## docs: build the documentation site into docs/dist; fails on a link to a page or heading that is not there
docs: $(DOCS)/node_modules
	cd $(DOCS) && pnpm build

## docs-dev: serve the documentation site at http://localhost:4321/localspace/, updated on each change
docs-dev: $(DOCS)/node_modules
	cd $(DOCS) && pnpm dev

## docs-cli: write the command reference (docs/src/content/docs/reference/cli) from lo's commands and their help text
docs-cli:
	UPDATE_CLI_DOCS=1 go test ./cmd/localspace -run TestCLIReference -count=1

## docs-lint: check the prose against Simplified Technical English (Vale, .vale.ini)
docs-lint:
	vale $(PROSE)

## types: regenerate the dashboard's TypeScript types of internal/contract (tygo)
types:
	go tool tygo generate

## test: run the tests with the race detector (both modules: the main one and sdk/)
test:
	go test -race ./...
	cd sdk && go test -race ./...

## test-integration: run every test, including those that need Docker (start OrbStack or Docker first) or pm2 (skipped when pm2 is not on PATH)
test-integration:
	go test -race -tags integration -count=1 ./...

## lint: run every linter in .golangci.yml, oxlint for the dashboard, and the copy-paste check
lint: $(DASHBOARD)/node_modules dupes
	golangci-lint run ./...
	cd sdk && golangci-lint run ./...
	cd $(DASHBOARD) && pnpm lint

## dupes: fail on code copied across Go and the dashboard (jscpd, .jscpd.json; tests and generated code are left out)
dupes: $(DASHBOARD)/node_modules
	$(DASHBOARD)/node_modules/.bin/jscpd

## fmt: format the code (gofumpt, goimports, golines; prettier for the dashboard)
fmt: $(DASHBOARD)/node_modules
	golangci-lint fmt ./...
	cd sdk && golangci-lint fmt ./...
	cd $(DASHBOARD) && pnpm format

## check: what CI runs: fails on unformatted code, lint findings, copied code, type errors, failing tests or prose that is not STE
check: check-go check-dashboard check-docs dupes

## check-go: check's Go part (both modules): format, lint (also as built for Windows), tests with -race; needs no Node
check-go:
	golangci-lint fmt --diff ./...
	cd sdk && golangci-lint fmt --diff ./...
	golangci-lint run ./...
	cd sdk && golangci-lint run ./...
	GOOS=windows golangci-lint run ./...
	cd sdk && GOOS=windows golangci-lint run ./...
	go test -race ./...
	cd sdk && go test -race ./...

## check-dashboard: check's dashboard part: prettier, oxlint, tsc
check-dashboard: $(DASHBOARD)/node_modules
	cd $(DASHBOARD) && pnpm format:check && pnpm lint && pnpm typecheck

## check-docs: check's documentation part: Vale, prettier, and a build of the site that checks its links
check-docs: $(DOCS)/node_modules docs-lint
	cd $(DOCS) && pnpm format:check && pnpm build

## vuln: report known vulnerabilities in code both modules call, the Go release included (govulncheck; needs the network, so not part of check)
vuln:
	go tool govulncheck ./...
	go tool govulncheck -C sdk ./...

## tidy: tidy go.mod and go.sum of both modules
tidy:
	go mod tidy
	cd sdk && go mod tidy

## generate: regenerate the typed state queries (sqlc 1.31: go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1)
generate:
	sqlc generate

## proto: regenerate the plugin protocol's Go code (protoc, protoc-gen-go, protoc-gen-go-grpc)
proto:
	protoc --go_out=sdk --go_opt=module=github.com/sanlilab/localspace/sdk \
		--go-grpc_out=sdk --go-grpc_opt=module=github.com/sanlilab/localspace/sdk \
		api/localspace/plugin/v1/plugin.proto

## hooks: install the git hooks of lefthook.yml (checks on commit and push, each only for the side that changed)
hooks:
	go tool lefthook install
