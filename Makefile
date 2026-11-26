.PHONY: build check walk update

build:
	go build -o bin/relay-tui ./cmd/relay-tui

check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	go vet ./...
	go test -race -count=1 ./...
	@# The surface rules are rare-sequence properties: run them deep.
	go test -count=1 ./internal/ui -run TestSurfaceRules -rapid.checks=1000
	$(MAKE) walk

# Walks: scripts that use the real binary in tmux, as Kira would, against
# the fake hub. Each exits non-zero when a check fails.
walk:
	@for w in walks/*.sh; do echo "== $$w"; $$w || exit 1; done

# Keep dependencies current.
update:
	go get -u ./...
	go mod tidy
	$(MAKE) check
