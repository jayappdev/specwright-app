# Flow Studio tasks. `make check` runs what CI runs.
.PHONY: api check test test-race e2e lint vet fmt fmt-check ui-check ui-test ui-lint ui-fmt ui-fmt-check ui-build build dev devserver

check: fmt-check vet test ui-check

# --- Go ---------------------------------------------------------------------
test:
	go test ./...

test-race:
	go test -race ./...

# end-to-end smoke tests: the app layer on a temporary project, with a fake
# claude CLI (e2e/fakeclaude) that prints canned output; spends nothing
e2e:
	go test -tags e2e -race -count=1 ./e2e/...

vet:
	go vet ./...

# staticcheck, pinned; its settings are in staticcheck.conf. Not part of
# `check` because the first run downloads it; CI runs it as its own job.
lint:
	go run honnef.co/go/tools/cmd/staticcheck@2026.1 ./...

# the UI's list of backend methods and their TypeScript declarations,
# generated from App (app.go); TestAPIFiles fails when they are stale
api:
	go test -run TestAPIFiles -update -count=1 .

fmt:
	gofmt -w $$(git ls-files --cached --others --exclude-standard '*.go')

fmt-check:
	@out=$$(gofmt -l $$(git ls-files --cached --others --exclude-standard '*.go')); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# --- frontend ---------------------------------------------------------------
ui-check: ui-lint ui-fmt-check ui-test ui-build

ui-test:
	npm --prefix frontend test

ui-lint:
	npm --prefix frontend run lint

ui-fmt:
	npm --prefix frontend run format

ui-fmt-check:
	npm --prefix frontend run format:check

ui-build:
	npm --prefix frontend run build

# --- app --------------------------------------------------------------------
# FEATURES=chats,askai (or all: the owner's build, with SPECWRIGHT_OWNER_KEY);
# none: the core app (go run ./scripts/edition -list)
build:
	wails build -trimpath -ldflags "$$(go run ./scripts/edition -features '$(FEATURES)')"

# browser preview of the UI on http://localhost:5173 (mock backend)
dev:
	npm --prefix frontend run dev

# the real Go backend for the browser preview: run it, then `make dev`, and
# open the URL it prints (WORKSPACE=… opens a project folder at start)
devserver:
	go run . devserver $(if $(WORKSPACE),-workspace $(WORKSPACE))
