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

# Walks: EDN files that use the real binary in tmux, as Kira would, against
# the fake hub. factory's walk driver runs them, from a factory checkout
# beside this one; without it the target fails rather than skipping.
FACTORY ?= ../factory
walk:
	@test -f $(FACTORY)/skill/bb/walk.clj || { echo "walk: no driver at $(FACTORY)/skill/bb/walk.clj; walks need a factory checkout beside relay-tui (or FACTORY=<dir>)"; exit 1; }
	bb $(FACTORY)/skill/bb/walk.clj --root . walks/*.edn

# Keep dependencies current.
update:
	go get -u ./...
	go mod tidy
	$(MAKE) check
